//go:build integration

package database_test

import (
	"context"
	"testing"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// #1177: the primary file of a scene can be deleted, and the scene stays.
func TestSceneReleasePrimaryFile(t *testing.T) {
	remove := func(ctx context.Context, t *testing.T, id models.FileID) []*models.Scene {
		t.Helper()
		scenes, err := rangeService().ReleasePrimaryFile(ctx, id)
		require.NoError(t, err)
		require.NoError(t, db.File().Destroy(ctx, id))
		return scenes
	}
	load := func(ctx context.Context, t *testing.T, id int) *models.Scene {
		t.Helper()
		s, err := db.Scene().Find(ctx, id)
		require.NoError(t, err)
		require.NotNil(t, s)
		require.NoError(t, s.LoadFiles(ctx, db.Scene()))
		return s
	}

	runWithRollbackTxn(t, "the next file becomes primary, then none", func(t *testing.T, ctx context.Context) {
		first := rangeVideoFileWith(ctx, t, "first.mp4", 10, nil)
		second := rangeVideoFileWith(ctx, t, "second.mkv", 20, nil)
		s, err := newRangeScene(ctx, t, rangeService(), "", nil, nil, first.ID, second.ID)
		require.NoError(t, err)

		scenes := remove(ctx, t, first.ID)
		require.Len(t, scenes, 1)
		assert.Equal(t, s.ID, scenes[0].ID)

		got := load(ctx, t, s.ID)
		require.NotNil(t, got.PrimaryFileID)
		assert.Equal(t, second.ID, *got.PrimaryFileID)
		assert.Len(t, got.Files.List(), 1)
		assert.Empty(t, got.Title, "it still has the name of a file")

		remove(ctx, t, second.ID)
		got = load(ctx, t, s.ID)
		assert.Nil(t, got.PrimaryFileID)
		assert.Empty(t, got.Files.List())
		assert.Equal(t, "second", got.Title)
	})

	runWithRollbackTxn(t, "a title stays", func(t *testing.T, ctx context.Context) {
		f := rangeVideoFileWith(ctx, t, "titled.mp4", 10, nil)
		s, err := newRangeScene(ctx, t, rangeService(), "My title", nil, nil, f.ID)
		require.NoError(t, err)
		remove(ctx, t, f.ID)
		assert.Equal(t, "My title", load(ctx, t, s.ID).Title)
	})

	runWithRollbackTxn(t, "all scenes that are parts of the file", func(t *testing.T, ctx context.Context) {
		f, scenes := sharedFile(ctx, t, rangeService(), "shared.mp4", nil)
		assert.Len(t, remove(ctx, t, f.ID), len(scenes))
		for _, s := range scenes {
			got := load(ctx, t, s.ID)
			assert.Empty(t, got.Files.List())
			assert.NotEmpty(t, got.Title)
			assert.Nil(t, got.StartTime)
			assert.Nil(t, got.EndTime)
		}
	})

	runWithRollbackTxn(t, "not if a scene is hidden from the account", func(t *testing.T, ctx context.Context) {
		f := rangeVideoFileWith(ctx, t, "hidden.mp4", 10, nil)
		_, err := newRangeScene(ctx, t, rangeService(), "Hidden", nil, nil, f.ID)
		require.NoError(t, err)

		limited := models.WithLibraryLimit(ctx, &models.LibraryLimit{TagIDs: []int{tagIDs[tagIdxWithScene]}})
		_, err = rangeService().ReleasePrimaryFile(limited, f.ID)
		assert.ErrorContains(t, err, "can't see")
	})

	runWithRollbackTxn(t, "not if a hidden scene has it as another file", func(t *testing.T, ctx context.Context) {
		f := rangeVideoFileWith(ctx, t, "also-hidden.mp4", 10, nil)
		end := 5.0
		visible, err := newRangeScene(ctx, t, rangeService(), "Visible", nil, &end, f.ID)
		require.NoError(t, err)
		_, err = db.Scene().UpdatePartial(ctx, visible.ID, models.ScenePartial{
			TagIDs: &models.UpdateIDs{IDs: []int{tagIDs[tagIdxWithScene]}, Mode: models.RelationshipUpdateModeSet},
		})
		require.NoError(t, err)

		other := rangeVideoFileWith(ctx, t, "other.mp4", 10, nil)
		hidden, err := newRangeScene(ctx, t, rangeService(), "Hidden", nil, nil, other.ID)
		require.NoError(t, err)
		require.NoError(t, db.Scene().AddFileID(ctx, hidden.ID, f.ID))

		limited := models.WithLibraryLimit(ctx, &models.LibraryLimit{TagIDs: []int{tagIDs[tagIdxWithScene]}})
		_, err = rangeService().ReleasePrimaryFile(limited, f.ID)
		assert.ErrorContains(t, err, "can't see")
	})
}
