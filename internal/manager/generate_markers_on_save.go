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
	// asks the job manager, since the job can be cancelled before it starts
	cancelled func() bool
	ids       []string
}

func (j *markerJob) isCancelled() bool {
	return (j.ctx != nil && j.ctx.Err() != nil) || (j.cancelled != nil && j.cancelled())
}

// queued is called once the job is in the job manager.
func (q *markerQueue) queued(j *markerJob, cancelled func() bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j.cancelled = cancelled
}

// add returns the job that the marker is for if that has to be started.
func (q *markerQueue) add(id int) *markerJob {
	q.mu.Lock()
	defer q.mu.Unlock()

	j := q.current
	// a cancelled job doesn't do any more markers, but can take a while to end
	start := j == nil || j.isCancelled()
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

	jobID := s.JobManager.Start(ctx, "Generating markers...", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		s.savedMarkers.started(ctx, queued)
		s.savedMarkers.run.Lock()
		defer s.savedMarkers.run.Unlock()

		for {
			ids := s.savedMarkers.take(queued)
			if len(ids) == 0 {
				return nil
			}

			algo := config.GetInstance().GetVideoFileNamingAlgorithm()
			shared, err := sharedMarkers(ctx, s.Repository, s.SceneService, algo, ids)
			if err != nil {
				// none is replaced if it isn't known
				logger.Errorf("error finding markers: %v", err)
				shared = ids
			}
			input := markerGenerateInput(ids, config.GetInstance().GetDefaultGenerateSettings())
			var generated []*models.SceneMarker
			for _, part := range []struct {
				ids       []string
				overwrite bool
			}{
				{slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(shared, id) }), true},
				// the file of another marker isn't replaced
				{shared, false},
			} {
				if len(part.ids) == 0 {
					continue
				}
				input.MarkerIDs, input.Overwrite = part.ids, part.overwrite
				j := &GenerateJob{
					repository:  s.Repository,
					input:       input,
					besideQueue: true,
				}
				progress.SetProcessed(0)
				if err := j.Execute(ctx, progress); err != nil {
					logger.Errorf("error generating markers: %v", err)
				}
				generated = append(generated, j.markers...)
			}

			d := &scene.FileDeleter{
				Deleter:        file.NewDeleter(),
				FileNamingAlgo: algo,
				Paths:          s.Paths,
			}
			// also if it was cancelled
			if err := deleteOutdatedMarkerFiles(context.WithoutCancel(ctx), s.Repository, s.SceneService, d, generated); err != nil {
				logger.Errorf("error deleting files of changed markers: %v", err)
			}
		}
	}))
	s.savedMarkers.queued(queued, func() bool {
		j := s.JobManager.GetJob(jobID)
		// also if it has ended some other way, such as a crash
		return j == nil || j.Status == job.StatusStopping || j.Status == job.StatusCancelled || j.Status == job.StatusFailed || j.Status == job.StatusFinished
	})
}

// sharedMarkers returns the markers whose generated files have the same names as
// those of another marker. The names only have the whole second of the start.
func sharedMarkers(ctx context.Context, r models.Repository, service SceneService, algo models.HashAlgorithm, ids []string) ([]string, error) {
	var ret []string
	err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		for _, id := range ids {
			markerID, err := strconv.Atoi(id)
			if err != nil {
				return err
			}
			m, err := r.SceneMarker.Find(ctx, markerID)
			if err != nil {
				return err
			}
			// deleted in the meantime, and not generated
			if m == nil {
				continue
			}
			sc, err := r.Scene.Find(ctx, m.SceneID)
			if err != nil {
				return err
			}
			if sc == nil {
				continue
			}
			shared, err := service.MarkerFilesShared(ctx, sc, m, algo)
			if err != nil {
				return err
			}
			if shared {
				ret = append(ret, id)
			}
		}
		return nil
	})
	return ret, err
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
