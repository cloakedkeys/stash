//go:build integration
// +build integration

package database_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stashapp/stash/pkg/models"
)

// BenchmarkBulkSceneUpdate500 measures one part of an edit of many scenes, done
// the way bulkSceneUpdate does it: one transaction that finds each scene, loads
// its locked fields and updates it, then a read of each scene afterwards. The
// page sends 500 scenes at a time (EDIT_CHUNK_SIZE in
// ui/v2.5/src/components/List/chunkRunner.ts). A part should take under two
// seconds, so that other writers aren't held up for long.
//
//	go test -tags "sqlite_stat4 sqlite_math_functions integration" -run '^$' -bench BulkSceneUpdate500 ./pkg/database
func BenchmarkBulkSceneUpdate500(b *testing.B) {
	const n = 500
	ids := make([]int, n)
	runTxn(b, func(ctx context.Context) error {
		for i := range ids {
			s := models.Scene{Title: fmt.Sprintf("bulk update %d", i)}
			if err := db.Scene().Create(ctx, &s, nil); err != nil {
				return err
			}
			ids[i] = s.ID
		}
		return nil
	})
	b.Cleanup(func() {
		runTxn(b, func(ctx context.Context) error {
			for _, id := range ids {
				if err := db.Scene().Destroy(ctx, id); err != nil {
					return err
				}
			}
			return nil
		})
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// every run writes: the tag is added, then removed
		mode := models.RelationshipUpdateModeAdd
		if i%2 == 1 {
			mode = models.RelationshipUpdateModeRemove
		}
		partial := models.NewScenePartial()
		partial.Details = models.NewOptionalString(fmt.Sprintf("run %d", i))
		partial.TagIDs = &models.UpdateIDs{IDs: []int{tagIDs[0]}, Mode: mode}

		runTxn(b, func(ctx context.Context) error {
			qb := db.Scene()
			for _, id := range ids {
				s, err := qb.Find(ctx, id)
				if err != nil {
					return err
				}
				if err := s.LoadLockState(ctx, qb); err != nil {
					return err
				}
				p := partial
				s.RemoveLockedFields(&p)
				if _, err := qb.UpdatePartial(ctx, id, p); err != nil {
					return err
				}
			}
			return nil
		})

		// the scenes are read again after the transaction, one at a time
		for _, id := range ids {
			runTxn(b, func(ctx context.Context) error {
				_, err := db.Scene().Find(ctx, id)
				return err
			})
		}
	}
}
