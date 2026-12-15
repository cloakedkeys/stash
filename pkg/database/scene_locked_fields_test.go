//go:build integration
// +build integration

package database_test

import (
	"context"
	"testing"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/assert"
)

func Test_sceneQueryBuilder_LockedFields(t *testing.T) {
	qb := db.Scene()

	runWithRollbackTxn(t, "locked fields", func(t *testing.T, ctx context.Context) {
		assert := assert.New(t)

		s := models.Scene{
			Title:        "locked",
			LockedFields: models.NewRelatedValues([]models.SceneLockableField{"TITLE", "DATE"}),
		}
		if !assert.NoError(qb.Create(ctx, &s, nil)) {
			return
		}

		got, err := qb.GetLockedFields(ctx, s.ID)
		assert.NoError(err)
		assert.ElementsMatch([]models.SceneLockableField{"TITLE", "DATE"}, got)

		_, err = qb.UpdatePartial(ctx, s.ID, models.ScenePartial{
			LockedFields: &models.UpdateValues[models.SceneLockableField]{Values: []models.SceneLockableField{"STUDIO"}, Mode: models.RelationshipUpdateModeSet},
		})
		assert.NoError(err)

		got, err = qb.GetLockedFields(ctx, s.ID)
		assert.NoError(err)
		assert.Equal([]models.SceneLockableField{"STUDIO"}, got)

		assert.NoError(qb.Destroy(ctx, s.ID))

		got, err = qb.GetLockedFields(ctx, s.ID)
		assert.NoError(err)
		assert.Empty(got)
	})
}
