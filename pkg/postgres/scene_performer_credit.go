package postgres

import (
	"context"
	"fmt"

	"github.com/doug-martin/goqu/v9"
	"github.com/jmoiron/sqlx"
	"gopkg.in/guregu/null.v4"

	"github.com/stashapp/stash/pkg/librarylimit"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
)

const performersScenesTagsTable = "performers_scenes_tags"

var performersScenesTagsJoinTable = goqu.T(performersScenesTagsTable)

// scenePerformersTable links scenes to performers. A link holds the performer's
// credit in the scene, so a performer who stays in the scene keeps their row:
// only the performers who leave are deleted, with their tags, and only those
// who join are added.
type scenePerformersTable struct {
	joinTable
}

func (t *scenePerformersTable) replaceJoins(ctx context.Context, id int, performerIDs []int) error {
	existing, err := t.get(ctx, id)
	if err != nil {
		return err
	}

	if err := t.destroyJoins(ctx, id, sliceutil.Exclude(existing, performerIDs)); err != nil {
		return err
	}

	return t.insertJoins(ctx, id, sliceutil.Exclude(performerIDs, existing))
}

func (t *scenePerformersTable) destroyJoins(ctx context.Context, id int, performerIDs []int) error {
	if len(performerIDs) == 0 {
		return nil
	}

	if err := t.joinTable.destroyJoins(ctx, id, performerIDs); err != nil {
		return err
	}

	// ids out of range have no links to remove
	if idOutOfRange(id) {
		return nil
	}

	// each id is its own parameter, and a statement can only have 65535 of them
	return batchExec(idsInRange(performerIDs), defaultBatchSize, func(batch []int) error {
		q := dialect.Delete(performersScenesTagsJoinTable).Prepared(true).Where(
			performersScenesTagsJoinTable.Col(sceneIDColumn).Eq(id),
			performersScenesTagsJoinTable.Col(performerIDColumn).In(batch),
		)
		if _, err := exec(ctx, q); err != nil {
			return fmt.Errorf("destroying %s: %w", performersScenesTagsTable, err)
		}
		return nil
	})
}

func (t *scenePerformersTable) modifyJoins(ctx context.Context, id int, performerIDs []int, mode models.RelationshipUpdateMode) error {
	switch mode {
	case models.RelationshipUpdateModeSet:
		return t.replaceJoins(ctx, id, performerIDs)
	case models.RelationshipUpdateModeAdd:
		return t.addJoins(ctx, id, performerIDs)
	case models.RelationshipUpdateModeRemove:
		return t.destroyJoins(ctx, id, performerIDs)
	}

	return nil
}

type scenePerformerCreditRow struct {
	SceneID     int         `db:"scene_id"`
	PerformerID int         `db:"performer_id"`
	CreditedAs  null.String `db:"credited_as"`
	Role        null.String `db:"role"`
	Main        null.Bool   `db:"main"`
}

func (r scenePerformerCreditRow) resolve() models.ScenePerformerCredit {
	return models.ScenePerformerCredit{
		PerformerID: r.PerformerID,
		CreditedAs:  r.CreditedAs.Ptr(),
		Role:        r.Role.Ptr(),
		Main:        r.Main.Ptr(),
	}
}

type scenePerformerTagRow struct {
	SceneID     int `db:"scene_id"`
	PerformerID int `db:"performer_id"`
	TagID       int `db:"tag_id"`
}

func (qb *SceneStore) GetManyPerformerCredits(ctx context.Context, ids []int) ([][]models.ScenePerformerCredit, error) {
	type key struct{ scene, performer int }
	byScene := map[int][]models.ScenePerformerCredit{}
	tags := map[key][]int{}

	if err := batchExec(idsInRange(ids), defaultBatchSize, func(batch []int) error {
		q := dialect.From(scenesPerformersJoinTable).Prepared(true).
			Select(sceneIDColumn, performerIDColumn, "credited_as", "role", "main").
			Where(scenesPerformersJoinTable.Col(sceneIDColumn).In(batch)).
			Order(goqu.C(sceneIDColumn).Asc(), goqu.C(performerIDColumn).Asc())

		const single = false
		if err := queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
			var row scenePerformerCreditRow
			if err := rows.StructScan(&row); err != nil {
				return err
			}
			byScene[row.SceneID] = append(byScene[row.SceneID], row.resolve())
			return nil
		}); err != nil {
			return err
		}

		q = dialect.From(performersScenesTagsJoinTable).Prepared(true).
			Select(sceneIDColumn, performerIDColumn, tagIDColumn).
			Where(performersScenesTagsJoinTable.Col(sceneIDColumn).In(batch)).
			Order(goqu.C(sceneIDColumn).Asc(), goqu.C(performerIDColumn).Asc(), goqu.C(tagIDColumn).Asc())

		return queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
			var row scenePerformerTagRow
			if err := rows.StructScan(&row); err != nil {
				return err
			}
			k := key{row.SceneID, row.PerformerID}
			tags[k] = append(tags[k], row.TagID)
			return nil
		})
	}); err != nil {
		return nil, fmt.Errorf("getting scene performer credits: %w", err)
	}

	ret := make([][]models.ScenePerformerCredit, len(ids))
	for i, id := range ids {
		credits := byScene[id]
		ret[i] = make([]models.ScenePerformerCredit, len(credits))
		for j, c := range credits {
			c.TagIDs = tags[key{id, c.PerformerID}]
			ret[i][j] = c
		}
	}
	return ret, nil
}

func (qb *SceneStore) GetPerformerRoles(ctx context.Context) ([]string, error) {
	table := scenesPerformersJoinTable
	scenes := goqu.T(sceneTable)
	role := table.Col("role")
	q := dialect.From(table).InnerJoin(scenes, goqu.On(scenes.Col(idColumn).Eq(table.Col(sceneIDColumn)))).
		Select(role).Where(role.IsNotNull()).GroupBy(role).
		Order(goqu.COUNT("*").Desc(), role.Asc())
	q = librarylimit.Apply(ctx, q, librarylimit.Scenes)

	ret := []string{}
	const single = false
	if err := queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
		var v string
		if err := rows.Scan(&v); err != nil {
			return err
		}
		ret = append(ret, v)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("getting scene performer roles: %w", err)
	}
	return ret, nil
}

func (qb *SceneStore) SetPerformerCredits(ctx context.Context, sceneID int, credits []models.ScenePerformerCredit) error {
	credits, err := models.NormalizeScenePerformerCredits(credits)
	if err != nil {
		return err
	}

	if err := scenesPerformersTableMgr.replaceJoins(ctx, sceneID, models.ScenePerformerCreditPerformerIDs(credits)); err != nil {
		return err
	}

	for _, c := range credits {
		q := dialect.Update(scenesPerformersJoinTable).Prepared(true).Set(goqu.Record{
			"credited_as": null.StringFromPtr(c.CreditedAs),
			"role":        null.StringFromPtr(c.Role),
			"main":        null.BoolFromPtr(c.Main),
		}).Where(
			scenesPerformersJoinTable.Col(sceneIDColumn).Eq(sceneID),
			scenesPerformersJoinTable.Col(performerIDColumn).Eq(c.PerformerID),
		)
		if _, err := exec(ctx, q); err != nil {
			return fmt.Errorf("setting credit of performer %d: %w", c.PerformerID, err)
		}
	}

	if _, err := exec(ctx, dialect.Delete(performersScenesTagsJoinTable).Prepared(true).Where(
		performersScenesTagsJoinTable.Col(sceneIDColumn).Eq(sceneID),
	)); err != nil {
		return fmt.Errorf("destroying %s: %w", performersScenesTagsTable, err)
	}

	for _, c := range credits {
		for _, tagID := range c.TagIDs {
			if idOutOfRange(tagID) {
				return foreignKeyNotFoundError(tagIDColumn, tagID)
			}
			q := dialect.Insert(performersScenesTagsJoinTable).Prepared(true).Rows(goqu.Record{
				sceneIDColumn:     sceneID,
				performerIDColumn: c.PerformerID,
				tagIDColumn:       tagID,
			})
			if _, err := exec(ctx, q); err != nil {
				if isForeignKeyError(err) {
					return foreignKeyNotFoundError(tagIDColumn, tagID)
				}
				return fmt.Errorf("setting tags of performer %d: %w", c.PerformerID, err)
			}
		}
	}

	return nil
}
