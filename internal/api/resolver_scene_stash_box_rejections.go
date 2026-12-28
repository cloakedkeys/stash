package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
)

func (r *sceneResolver) RejectedStashBoxMatches(ctx context.Context, obj *models.Scene) ([]*models.StashBoxRejection, error) {
	rejected, err := loaders.From(ctx).SceneStashBoxRejections.Load(obj.ID)
	if err != nil {
		return nil, err
	}
	ret := make([]*models.StashBoxRejection, len(rejected))
	for i := range rejected {
		ret[i] = &rejected[i]
	}
	return ret, nil
}

// withStashBoxMatch calls fn if the scene exists and the match is complete.
func (r *mutationResolver) withStashBoxMatch(ctx context.Context, id, endpoint, stashID string, fn func(ctx context.Context, sceneID int) error) error {
	sceneID, err := strconv.Atoi(id)
	if err != nil {
		return fmt.Errorf("converting scene id: %w", err)
	}
	if endpoint == "" || stashID == "" {
		return errors.New("stash-box endpoint and stash ID are needed")
	}

	return r.withTxn(ctx, func(ctx context.Context) error {
		s, err := r.repository.Scene.Find(ctx, sceneID)
		if err != nil {
			return err
		}
		if s == nil {
			return fmt.Errorf("scene with id %d not found", sceneID)
		}
		return fn(ctx, sceneID)
	})
}

func (r *mutationResolver) SceneStashBoxMatchReject(ctx context.Context, input SceneStashBoxRejectInput) (*SceneStashBoxRejectResult, error) {
	var ret SceneStashBoxRejectResult
	err := r.withStashBoxMatch(ctx, input.SceneID, input.StashBoxEndpoint, input.StashID, func(ctx context.Context, sceneID int) error {
		qb := r.repository.Scene

		stashIDs, err := qb.GetStashIDs(ctx, sceneID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(stashIDs, func(s models.StashID) bool {
			return s.Endpoint == input.StashBoxEndpoint && s.StashID == input.StashID
		}) {
			return errors.New("the scene has this stash ID: remove it from the scene first")
		}

		if err := qb.RejectStashBoxMatch(ctx, sceneID, input.StashBoxEndpoint, input.StashID); err != nil {
			return err
		}

		rejected, err := qb.GetManyStashBoxRejections(ctx, []int{sceneID})
		if err != nil {
			return err
		}
		for i, v := range rejected[0] {
			if v.Endpoint == input.StashBoxEndpoint && v.StashID == input.StashID {
				ret.Rejection = &rejected[0][i]
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &ret, nil
}

func (r *mutationResolver) SceneStashBoxMatchRestore(ctx context.Context, input SceneStashBoxRestoreInput) (ret bool, err error) {
	err = r.withStashBoxMatch(ctx, input.SceneID, input.StashBoxEndpoint, input.StashID, func(ctx context.Context, sceneID int) error {
		ret, err = r.repository.Scene.RestoreStashBoxMatch(ctx, sceneID, input.StashBoxEndpoint, input.StashID)
		return err
	})
	return ret, err
}
