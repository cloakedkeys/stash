//go:build integration

package database_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/jsonschema"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stashapp/stash/pkg/scene"
)

// newMarkerWithEverything makes a scene with a marker that has its own
// performers, and the test user's rating and O-count.
func newMarkerWithEverything(ctx context.Context, t *testing.T) (*models.Scene, *models.SceneMarker, []*models.Performer) {
	t.Helper()
	var performers []*models.Performer
	for _, name := range []string{"marker export one", "marker export two"} {
		p := models.Performer{Name: name}
		require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: &p}))
		performers = append(performers, &p)
	}

	sc := &models.Scene{Title: "marker export scene"}
	require.NoError(t, db.Scene().Create(ctx, sc, nil))

	now := time.Now()
	rating := 70
	m := &models.SceneMarker{
		Title:        "exported",
		SceneID:      sc.ID,
		PrimaryTagID: tagIDs[tagIdxWithScene],
		Seconds:      12,
		CreatedAt:    now,
		UpdatedAt:    now,
		PerformerIDs: models.NewRelatedIDs([]int{performers[0].ID, performers[1].ID}),
		Rating:       &rating,
	}
	require.NoError(t, db.SceneMarker().Create(ctx, m))
	for range 3 {
		_, err := db.SceneMarker().IncrementOCounter(ctx, m.ID)
		require.NoError(t, err)
	}
	return sc, m, performers
}

func importMarker(ctx context.Context, sceneID int, input jsonschema.SceneMarker, missing models.ImportMissingRefEnum) (*models.SceneMarker, error) {
	i := &scene.MarkerImporter{
		SceneID:             sceneID,
		ReaderWriter:        db.SceneMarker(),
		TagWriter:           db.Tag(),
		PerformerWriter:     db.Performer(),
		Input:               input,
		MissingRefBehaviour: missing,
	}
	if err := i.PreImport(ctx); err != nil {
		return nil, err
	}
	id, err := i.Create(ctx)
	if err != nil {
		return nil, err
	}
	if err := i.PostImport(ctx, *id); err != nil {
		return nil, err
	}
	return db.SceneMarker().Find(ctx, *id)
}

func TestSceneMarkerExportImport(t *testing.T) {
	runWithRollbackTxn(t, "round trip", func(t *testing.T, ctx context.Context) {
		sc, _, performers := newMarkerWithEverything(ctx, t)

		exported, err := scene.GetSceneMarkersJSON(ctx, db.SceneMarker(), db.Tag(), db.Performer(), sc)
		require.NoError(t, err)
		require.Len(t, exported, 1)
		assert.ElementsMatch(t, []string{performers[0].Name, performers[1].Name}, exported[0].Performers)
		assert.Equal(t, 70, exported[0].Rating)
		assert.Equal(t, 3, exported[0].OCounter)

		ids, err := scene.GetDependentMarkerPerformerIDs(ctx, db.SceneMarker(), sc)
		require.NoError(t, err)
		assert.ElementsMatch(t, []int{performers[0].ID, performers[1].ID}, ids)

		target := &models.Scene{Title: "marker import scene"}
		require.NoError(t, db.Scene().Create(ctx, target, nil))
		m, err := importMarker(ctx, target.ID, exported[0], models.ImportMissingRefEnumFail)
		require.NoError(t, err)
		got, err := db.SceneMarker().GetPerformerIDs(ctx, m.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []int{performers[0].ID, performers[1].ID}, got)
		require.NotNil(t, m.Rating)
		assert.Equal(t, 70, *m.Rating)
		assert.Equal(t, 3, m.OCounter)
	})

	runWithRollbackTxn(t, "an export from before marker performers", func(t *testing.T, ctx context.Context) {
		tag, err := db.Tag().Find(ctx, tagIDs[tagIdxWithScene])
		require.NoError(t, err)
		var old jsonschema.SceneMarker
		require.NoError(t, json.Unmarshal([]byte(`{"title":"old","seconds":"4.0","primary_tag":"`+tag.Name+`","created_at":"2020-01-01T00:00:00Z","updated_at":"2020-01-01T00:00:00Z"}`), &old))

		target := &models.Scene{Title: "old marker import scene"}
		require.NoError(t, db.Scene().Create(ctx, target, nil))
		m, err := importMarker(ctx, target.ID, old, models.ImportMissingRefEnumFail)
		require.NoError(t, err)
		assert.Equal(t, "old", m.Title)
		assert.Nil(t, m.Rating)
		assert.Zero(t, m.OCounter)
		got, err := db.SceneMarker().GetPerformerIDs(ctx, m.ID)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	runWithRollbackTxn(t, "a missing performer", func(t *testing.T, ctx context.Context) {
		sc, existing, performers := newMarkerWithEverything(ctx, t)
		exported, err := scene.GetSceneMarkersJSON(ctx, db.SceneMarker(), db.Tag(), db.Performer(), sc)
		require.NoError(t, err)
		input := exported[0]
		input.Performers = []string{performers[0].Name, "marker export nobody"}

		_, err = importMarker(ctx, sc.ID, input, models.ImportMissingRefEnumFail)
		assert.ErrorContains(t, err, "scene marker performers [marker export nobody] not found")

		m, err := importMarker(ctx, sc.ID, input, models.ImportMissingRefEnumIgnore)
		require.NoError(t, err)
		got, err := db.SceneMarker().GetPerformerIDs(ctx, m.ID)
		require.NoError(t, err)
		assert.Equal(t, []int{performers[0].ID}, got)

		// Overwriting an existing marker when all listed performers are missing and ignored keeps its existing performers.
		onlyMissing := exported[0]
		onlyMissing.Performers = []string{"marker export nobody"}
		ow := &scene.MarkerImporter{
			SceneID:             sc.ID,
			ReaderWriter:        db.SceneMarker(),
			TagWriter:           db.Tag(),
			PerformerWriter:     db.Performer(),
			Input:               onlyMissing,
			MissingRefBehaviour: models.ImportMissingRefEnumIgnore,
		}
		require.NoError(t, ow.PreImport(ctx))
		require.NoError(t, ow.Update(ctx, existing.ID))
		require.NoError(t, ow.PostImport(ctx, existing.ID))
		kept, err := db.SceneMarker().GetPerformerIDs(ctx, existing.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []int{performers[0].ID, performers[1].ID}, kept)

		m, err = importMarker(ctx, sc.ID, input, models.ImportMissingRefEnumCreate)
		require.NoError(t, err)
		got, err = db.SceneMarker().GetPerformerIDs(ctx, m.ID)
		require.NoError(t, err)
		assert.Len(t, got, 2)
	})
}

// rule 5: merging scenes moves the markers with their performers and each
// user's data, and the markers keep their IDs
func TestSceneMergeKeepsMarkerPerformersAndUserData(t *testing.T) {
	runWithRollbackTxn(t, "merge", func(t *testing.T, ctx context.Context) {
		src, m, performers := newMarkerWithEverything(ctx, t)
		dest := &models.Scene{Title: "marker merge destination"}
		require.NoError(t, db.Scene().Create(ctx, dest, nil))

		p := paths.NewPaths(t.TempDir(), "")
		svc := rangeService()
		svc.Paths = &p
		svc.Config = oshashNaming{}
		deleter := &scene.FileDeleter{Deleter: file.NewDeleter(), FileNamingAlgo: models.HashAlgorithmOshash, Paths: &p}
		require.NoError(t, svc.Merge(ctx, []int{src.ID}, dest.ID, deleter, scene.MergeOptions{}))

		moved := findMarker(ctx, t, m.ID)
		assert.Equal(t, dest.ID, moved.SceneID)
		require.NotNil(t, moved.Rating)
		assert.Equal(t, 70, *moved.Rating)
		assert.Equal(t, 3, moved.OCounter)
		got, err := db.SceneMarker().GetPerformerIDs(ctx, m.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []int{performers[0].ID, performers[1].ID}, got)
	})
}
