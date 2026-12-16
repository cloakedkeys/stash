//go:build integration

package manager

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/jsonschema"
	"github.com/stashapp/stash/pkg/sqlite"
	_ "github.com/stashapp/stash/pkg/sqlite/migrations"
	"github.com/stashapp/stash/pkg/tag"
	"github.com/stretchr/testify/require"
)

func TestImportPerformersMissingTag(t *testing.T) {
	config.InitializeEmpty()
	db := sqlite.NewDatabase()
	ctx := t.Context()
	require.NoError(t, db.Open(ctx, filepath.Join(t.TempDir(), "import.sqlite")))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	task := ImportTask{repository: db.Repository()}
	task.json.json.Performers = t.TempDir()

	check := func(missing models.ImportMissingRefEnum, duplicate ImportDuplicateEnum, names, want []string) {
		t.Helper()
		task.MissingRefBehaviour = missing
		task.DuplicateBehaviour = duplicate
		input := jsonschema.Performer{Name: "Sample", Tags: names}
		require.NoError(t, task.json.savePerformer(input.Filename(), &input))
		task.ImportPerformers(ctx)

		var performers []*models.Performer
		var tags, linked []*models.Tag
		require.NoError(t, task.repository.WithReadTxn(ctx, func(ctx context.Context) error {
			var err error
			if performers, err = db.Performer().All(ctx); err != nil {
				return err
			}
			if tags, err = db.Tag().All(ctx); err != nil {
				return err
			}
			if len(performers) == 1 {
				linked, err = db.Tag().FindByPerformerID(ctx, performers[0].ID)
			}
			return err
		}))
		if want == nil {
			require.Empty(t, performers)
		} else {
			require.Len(t, performers, 1)
		}
		require.ElementsMatch(t, want, tag.GetNames(tags))
		require.ElementsMatch(t, want, tag.GetNames(linked))
	}

	// Import the same performer in stages, first as a new profile, then as a duplicate.
	one, both := []string{"One"}, []string{"One", "Two"}
	check(models.ImportMissingRefEnumFail, ImportDuplicateEnumIgnore, one, nil)
	check(models.ImportMissingRefEnumCreate, ImportDuplicateEnumIgnore, one, one)
	check(models.ImportMissingRefEnumCreate, ImportDuplicateEnumIgnore, []string{"Skipped"}, one)
	check(models.ImportMissingRefEnumIgnore, ImportDuplicateEnumOverwrite, both, one)
	check(models.ImportMissingRefEnumFail, ImportDuplicateEnumOverwrite, both, one)
	check(models.ImportMissingRefEnumCreate, ImportDuplicateEnumOverwrite, both, both)
}
