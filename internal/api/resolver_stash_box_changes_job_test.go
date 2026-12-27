package api

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stashapp/stash/pkg/models"
)

func TestStashBoxChangeJobs(t *testing.T) {
	jobs := stashBoxChangeJobs{results: map[string]*stashBoxChangeJobResults{}}
	jobs.start("1", 7, 3)
	jobs.add("1", &StashBoxSceneChangeResult{SceneID: "a", Change: StashBoxSceneChangeUnchanged})
	jobs.add("1", &StashBoxSceneChangeResult{SceneID: "b", Change: StashBoxSceneChangeDeleted})
	jobs.add("99", &StashBoxSceneChangeResult{})

	got := jobs.get("1", 7)
	assert.Equal(t, 3, got.Total)
	assert.Equal(t, 2, got.Checked)
	assert.Len(t, got.Results, 1)
	assert.Equal(t, "b", got.Results[0].SceneID)
	assert.Nil(t, jobs.get("1", 8), "of another user")

	for i := range maxStashBoxChangeJobs {
		jobs.start(strconv.Itoa(i+2), 7, 1)
	}
	assert.Nil(t, jobs.get("1", 7), "only the last ones are kept")
	assert.NotNil(t, jobs.get("2", 7))
	assert.Len(t, jobs.results, maxStashBoxChangeJobs)

	assert.True(t, jobs.owns("2", 7))
	assert.False(t, jobs.owns("2", 8), "of another user")
	assert.False(t, jobs.owns("1", 7), "not kept anymore")
}

// editors can stop their own job, which stopJob doesn't let them, but not others'
func TestStopStashBoxSceneChangesJob(t *testing.T) {
	saved := stashBoxSceneChangeJobs
	stashBoxSceneChangeJobs = &stashBoxChangeJobs{results: map[string]*stashBoxChangeJobResults{}}
	t.Cleanup(func() { stashBoxSceneChangeJobs = saved })
	stashBoxSceneChangeJobs.start("5", 7, 1)

	r := &mutationResolver{}
	for _, tc := range []struct {
		name  string
		user  int
		jobID string
	}{
		{"another user's", 8, "5"},
		{"unknown", 7, "6"},
		{"not a number", 7, "x"},
	} {
		ok, err := r.StopStashBoxSceneChangesJob(models.WithUserID(context.Background(), tc.user), tc.jobID)
		assert.Error(t, err, tc.name)
		assert.False(t, ok, tc.name)
	}
}
