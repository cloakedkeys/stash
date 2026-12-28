package api

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/stashapp/stash/pkg/models"
)

func (r *mutationResolver) SceneStashIDSeen(ctx context.Context, input SceneStashIDSeenInput) (*models.Scene, error) {
	id, err := strconv.Atoi(input.SceneID)
	if err != nil {
		return nil, fmt.Errorf("converting id: %w", err)
	}

	if err := r.withTxn(ctx, func(ctx context.Context) error {
		found, err := r.repository.Scene.MarkStashIDSeen(ctx, id, input.Endpoint, input.StashID, input.UpdatedAt)
		if err != nil {
			return err
		}
		if !found {
			return errors.New("the scene isn't matched with this entry anymore")
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return r.getScene(ctx, id)
}
