//go:build integration

package database_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func TestSceneDuplicateRejections(t *testing.T) {
	pair := models.NewScenePair

	runWithRollbackTxn(t, "pairs", func(t *testing.T, ctx context.Context) {
		qb := db.Scene()
		var ids []int
		for i := 0; i < 5; i++ {
			s := models.NewScene()
			require.NoError(t, qb.Create(ctx, &s, nil))
			ids = append(ids, s.ID)
		}
		reject := func(want int, pairs ...models.ScenePair) {
			t.Helper()
			n, err := qb.RejectDuplicates(ctx, pairs)
			require.NoError(t, err)
			assert.Equal(t, want, n)
		}
		all := func(want ...models.ScenePair) {
			t.Helper()
			got, err := qb.GetDuplicateRejections(ctx)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		}

		all()
		reject(0)
		reject(2, pair(ids[1], ids[0]), pair(ids[2], ids[0]))
		// the same pair in another order is the same row
		reject(1, pair(ids[0], ids[1]), pair(ids[1], ids[3]))
		all(pair(ids[0], ids[1]), pair(ids[0], ids[2]), pair(ids[1], ids[3]))

		others, err := qb.GetManyNotDuplicateOf(ctx, []int{ids[4], ids[0], ids[1]})
		require.NoError(t, err)
		assert.Equal(t, [][]int{nil, {ids[1], ids[2]}, {ids[0], ids[3]}}, others)

		n, err := qb.RestoreDuplicates(ctx, []models.ScenePair{pair(ids[2], ids[0]), pair(ids[2], ids[3])})
		require.NoError(t, err)
		assert.Equal(t, 1, n)

		// 0-1 and 1-3 are left. Merging 1 into 0 drops the first and moves the second
		reject(1, pair(ids[1], ids[4]))
		require.NoError(t, qb.MergeDuplicateRejections(ctx, ids[0], []int{ids[1], ids[4]}))
		require.NoError(t, qb.Destroy(ctx, ids[1]))
		require.NoError(t, qb.Destroy(ctx, ids[4]))
		all(pair(ids[0], ids[3]))

		// a deleted scene takes its pairs with it
		require.NoError(t, qb.Destroy(ctx, ids[3]))
		all()
	})

	// more than fit into one statement
	runWithRollbackTxn(t, "many", func(t *testing.T, ctx context.Context) {
		var ids []int
		for i := 0; i < 45; i++ {
			s := models.NewScene()
			require.NoError(t, db.Scene().Create(ctx, &s, nil))
			ids = append(ids, s.ID)
		}
		var pairs []models.ScenePair
		for i, a := range ids {
			for _, b := range ids[i+1:] {
				pairs = append(pairs, pair(a, b))
			}
		}
		n, err := db.Scene().RejectDuplicates(ctx, pairs)
		require.NoError(t, err)
		assert.Equal(t, 990, n)
		n, err = db.Scene().RestoreDuplicates(ctx, pairs)
		require.NoError(t, err)
		assert.Equal(t, 990, n)
	})
}

// 1 and 2 are similar, and 2 and 3, but 1 and 3 aren't.
func TestFindDuplicatesWithRejectedChain(t *testing.T) {
	runWithRollbackTxn(t, "chain", func(t *testing.T, ctx context.Context) {
		folder := &models.Folder{Path: "rejected_chain"}
		require.NoError(t, db.Folder().Create(ctx, folder))
		var ids []int
		for i, bits := range []int64{0, 1, 3} {
			basename := fmt.Sprintf("chain_%d.mp4", i)
			f := &models.VideoFile{BaseFile: &models.BaseFile{
				Path: folder.Path + "/" + basename, Basename: basename, ParentFolderID: folder.ID,
				Fingerprints: models.Fingerprints{{Type: models.FingerprintTypePhash, Fingerprint: int64(0x3c3c5a5a3c3c5a5a) ^ bits}},
			}, Duration: 10}
			require.NoError(t, db.File().Create(ctx, f))
			s := models.NewScene()
			require.NoError(t, db.Scene().Create(ctx, &s, []models.FileID{f.ID}))
			ids = append(ids, s.ID)
		}

		find := func(rejected ...models.ScenePair) [][]int {
			groups, err := db.Scene().FindDuplicates(ctx, 1, -1, nil, false, rejected)
			require.NoError(t, err)
			var ret [][]int
			for _, g := range groups {
				var group []int
				for _, s := range g {
					if slices.Contains(ids, s.ID) {
						group = append(group, s.ID)
					}
				}
				if len(group) > 0 {
					ret = append(ret, group)
				}
			}
			return ret
		}
		assert.Equal(t, [][]int{ids}, find())
		assert.Equal(t, [][]int{ids[1:]}, find(models.NewScenePair(ids[0], ids[1])))
		assert.Empty(t, find(models.NewScenePair(ids[0], ids[1]), models.NewScenePair(ids[1], ids[2])))
	})
}

// A pair that's added while its scene is merged must not get lost without an error.
func TestRejectDuplicatesDuringMerge(t *testing.T) {
	var ids []int
	require.NoError(t, withTxn(func(ctx context.Context) error {
		for range 3 {
			s := models.NewScene()
			if err := db.Scene().Create(ctx, &s, nil); err != nil {
				return err
			}
			ids = append(ids, s.ID)
		}
		return nil
	}))
	source, dest, other := ids[0], ids[1], ids[2]
	defer func() {
		require.NoError(t, withTxn(func(ctx context.Context) error {
			if err := db.Scene().Destroy(ctx, dest); err != nil {
				return err
			}
			return db.Scene().Destroy(ctx, other)
		}))
	}()

	done := make(chan error)
	require.NoError(t, withTxn(func(ctx context.Context) error {
		if err := db.Scene().MergeDuplicateRejections(ctx, dest, []int{source}); err != nil {
			return err
		}
		go func() {
			done <- withTxn(func(ctx context.Context) error {
				_, err := db.Scene().RejectDuplicates(ctx, []models.ScenePair{models.NewScenePair(source, other)})
				return err
			})
		}()
		waitUntilBlocked(ctx, t)
		return db.Scene().Destroy(ctx, source)
	}))
	require.Error(t, <-done, "the scene is gone")
}

// The same with a pair that's restored.
func TestRestoreDuplicatesDuringMerge(t *testing.T) {
	var ids []int
	require.NoError(t, withTxn(func(ctx context.Context) error {
		for range 3 {
			s := models.NewScene()
			if err := db.Scene().Create(ctx, &s, nil); err != nil {
				return err
			}
			ids = append(ids, s.ID)
		}
		_, err := db.Scene().RejectDuplicates(ctx, []models.ScenePair{models.NewScenePair(ids[0], ids[2])})
		return err
	}))
	source, dest, other := ids[0], ids[1], ids[2]
	defer func() {
		require.NoError(t, withTxn(func(ctx context.Context) error {
			if err := db.Scene().Destroy(ctx, dest); err != nil {
				return err
			}
			return db.Scene().Destroy(ctx, other)
		}))
	}()

	done := make(chan error)
	require.NoError(t, withTxn(func(ctx context.Context) error {
		if err := db.Scene().MergeDuplicateRejections(ctx, dest, []int{source}); err != nil {
			return err
		}
		go func() {
			done <- withTxn(func(ctx context.Context) error {
				n, err := db.Scene().RestoreDuplicates(ctx, []models.ScenePair{models.NewScenePair(source, other)})
				if err == nil && n > 0 {
					return fmt.Errorf("restored %d pairs of a scene that's gone", n)
				}
				return err
			})
		}()
		waitUntilBlocked(ctx, t)
		return db.Scene().Destroy(ctx, source)
	}))
	require.NoError(t, <-done)
	require.NoError(t, withTxn(func(ctx context.Context) error {
		got, err := db.Scene().GetManyNotDuplicateOf(ctx, []int{dest})
		assert.Equal(t, [][]int{{other}}, got, "it was merged first, so the pair is the kept scene's now")
		return err
	}))
}
