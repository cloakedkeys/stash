package postgres

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/doug-martin/goqu/v9"

	"github.com/stashapp/stash/pkg/models"
)

// MarkStashIDSeen sets the time of the scene's match on the endpoint to seenAt,
// unless it's later already. It returns false if the scene isn't matched with
// stashID there. Only that row changes, so that an edit of other matches in
// the meantime stays.
func (qb *SceneStore) MarkStashIDSeen(ctx context.Context, sceneID int, endpoint string, stashID string, seenAt time.Time) (bool, error) {
	ids, err := scenesStashIDsTableMgr.get(ctx, sceneID)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(ids, func(s models.StashID) bool { return s.Endpoint == endpoint && s.StashID == stashID })
	if i < 0 {
		return false, nil
	}
	if !ids[i].UpdatedAt.Before(seenAt) {
		return true, nil
	}

	q := dialect.Update(scenesStashIDsJoinTable).Set(goqu.Record{"updated_at": seenAt}).Where(
		scenesStashIDsJoinTable.Col(sceneIDColumn).Eq(sceneID),
		scenesStashIDsJoinTable.Col("endpoint").Eq(endpoint),
		scenesStashIDsJoinTable.Col("stash_id").Eq(stashID),
	)
	res, err := exec(ctx, q)
	if err != nil {
		return false, fmt.Errorf("updating stash id: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
