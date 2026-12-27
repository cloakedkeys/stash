package api

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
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
}
