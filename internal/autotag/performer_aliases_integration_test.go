//go:build integration

package autotag

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stashapp/stash/pkg/match"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/require"
)

// Runs unchanged on SQLite and PostgreSQL, using rollback-only fixtures. Both
// directions have to give the same answer.
func TestPerformerDirections_Aliases(t *testing.T) {
	type performer struct {
		name    string
		aliases []string
		want    bool // with aliases
		wantOff bool // without
	}

	for _, tc := range []struct {
		name       string
		filename   string
		performers []performer
	}{
		{"alias only", "Janey Fox - beach.mp4", []performer{{"Jane Doe", []string{"Janey Fox"}, true, false}}},
		{"name still matches", "Jane Doe - beach.mp4", []performer{{"Jane Doe", []string{"Janey Fox"}, true, true}}},
		{"name and alias are the same performer", "Jane Doe as Janey Fox.mp4", []performer{{"Jane Doe", []string{"Janey Fox"}, true, true}}},
		{"alias inside another performer's name", "Jane Doe - beach.mp4", []performer{{"Jane Doe", nil, true, true}, {"Mary Major", []string{"Jane"}, false, false}}},
		{"alias next to another performer's name", "Jane Doe with Jane.mp4", []performer{{"Jane Doe", nil, true, true}, {"Mary Major", []string{"Jane"}, true, false}}},
		{"name inside another performer's alias", "Jane Doe - beach.mp4", []performer{{"Jane", nil, false, true}, {"Mary Major", []string{"Jane Doe"}, true, false}}},
		{"alias shared by two performers", "Foxy.mp4", []performer{{"Jane Doe", []string{"Foxy"}, true, false}, {"Mary Major", []string{"Foxy"}, true, false}}},
		{"username with a symbol", "2024 @janefox.mp4", []performer{{"Mary Major", []string{"@janefox"}, true, false}}},
		{"short username with a symbol", "2024 @x.mp4", []performer{{"Mary Major", []string{"@x"}, true, false}}},
		{"single letter after a symbol", "@JFox.mp4", []performer{{"Mary Major", []string{"@J Fox"}, true, false}}},
		{"single digit after a symbol", "@4You.mp4", []performer{{"Mary Major", []string{"@4 You"}, true, false}}},
		{"overlapping longer names", "Jo Jo Jo.mp4", []performer{{"Mary Major", []string{"Jo Jo"}, true, false}, {"Jane Doe", []string{"Jo"}, false, false}}},
		{"overlapping longer names, and one apart", "Jo Jo Jo with Jo.mp4", []performer{{"Mary Major", []string{"Jo Jo"}, true, false}, {"Jane Doe", []string{"Jo"}, true, false}}},
		{"overlapping names with symbols", "@Jo@Jo@Jo.mp4", []performer{{"Mary Major", []string{"@Jo@Jo"}, true, false}, {"Jane Doe", []string{"Jo"}, true, false}}},
		{"name in the middle of a word", "@Jane@Mary.mp4", []performer{{"Mary Major", []string{"@Mary"}, false, false}}},
		{"digits that aren't ASCII", "2024 @\uff11\uff12.mp4", []performer{{"Mary Major", []string{"@\uff11\uff12"}, true, false}}},
		{"alias with only spaces", "Market - beach.mp4", []performer{{"Mary Major", []string{"  "}, false, false}}},
		{"alias starting with a single letter", "J Fox - beach.mp4", []performer{{"Mary Major", []string{"J Fox"}, true, false}}},
		{"one letter alias is skipped", "J.mp4", []performer{{"Mary Major", []string{"J"}, false, false}}},
		{"part of a word", "Foxytail.mp4", []performer{{"Mary Major", []string{"Foxy"}, false, false}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rollback := errors.New("rollback alias fixtures")
			err := withTxn(func(ctx context.Context) error {
				var performers []*models.Performer
				for _, p := range tc.performers {
					model := &models.Performer{Name: p.name, Aliases: models.NewRelatedStrings(p.aliases)}
					if err := r.Performer.Create(ctx, &models.CreatePerformerInput{Performer: model}); err != nil {
						return err
					}
					found, err := r.Performer.Find(ctx, model.ID)
					if err != nil {
						return err
					}
					if err := found.LoadAliases(ctx, r.Performer); err != nil {
						return err
					}
					performers = append(performers, found)
				}

				f, err := createSceneFile(ctx, filepath.Join("performer-aliases", tc.filename), r.Folder, r.File)
				if err != nil {
					return err
				}
				s := &models.Scene{}
				if err := createScene(ctx, r.Scene, s, f); err != nil {
					return err
				}

				for _, useAliases := range []bool{true, false} {
					cache := &match.Cache{}
					preload := cache.PreloadPerformers
					if useAliases {
						preload = cache.PreloadPerformersWithAliases
					}
					if err := preload(ctx, r.Performer); err != nil {
						return err
					}

					fromPath := make(map[int]bool)
					ft := getSceneFileTagger(s, cache)
					ft.performerOptions.UseAliases = useAliases
					if err := ft.tagPerformers(ctx, r.Performer, func(_, id int) (bool, error) { fromPath[id] = true; return false, nil }); err != nil {
						return err
					}

					for i, p := range performers {
						fromPerformer := false
						for _, pt := range getPerformerTaggers(p, cache, useAliases) {
							pt.performerOptions.UseAliases = useAliases
							pt.performerReader = r.Performer
							if err := pt.tagScenes(ctx, nil, r.Scene, models.SceneLockableFieldPerformers, func(candidate *models.Scene) (bool, error) {
								fromPerformer = fromPerformer || candidate.ID == s.ID
								return false, nil
							}); err != nil {
								return err
							}
						}

						want := tc.performers[i].wantOff
						if useAliases {
							want = tc.performers[i].want
						}
						if fromPath[p.ID] != want || fromPerformer != want {
							t.Errorf("aliases %v, %s: file direction %v, performer direction %v, want %v", useAliases, p.Name, fromPath[p.ID], fromPerformer, want)
						}
					}
				}
				return rollback
			})
			require.ErrorIs(t, err, rollback)
		})
	}
}

func TestPerformerAliasesNeedPreload(t *testing.T) {
	_, err := match.PathToPerformersWithOptions(context.Background(), "a.mp4", r.Performer, &match.Cache{}, false, match.PerformerOptions{UseAliases: true})
	require.Error(t, err)
}
