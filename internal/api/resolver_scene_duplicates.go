package api

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
)

func (r *sceneResolver) NotDuplicateOf(ctx context.Context, obj *models.Scene) ([]*models.Scene, error) {
	ids, err := loaders.From(ctx).SceneNotDuplicateOf.Load(obj.ID)
	if err != nil {
		return nil, err
	}

	found, errs := loaders.From(ctx).SceneByID.LoadAll(ids)
	ret := make([]*models.Scene, 0, len(found))
	for i, s := range found {
		if errs != nil && errs[i] != nil {
			return nil, errs[i]
		}
		// not one that this user can't see
		if s != nil {
			ret = append(ret, s)
		}
	}
	return ret, nil
}

func (r *mutationResolver) SceneDuplicatesReject(ctx context.Context, input SceneDuplicatePairsInput) (int, error) {
	return r.changeDuplicatePairs(ctx, input, r.repository.Scene.RejectDuplicates)
}

func (r *mutationResolver) SceneDuplicatesRestore(ctx context.Context, input SceneDuplicatePairsInput) (int, error) {
	return r.changeDuplicatePairs(ctx, input, r.repository.Scene.RestoreDuplicates)
}

func (r *mutationResolver) changeDuplicatePairs(ctx context.Context, input SceneDuplicatePairsInput, change func(context.Context, []models.ScenePair) (int, error)) (ret int, err error) {
	sceneIDs, err := stringslice.StringSliceToIntSlice(input.SceneIds)
	if err != nil {
		return 0, fmt.Errorf("converting scene ids: %w", err)
	}
	otherIDs, err := stringslice.StringSliceToIntSlice(input.OtherSceneIds)
	if err != nil {
		return 0, fmt.Errorf("converting other scene ids: %w", err)
	}
	pairs, err := scene.DuplicatePairs(sceneIDs, otherIDs)
	if err != nil {
		return 0, err
	}

	err = r.withTxn(ctx, func(ctx context.Context) error {
		// all of them must exist, and this user must be able to see them
		ids := slices.Concat(sceneIDs, otherIDs)
		found, err := r.repository.Scene.FindMany(ctx, ids)
		if err != nil {
			return fmt.Errorf("finding scenes: %w", err)
		}
		if len(found) != len(ids) {
			return errors.New("not all of the scenes were found")
		}
		ret, err = change(ctx, pairs)
		return err
	})
	loaders.InvalidateNotDuplicateOf(ctx)
	return ret, err
}
