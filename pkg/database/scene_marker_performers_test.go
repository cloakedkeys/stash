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

// markerPerformersFixture is a scene with performer onScene, and markers of
// that scene with their own performers.
type markerPerformersFixture struct {
	scene     *models.Scene
	performer []int // 0 is the scene's performer, 1 to 3 are only on markers
	none      *models.SceneMarker
	one       *models.SceneMarker // performer 1
	both      *models.SceneMarker // performers 1 and 2
	other     *models.SceneMarker // performer 3
}

func newMarkerPerformersFixture(ctx context.Context, t *testing.T) markerPerformersFixture {
	t.Helper()
	var f markerPerformersFixture
	for i := range 4 {
		p := models.Performer{Name: "marker performer " + strconv.Itoa(i)}
		require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: &p}))
		f.performer = append(f.performer, p.ID)
	}

	f.scene = &models.Scene{Title: "marker performers scene", PerformerIDs: models.NewRelatedIDs([]int{f.performer[0]})}
	require.NoError(t, db.Scene().Create(ctx, f.scene, nil))

	now := time.Now()
	newMarker := func(title string, seconds float64, performers []int) *models.SceneMarker {
		m := &models.SceneMarker{
			Title:        title,
			SceneID:      f.scene.ID,
			PrimaryTagID: tagIDs[tagIdxWithScene],
			Seconds:      seconds,
			CreatedAt:    now,
			UpdatedAt:    now,
			PerformerIDs: models.NewRelatedIDs(performers),
		}
		require.NoError(t, db.SceneMarker().Create(ctx, m))
		return m
	}
	f.none = newMarker("none", 1, nil)
	f.one = newMarker("one", 2, []int{f.performer[1]})
	f.both = newMarker("both", 3, []int{f.performer[1], f.performer[2]})
	f.other = newMarker("other", 4, []int{f.performer[3]})
	return f
}

func (f markerPerformersFixture) query(ctx context.Context, t *testing.T, filter models.SceneMarkerFilterType) []int {
	t.Helper()
	filter.Scenes = &models.MultiCriterionInput{
		Value:    []string{strconv.Itoa(f.scene.ID)},
		Modifier: models.CriterionModifierIncludes,
	}
	markers, _, err := db.SceneMarker().Query(ctx, &filter, perPageAll())
	require.NoError(t, err)
	return markersToIDs(markers)
}

func TestSceneMarkerPerformersStore(t *testing.T) {
	runWithRollbackTxn(t, "create and update", func(t *testing.T, ctx context.Context) {
		f := newMarkerPerformersFixture(ctx, t)
		qb := db.SceneMarker()
		p := f.performer

		got, err := qb.GetPerformerIDs(ctx, f.both.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []int{p[1], p[2]}, got)

		got, err = qb.GetPerformerIDs(ctx, f.none.ID)
		require.NoError(t, err)
		assert.Empty(t, got)

		many, err := qb.GetManyPerformerIDs(ctx, []int{f.other.ID, f.none.ID, f.both.ID})
		require.NoError(t, err)
		require.Len(t, many, 3)
		assert.Equal(t, []int{p[3]}, many[0])
		assert.Empty(t, many[1])
		assert.ElementsMatch(t, []int{p[1], p[2]}, many[2])

		update := func(mode models.RelationshipUpdateMode, ids ...int) []int {
			t.Helper()
			partial := models.NewSceneMarkerPartial()
			partial.PerformerIDs = &models.UpdateIDs{IDs: ids, Mode: mode}
			_, err := qb.UpdatePartial(ctx, f.one.ID, partial)
			require.NoError(t, err)
			got, err := qb.GetPerformerIDs(ctx, f.one.ID)
			require.NoError(t, err)
			return got
		}

		assert.ElementsMatch(t, []int{p[1], p[3]}, update(models.RelationshipUpdateModeAdd, p[3], p[1]))
		assert.ElementsMatch(t, []int{p[3]}, update(models.RelationshipUpdateModeRemove, p[1]))
		assert.ElementsMatch(t, []int{p[0], p[2]}, update(models.RelationshipUpdateModeSet, p[0], p[2]))
		assert.Empty(t, update(models.RelationshipUpdateModeSet))

		// a partial update that leaves the performers out keeps them
		partial := models.NewSceneMarkerPartial()
		partial.Title = models.NewOptionalString("renamed")
		_, err = qb.UpdatePartial(ctx, f.both.ID, partial)
		require.NoError(t, err)
		got, err = qb.GetPerformerIDs(ctx, f.both.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []int{p[1], p[2]}, got)

		// destroying a performer or a marker removes its rows
		require.NoError(t, db.Performer().Destroy(ctx, p[2]))
		got, err = qb.GetPerformerIDs(ctx, f.both.ID)
		require.NoError(t, err)
		assert.Equal(t, []int{p[1]}, got)

		require.NoError(t, qb.Destroy(ctx, f.both.ID))
		many, err = qb.GetManyPerformerIDs(ctx, []int{f.both.ID})
		require.NoError(t, err)
		assert.Empty(t, many[0])
	})
}

func TestSceneMarkerQueryMarkerPerformers(t *testing.T) {
	runWithRollbackTxn(t, "marker performers", func(t *testing.T, ctx context.Context) {
		f := newMarkerPerformersFixture(ctx, t)
		p := f.performer
		criterion := func(modifier models.CriterionModifier, ids ...int) models.SceneMarkerFilterType {
			c := &models.MultiCriterionInput{Modifier: modifier}
			for _, id := range ids {
				c.Value = append(c.Value, strconv.Itoa(id))
			}
			return models.SceneMarkerFilterType{MarkerPerformers: c}
		}

		assert.ElementsMatch(t, []int{f.one.ID, f.both.ID, f.other.ID},
			f.query(ctx, t, criterion(models.CriterionModifierIncludes, p[1], p[3])), "includes")
		assert.ElementsMatch(t, []int{f.both.ID},
			f.query(ctx, t, criterion(models.CriterionModifierIncludesAll, p[1], p[2])), "includes all")
		assert.ElementsMatch(t, []int{f.none.ID, f.other.ID},
			f.query(ctx, t, criterion(models.CriterionModifierExcludes, p[1])), "excludes")
		assert.ElementsMatch(t, []int{f.none.ID},
			f.query(ctx, t, criterion(models.CriterionModifierIsNull)), "is null")
		assert.ElementsMatch(t, []int{f.one.ID, f.both.ID, f.other.ID},
			f.query(ctx, t, criterion(models.CriterionModifierNotNull)), "not null")

		// the scene's performer isn't a marker performer
		assert.Empty(t, f.query(ctx, t, criterion(models.CriterionModifierIncludes, p[0])))
	})

	// rule 1: performers still means the performers of the marker's scene
	runWithRollbackTxn(t, "performers keeps meaning the scene's", func(t *testing.T, ctx context.Context) {
		f := newMarkerPerformersFixture(ctx, t)
		p := f.performer
		scenePerformers := func(modifier models.CriterionModifier, id int) models.SceneMarkerFilterType {
			return models.SceneMarkerFilterType{Performers: &models.MultiCriterionInput{
				Value:    []string{strconv.Itoa(id)},
				Modifier: modifier,
			}}
		}

		all := []int{f.none.ID, f.one.ID, f.both.ID, f.other.ID}
		assert.ElementsMatch(t, all, f.query(ctx, t, scenePerformers(models.CriterionModifierIncludes, p[0])))
		assert.Empty(t, f.query(ctx, t, scenePerformers(models.CriterionModifierIncludes, p[1])))
		assert.ElementsMatch(t, all, f.query(ctx, t, scenePerformers(models.CriterionModifierExcludes, p[1])))
	})
}

// rule 6: merging performers moves the marker rows to the kept performer, and
// a marker that had both keeps one row
func TestSceneMarkerPerformersPerformerMerge(t *testing.T) {
	runWithRollbackTxn(t, "merge", func(t *testing.T, ctx context.Context) {
		f := newMarkerPerformersFixture(ctx, t)
		p := f.performer

		require.NoError(t, db.Performer().Merge(ctx, []int{p[2], p[3]}, p[1]))

		many, err := db.SceneMarker().GetManyPerformerIDs(ctx, []int{f.none.ID, f.one.ID, f.both.ID, f.other.ID})
		require.NoError(t, err)
		assert.Empty(t, many[0])
		assert.Equal(t, []int{p[1]}, many[1])
		assert.Equal(t, []int{p[1]}, many[2])
		assert.Equal(t, []int{p[1]}, many[3])
	})
}
