package api

import (
	"context"
	"fmt"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
	"github.com/stashapp/stash/pkg/stashbox"
)

// each scene is one request to the stash-box, which only allows so many
const maxStashBoxSceneChanges = 40

func (r *queryResolver) StashBoxSceneChanges(ctx context.Context, input StashBoxSceneChangeInput) ([]*StashBoxSceneChangeResult, error) {
	sceneIDs, err := stringslice.StringSliceToIntSlice(input.SceneIds)
	if err != nil {
		return nil, fmt.Errorf("converting scene ids: %w", err)
	}
	sceneIDs = sliceutil.AppendUniques(nil, sceneIDs)
	if len(sceneIDs) > maxStashBoxSceneChanges {
		return nil, fmt.Errorf("only %d scenes can be checked at once", maxStashBoxSceneChanges)
	}

	box, err := resolveStashBox(nil, &input.StashBoxEndpoint)
	if err != nil {
		return nil, err
	}

	matches := make(map[int][]models.StashID)
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		for _, id := range sceneIDs {
			if matches[id], err = r.repository.Scene.GetStashIDs(ctx, id); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	client := r.newStashBoxClient(*box)
	ret := []*StashBoxSceneChangeResult{}
	for _, id := range sceneIDs {
		for _, match := range matches[id] {
			if match.Endpoint != box.Endpoint {
				continue
			}
			info, err := client.FindSceneUpdateInfo(ctx, match.StashID)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			ret = append(ret, stashBoxSceneChange(id, match, info, err))
		}
	}
	return ret, nil
}

func stashBoxSceneChange(sceneID int, match models.StashID, info *stashbox.SceneUpdateInfo, err error) *StashBoxSceneChangeResult {
	ret := &StashBoxSceneChangeResult{
		SceneID:   fmt.Sprint(sceneID),
		StashID:   match.StashID,
		MatchedAt: match.UpdatedAt,
		Change:    StashBoxSceneChangeUnchanged,
	}

	switch {
	case err != nil:
		message := err.Error()
		ret.Change, ret.Error = StashBoxSceneChangeError, &message
		return ret
	case info == nil:
		ret.Change = StashBoxSceneChangeNotFound
		return ret
	case info.Deleted:
		ret.Change = StashBoxSceneChangeDeleted
	// the time of the match is stored in seconds
	case info.Updated.Unix() > match.UpdatedAt.Unix():
		ret.Change = StashBoxSceneChangeChanged
	}
	ret.RemoteUpdatedAt = &info.Updated
	return ret
}
