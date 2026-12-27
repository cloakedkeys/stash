//go:build integration

package database_test

import (
	"context"
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

const multiSortToken = "multisorttoken"

func querySortedScenes(ctx context.Context, perPage, page int, sorts ...models.FindSort) ([]int, error) {
	q := multiSortToken
	r, err := db.Scene().Query(ctx, models.SceneQueryOptions{QueryOptions: models.QueryOptions{
		FindFilter: &models.FindFilterType{Q: &q, PerPage: &perPage, Page: &page, Sorts: sorts},
	}})
	if err != nil {
		return nil, err
	}
	return r.IDs, nil
}

// createMultiSortScenes returns the ids of six scenes in two studios, on two
// dates and with three titles.
func createMultiSortScenes(ctx context.Context, t *testing.T) []int {
	studios := map[string]*int{}
	for _, name := range []string{"A", "B"} {
		studio := &models.Studio{Name: multiSortToken + " " + name}
		require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: studio}))
		studios[name] = &studio.ID
	}

	var ids []int
	for _, s := range []struct{ studio, date, title string }{
		{"A", "2020-01-01", "10"},
		{"B", "2020-01-02", "2"},
		{"A", "2020-01-02", "2"},
		{"A", "2020-01-02", "10"},
		{"B", "2020-01-01", "1"},
		{"B", "2020-01-01", "2"},
	} {
		date, err := models.ParseDate(s.date)
		require.NoError(t, err)
		scene := models.NewScene()
		scene.Title = multiSortToken + " " + s.title
		scene.StudioID = studios[s.studio]
		scene.Date = &date
		require.NoError(t, db.Scene().Create(ctx, &scene, nil))
		ids = append(ids, scene.ID)
	}
	return ids
}

func TestSceneMultiSort(t *testing.T) {
	asc, desc := models.SortDirectionEnumAsc, models.SortDirectionEnumDesc

	for _, tt := range []struct {
		name  string
		sorts []models.FindSort
		// indexes of the scenes above
		want []int
	}{
		// a name doesn't keep the next sort from being used, on SQLite either.
		// Scenes that all sorts rank the same are sorted by title
		{"studio, newest", []models.FindSort{{Sort: "studio"}, {Sort: "date", Direction: &desc}}, []int{2, 3, 0, 1, 4, 5}},
		{"studio Z-A, oldest", []models.FindSort{{Sort: "studio", Direction: &desc}, {Sort: "date", Direction: &asc}}, []int{4, 5, 1, 0, 2, 3}},
		// #1601
		{"newest, title Z-A", []models.FindSort{{Sort: "date", Direction: &desc}, {Sort: "title", Direction: &desc}}, []int{3, 1, 2, 0, 5, 4}},
		{"title, newest", []models.FindSort{{Sort: "title"}, {Sort: "date", Direction: &desc}}, []int{4, 2, 1, 5, 3, 0}},
		{"three", []models.FindSort{{Sort: "date"}, {Sort: "studio", Direction: &desc}, {Sort: "title", Direction: &desc}}, []int{5, 4, 0, 1, 3, 2}},
	} {
		runWithRollbackTxn(t, tt.name, func(t *testing.T, ctx context.Context) {
			ids := createMultiSortScenes(ctx, t)
			index := func(got []int) []int {
				ret := make([]int, len(got))
				for i, id := range got {
					ret[i] = slices.Index(ids, id)
				}
				return ret
			}

			got, err := querySortedScenes(ctx, models.PerPageAll, 1, tt.sorts...)
			require.NoError(t, err)
			assert.Equal(t, tt.want, index(got))

			var paged []int
			for page := 1; page <= 3; page++ {
				got, err := querySortedScenes(ctx, 2, page, tt.sorts...)
				require.NoError(t, err)
				paged = append(paged, got...)
			}
			assert.Equal(t, tt.want, index(paged), "in pages")
		})
	}

	runWithRollbackTxn(t, "random last", func(t *testing.T, ctx context.Context) {
		ids := createMultiSortScenes(ctx, t)
		orders := map[int]bool{}
		for _, seed := range []string{"1", "22", "333", "4444", "55555", "666666", "7777777"} {
			got, err := querySortedScenes(ctx, models.PerPageAll, 1, models.FindSort{Sort: "date"}, models.FindSort{Sort: "random_" + seed})
			require.NoError(t, err)
			assert.ElementsMatch(t, []int{ids[0], ids[4], ids[5]}, got[:3], "the first date stays first")
			orders[got[0]] = true
		}
		assert.Greater(t, len(orders), 1, "scenes of the same date are in a random order")
	})
}

// names that differ only in capitals are the same name, on both databases, so
// the next sort orders them
func TestSceneMultiSortCapitals(t *testing.T) {
	asc, desc := models.SortDirectionEnumAsc, models.SortDirectionEnumDesc
	runWithRollbackTxn(t, "capitals", func(t *testing.T, ctx context.Context) {
		var ids []int
		for _, s := range []struct{ title, date string }{
			{"Beach", "2021-01-01"},
			{"beach", "2020-01-01"},
			{"BEACH", "2022-01-01"},
		} {
			date, err := models.ParseDate(s.date)
			require.NoError(t, err)
			scene := models.NewScene()
			scene.Title = multiSortToken + " " + s.title
			scene.Date = &date
			require.NoError(t, db.Scene().Create(ctx, &scene, nil))
			ids = append(ids, scene.ID)
		}

		got, err := querySortedScenes(ctx, models.PerPageAll, 1, models.FindSort{Sort: "title"}, models.FindSort{Sort: "date", Direction: &desc})
		require.NoError(t, err)
		assert.Equal(t, []int{ids[2], ids[0], ids[1]}, got, "newest")

		got, err = querySortedScenes(ctx, models.PerPageAll, 1, models.FindSort{Sort: "title"}, models.FindSort{Sort: "date", Direction: &asc})
		require.NoError(t, err)
		assert.Equal(t, []int{ids[1], ids[0], ids[2]}, got, "oldest")
	})
}

// every sort can come before and after every other one
func TestSceneMultiSortPairs(t *testing.T) {
	pinned, err := os.ReadFile("../sqlite/testdata/scene_sorts.txt")
	require.NoError(t, err)
	var sorts []string
	for _, m := range regexp.MustCompile(`(?m)^-- (\S+) ASC`).FindAllStringSubmatch(string(pinned), -1) {
		sorts = append(sorts, m[1])
	}
	require.Greater(t, len(sorts), 30)

	runWithRollbackTxn(t, "all pairs", func(t *testing.T, ctx context.Context) {
		ids := createMultiSortScenes(ctx, t)
		for _, a := range sorts {
			for _, b := range sorts {
				got, err := querySortedScenes(ctx, models.PerPageAll, 1, models.FindSort{Sort: a}, models.FindSort{Sort: b})
				if a == "random_12345" {
					require.Error(t, err)
					continue
				}
				require.NoError(t, err, "%s, %s", a, b)
				require.ElementsMatch(t, ids, got, "%s, %s", a, b)
			}
		}
	})
}
