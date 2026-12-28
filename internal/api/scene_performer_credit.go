package api

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
)

var errPerformerCreditsWithIDs = errors.New("performer_credits and performer_ids can't both be given")

// performerCredits converts performer_credits. It returns nil when they weren't
// given, and an empty list when they were given empty, which removes every
// performer.
func (t changesetTranslator) performerCredits(input []models.ScenePerformerCreditInput, performerIDs []string) ([]models.ScenePerformerCredit, error) {
	if !t.hasField("performer_credits") && input == nil {
		return nil, nil
	}
	if t.hasField("performer_ids") || performerIDs != nil {
		return nil, errPerformerCreditsWithIDs
	}

	ret := make([]models.ScenePerformerCredit, len(input))
	for i, c := range input {
		performerID, err := strconv.Atoi(c.PerformerID)
		if err != nil {
			return nil, fmt.Errorf("converting performer id %q: %w", c.PerformerID, err)
		}
		tagIDs, err := stringslice.StringSliceToIntSlice(c.TagIds)
		if err != nil {
			return nil, fmt.Errorf("converting tag ids of performer %d: %w", performerID, err)
		}
		ret[i] = models.ScenePerformerCredit{
			PerformerID: performerID,
			CreditedAs:  c.CreditedAs,
			Role:        c.Role,
			Main:        c.Main,
			TagIDs:      tagIDs,
		}
	}

	return models.NormalizeScenePerformerCredits(ret)
}

func (r *Resolver) ScenePerformerCredit() ScenePerformerCreditResolver {
	return &scenePerformerCreditResolver{r}
}

type scenePerformerCreditResolver struct{ *Resolver }

func (r *scenePerformerCreditResolver) Performer(ctx context.Context, obj *models.ScenePerformerCredit) (*models.Performer, error) {
	return loaders.From(ctx).PerformerByID.Load(obj.PerformerID)
}

func (r *scenePerformerCreditResolver) Tags(ctx context.Context, obj *models.ScenePerformerCredit) ([]*models.Tag, error) {
	ret, errs := loaders.From(ctx).TagByID.LoadAll(obj.TagIDs)
	return withoutNil(ret), firstError(errs)
}

func (r *sceneResolver) PerformerCredits(ctx context.Context, obj *models.Scene) ([]*models.ScenePerformerCredit, error) {
	credits, err := loaders.From(ctx).ScenePerformerCredits.Load(obj.ID)
	if err != nil {
		return nil, err
	}

	ret := make([]*models.ScenePerformerCredit, len(credits))
	for i := range credits {
		ret[i] = &credits[i]
	}
	return ret, nil
}

func (r *queryResolver) ScenePerformerRoles(ctx context.Context) (ret []string, err error) {
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		ret, err = r.repository.Scene.GetPerformerRoles(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	return ret, nil
}
