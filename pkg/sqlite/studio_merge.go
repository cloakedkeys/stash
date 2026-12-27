package sqlite

import (
	"context"
	"errors"
	"fmt"
)

// studioContentTables are the tables of what a studio can have, besides child
// studios.
var studioContentTables = []string{sceneTable, imageTable, galleryTable, groupTable, audioTable}

// LockForMerge does nothing: SQLite writes one transaction at a time.
func (qb *StudioStore) LockForMerge(ctx context.Context, ids []int) error {
	return nil
}

// Merge moves the content, the child studios and every user's rating and
// favorite of the source studios to the destination, and deletes the sources.
// Their other details aren't kept: see studio.Merge.
func (qb *StudioStore) Merge(ctx context.Context, source []int, destination int) error {
	if len(source) == 0 {
		return nil
	}

	inBinding := getInBinding(len(source))
	args := []interface{}{destination}
	for _, id := range source {
		if id == destination {
			return errors.New("cannot merge where source == destination")
		}
		args = append(args, id)
	}

	for _, table := range studioContentTables {
		if _, err := dbWrapper.Exec(ctx, "UPDATE "+table+" SET studio_id = ? WHERE studio_id IN "+inBinding, args...); err != nil {
			return fmt.Errorf("moving %s: %w", table, err)
		}
	}

	if _, err := dbWrapper.Exec(ctx, "UPDATE "+studioTable+" SET parent_id = ? WHERE parent_id IN "+inBinding+" AND id <> ?", append(args, destination)...); err != nil {
		return fmt.Errorf("moving child studios: %w", err)
	}

	// one at a time, since the first one with a value wins
	for _, id := range source {
		if _, err := dbWrapper.Exec(ctx, `INSERT INTO studios_user_data (studio_id, user_id, rating, favorite)
SELECT ?, user_id, rating, favorite FROM studios_user_data WHERE studio_id = ?
ON CONFLICT (studio_id, user_id) DO UPDATE SET
rating = COALESCE(studios_user_data.rating, excluded.rating),
favorite = studios_user_data.favorite OR excluded.favorite`, destination, id); err != nil {
			return fmt.Errorf("moving ratings and favorites: %w", err)
		}
	}

	for _, id := range source {
		if err := qb.Destroy(ctx, id); err != nil {
			return err
		}
	}

	return nil
}
