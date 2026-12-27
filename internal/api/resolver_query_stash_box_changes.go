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
	// before any is read
	if len(sliceutil.AppendUniques(nil, input.SceneIds)) > maxStashBoxSceneChanges {
		return nil, fmt.Errorf("only %d scenes can be checked at once: use stashBoxSceneChangesJob for more", maxStashBoxSceneChanges)
	}
	check, err := r.newStashBoxSceneCheck(ctx, input)
	if err != nil {
		return nil, err
	}
	if len(check.matches) > maxStashBoxSceneChanges {
		return nil, fmt.Errorf("only %d scenes can be checked at once: use stashBoxSceneChangesJob for more", maxStashBoxSceneChanges)
	}

	ret := []*StashBoxSceneChangeResult{}
	for _, m := range check.matches {
		result, err := check.run(ctx, m)
		if err != nil {
			return nil, err
		}
		ret = append(ret, result)
	}
	return ret, nil
}

type stashBoxSceneMatch struct {
	sceneID int
	models.StashID
}

type stashBoxSceneCheck struct {
	client  *stashbox.Client
	matches []stashBoxSceneMatch
}

// newStashBoxSceneCheck finds the matches of the scenes with the stash-box.
func (r *Resolver) newStashBoxSceneCheck(ctx context.Context, input StashBoxSceneChangeInput) (*stashBoxSceneCheck, error) {
	sceneIDs, err := stringslice.StringSliceToIntSlice(input.SceneIds)
	if err != nil {
		return nil, fmt.Errorf("converting scene ids: %w", err)
	}

	box, err := resolveStashBox(nil, &input.StashBoxEndpoint)
	if err != nil {
		return nil, err
	}

	ret := &stashBoxSceneCheck{client: r.newStashBoxClient(*box)}
	err = r.withReadTxn(ctx, func(ctx context.Context) error {
		qb := r.repository.Scene
		// leaves out scenes that were deleted meanwhile, as before
		found, err := qb.FindByIDs(ctx, sliceutil.AppendUniques(nil, sceneIDs))
		if err != nil {
			return err
		}
		ids := make([]int, len(found))
		for i, s := range found {
			ids[i] = s.ID
		}
		// and those that this user can't see
		scenes, err := qb.FindMany(ctx, ids)
		if err != nil {
			return err
		}
		for _, s := range scenes {
			stashIDs, err := qb.GetStashIDs(ctx, s.ID)
			if err != nil {
				return err
			}
			for _, id := range stashIDs {
				if id.Endpoint == box.Endpoint {
					ret.matches = append(ret.matches, stashBoxSceneMatch{s.ID, id})
				}
			}
		}
		return nil
	})
	return ret, err
}

// run checks one match. It only returns an error if it was cancelled.
func (c *stashBoxSceneCheck) run(ctx context.Context, m stashBoxSceneMatch) (*StashBoxSceneChangeResult, error) {
	info, err := c.client.FindSceneUpdateInfo(ctx, m.StashID.StashID)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return stashBoxSceneChange(m.sceneID, m.StashID, info, err), nil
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
