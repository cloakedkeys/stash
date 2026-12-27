package manager

import (
	"context"
	"slices"
	"strconv"
	"sync"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scene"
)

// markerQueue collects the markers that were saved while others are generated.
// Copying the markers of a scene saves many of them at once, and they must not
// all be generated at the same time.
type markerQueue struct {
	// held by the running job, since a cancelled one still writes its last file
	run sync.Mutex

	mu sync.Mutex
	// the job that takes new markers, or nil
	current *markerJob
}

type markerJob struct {
	// nil until the job has started
	ctx context.Context
	ids []string
}

// add returns the job that the marker is for if that has to be started.
func (q *markerQueue) add(id int) *markerJob {
	q.mu.Lock()
	defer q.mu.Unlock()

	j := q.current
	// a cancelled job doesn't do any more markers, but can take a while to end
	start := j == nil || (j.ctx != nil && j.ctx.Err() != nil)
	if start {
		j = &markerJob{}
		q.current = j
	}

	if s := strconv.Itoa(id); !slices.Contains(j.ids, s) {
		j.ids = append(j.ids, s)
	}
	if start {
		return j
	}
	return nil
}

// started has to be called before the job waits for another one, so that add
// knows when it's cancelled.
func (q *markerQueue) started(ctx context.Context, j *markerJob) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j.ctx = ctx
}

// take returns the waiting markers of the job. If there are none, or if it was
// cancelled, the job has to end.
func (q *markerQueue) take(j *markerJob) []string {
	q.mu.Lock()
	defer q.mu.Unlock()

	ret := j.ids
	j.ids = nil
	if j.ctx.Err() != nil {
		ret = nil
	}
	if len(ret) == 0 && q.current == j {
		q.current = nil
	}
	return ret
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

	queued := s.savedMarkers.add(markerID)
	if queued == nil {
		return
	}

	s.JobManager.Start(ctx, "Generating markers...", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		s.savedMarkers.started(ctx, queued)
		s.savedMarkers.run.Lock()
		defer s.savedMarkers.run.Unlock()

		for {
			ids := s.savedMarkers.take(queued)
			if len(ids) == 0 {
				return nil
			}

			j := &GenerateJob{
				repository: s.Repository,
				input:      markerGenerateInput(ids, config.GetInstance().GetDefaultGenerateSettings()),

				besideQueue: true,
			}
			progress.SetProcessed(0)
			if err := j.Execute(ctx, progress); err != nil {
				logger.Errorf("error generating markers: %v", err)
			}

			d := &scene.FileDeleter{
				Deleter:        file.NewDeleter(),
				FileNamingAlgo: config.GetInstance().GetVideoFileNamingAlgorithm(),
				Paths:          s.Paths,
			}
			// also if it was cancelled
			if err := deleteOutdatedMarkerFiles(context.WithoutCancel(ctx), s.Repository, s.SceneService, d, j.markers); err != nil {
				logger.Errorf("error deleting files of changed markers: %v", err)
			}
		}
	}))
}

func sameEnd(a, b *float64) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

// deleteOutdatedMarkerFiles deletes the files of markers that were changed or
// deleted while they were generated. There was nothing to delete at that time.
func deleteOutdatedMarkerFiles(ctx context.Context, r models.Repository, service SceneService, d *scene.FileDeleter, generated []*models.SceneMarker) error {
	if err := r.WithTxn(ctx, func(ctx context.Context) error {
		for _, m := range generated {
			now, err := r.SceneMarker.Find(ctx, m.ID)
			if err != nil {
				return err
			}
			// The file can have the same name with other times, since the names only
			// have the whole second of the start.
			if now != nil && now.SceneID == m.SceneID && now.Seconds == m.Seconds && sameEnd(now.EndSeconds, m.EndSeconds) {
				continue
			}

			sc, err := r.Scene.Find(ctx, m.SceneID)
			if err != nil {
				return err
			}
			if sc == nil {
				continue
			}
			if err := service.MarkMarkerFiles(ctx, sc, m, d); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		d.Rollback()
		return err
	}

	d.Commit()
	return nil
}
