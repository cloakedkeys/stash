package loaders

import (
	"context"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Performers' images asked for together are loaded in one bulk request, and
// each performer gets its own. The batch is closed by its size rather than
// the wait, so the test doesn't depend on how fast the machine is.
func TestPerformerImagesAreBatched(t *testing.T) {
	db := mocks.NewDatabase()
	m := Middleware{Repository: db.Repository()}
	db.Performer.On("GetAlternateImagesBulk", mock.Anything, []int{1, 2}).
		Return([][]models.PerformerImage{{{Checksum: "a"}}, {{Checksum: "b"}}}, nil).Once()

	l := &PerformerImagesLoader{wait: time.Hour, maxBatch: 2, fetch: m.fetchPerformerImages(context.Background())}
	done := make(chan struct{})
	var images [][]models.PerformerImage
	var errs []error
	go func() {
		images, errs = l.LoadAll([]int{1, 2})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("the images were not loaded in one request")
	}

	require.Equal(t, []error{nil, nil}, errs)
	require.Equal(t, [][]models.PerformerImage{{{Checksum: "a"}}, {{Checksum: "b"}}}, images)
	db.AssertExpectations(t)
}
