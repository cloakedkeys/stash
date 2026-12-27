package postgres

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/jmoiron/sqlx"

	"github.com/stashapp/stash/pkg/models"
)

const otherSceneIDColumn = "other_scene_id"

var duplicateRejectionsTable = goqu.T("scene_duplicate_rejections")

// each pair has three values, and SQLite allows a limited number of them
const duplicateRejectionBatchSize = 300

func inPairBatches(pairs []models.ScenePair, fn func(batch []models.ScenePair) (int64, error)) (int, error) {
	total := 0
	for start := 0; start < len(pairs); start += duplicateRejectionBatchSize {
		n, err := fn(pairs[start:min(start+duplicateRejectionBatchSize, len(pairs))])
		if err != nil {
			return total, err
		}
		total += int(n)
	}
	return total, nil
}

// RejectDuplicates remembers that the scenes of each pair aren't duplicates.
// It returns how many pairs weren't known before.
func (qb *SceneStore) RejectDuplicates(ctx context.Context, pairs []models.ScenePair) (int, error) {
	now := UTCTimestamp{Timestamp{time.Now()}}
	return inPairBatches(pairs, func(batch []models.ScenePair) (int64, error) {
		rows := make([]interface{}, len(batch))
		for i, p := range batch {
			rows[i] = goqu.Record{sceneIDColumn: p[0], otherSceneIDColumn: p[1], "created_at": now}
		}
		ret, err := exec(ctx, dialect.Insert(duplicateRejectionsTable).Prepared(true).Rows(rows...).OnConflict(goqu.DoNothing()))
		if err != nil {
			return 0, fmt.Errorf("storing scenes that aren't duplicates: %w", err)
		}
		return ret.RowsAffected()
	})
}

// RestoreDuplicates forgets that the scenes of each pair aren't duplicates.
// It returns how many of the pairs were known.
func (qb *SceneStore) RestoreDuplicates(ctx context.Context, pairs []models.ScenePair) (int, error) {
	// A merge would give the pair to the scene that's kept. Like the reject,
	// which does it for the foreign keys, it waits for a merge first.
	var ids []int
	for _, p := range pairs {
		ids = append(ids, p[0], p[1])
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if err := batchExec(ids, defaultBatchSize, func(batch []int) error {
		args := make([]interface{}, len(batch))
		for i, id := range batch {
			args[i] = id
		}
		_, err := dbWrapper.Exec(ctx, "SELECT 1 FROM "+sceneTable+" WHERE id IN "+getInBinding(len(batch))+" ORDER BY id FOR KEY SHARE", args...)
		return err
	}); err != nil {
		return 0, fmt.Errorf("locking scenes: %w", err)
	}

	return inPairBatches(pairs, func(batch []models.ScenePair) (int64, error) {
		where := make([]exp.Expression, len(batch))
		for i, p := range batch {
			where[i] = goqu.Ex{sceneIDColumn: p[0], otherSceneIDColumn: p[1]}
		}
		ret, err := exec(ctx, dialect.Delete(duplicateRejectionsTable).Prepared(true).Where(goqu.Or(where...)))
		if err != nil {
			return 0, fmt.Errorf("removing scenes that aren't duplicates: %w", err)
		}
		return ret.RowsAffected()
	})
}

func (qb *SceneStore) queryDuplicateRejections(ctx context.Context, q *goqu.SelectDataset) ([]models.ScenePair, error) {
	var ret []models.ScenePair
	const single = false
	err := queryFunc(ctx, q.Order(goqu.C(sceneIDColumn).Asc(), goqu.C(otherSceneIDColumn).Asc()), single, func(rows *sqlx.Rows) error {
		var a, b int
		if err := rows.Scan(&a, &b); err != nil {
			return err
		}
		ret = append(ret, models.NewScenePair(a, b))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("getting scenes that aren't duplicates: %w", err)
	}
	return ret, nil
}

// GetDuplicateRejections returns every pair of scenes that aren't duplicates.
func (qb *SceneStore) GetDuplicateRejections(ctx context.Context) ([]models.ScenePair, error) {
	return qb.queryDuplicateRejections(ctx, dialect.From(duplicateRejectionsTable).Select(sceneIDColumn, otherSceneIDColumn))
}

// GetManyNotDuplicateOf returns the ids of the scenes that each of the scenes
// isn't a duplicate of.
func (qb *SceneStore) GetManyNotDuplicateOf(ctx context.Context, ids []int) ([][]int, error) {
	others := map[int][]int{}
	if err := batchExec(ids, defaultBatchSize/2, func(batch []int) error {
		pairs, err := qb.queryDuplicateRejections(ctx, dialect.From(duplicateRejectionsTable).Prepared(true).
			Select(sceneIDColumn, otherSceneIDColumn).
			Where(goqu.Or(goqu.C(sceneIDColumn).In(batch), goqu.C(otherSceneIDColumn).In(batch))))
		if err != nil {
			return err
		}
		wanted := make(map[int]bool, len(batch))
		for _, id := range batch {
			wanted[id] = true
		}
		for _, p := range pairs {
			if wanted[p[0]] {
				others[p[0]] = append(others[p[0]], p[1])
			}
			if wanted[p[1]] {
				others[p[1]] = append(others[p[1]], p[0])
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	ret := make([][]int, len(ids))
	for i, id := range ids {
		ret[i] = others[id]
	}
	return ret, nil
}

// MergeDuplicateRejections gives the destination the pairs of the sources,
// except for those between the merged scenes.
func (qb *SceneStore) MergeDuplicateRejections(ctx context.Context, destinationID int, sourceIDs []int) error {
	merged := map[int]bool{destinationID: true}
	for _, id := range sourceIDs {
		merged[id] = true
	}

	// Otherwise a pair that somebody adds now would be deleted with the source.
	if err := lockRows(ctx, sceneTable, sourceIDs); err != nil {
		return err
	}
	others, err := qb.GetManyNotDuplicateOf(ctx, sourceIDs)
	if err != nil {
		return err
	}

	seen := map[int]bool{}
	var pairs []models.ScenePair
	for _, list := range others {
		for _, id := range list {
			if !merged[id] && !seen[id] {
				seen[id] = true
				pairs = append(pairs, models.NewScenePair(destinationID, id))
			}
		}
	}
	// the pairs of the sources are deleted with them
	_, err = qb.RejectDuplicates(ctx, pairs)
	return err
}
