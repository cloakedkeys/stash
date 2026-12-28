//go:build integration

package database_test

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

// a list other than scenes, for the multi-sort tests
type sortedList struct {
	// the name of its pinned sorts in pkg/sqlite/testdata
	name string
	// a sort that ranks all the test items the same
	tie    string
	create func(ctx context.Context, t *testing.T, name string) int
	query  func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error)
}

func sortedIDs[T any](items []T, id func(T) int) []int {
	ret := make([]int, len(items))
	for i, item := range items {
		ret[i] = id(item)
	}
	return ret
}

var sortedLists = []sortedList{
	{
		name: "audio",
		tie:  "tag_count",
		create: func(ctx context.Context, t *testing.T, name string) int {
			a := models.NewAudio()
			a.Title = name
			require.NoError(t, db.Audio().Create(ctx, &a, nil))
			return a.ID
		},
		query: func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error) {
			r, err := db.Audio().Query(ctx, models.AudioQueryOptions{QueryOptions: models.QueryOptions{FindFilter: findFilter}})
			if err != nil {
				return nil, err
			}
			return r.IDs, nil
		},
	},
	{
		name: "gallery",
		tie:  "tag_count",
		create: func(ctx context.Context, t *testing.T, name string) int {
			g := models.NewGallery()
			g.Title = name
			require.NoError(t, db.Gallery().Create(ctx, &models.CreateGalleryInput{Gallery: &g}))
			return g.ID
		},
		query: func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error) {
			r, _, err := db.Gallery().Query(ctx, nil, findFilter)
			return sortedIDs(r, func(g *models.Gallery) int { return g.ID }), err
		},
	},
	{
		name: "group",
		tie:  "tag_count",
		create: func(ctx context.Context, t *testing.T, name string) int {
			g := models.NewGroup()
			g.Name = name
			require.NoError(t, db.Group().Create(ctx, &g))
			return g.ID
		},
		query: func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error) {
			r, _, err := db.Group().Query(ctx, nil, findFilter)
			return sortedIDs(r, func(g *models.Group) int { return g.ID }), err
		},
	},
	{
		name: "image",
		tie:  "tag_count",
		create: func(ctx context.Context, t *testing.T, name string) int {
			i := models.NewImage()
			i.Title = name
			require.NoError(t, db.Image().Create(ctx, &models.CreateImageInput{Image: &i}))
			return i.ID
		},
		query: func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error) {
			r, err := db.Image().Query(ctx, models.ImageQueryOptions{QueryOptions: models.QueryOptions{FindFilter: findFilter}})
			if err != nil {
				return nil, err
			}
			return r.IDs, nil
		},
	},
	{
		name: "performer",
		tie:  "tag_count",
		create: func(ctx context.Context, t *testing.T, name string) int {
			p := models.NewPerformer()
			p.Name = name
			require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: &p}))
			return p.ID
		},
		query: func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error) {
			r, _, err := db.Performer().Query(ctx, nil, findFilter)
			return sortedIDs(r, func(p *models.Performer) int { return p.ID }), err
		},
	},
	{
		name: "scene_marker",
		tie:  "scene_id",
		create: func(ctx context.Context, t *testing.T, name string) int {
			tag := models.NewTag()
			tag.Name = name + " tag"
			require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: &tag}))
			// every marker is on the same scene, so that scene_id ties
			scene := models.NewScene()
			scene.Title = multiSortToken + " marker scene"
			r, err := db.Scene().Query(ctx, models.SceneQueryOptions{QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{Q: &scene.Title}}})
			require.NoError(t, err)
			if len(r.IDs) > 0 {
				scene.ID = r.IDs[0]
			} else {
				require.NoError(t, db.Scene().Create(ctx, &scene, nil))
			}
			m := models.NewSceneMarker()
			m.Title = name
			m.SceneID = scene.ID
			m.PrimaryTagID = tag.ID
			require.NoError(t, db.SceneMarker().Create(ctx, &m))
			return m.ID
		},
		query: func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error) {
			r, _, err := db.SceneMarker().Query(ctx, nil, findFilter)
			return sortedIDs(r, func(m *models.SceneMarker) int { return m.ID }), err
		},
	},
	{
		name: "story",
		tie:  "author",
		create: func(ctx context.Context, t *testing.T, name string) int {
			s := models.NewStory()
			s.Title = name
			require.NoError(t, db.Story().Create(ctx, &s, nil))
			return s.ID
		},
		query: func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error) {
			r, err := db.Story().Query(ctx, models.StoryQueryOptions{QueryOptions: models.QueryOptions{FindFilter: findFilter}})
			if err != nil {
				return nil, err
			}
			return r.IDs, nil
		},
	},
	{
		name: "studio",
		tie:  "tag_count",
		create: func(ctx context.Context, t *testing.T, name string) int {
			s := models.NewStudio()
			s.Name = name
			require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: &s}))
			return s.ID
		},
		query: func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error) {
			r, _, err := db.Studio().Query(ctx, nil, findFilter)
			return sortedIDs(r, func(s *models.Studio) int { return s.ID }), err
		},
	},
	{
		name: "tag",
		tie:  "scenes_count",
		create: func(ctx context.Context, t *testing.T, name string) int {
			tag := models.NewTag()
			tag.Name = name
			require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: &tag}))
			return tag.ID
		},
		query: func(ctx context.Context, findFilter *models.FindFilterType) ([]int, error) {
			r, _, err := db.Tag().Query(ctx, nil, findFilter)
			return sortedIDs(r, func(t *models.Tag) int { return t.ID }), err
		},
	},
}

// createSortedItems makes three items named a, b and c, in that order
func (l sortedList) createSortedItems(ctx context.Context, t *testing.T) []int {
	var ret []int
	for _, n := range []string{"a", "b", "c"} {
		ret = append(ret, l.create(ctx, t, multiSortToken+" "+n))
	}
	return ret
}

func (l sortedList) sorted(ctx context.Context, perPage, page int, sorts ...models.FindSort) ([]int, error) {
	q := multiSortToken
	return l.query(ctx, &models.FindFilterType{Q: &q, PerPage: &perPage, Page: &page, Sorts: sorts})
}

// the next sort orders the items that the first one ranks the same, on every
// list, and in pages too
func TestListMultiSort(t *testing.T) {
	asc, desc := models.SortDirectionEnumAsc, models.SortDirectionEnumDesc
	for _, l := range sortedLists {
		runWithRollbackTxn(t, l.name, func(t *testing.T, ctx context.Context) {
			created := l.createSortedItems(ctx, t)
			newest := slices.Clone(created)
			slices.Reverse(newest)

			got, err := l.sorted(ctx, models.PerPageAll, 1, models.FindSort{Sort: l.tie}, models.FindSort{Sort: "id", Direction: &desc})
			require.NoError(t, err)
			assert.Equal(t, newest, got, "then newest")

			var paged []int
			for page := 1; page <= 2; page++ {
				got, err := l.sorted(ctx, 2, page, models.FindSort{Sort: l.tie, Direction: &desc}, models.FindSort{Sort: "id", Direction: &desc})
				require.NoError(t, err)
				paged = append(paged, got...)
			}
			assert.Equal(t, newest, paged, "in pages")

			got, err = l.sorted(ctx, models.PerPageAll, 1, models.FindSort{Sort: l.tie}, models.FindSort{Sort: "id", Direction: &asc})
			require.NoError(t, err)
			assert.Equal(t, created, got, "then oldest")
		})
	}
}

// every sort can come before and after every other one, on every list
func TestListMultiSortPairs(t *testing.T) {
	for _, l := range sortedLists {
		pinned, err := os.ReadFile("../sqlite/testdata/" + l.name + "_sorts.txt")
		require.NoError(t, err)
		var sorts []string
		for _, m := range regexp.MustCompile(`(?m)^-- (\S+) ASC\r?$`).FindAllStringSubmatch(string(pinned), -1) {
			sorts = append(sorts, m[1])
		}
		require.Greater(t, len(sorts), 3, l.name)

		runWithRollbackTxn(t, l.name, func(t *testing.T, ctx context.Context) {
			created := l.createSortedItems(ctx, t)
			for _, a := range sorts {
				for _, b := range sorts {
					got, err := l.sorted(ctx, models.PerPageAll, 1, models.FindSort{Sort: a}, models.FindSort{Sort: b})
					if strings.HasPrefix(a, "random_") {
						require.Error(t, err)
						continue
					}
					require.NoError(t, err, "%s, %s", a, b)
					require.ElementsMatch(t, created, got, "%s, %s", a, b)
				}
			}
		})
	}
}
