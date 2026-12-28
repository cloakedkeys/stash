package postgres

import (
	"context"
	"errors"
	"fmt"
)

// studioContentTables are the tables of what a studio can have, besides child
// studios.
var studioContentTables = []string{sceneTable, imageTable, galleryTable, groupTable, audioTable}

// studioHierarchyLockSpace is the first key of LockStudioHierarchy's lock.
const studioHierarchyLockSpace = 0x73747564 // "stud"

// LockStudioHierarchy implements studio.HierarchyLocker.
func (qb *StudioStore) LockStudioHierarchy(ctx context.Context) error {
	if _, err := dbWrapper.Exec(ctx, "SELECT pg_advisory_xact_lock(?, ?)", studioHierarchyLockSpace, 0); err != nil {
		return fmt.Errorf("locking parent studios: %w", err)
	}
	return nil
}

func (qb *StudioStore) LockForMerge(ctx context.Context, ids []int) error {
	// first, so a merge that waits for it holds nothing else
	if err := qb.LockStudioHierarchy(ctx); err != nil {
		return err
	}
	if err := lockRows(ctx, studioTable, ids); err != nil {
		return err
	}

	// existing ones are changed without the row of the studio
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	if _, err := dbWrapper.Exec(ctx, "SELECT 1 FROM studios_user_data WHERE studio_id IN "+getInBinding(len(ids))+" ORDER BY studio_id, user_id FOR UPDATE", args...); err != nil {
		return fmt.Errorf("locking ratings and favorites: %w", err)
	}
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
