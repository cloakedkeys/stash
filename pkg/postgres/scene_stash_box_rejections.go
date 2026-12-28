package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/jmoiron/sqlx"
	"gopkg.in/guregu/null.v4/zero"

	"github.com/stashapp/stash/pkg/models"
)

var stashBoxRejectionsTable = goqu.T("scene_stash_box_rejections")

type stashBoxRejectionRow struct {
	SceneID   int         `db:"scene_id"`
	Endpoint  string      `db:"endpoint"`
	StashID   string      `db:"stash_id"`
	CreatedAt Timestamp   `db:"created_at"`
	Reported  zero.String `db:"reported_fingerprints"`
}

func stashBoxRejectionWhere(sceneID int, endpoint, stashID string) exp.Ex {
	return exp.Ex{sceneIDColumn: sceneID, "endpoint": endpoint, "stash_id": stashID}
}

// RejectStashBoxMatch remembers that a stash-box scene isn't this scene. It
// does nothing if this is known already.
func (qb *SceneStore) RejectStashBoxMatch(ctx context.Context, sceneID int, endpoint, stashID string) error {
	row := goqu.Record(stashBoxRejectionWhere(sceneID, endpoint, stashID))
	row["created_at"] = UTCTimestamp{Timestamp{time.Now()}}
	if _, err := exec(ctx, dialect.Insert(stashBoxRejectionsTable).Prepared(true).Rows(row).OnConflict(goqu.DoNothing())); err != nil {
		return fmt.Errorf("storing rejected stash-box match: %w", err)
	}
	return nil
}

// RestoreStashBoxMatch forgets that a stash-box scene isn't this scene. It
// returns whether that was known.
func (qb *SceneStore) RestoreStashBoxMatch(ctx context.Context, sceneID int, endpoint, stashID string) (bool, error) {
	ret, err := exec(ctx, dialect.Delete(stashBoxRejectionsTable).Prepared(true).Where(stashBoxRejectionWhere(sceneID, endpoint, stashID)))
	if err != nil {
		return false, fmt.Errorf("removing rejected stash-box match: %w", err)
	}
	n, err := ret.RowsAffected()
	return n > 0, err
}

// SetStashBoxMatchReport stores which fingerprints were reported to the
// stash-box for a rejection. None clears it. It returns false if there is
// no such rejection.
func (qb *SceneStore) SetStashBoxMatchReport(ctx context.Context, sceneID int, endpoint, stashID string, reported []models.ReportedFingerprint) (bool, error) {
	var value interface{}
	if len(reported) > 0 {
		data, err := json.Marshal(reported)
		if err != nil {
			return false, err
		}
		value = string(data)
	}
	q := dialect.Update(stashBoxRejectionsTable).Prepared(true).
		Set(goqu.Record{"reported_fingerprints": value}).
		Where(stashBoxRejectionWhere(sceneID, endpoint, stashID))
	ret, err := exec(ctx, q)
	if err != nil {
		return false, fmt.Errorf("storing reported fingerprints: %w", err)
	}
	n, err := ret.RowsAffected()
	return n > 0, err
}

// GetManyStashBoxRejections returns the stash-box scenes that each of the
// scenes isn't.
func (qb *SceneStore) GetManyStashBoxRejections(ctx context.Context, ids []int) ([][]models.StashBoxRejection, error) {
	byScene := map[int][]models.StashBoxRejection{}
	if err := batchExec(ids, defaultBatchSize, func(batch []int) error {
		q := dialect.From(stashBoxRejectionsTable).Prepared(true).
			Select(sceneIDColumn, "endpoint", "stash_id", "created_at", "reported_fingerprints").
			Where(goqu.C(sceneIDColumn).In(batch)).
			Order(goqu.C("created_at").Asc(), goqu.C("endpoint").Asc(), goqu.C("stash_id").Asc())

		const single = false
		return queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
			var row stashBoxRejectionRow
			if err := rows.StructScan(&row); err != nil {
				return err
			}
			r := models.StashBoxRejection{
				Endpoint:  row.Endpoint,
				StashID:   row.StashID,
				CreatedAt: row.CreatedAt.Timestamp,
			}
			if row.Reported.String != "" {
				if err := json.Unmarshal([]byte(row.Reported.String), &r.ReportedFingerprints); err != nil {
					return fmt.Errorf("reading reported fingerprints: %w", err)
				}
			}
			byScene[row.SceneID] = append(byScene[row.SceneID], r)
			return nil
		})
	}); err != nil {
		return nil, fmt.Errorf("getting rejected stash-box matches: %w", err)
	}

	ret := make([][]models.StashBoxRejection, len(ids))
	for i, id := range ids {
		ret[i] = byScene[id]
	}
	return ret, nil
}

// MergeStashBoxRejections gives the destination the rejected stash-box matches
// of the sources, except for its own stash IDs, combining any reported
// fingerprints when scenes rejected the same match.
func (qb *SceneStore) MergeStashBoxRejections(ctx context.Context, destinationID int, sourceIDs []int) error {
	if len(sourceIDs) > 0 {
		// a mark or report added meanwhile would be lost when the source is deleted
		if err := lockRows(ctx, sceneTable, append([]int{destinationID}, sourceIDs...)); err != nil {
			return err
		}
	}
	for _, id := range sourceIDs {
		if _, err := dbWrapper.Exec(ctx, `INSERT INTO scene_stash_box_rejections (scene_id, endpoint, stash_id, reported_fingerprints, created_at)
SELECT ?, endpoint, stash_id, reported_fingerprints, created_at FROM scene_stash_box_rejections WHERE scene_id = ?
ON CONFLICT DO NOTHING`, destinationID, id); err != nil {
			return fmt.Errorf("merging rejected stash-box matches: %w", err)
		}
	}
	if err := qb.combineMergedStashBoxReports(ctx, destinationID, sourceIDs); err != nil {
		return err
	}
	return qb.removeAppliedRejections(ctx, destinationID)
}

func (qb *SceneStore) combineMergedStashBoxReports(ctx context.Context, destinationID int, sourceIDs []int) error {
	if len(sourceIDs) == 0 {
		return nil
	}
	all, err := qb.GetManyStashBoxRejections(ctx, append([]int{destinationID}, sourceIDs...))
	if err != nil {
		return err
	}

	type matchKey struct {
		endpoint string
		stashID  string
	}
	dest := make(map[matchKey][]models.ReportedFingerprint, len(all[0]))
	for _, r := range all[0] {
		dest[matchKey{r.Endpoint, r.StashID}] = slices.Clone(r.ReportedFingerprints)
	}

	var changed []matchKey
	seenChanged := make(map[matchKey]bool)
	for _, rejections := range all[1:] {
		for _, r := range rejections {
			if len(r.ReportedFingerprints) == 0 {
				continue
			}
			key := matchKey{r.Endpoint, r.StashID}
			combined := dest[key]
			before := len(combined)
			for _, fp := range r.ReportedFingerprints {
				if !slices.Contains(combined, fp) {
					combined = append(combined, fp)
				}
			}
			if len(combined) > before {
				dest[key] = combined
				if !seenChanged[key] {
					seenChanged[key] = true
					changed = append(changed, key)
				}
			}
		}
	}

	for _, key := range changed {
		if _, err := qb.SetStashBoxMatchReport(ctx, destinationID, key.endpoint, key.stashID, dest[key]); err != nil {
			return err
		}
	}
	return nil
}

// removeAppliedRejections removes the rejections of stash IDs that the scene
// has. It has one after all, so a real match wins.
func (qb *SceneStore) removeAppliedRejections(ctx context.Context, id int) error {
	if _, err := dbWrapper.Exec(ctx, `DELETE FROM scene_stash_box_rejections WHERE scene_id = ? AND EXISTS (
SELECT 1 FROM scene_stash_ids s WHERE s.scene_id = scene_stash_box_rejections.scene_id
AND s.endpoint = scene_stash_box_rejections.endpoint AND s.stash_id = scene_stash_box_rejections.stash_id)`, id); err != nil {
		return fmt.Errorf("removing rejected stash-box matches: %w", err)
	}
	return nil
}
