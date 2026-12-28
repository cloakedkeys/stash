package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
)

func (r *mutationResolver) SceneSetWatchLater(ctx context.Context, ids []string, value bool) (bool, error) {
	sceneIDs, err := stringslice.StringSliceToIntSlice(ids)
	if err != nil {
		return false, fmt.Errorf("converting ids: %w", err)
	}
	sceneIDs = sliceutil.AppendUniques(nil, sceneIDs)

	if _, ok := models.UserIDFromContext(ctx); !ok {
		return false, errors.New("a watch later list needs a user")
	}

	if err := r.withTxn(ctx, func(ctx context.Context) error {
		// all of them must exist, and this user must be able to see them
		found, err := r.repository.Scene.FindMany(ctx, sceneIDs)
		if err != nil {
			return fmt.Errorf("finding scenes: %w", err)
		}
		if len(found) != len(sceneIDs) {
			return errors.New("not all of the scenes were found")
		}
		return r.repository.Scene.SetWatchLater(ctx, sceneIDs, value)
	}); err != nil {
		return false, err
	}
	return true, nil
}
