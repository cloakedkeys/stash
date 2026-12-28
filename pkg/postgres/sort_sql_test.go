package postgres

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

// pinSortSQL pins the SQL of every sort of a list, in both directions, with no
// sort and followed by another sort, so that a change to how it's put together
// can't change an order by accident. sql returns the query for a find filter.
//
// To accept a change on purpose, run it with UPDATE_SORTS=1.
func pinSortSQL(t *testing.T, name string, options sortOptions, sql func(ctx context.Context, findFilter *models.FindFilterType) (string, error)) {
	t.Helper()
	golden := "testdata/" + name + "_sorts.txt"
	ctx := context.Background()

	var got strings.Builder
	write := func(label string, findFilter *models.FindFilterType) {
		s, err := sql(ctx, findFilter)
		if err != nil {
			s = "error: " + err.Error()
		}
		// basename takes a separator on Windows only (see getBasenameSQL), so
		// the pinned SQL is kept in the form other systems give
		s = strings.ReplaceAll(s, ", '\\')", ")")
		got.WriteString("-- " + label + "\n" + s + "\n")
	}

	for _, sort := range options {
		if sort == "random" {
			sort = "random_12345"
		}
		for _, direction := range models.AllSortDirectionEnum {
			write(sort+" "+direction.String(), &models.FindFilterType{Sort: &sort, Direction: &direction})
		}
	}
	write("no sort", &models.FindFilterType{})

	// each sort followed by another one, which only orders what it ranks the
	// same
	desc := models.SortDirectionEnumDesc
	for _, sort := range options {
		if sort != "random" {
			write(sort+" DESC, then id", &models.FindFilterType{Sorts: []models.FindSort{{Sort: sort, Direction: &desc}, {Sort: "id"}}})
		}
	}

	if os.Getenv("UPDATE_SORTS") == "1" {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(got.String()), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	require.Equal(t, strings.ReplaceAll(string(want), "\r\n", "\n"), got.String())
}

func TestAudioSortSQL(t *testing.T) {
	pinSortSQL(t, "audio", audioSortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query := audioRepository.newQuery()
		distinctIDs(&query, audioTable)
		err := (&AudioStore{}).setAudioSort(ctx, &query, findFilter)
		return query.toSQL(true), err
	})
}

func TestGallerySortSQL(t *testing.T) {
	pinSortSQL(t, "gallery", gallerySortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query := galleryRepository.newQuery()
		distinctIDs(&query, galleryTable)
		err := (&GalleryStore{}).setGallerySort(ctx, &query, findFilter)
		return query.toSQL(true), err
	})
}

func TestGroupSortSQL(t *testing.T) {
	pinSortSQL(t, "group", groupSortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query := groupRepository.newQuery()
		distinctIDs(&query, groupTable)
		err := (&GroupStore{}).setGroupSort(ctx, &query, findFilter)
		return query.toSQL(true), err
	})
}

func TestImageSortSQL(t *testing.T) {
	pinSortSQL(t, "image", imageSortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query := imageRepository.newQuery()
		distinctIDs(&query, imageTable)
		err := (&ImageStore{}).setImageSortAndPagination(ctx, &query, findFilter)
		return query.toSQL(true), err
	})
}

func TestPerformerSortSQL(t *testing.T) {
	pinSortSQL(t, "performer", performerSortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query := performerRepository.newQuery()
		distinctIDs(&query, performerTable)
		sort, group, err := (&PerformerStore{}).getPerformerSort(ctx, findFilter, nil)
		query.sort = sort
		query.addGroupBy(group...)
		return query.toSQL(true), err
	})
}

func TestSceneMarkerSortSQL(t *testing.T) {
	pinSortSQL(t, "scene_marker", sceneMarkerSortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query := sceneMarkerRepository.newQuery()
		distinctIDs(&query, sceneMarkerTable)
		err := (&SceneMarkerStore{}).setSceneMarkerSort(ctx, &query, findFilter)
		return query.toSQL(true), err
	})
}

func TestStorySortSQL(t *testing.T) {
	pinSortSQL(t, "story", storySortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query, err := (&StoryStore{}).makeQuery(ctx, nil, findFilter)
		if err != nil {
			return "", err
		}
		return query.toSQL(true), nil
	})
}

func TestStudioSortSQL(t *testing.T) {
	pinSortSQL(t, "studio", studioSortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query := studioRepository.newQuery()
		distinctIDs(&query, studioTable)
		sort, group, err := (&StudioStore{}).getStudioSort(ctx, findFilter)
		query.sort = sort
		query.addGroupBy(group...)
		return query.toSQL(true), err
	})
}

func TestTagSortSQL(t *testing.T) {
	pinSortSQL(t, "tag", tagSortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query := tagRepository.newQuery()
		distinctIDs(&query, tagTable)
		sort, group, err := (&TagStore{}).getTagSort(ctx, &query, findFilter)
		query.sort = sort
		query.addGroupBy(group...)
		return query.toSQL(true), err
	})
}
