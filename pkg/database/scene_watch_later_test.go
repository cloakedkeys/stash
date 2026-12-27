//go:build integration

package database_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func TestSceneWatchLater(t *testing.T) {
	runWithRollbackTxn(t, "watch later", func(t *testing.T, ctx context.Context) {
		qb := db.Scene()
		other := models.User{Username: "watch-later", Roles: models.Roles{models.RoleEnumRead}}
		require.NoError(t, db.User().Create(ctx, &other, ""))
		otherCtx := models.WithUserID(ctx, other.ID)

		ids := make([]int, 5)
		index := map[int]int{}
		for i := range ids {
			s := models.NewScene()
			require.NoError(t, qb.Create(ctx, &s, nil))
			ids[i] = s.ID
			index[s.ID] = i
		}

		set := func(ctx context.Context, value bool, scenes ...int) {
			t.Helper()
			var sceneIDs []int
			for _, i := range scenes {
				sceneIDs = append(sceneIDs, ids[i])
			}
			require.NoError(t, qb.SetWatchLater(ctx, sceneIDs, value))
		}
		list := func(ctx context.Context, direction models.SortDirectionEnum) []int {
			t.Helper()
			yes, sort, perPage := true, "watch_later_at", models.PerPageAll
			got, err := qb.Query(ctx, models.SceneQueryOptions{
				SceneFilter:  &models.SceneFilterType{WatchLater: &yes},
				QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{Sort: &sort, Direction: &direction, PerPage: &perPage}},
			})
			require.NoError(t, err)
			ret := []int{}
			for _, id := range got.IDs {
				ret = append(ret, index[id])
			}
			return ret
		}
		asc, desc := models.SortDirectionEnumAsc, models.SortDirectionEnumDesc

		assert.Empty(t, list(ctx, asc))
		// in the order they were added, also at the same moment
		set(ctx, true, 3, 1)
		set(ctx, true, 2)
		assert.Equal(t, []int{3, 1, 2}, list(ctx, asc))
		assert.Equal(t, []int{2, 1, 3}, list(ctx, desc))
		// one that's on the list keeps its place
		set(ctx, true, 3, 0)
		assert.Equal(t, []int{3, 1, 2, 0}, list(ctx, asc))

		// everybody has their own list
		assert.Empty(t, list(otherCtx, asc))
		set(otherCtx, true, 0, 4)
		set(ctx, false, 0, 4)
		assert.Equal(t, []int{3, 1, 2}, list(ctx, asc))
		assert.Equal(t, []int{0, 4}, list(otherCtx, asc))

		s, err := qb.Find(ctx, ids[3])
		require.NoError(t, err)
		require.NotNil(t, s.WatchLaterAt)
		s, err = qb.Find(ctx, ids[0])
		require.NoError(t, err)
		assert.Nil(t, s.WatchLaterAt)

		// the other scenes, and all of them by this sort: the listed ones first
		no, sort, perPage := false, "watch_later_at", models.PerPageAll
		got, err := qb.Query(ctx, models.SceneQueryOptions{
			SceneFilter:  &models.SceneFilterType{WatchLater: &no},
			QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{PerPage: &perPage}},
		})
		require.NoError(t, err)
		assert.Contains(t, got.IDs, ids[0])
		assert.NotContains(t, got.IDs, ids[3])
		got, err = qb.Query(ctx, models.SceneQueryOptions{QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{Sort: &sort, PerPage: &perPage}}})
		require.NoError(t, err)
		assert.Equal(t, []int{ids[3], ids[1], ids[2]}, got.IDs[:3])

		// a rating doesn't change it, and other data stays when it's removed
		partial := models.NewScenePartial()
		partial.Rating = models.NewOptionalInt(60)
		partial.Favorite = models.NewOptionalBool(true)
		_, err = qb.UpdatePartial(ctx, ids[1], partial)
		require.NoError(t, err)
		assert.Equal(t, []int{3, 1, 2}, list(ctx, asc))

		// merging keeps the earliest time and the favorite, for every user
		before, err := qb.Find(ctx, ids[1])
		require.NoError(t, err)
		require.NotNil(t, before.WatchLaterAt)
		require.NoError(t, qb.MergeUserData(ctx, ids[2], []int{ids[1], ids[0]}, false, false))
		require.NoError(t, qb.Destroy(ctx, ids[1]))
		require.NoError(t, qb.Destroy(ctx, ids[0]))
		assert.Equal(t, []int{3, 2}, list(ctx, asc))
		assert.Equal(t, []int{2, 4}, list(otherCtx, asc))
		s, err = qb.Find(ctx, ids[2])
		require.NoError(t, err)
		assert.True(t, s.Favorite)
		assert.Equal(t, 60, *s.Rating)
		require.NotNil(t, s.WatchLaterAt)
		assert.True(t, before.WatchLaterAt.Equal(*s.WatchLaterAt), "the time of the merged scene, added first")

		set(ctx, false, 2)
		s, err = qb.Find(ctx, ids[2])
		require.NoError(t, err)
		assert.Equal(t, 60, *s.Rating)
	})
}
