package manager

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func TestMarkerQueue(t *testing.T) {
	var q markerQueue

	assert.True(t, q.add(1), "starts a job")
	assert.False(t, q.add(2), "the same job takes it")
	assert.False(t, q.add(2))
	assert.Equal(t, []string{"1", "2"}, q.take())

	// saved while the first ones are generated
	assert.False(t, q.add(3))
	assert.Equal(t, []string{"3"}, q.take())

	assert.Empty(t, q.take(), "the job ends")
	assert.True(t, q.add(4), "so the next one needs a new job")

	// cancelled
	q.clear()
	assert.True(t, q.add(5))
	assert.Equal(t, []string{"5"}, q.take())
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

	besideQueueJobs.Add(1)
	require.NoError(t, (&GenerateJob{}).emptyTmpDir(empty))
	assert.Zero(t, emptied, "not while markers are generated")

	besideQueueJobs.Add(-1)
	require.NoError(t, (&GenerateJob{}).emptyTmpDir(empty))
	assert.Equal(t, 1, emptied)
}
