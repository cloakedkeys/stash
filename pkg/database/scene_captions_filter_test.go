//go:build integration

package database_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// #1519: a language finds its captions with any of its codes, and only those.
func TestSceneCaptionLanguageFilter(t *testing.T) {
	runWithRollbackTxn(t, "captions", func(t *testing.T, ctx context.Context) {
		// each caption is in a scene of its own
		codes := []string{"cs", "cze", "CES", "en", "ven", "00", "und", "iw", "heb"}
		result, err := db.Scene().Query(ctx, models.SceneQueryOptions{})
		require.NoError(t, err)
		all, err := result.Resolve(ctx)
		require.NoError(t, err)

		sceneCodes := map[int]string{}
		fileCodes := map[models.FileID]string{}
		for _, s := range all {
			if len(sceneCodes) == len(codes) {
				break
			}
			require.NoError(t, s.LoadFiles(ctx, db.Scene()))
			f := s.Files.Primary()
			if f == nil {
				continue
			}
			code := codes[len(sceneCodes)]
			require.NoError(t, db.File().UpdateCaptions(ctx, f.ID, []*models.VideoCaption{{LanguageCode: code, Filename: "x." + code + ".srt", CaptionType: "srt"}}))
			sceneCodes[s.ID] = code
			fileCodes[f.ID] = code
		}
		require.Len(t, sceneCodes, len(codes))

		find := func(value string, modifier models.CriterionModifier) (found []string, count int) {
			perPage := -1
			result, err := db.Scene().Query(ctx, models.SceneQueryOptions{
				QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{PerPage: &perPage}},
				SceneFilter:  &models.SceneFilterType{Captions: &models.StringCriterionInput{Value: value, Modifier: modifier}},
			})
			require.NoError(t, err)
			for _, id := range result.IDs {
				if code, ok := sceneCodes[id]; ok {
					found = append(found, code)
				}
			}
			return found, len(result.IDs)
		}

		// the same filter for the files of the scenes
		findFiles := func(value string, modifier models.CriterionModifier) (found []string, count int) {
			perPage := -1
			result, err := db.File().Query(ctx, models.FileQueryOptions{
				QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{PerPage: &perPage}},
				FileFilter: &models.FileFilterType{VideoFileFilter: &models.VideoFileFilterInput{
					Captions: &models.StringCriterionInput{Value: value, Modifier: modifier},
				}},
			})
			require.NoError(t, err)
			for _, id := range result.IDs {
				if code, ok := fileCodes[id]; ok {
					found = append(found, code)
				}
			}
			return found, len(result.IDs)
		}

		for value, want := range map[string][]string{
			"cs":  {"cs", "cze", "CES"},
			"cze": {"cs", "cze", "CES"},
			"en":  {"en"},
			"00":  {"00", "und"},
			"he":  {"iw", "heb"},
			"heb": {"iw", "heb"},
			"da":  nil,
		} {
			found, count := find(value, models.CriterionModifierIncludes)
			assert.ElementsMatch(t, want, found, "includes %s", value)
			assert.Equal(t, len(want), count, "includes %s", value)
			found, count = findFiles(value, models.CriterionModifierIncludes)
			assert.ElementsMatch(t, want, found, "files, includes %s", value)
			assert.Equal(t, len(want), count, "files, includes %s", value)

			var rest []string
			for _, code := range codes {
				if !slices.Contains(want, code) {
					rest = append(rest, code)
				}
			}
			found, _ = find(value, models.CriterionModifierExcludes)
			assert.ElementsMatch(t, rest, found, "excludes %s", value)
			found, _ = findFiles(value, models.CriterionModifierExcludes)
			assert.ElementsMatch(t, rest, found, "files, excludes %s", value)
		}
	})
}
