//go:build integration

package database_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/jsonschema"
	"github.com/stashapp/stash/pkg/tag"
)

func TestTagAppearance(t *testing.T) {
	const token = "tagappearancetoken"
	types := func(v ...models.TagObjectType) []models.TagObjectType { return v }

	runWithRollbackTxn(t, "tags", func(t *testing.T, ctx context.Context) {
		qb := db.Tag()
		create := func(name, color string, hide bool, appliesTo ...models.TagObjectType) *models.Tag {
			o := models.NewTag()
			o.Name = token + " " + name
			o.Color = color
			o.HideFromPickers = hide
			o.AppliesTo = models.NewRelatedValues(appliesTo)
			require.NoError(t, qb.Create(ctx, &models.CreateTagInput{Tag: &o}))
			return &o
		}
		plain := create("plain", "", false)
		scenes := create("scenes", "#a1b2c3", false, models.TagObjectTypeScene, models.TagObjectTypeImage)
		hidden := create("hidden", "", true)

		find := func(filter models.TagFilterType) []string {
			q, perPage, sort := token, models.PerPageAll, "name"
			tags, _, err := qb.Query(ctx, &filter, &models.FindFilterType{Q: &q, PerPage: &perPage, Sort: &sort})
			require.NoError(t, err)
			ret := []string{}
			for _, o := range tags {
				ret = append(ret, o.Name[len(token)+1:])
			}
			return ret
		}
		yes, no, scene, studio := true, false, models.TagObjectTypeScene, models.TagObjectTypeStudio
		assert.Equal(t, []string{"hidden", "plain", "scenes"}, find(models.TagFilterType{}))
		assert.Equal(t, []string{"hidden"}, find(models.TagFilterType{HideFromPickers: &yes}))
		assert.Equal(t, []string{"plain", "scenes"}, find(models.TagFilterType{HideFromPickers: &no, AppliesTo: &scene}))
		assert.Equal(t, []string{"plain"}, find(models.TagFilterType{HideFromPickers: &no, AppliesTo: &studio}))
		assert.Equal(t, []string{"scenes"}, find(models.TagFilterType{Color: &models.StringCriterionInput{Value: "#a1b2c3", Modifier: models.CriterionModifierEquals}}))
		assert.Equal(t, []string{"hidden", "plain"}, find(models.TagFilterType{Color: &models.StringCriterionInput{Modifier: models.CriterionModifierIsNull}}))

		got, err := qb.Find(ctx, scenes.ID)
		require.NoError(t, err)
		assert.Equal(t, "#a1b2c3", got.Color)
		require.NoError(t, got.LoadAppliesTo(ctx, qb))
		assert.ElementsMatch(t, types(models.TagObjectTypeScene, models.TagObjectTypeImage), got.AppliesTo.List())

		// other changes leave them alone
		partial := models.NewTagPartial()
		partial.Description = models.NewOptionalString("x")
		_, err = qb.UpdatePartial(ctx, scenes.ID, partial)
		require.NoError(t, err)
		assert.Equal(t, []string{"plain"}, find(models.TagFilterType{HideFromPickers: &no, AppliesTo: &studio}))

		// exported and imported
		json, err := tag.ToJSON(ctx, qb, got)
		require.NoError(t, err)
		assert.Equal(t, "#a1b2c3", json.Color)
		json.Name = token + " imported"
		importer := tag.Importer{ReaderWriter: qb, Input: *json}
		require.NoError(t, importer.PreImport(ctx))
		id, err := importer.Create(ctx)
		require.NoError(t, err)
		imported, err := qb.Find(ctx, *id)
		require.NoError(t, err)
		require.NoError(t, imported.LoadAppliesTo(ctx, qb))
		assert.Equal(t, "#a1b2c3", imported.Color)
		assert.ElementsMatch(t, got.AppliesTo.List(), imported.AppliesTo.List())
		require.NoError(t, qb.Destroy(ctx, *id))

		// removed, by an empty value as well
		partial = models.NewTagPartial()
		partial.Color = models.NewOptionalString("")
		partial.HideFromPickers = models.NewOptionalBool(true)
		partial.AppliesTo = &models.UpdateValues[models.TagObjectType]{Mode: models.RelationshipUpdateModeSet}
		got, err = qb.UpdatePartial(ctx, scenes.ID, partial)
		require.NoError(t, err)
		assert.Empty(t, got.Color)
		assert.Equal(t, []string{"hidden", "plain", "scenes"}, find(models.TagFilterType{AppliesTo: &studio}))
		assert.Equal(t, []string{"hidden", "plain", "scenes"}, find(models.TagFilterType{Color: &models.StringCriterionInput{Modifier: models.CriterionModifierIsNull}}))

		// merging: the kept tag's own settings stay, and it takes the first color
		red, blue := create("red", "#ff0000", true, models.TagObjectTypeStudio), create("blue", "#0000ff", false)
		require.NoError(t, qb.Merge(ctx, []int{hidden.ID, red.ID, blue.ID}, plain.ID))
		got, err = qb.Find(ctx, plain.ID)
		require.NoError(t, err)
		require.NoError(t, got.LoadAppliesTo(ctx, qb))
		assert.Equal(t, "#ff0000", got.Color)
		assert.False(t, got.HideFromPickers)
		assert.Empty(t, got.AppliesTo.List())
		green := create("green", "#00ff00", false)
		require.NoError(t, qb.Merge(ctx, []int{green.ID}, plain.ID))
		got, err = qb.Find(ctx, plain.ID)
		require.NoError(t, err)
		assert.Equal(t, "#ff0000", got.Color)
	})

	err := preImportTag(jsonschema.Tag{Name: "x", Color: "red"})
	require.Error(t, err)
	err = preImportTag(jsonschema.Tag{Name: "x", AppliesTo: types("CAR")})
	require.Error(t, err)
}

func preImportTag(input jsonschema.Tag) error {
	importer := tag.Importer{Input: input}
	return importer.PreImport(context.Background())
}
