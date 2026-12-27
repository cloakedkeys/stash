package api

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/models"
)

// how many jobs' results are kept. They're gone after a restart
const maxStashBoxChangeJobs = 10

type stashBoxChangeJobResults struct {
	userID int
	StashBoxSceneChangesJobResult
}

// stashBoxChangeJobs has the results of the last jobs, by job id.
type stashBoxChangeJobs struct {
	mu      sync.Mutex
	order   []string
	results map[string]*stashBoxChangeJobResults
}

var stashBoxSceneChangeJobs = &stashBoxChangeJobs{results: map[string]*stashBoxChangeJobResults{}}

func (j *stashBoxChangeJobs) start(jobID string, userID, total int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.results[jobID] = &stashBoxChangeJobResults{userID: userID, StashBoxSceneChangesJobResult: StashBoxSceneChangesJobResult{Total: total}}
	j.order = append(j.order, jobID)
	if len(j.order) > maxStashBoxChangeJobs {
		delete(j.results, j.order[0])
		j.order = j.order[1:]
	}
}

func (j *stashBoxChangeJobs) add(jobID string, result *StashBoxSceneChangeResult) {
	j.mu.Lock()
	defer j.mu.Unlock()
	// not if ten others were started since
	if r := j.results[jobID]; r != nil {
		r.Checked++
		if result.Change != StashBoxSceneChangeUnchanged {
			r.Results = append(r.Results, result)
		}
	}
}

// get returns a copy of the results so far, or nil if there are none for this user.
func (j *stashBoxChangeJobs) get(jobID string, userID int) *StashBoxSceneChangesJobResult {
	j.mu.Lock()
	defer j.mu.Unlock()
	r := j.results[jobID]
	if r == nil || r.userID != userID {
		return nil
	}
	ret := r.StashBoxSceneChangesJobResult
	ret.Results = append([]*StashBoxSceneChangeResult{}, r.Results...)
	return &ret
}

func (r *mutationResolver) StashBoxSceneChangesJob(ctx context.Context, input StashBoxSceneChangeInput) (string, error) {
	check, err := r.newStashBoxSceneCheck(ctx, input)
	if err != nil {
		return "", err
	}

	userID, _ := models.UserIDFromContext(ctx)
	// the job can start before its id is known here
	ready := make(chan string, 1)
	id := manager.GetInstance().JobManager.Add(ctx, fmt.Sprintf("Checking %d scenes for changes on the stash-box...", len(check.matches)), job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		jobID := <-ready
		progress.SetTotal(len(check.matches))
		for _, m := range check.matches {
			result, err := check.run(ctx, m)
			if err != nil {
				// stopped: what was found so far stays
				return nil
			}
			stashBoxSceneChangeJobs.add(jobID, result)
			progress.Increment()
		}
		return nil
	}))
	jobID := strconv.Itoa(id)
	stashBoxSceneChangeJobs.start(jobID, userID, len(check.matches))
	ready <- jobID
	return jobID, nil
}

// owns returns whether the user started the job.
func (j *stashBoxChangeJobs) owns(jobID string, userID int) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	r := j.results[jobID]
	return r != nil && r.userID == userID
}

// StopStashBoxSceneChangesJob lets the user who started the job stop it, which
// stopJob only lets administrators do.
func (r *mutationResolver) StopStashBoxSceneChangesJob(ctx context.Context, jobID string) (bool, error) {
	userID, _ := models.UserIDFromContext(ctx)
	id, err := strconv.Atoi(jobID)
	if err != nil || !stashBoxSceneChangeJobs.owns(jobID, userID) {
		return false, fmt.Errorf("no such job of yours: %s", jobID)
	}
	manager.GetInstance().JobManager.CancelJob(id)
	return true, nil
}

func (r *queryResolver) StashBoxSceneChangesJobResult(ctx context.Context, jobID string) (*StashBoxSceneChangesJobResult, error) {
	userID, _ := models.UserIDFromContext(ctx)
	return stashBoxSceneChangeJobs.get(jobID, userID), nil
}
