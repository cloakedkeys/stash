//go:build integration

package database_test

import (
	"context"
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
