//go:build integration
// +build integration

package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/audio"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A favorite sent with the merge wins over the merged ones, as for scenes.
func TestAudioMergeProvidedFavorite(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value models.OptionalBool
		want  bool
	}{
		{"not sent", models.OptionalBool{}, true},
		{"sent as false", models.NewOptionalBool(false), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runRollbackTxn(t, func(ctx context.Context) error {
				qb := db.Audio()
				now := time.Now().UTC()
				kept := models.Audio{Title: "kept", CreatedAt: now, UpdatedAt: now}
				source := models.Audio{Title: "source", CreatedAt: now, UpdatedAt: now}
				require.NoError(t, qb.Create(ctx, &kept, nil))
				require.NoError(t, qb.Create(ctx, &source, nil))
				_, err := qb.UpdatePartial(ctx, source.ID, models.AudioPartial{Favorite: models.NewOptionalBool(true)})
				require.NoError(t, err)

				p := paths.NewPaths(t.TempDir(), "")
				svc := audio.Service{File: db.File(), Repository: qb, Paths: &p}
				deleter := &audio.FileDeleter{Deleter: file.NewDeleter(), FileNamingAlgo: models.HashAlgorithmOshash, Paths: &p}
				require.NoError(t, svc.Merge(ctx, []int{source.ID}, kept.ID, deleter, audio.MergeOptions{
					AudioPartial: models.AudioPartial{Favorite: tc.value},
				}))

				merged, err := qb.Find(ctx, kept.ID)
				require.NoError(t, err)
				assert.Equal(t, tc.want, merged.Favorite)
				return nil
			})
		})
	}
}
