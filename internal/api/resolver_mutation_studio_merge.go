package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/plugin/hook"
	"github.com/stashapp/stash/pkg/sliceutil"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
	"github.com/stashapp/stash/pkg/studio"
)

func (r *mutationResolver) StudioMerge(ctx context.Context, input StudioMergeInput) (*models.Studio, error) {
	srcIDs, err := stringslice.StringSliceToIntSlice(input.Source)
	if err != nil {
		return nil, fmt.Errorf("converting source ids: %w", err)
	}
	srcIDs = sliceutil.AppendUniques(nil, srcIDs)

	destID, err := strconv.Atoi(input.Destination)
	if err != nil {
		return nil, fmt.Errorf("converting destination id: %w", err)
	}

	if slices.Contains(srcIDs, destID) {
		return nil, errors.New("destination studio cannot be in source list")
	}

	if err := r.withTxn(ctx, func(ctx context.Context) error {
		return studio.Merge(ctx, srcIDs, destID, r.repository.Studio)
	}); err != nil {
		return nil, err
	}

	for _, id := range srcIDs {
		r.hookExecutor.ExecutePostHooks(ctx, id, hook.StudioDestroyPost, input, nil)
	}
	r.hookExecutor.ExecutePostHooks(ctx, destID, hook.StudioUpdatePost, input, nil)
	return r.getStudio(ctx, destID)
}
