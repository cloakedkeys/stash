package manager

import (
	"path/filepath"
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestGeneratePathSelection(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "library")
	selected := filepath.Join(root, "selected")
	outside := filepath.Join(dir, "old-library")

	cfg := config.InitializeEmpty()
	cfg.SetInterface(config.Stash, config.StashConfigs{{Path: root}})
	p := paths.NewPaths(filepath.Join(dir, "generated"), "")
	previous := instance
	instance = &Manager{Config: cfg, Paths: &p}
	t.Cleanup(func() { instance = previous })

	jobs := job.NewManager()
	defer jobs.Stop()

	for _, tc := range []struct {
		name    string
		paths   []string
		queries int
	}{
		{"no folder selection means the whole library", nil, 1},
		{"outside folders never mean the whole library", []string{outside}, 0},
		{"keep valid folders", []string{outside, selected}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := mocks.NewDatabase()
			db.Scene.On("Query", mock.Anything, mock.Anything).Return(mocks.SceneQueryResult(nil, 0), nil)
			db.Image.On("Query", mock.Anything, mock.Anything).Return(mocks.ImageQueryResult(nil, 0), nil)
			j := &GenerateJob{
				repository: db.Repository(),
				input:      GenerateMetadataInput{Paths: tc.paths, Sprites: true, ImageThumbnails: true, Overwrite: true},
			}
			require.NoError(t, jobs.AddAndWait(t.Context(), "generate", j))

			require.Len(t, db.Scene.Calls, tc.queries)
			require.Len(t, db.Image.Calls, tc.queries)
			if tc.queries == 1 {
				var want *models.StringCriterionInput
				if len(tc.paths) > 0 {
					want = &models.StringCriterionInput{
						Value:       selected + string(filepath.Separator),
						Modifier:    models.CriterionModifierEquals,
						MatchPrefix: true,
					}
				}
				require.Equal(t, want, db.Scene.Calls[0].Arguments.Get(1).(models.SceneQueryOptions).SceneFilter.Path)
				require.Equal(t, want, db.Image.Calls[0].Arguments.Get(1).(models.ImageQueryOptions).ImageFilter.Path)
			}
		})
	}
}
