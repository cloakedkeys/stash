//go:build integration

package database_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func TestPerformerSortName(t *testing.T) {
	const token = "sortnametoken"

	runWithRollbackTxn(t, "sort name", func(t *testing.T, ctx context.Context) {
		qb := db.Performer()
		ids := map[string]int{}
		for _, p := range []struct{ name, sortName string }{
			{"The Great " + token, "Great"},
			{"Anna " + token, ""},
			{"Zoe " + token, ""},
			{"Hana " + token, ""},
			{"10 " + token, "Number 10"},
			{"2 " + token, "number 2"},
		} {
			performer := models.NewPerformer()
			performer.Name = p.name
			performer.SortName = p.sortName
			require.NoError(t, qb.Create(ctx, &models.CreatePerformerInput{Performer: &performer}))
			assert.Equal(t, p.sortName, performer.SortName)
			ids[p.name] = performer.ID
		}

		names := func(q, sort string, direction models.SortDirectionEnum) []string {
			t.Helper()
			perPage := models.PerPageAll
			got, _, err := qb.Query(ctx, nil, &models.FindFilterType{Q: &q, Sort: &sort, Direction: &direction, PerPage: &perPage})
			require.NoError(t, err)
			var ret []string
			for _, p := range got {
				ret = append(ret, p.Name[:len(p.Name)-len(token)-1])
			}
			return ret
		}

		asc, desc := models.SortDirectionEnumAsc, models.SortDirectionEnumDesc
		assert.Equal(t, []string{"Anna", "The Great", "Hana", "2", "10", "Zoe"}, names(token, "name", asc))
		assert.Equal(t, []string{"Zoe", "10", "2", "Hana", "The Great", "Anna"}, names(token, "name", desc))
		// all have the same number of tags, so the name decides
		assert.Equal(t, []string{"Anna", "The Great", "Hana", "2", "10", "Zoe"}, names(token, "tag_count", asc))

		// it isn't searched, and isn't matched by Auto Tag
		assert.Empty(t, names("Number", "name", asc))
		found, err := qb.QueryForAutoTag(ctx, []string{"nu"})
		require.NoError(t, err)
		for _, p := range found {
			assert.NotContains(t, p.Name, token)
		}

		// an empty one is removed
		partial := models.NewPerformerPartial()
		partial.SortName = models.NewOptionalString("")
		got, err := qb.UpdatePartial(ctx, ids["The Great "+token], partial)
		require.NoError(t, err)
		assert.Empty(t, got.SortName)
		assert.Equal(t, []string{"Anna", "Hana", "2", "10", "The Great", "Zoe"}, names(token, "name", asc))
	})
}
