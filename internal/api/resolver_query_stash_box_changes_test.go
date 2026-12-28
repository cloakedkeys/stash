package api

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/stashbox"
)

func TestStashBoxSceneChange(t *testing.T) {
	matched := time.Date(2025, 5, 5, 12, 0, 0, 0, time.UTC)
	info := func(updated time.Time, deleted bool) *stashbox.SceneUpdateInfo {
		return &stashbox.SceneUpdateInfo{Updated: updated, Deleted: deleted}
	}
	for name, tt := range map[string]struct {
		info *stashbox.SceneUpdateInfo
		err  error
		want StashBoxSceneChange
	}{
		"earlier":                 {info(matched.Add(-time.Hour), false), nil, StashBoxSceneChangeUnchanged},
		"in the same second":      {info(matched.Add(900*time.Millisecond), false), nil, StashBoxSceneChangeUnchanged},
		"later":                   {info(matched.Add(time.Second), false), nil, StashBoxSceneChangeChanged},
		"later, in another zone":  {info(matched.Add(time.Second).In(time.FixedZone("", -8*3600)), false), nil, StashBoxSceneChangeChanged},
		"deleted":                 {info(matched.Add(-time.Hour), true), nil, StashBoxSceneChangeDeleted},
		"not found":               {nil, nil, StashBoxSceneChangeNotFound},
		"the stash-box is broken": {nil, errors.New("broken"), StashBoxSceneChangeError},
	} {
		got := stashBoxSceneChange(3, models.StashID{StashID: "x", UpdatedAt: matched}, tt.info, tt.err)
		assert.Equal(t, tt.want, got.Change, name)
		assert.Equal(t, "3", got.SceneID)
		assert.Equal(t, tt.info != nil, got.RemoteUpdatedAt != nil, name)
		assert.Equal(t, tt.err != nil, got.Error != nil, name)
	}
}
