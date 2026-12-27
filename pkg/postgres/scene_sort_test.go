package postgres

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

// TestSceneSortSQL pins the SQL of every scene sort, so that a change to how
// it's put together can't change an order by accident.
//
// To accept a change on purpose, run it with UPDATE_SCENE_SORTS=1.
func TestSceneSortSQL(t *testing.T) {
	const golden = "testdata/scene_sorts.txt"

	sorts := make([]string, 0, len(sceneSortOptions))
	for _, sort := range sceneSortOptions {
		if sort == "random" {
			sort = "random_12345"
		}
		sorts = append(sorts, sort)
	}

	var got strings.Builder
	for _, sort := range sorts {
		for _, direction := range models.AllSortDirectionEnum {
			qb := &SceneStore{}
			query := sceneRepository.newQuery()
			distinctIDs(&query, sceneTable)
			require.NoError(t, qb.setSceneSort(context.Background(), &query, &models.FindFilterType{Sort: &sort, Direction: &direction}))
			got.WriteString("-- " + sort + " " + direction.String() + "\n" + query.toSQL(true) + "\n")
		}
	}

	if os.Getenv("UPDATE_SCENE_SORTS") == "1" {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(got.String()), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	require.Equal(t, strings.ReplaceAll(string(want), "\r\n", "\n"), got.String())
}
