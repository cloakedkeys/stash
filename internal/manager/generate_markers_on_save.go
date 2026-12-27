package manager

import (
	"context"
	"slices"
	"strconv"
	"sync"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
)

// markerQueue collects the markers that were saved while others are generated.
// Copying the markers of a scene saves many of them at once, and they must not
// all be generated at the same time.
type markerQueue struct {
	mu      sync.Mutex
	ids     []string
	running bool
}

// add returns true if a job has to be started for the queue.
func (q *markerQueue) add(id int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	if s := strconv.Itoa(id); !slices.Contains(q.ids, s) {
		q.ids = append(q.ids, s)
	}

	start := !q.running
	q.running = true
	return start
}

// take returns the waiting markers. If there are none, the job has to end.
func (q *markerQueue) take() []string {
	q.mu.Lock()
	defer q.mu.Unlock()

	ret := q.ids
	q.ids = nil
	if len(ret) == 0 {
		q.running = false
	}
	return ret
}

func (q *markerQueue) clear() {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.ids = nil
	q.running = false
}

// markerGenerateInput returns what the saved options of the Generate task say
// for markers. It's the video if they don't have any of the options.
func markerGenerateInput(ids []string, defaults *models.GenerateMetadataOptions) GenerateMetadataInput {
	// Overwrite, since the times can change while the old ones are generated.
	ret := GenerateMetadataInput{MarkerIDs: ids, Overwrite: true}
	if defaults != nil {
		ret.Markers = defaults.Markers
		ret.MarkerImagePreviews = defaults.MarkerImagePreviews
		ret.MarkerScreenshots = defaults.MarkerScreenshots
	}
	if !ret.Markers && !ret.MarkerImagePreviews && !ret.MarkerScreenshots {
		ret.Markers = true
	}
	return ret
}

// GenerateSavedMarker generates the files of a marker that was created, or
// whose time was changed. It doesn't wait for other tasks, such as a scan.
func (s *Manager) GenerateSavedMarker(ctx context.Context, markerID int) {
	if err := s.validateFFmpeg(); err != nil {
		logger.Warnf("not generating marker %d: %v", markerID, err)
		return
	}
	if err := s.Paths.Generated.EnsureTmpDir(); err != nil {
		logger.Warnf("could not generate temporary directory: %v", err)
	}

	if !s.savedMarkers.add(markerID) {
		return
	}

	s.JobManager.Start(ctx, "Generating markers...", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		for {
			if ctx.Err() != nil {
				s.savedMarkers.clear()
				return nil
			}

			ids := s.savedMarkers.take()
			if len(ids) == 0 {
				return nil
			}

			j := &GenerateJob{
				repository: s.Repository,
				input:      markerGenerateInput(ids, config.GetInstance().GetDefaultGenerateSettings()),

				besideQueue: true,
			}
			if err := j.Execute(ctx, progress); err != nil {
				s.savedMarkers.clear()
				return err
			}
		}
	}))
}
