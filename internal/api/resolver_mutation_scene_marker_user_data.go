package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/plugin/hook"
)

// SceneMarkerUserDataUpdate sets the current user's rating of a marker. Like
// the scene's, it needs no permission to edit the library and doesn't change
// when the marker was last updated.
func (r *mutationResolver) SceneMarkerUserDataUpdate(ctx context.Context, input SceneMarkerUserRatingInput) (*models.SceneMarker, error) {
	id, err := strconv.Atoi(input.ID)
	if err != nil {
		return nil, fmt.Errorf("converting id: %w", err)
	}

	translator := changesetTranslator{inputMap: getUpdateInputMap(ctx)}
	partial := models.SceneMarkerPartial{Rating: translator.optionalInt(input.Rating100, "rating100")}

	if err := r.withTxn(ctx, func(ctx context.Context) error {
		if err := userDataObjectExists(ctx, r.repository.SceneMarker.Find, "scene marker", id); err != nil {
			return err
		}

		_, err := r.repository.SceneMarker.UpdatePartial(ctx, id, partial)
		return err
	}); err != nil {
		return nil, err
	}

	r.hookExecutor.ExecutePostHooks(ctx, id, hook.SceneMarkerUpdatePost, input, translator.getFields())
	return r.getSceneMarker(ctx, id)
}

// sceneMarkerO runs one of the current user's O-count changes on a marker. A
// marker's count is its own: the scene's count and history don't change.
func (r *mutationResolver) sceneMarkerO(ctx context.Context, id string, change func(models.SceneMarkerReaderWriter, context.Context, int) (int, error)) (ret int, err error) {
	markerID, err := strconv.Atoi(id)
	if err != nil {
		return 0, fmt.Errorf("converting id: %w", err)
	}

	if err := r.withTxn(ctx, func(ctx context.Context) error {
		qb := r.repository.SceneMarker

		if err := userDataObjectExists(ctx, qb.Find, "scene marker", markerID); err != nil {
			return err
		}

		ret, err = change(qb, ctx, markerID)
		return err
	}); err != nil {
		return 0, err
	}

	return ret, nil
}

func (r *mutationResolver) SceneMarkerIncrementO(ctx context.Context, id string) (int, error) {
	return r.sceneMarkerO(ctx, id, models.SceneMarkerReaderWriter.IncrementOCounter)
}

func (r *mutationResolver) SceneMarkerDecrementO(ctx context.Context, id string) (int, error) {
	return r.sceneMarkerO(ctx, id, models.SceneMarkerReaderWriter.DecrementOCounter)
}

func (r *mutationResolver) SceneMarkerResetO(ctx context.Context, id string) (int, error) {
	return r.sceneMarkerO(ctx, id, models.SceneMarkerReaderWriter.ResetOCounter)
}
