package api

import (
	"context"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
)

func (r *tagResolver) AppliesTo(ctx context.Context, obj *models.Tag) ([]models.TagObjectType, error) {
	if !obj.AppliesTo.Loaded() {
		if err := r.withReadTxn(ctx, func(ctx context.Context) error {
			return obj.LoadAppliesTo(ctx, r.repository.Tag)
		}); err != nil {
			return nil, err
		}
	}
	return obj.AppliesTo.List(), nil
}

func (t changesetTranslator) optionalTagColor(value *string, field string) (models.OptionalString, error) {
	ret := t.optionalString(value, field)
	color, err := models.NormalizeTagColor(ret.Value)
	ret.Value = color
	return ret, err
}

func (t changesetTranslator) updateTagObjectTypes(value []models.TagObjectType, field string) *models.UpdateValues[models.TagObjectType] {
	if !t.hasField(field) {
		return nil
	}
	return &models.UpdateValues[models.TagObjectType]{
		Values: sliceutil.AppendUniques(nil, value),
		Mode:   models.RelationshipUpdateModeSet,
	}
}
