//go:build integration

package database_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

// newUserDataMarkers makes a scene with three markers.
func newUserDataMarkers(ctx context.Context, t *testing.T) (*models.Scene, []*models.SceneMarker) {
	t.Helper()
	sc := &models.Scene{Title: "marker user data scene"}
	require.NoError(t, db.Scene().Create(ctx, sc, nil))

	now := time.Now()
	var markers []*models.SceneMarker
	for i := range 3 {
		m := &models.SceneMarker{
			Title:        "user data " + strconv.Itoa(i),
			SceneID:      sc.ID,
			PrimaryTagID: tagIDs[tagIdxWithScene],
			Seconds:      float64(i),
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		require.NoError(t, db.SceneMarker().Create(ctx, m))
		markers = append(markers, m)
	}
	return sc, markers
}

func setMarkerRating(ctx context.Context, t *testing.T, id int, rating models.OptionalInt) *models.SceneMarker {
	t.Helper()
	partial := models.NewSceneMarkerPartial()
	partial.Rating = rating
	m, err := db.SceneMarker().UpdatePartial(ctx, id, partial)
	require.NoError(t, err)
	return m
}

func findMarker(ctx context.Context, t *testing.T, id int) *models.SceneMarker {
	t.Helper()
	m, err := db.SceneMarker().Find(ctx, id)
	require.NoError(t, err)
	require.NotNil(t, m)
	return m
}

func TestSceneMarkerRating(t *testing.T) {
	runWithRollbackTxn(t, "each user rates for themselves", func(t *testing.T, ctx context.Context) {
		_, markers := newUserDataMarkers(ctx, t)
		other := models.User{Username: "marker-rating-user", Roles: models.Roles{models.RoleEnumRead}}
		require.NoError(t, db.User().Create(ctx, &other, ""))
		otherCtx := models.WithUserID(ctx, other.ID)
		id := markers[0].ID

		assert.Nil(t, findMarker(ctx, t, id).Rating)

		m := setMarkerRating(ctx, t, id, models.NewOptionalInt(80))
		require.NotNil(t, m.Rating)
		assert.Equal(t, 80, *m.Rating)
		setMarkerRating(otherCtx, t, id, models.NewOptionalInt(20))

		assert.Equal(t, 80, *findMarker(ctx, t, id).Rating)
		assert.Equal(t, 20, *findMarker(otherCtx, t, id).Rating)

		// read in a list, from FindBySceneID and from a query
		byScene, err := db.SceneMarker().FindBySceneID(ctx, markers[0].SceneID)
		require.NoError(t, err)
		require.Len(t, byScene, 3)
		assert.Equal(t, 80, *byScene[0].Rating)
		assert.Nil(t, byScene[1].Rating)

		// a partial update that leaves the rating out keeps it
		partial := models.NewSceneMarkerPartial()
		partial.Title = models.NewOptionalString("renamed")
		_, err = db.SceneMarker().UpdatePartial(ctx, id, partial)
		require.NoError(t, err)
		assert.Equal(t, 80, *findMarker(ctx, t, id).Rating)

		// cleared for one user only
		assert.Nil(t, setMarkerRating(ctx, t, id, models.NewOptionalIntPtr(nil)).Rating)
		assert.Equal(t, 20, *findMarker(otherCtx, t, id).Rating)

		// deleting a user removes their rows
		require.NoError(t, db.User().Destroy(ctx, other.ID))
		assert.Nil(t, findMarker(otherCtx, t, id).Rating)
	})

	runWithRollbackTxn(t, "create with a rating", func(t *testing.T, ctx context.Context) {
		sc, _ := newUserDataMarkers(ctx, t)
		rating := 60
		m := &models.SceneMarker{SceneID: sc.ID, PrimaryTagID: tagIDs[tagIdxWithScene], Rating: &rating}
		require.NoError(t, db.SceneMarker().Create(ctx, m))
		require.NotNil(t, m.Rating)
		assert.Equal(t, 60, *m.Rating)
	})
}

func TestSceneMarkerOCounter(t *testing.T) {
	runWithRollbackTxn(t, "count", func(t *testing.T, ctx context.Context) {
		sc, markers := newUserDataMarkers(ctx, t)
		qb := db.SceneMarker()
		other := models.User{Username: "marker-o-user", Roles: models.Roles{models.RoleEnumRead}}
		require.NoError(t, db.User().Create(ctx, &other, ""))
		otherCtx := models.WithUserID(ctx, other.ID)
		id := markers[0].ID

		sceneO, err := db.Scene().GetOCount(ctx, sc.ID)
		require.NoError(t, err)

		// never below zero
		n, err := qb.DecrementOCounter(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, 0, n)

		for want := 1; want <= 3; want++ {
			n, err = qb.IncrementOCounter(ctx, id)
			require.NoError(t, err)
			assert.Equal(t, want, n)
		}
		n, err = qb.DecrementOCounter(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, 2, n)
		assert.Equal(t, 2, findMarker(ctx, t, id).OCounter)

		// the other user's count is their own
		n, err = qb.IncrementOCounter(otherCtx, id)
		require.NoError(t, err)
		assert.Equal(t, 1, n)
		assert.Equal(t, 2, findMarker(ctx, t, id).OCounter)

		// a rating doesn't change the count
		setMarkerRating(ctx, t, id, models.NewOptionalInt(40))
		assert.Equal(t, 2, findMarker(ctx, t, id).OCounter)

		n, err = qb.ResetOCounter(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, 0, n)
		assert.Equal(t, 1, findMarker(otherCtx, t, id).OCounter)

		// the scene's count doesn't change
		after, err := db.Scene().GetOCount(ctx, sc.ID)
		require.NoError(t, err)
		assert.Equal(t, sceneO, after)
	})
}

func TestSceneMarkerQueryRatingAndOCounter(t *testing.T) {
	runWithRollbackTxn(t, "filter and sort", func(t *testing.T, ctx context.Context) {
		sc, m := newUserDataMarkers(ctx, t)
		qb := db.SceneMarker()
		other := models.User{Username: "marker-query-user", Roles: models.Roles{models.RoleEnumRead}}
		require.NoError(t, db.User().Create(ctx, &other, ""))
		otherCtx := models.WithUserID(ctx, other.ID)

		// m[0] rated 20 and counted 3 times, m[1] rated 90, m[2] neither
		setMarkerRating(ctx, t, m[0].ID, models.NewOptionalInt(20))
		setMarkerRating(ctx, t, m[1].ID, models.NewOptionalInt(90))
		for range 3 {
			_, err := qb.IncrementOCounter(ctx, m[0].ID)
			require.NoError(t, err)
		}
		// the other user's data doesn't count
		setMarkerRating(otherCtx, t, m[2].ID, models.NewOptionalInt(100))
		_, err := qb.IncrementOCounter(otherCtx, m[2].ID)
		require.NoError(t, err)

		query := func(ctx context.Context, filter models.SceneMarkerFilterType, sort string, dir models.SortDirectionEnum) []int {
			t.Helper()
			filter.Scenes = &models.MultiCriterionInput{Value: []string{strconv.Itoa(sc.ID)}, Modifier: models.CriterionModifierIncludes}
			ff := perPageAll()
			ff.Sort = &sort
			ff.Direction = &dir
			markers, _, err := qb.Query(ctx, &filter, ff)
			require.NoError(t, err)
			return markersToIDs(markers)
		}
		asc, desc := models.SortDirectionEnumAsc, models.SortDirectionEnumDesc
		intCriterion := func(modifier models.CriterionModifier, value int) *models.IntCriterionInput {
			return &models.IntCriterionInput{Value: value, Modifier: modifier}
		}

		assert.Equal(t, []int{m[1].ID}, query(ctx, models.SceneMarkerFilterType{Rating100: intCriterion(models.CriterionModifierGreaterThan, 50)}, "seconds", asc))
		assert.Equal(t, []int{m[2].ID}, query(ctx, models.SceneMarkerFilterType{Rating100: intCriterion(models.CriterionModifierIsNull, 0)}, "seconds", asc))
		assert.Equal(t, []int{m[0].ID}, query(ctx, models.SceneMarkerFilterType{OCounter: intCriterion(models.CriterionModifierGreaterThan, 0)}, "seconds", asc))
		assert.Equal(t, []int{m[1].ID, m[2].ID}, query(ctx, models.SceneMarkerFilterType{OCounter: intCriterion(models.CriterionModifierEquals, 0)}, "seconds", asc))
		assert.Equal(t, []int{m[2].ID}, query(otherCtx, models.SceneMarkerFilterType{OCounter: intCriterion(models.CriterionModifierGreaterThan, 0)}, "seconds", asc))

		assert.Equal(t, []int{m[1].ID, m[0].ID, m[2].ID}, query(ctx, models.SceneMarkerFilterType{}, "rating", desc))
		assert.Equal(t, []int{m[0].ID, m[1].ID, m[2].ID}, query(ctx, models.SceneMarkerFilterType{}, "o_counter", desc))
		assert.Equal(t, []int{m[2].ID, m[0].ID, m[1].ID}, query(otherCtx, models.SceneMarkerFilterType{}, "rating", desc))

		// Multi-sort by rating and o_counter together in a single query:
		// add a 4th marker tied with m[1] on rating (90) and with m[0] on having >0 O-count (2).
		m3 := &models.SceneMarker{
			Title:        "user data 3",
			SceneID:      sc.ID,
			PrimaryTagID: tagIDs[tagIdxWithScene],
			Seconds:      3,
			CreatedAt:    time.Now(),
			UpdatedAt:    time.Now(),
		}
		require.NoError(t, qb.Create(ctx, m3))
		setMarkerRating(ctx, t, m3.ID, models.NewOptionalInt(90))
		for range 2 {
			_, err := qb.IncrementOCounter(ctx, m3.ID)
			require.NoError(t, err)
		}

		queryMultiSort := func(ctx context.Context, sorts []models.FindSort) []int {
			t.Helper()
			filter := models.SceneMarkerFilterType{
				Scenes: &models.MultiCriterionInput{Value: []string{strconv.Itoa(sc.ID)}, Modifier: models.CriterionModifierIncludes},
			}
			ff := perPageAll()
			ff.Sorts = sorts
			markers, _, err := qb.Query(ctx, &filter, ff)
			require.NoError(t, err)
			return markersToIDs(markers)
		}

		// rating DESC, then o_counter DESC breaks the rating=90 tie in favour of m3 (o_counter=2) over m[1] (o_counter=0)
		assert.Equal(t, []int{m3.ID, m[1].ID, m[0].ID, m[2].ID}, queryMultiSort(ctx, []models.FindSort{
			{Sort: "rating", Direction: &desc},
			{Sort: "o_counter", Direction: &desc},
		}))
		// rating DESC, then o_counter ASC puts m[1] (o_counter=0) ahead of m3 (o_counter=2)
		assert.Equal(t, []int{m[1].ID, m3.ID, m[0].ID, m[2].ID}, queryMultiSort(ctx, []models.FindSort{
			{Sort: "rating", Direction: &desc},
			{Sort: "o_counter", Direction: &asc},
		}))
		// o_counter ASC, then rating DESC breaks the o_counter=0 tie in favour of m[1] (rating=90) over m[2] (unrated)
		assert.Equal(t, []int{m[1].ID, m[2].ID, m3.ID, m[0].ID}, queryMultiSort(ctx, []models.FindSort{
			{Sort: "o_counter", Direction: &asc},
			{Sort: "rating", Direction: &desc},
		}))
	})
}
