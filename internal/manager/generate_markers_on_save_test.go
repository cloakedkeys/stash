package manager

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stashapp/stash/pkg/scene"
)

func TestMarkerQueue(t *testing.T) {
	var q markerQueue
	ctx := context.Background()

	j := q.add(1)
	require.NotNil(t, j, "starts a job")
	assert.Nil(t, q.add(2), "the same job takes it")
	assert.Nil(t, q.add(2))
	assert.Equal(t, []string{"1", "2"}, q.take(ctx, j))

	// saved while the first ones are generated
	assert.Nil(t, q.add(3))
	assert.Equal(t, []string{"3"}, q.take(ctx, j))

	assert.Empty(t, q.take(ctx, j), "the job ends")
	assert.NotNil(t, q.add(4), "so the next one needs a new job")
}

// A cancelled job can take a while to end, and must not take the markers with it
// that are saved in that time.
func TestMarkerQueueCancelled(t *testing.T) {
	var q markerQueue
	ctx, cancel := context.WithCancel(context.Background())

	old := q.add(1)
	assert.Equal(t, []string{"1"}, q.take(ctx, old))
	assert.Nil(t, q.add(2))
	cancel()

	j := q.add(3)
	require.NotNil(t, j, "needs a new job")
	assert.Empty(t, q.take(ctx, old), "2 was cancelled")
	assert.Nil(t, q.add(4), "the new job still takes markers")
	assert.Equal(t, []string{"3", "4"}, q.take(context.Background(), j))
}

func TestMarkerGenerateInput(t *testing.T) {
	ids := []string{"1"}
	video := GenerateMetadataInput{MarkerIDs: ids, Overwrite: true, Markers: true}

	assert.Equal(t, video, markerGenerateInput(ids, nil))
	assert.Equal(t, video, markerGenerateInput(ids, &models.GenerateMetadataOptions{Sprites: true, Previews: true}))
	assert.Equal(t,
		GenerateMetadataInput{MarkerIDs: ids, Overwrite: true, MarkerScreenshots: true},
		markerGenerateInput(ids, &models.GenerateMetadataOptions{Sprites: true, MarkerScreenshots: true}),
		"only what's for markers",
	)
}

// The folder has the files of all running tasks, such as the parts of previews.
func TestMarkersLeaveTemporaryFilesAlone(t *testing.T) {
	emptied := 0
	empty := func() error { emptied++; return nil }

	require.NoError(t, (&GenerateJob{besideQueue: true}).emptyTmpDir(empty))
	assert.Zero(t, emptied, "the job for markers never does it")

	besideQueueMutex.RLock()
	require.NoError(t, (&GenerateJob{}).emptyTmpDir(empty))
	assert.Zero(t, emptied, "not while markers are generated")
	besideQueueMutex.RUnlock()

	require.NoError(t, (&GenerateJob{}).emptyTmpDir(func() error {
		assert.False(t, besideQueueMutex.TryRLock(), "no marker starts in the middle of it")
		return empty()
	}))
	assert.Equal(t, 1, emptied)
}

func TestDeleteOutdatedMarkerFiles(t *testing.T) {
	db := mocks.NewDatabase()
	sc := &models.Scene{ID: 1, OSHash: "0123456789abcdef"}
	generated := []*models.SceneMarker{
		{ID: 1, SceneID: 1, Seconds: 5},
		{ID: 2, SceneID: 1, Seconds: 15},
		{ID: 3, SceneID: 1, Seconds: 25},
		{ID: 4, SceneID: 1, Seconds: 35},
	}
	// 1 is the same, 2 has the same file, 3 was moved, and 4 was deleted
	db.SceneMarker.On("Find", mock.Anything, 1).Return(generated[0], nil)
	db.SceneMarker.On("Find", mock.Anything, 2).Return(&models.SceneMarker{ID: 2, SceneID: 1, Seconds: 15.5}, nil)
	db.SceneMarker.On("Find", mock.Anything, 3).Return(&models.SceneMarker{ID: 3, SceneID: 1, Seconds: 9}, nil)
	db.SceneMarker.On("Find", mock.Anything, 4).Return(nil, nil)
	db.Scene.On("Find", mock.Anything, 1).Return(sc, nil)

	service := &markedMarkers{}
	require.NoError(t, deleteOutdatedMarkerFiles(context.Background(), db.Repository(), service, &scene.FileDeleter{Deleter: file.NewDeleter()}, generated))
	assert.Equal(t, []int{25, 35}, service.seconds)
}

type markedMarkers struct {
	SceneService
	seconds []int
}

func (s *markedMarkers) MarkMarkerFiles(_ context.Context, _ *models.Scene, m *models.SceneMarker, _ *scene.FileDeleter) error {
	s.seconds = append(s.seconds, int(m.Seconds))
	return nil
}
