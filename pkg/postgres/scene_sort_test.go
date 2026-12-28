package postgres

import (
	"context"
	"testing"

	"github.com/stashapp/stash/pkg/models"
)

func TestSceneSortSQL(t *testing.T) {
	pinSortSQL(t, "scene", sceneSortOptions, func(ctx context.Context, findFilter *models.FindFilterType) (string, error) {
		query := sceneRepository.newQuery()
		distinctIDs(&query, sceneTable)
		err := (&SceneStore{}).setSceneSort(ctx, &query, findFilter)
		return query.toSQL(true), err
	})
}
