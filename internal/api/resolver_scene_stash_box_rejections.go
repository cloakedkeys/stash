package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/99designs/gqlgen/graphql"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/stashbox"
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

// findStashBoxRejection returns the scene's rejection of the stash-box scene,
// or nil.
func (r *mutationResolver) findStashBoxRejection(ctx context.Context, sceneID int, endpoint, stashID string) (*models.StashBoxRejection, error) {
	rejected, err := r.repository.Scene.GetManyStashBoxRejections(ctx, []int{sceneID})
	if err != nil {
		return nil, err
	}
	for i, v := range rejected[0] {
		if v.Endpoint == endpoint && v.StashID == stashID {
			return &rejected[0][i], nil
		}
	}
	return nil, nil
}

// stashBoxReporter is the part of the stash-box client that reports wrong
// matches.
type stashBoxReporter interface {
	ReportWrongMatch(ctx context.Context, scene *models.Scene, stashID string) stashbox.WrongMatchReport
	WithdrawReport(ctx context.Context, stashID string, reported []models.ReportedFingerprint) error
}

// stashBoxReporterFor returns the client for a configured stash-box. Its
// requests go through the endpoint's request limiter.
var stashBoxReporterFor = func(endpoint string) (stashBoxReporter, error) {
	box, err := resolveStashBox(nil, &endpoint)
	if err != nil {
		return nil, fmt.Errorf("%s isn't set up as a stash-box", endpoint)
	}
	return stashbox.NewClient(*box), nil
}

func (r *mutationResolver) SceneStashBoxMatchReject(ctx context.Context, input SceneStashBoxRejectInput) (*SceneStashBoxRejectResult, error) {
	var ret SceneStashBoxRejectResult
	var scene *models.Scene
	report := input.Report != nil && *input.Report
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

		if report {
			if scene, err = qb.Find(ctx, sceneID); err != nil {
				return err
			}
			if err := scene.LoadFiles(ctx, qb); err != nil {
				return err
			}
		}

		ret.Rejection, err = r.findStashBoxRejection(ctx, sceneID, input.StashBoxEndpoint, input.StashID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !report {
		return &ret, nil
	}

	// the rejection is kept whatever happens here; the note says what did
	var result stashbox.WrongMatchReport
	reporter, err := stashBoxReporterFor(input.StashBoxEndpoint)
	if err != nil {
		result.Note = err.Error() + ", so nothing was reported."
	} else {
		result = reporter.ReportWrongMatch(ctx, scene, input.StashID)
	}
	ret.ReportedCount = len(result.Reported)
	if result.Note != "" {
		ret.ReportNote = &result.Note
	}
	if len(result.Reported) == 0 {
		return &ret, nil
	}

	if err := r.withTxn(ctx, func(ctx context.Context) error {
		reported := append([]models.ReportedFingerprint{}, ret.Rejection.ReportedFingerprints...)
		for _, fp := range result.Reported {
			if !slices.Contains(reported, fp) {
				reported = append(reported, fp)
			}
		}
		stored, err := r.repository.Scene.SetStashBoxMatchReport(ctx, scene.ID, input.StashBoxEndpoint, input.StashID, reported)
		if err != nil {
			return err
		}
		if !stored {
			// restored meanwhile: the votes went out, but nothing here knows them
			note := "The match was restored meanwhile, so the votes sent weren't recorded and can't be taken back from here."
			if ret.ReportNote != nil {
				note = *ret.ReportNote + " " + note
			}
			ret.ReportNote = &note
		}
		rejection, err := r.findStashBoxRejection(ctx, scene.ID, input.StashBoxEndpoint, input.StashID)
		if rejection != nil {
			ret.Rejection = rejection
		}
		return err
	}); err != nil {
		return nil, fmt.Errorf("the match was reported, but storing what was sent failed: %w", err)
	}
	return &ret, nil
}

func (r *mutationResolver) SceneStashBoxMatchRestore(ctx context.Context, input SceneStashBoxRestoreInput) (bool, error) {
	var reported []models.ReportedFingerprint
	var sceneID int
	if err := r.withStashBoxMatch(ctx, input.SceneID, input.StashBoxEndpoint, input.StashID, func(ctx context.Context, id int) error {
		sceneID = id
		rejection, err := r.findStashBoxRejection(ctx, id, input.StashBoxEndpoint, input.StashID)
		if rejection != nil {
			reported = rejection.ReportedFingerprints
		}
		return err
	}); err != nil {
		return false, err
	}

	// taken back first, while the votes are still known
	var withdrawErr error
	if len(reported) > 0 && (input.WithdrawReport == nil || *input.WithdrawReport) {
		reporter, err := stashBoxReporterFor(input.StashBoxEndpoint)
		if err == nil {
			err = reporter.WithdrawReport(ctx, input.StashID, reported)
		}
		withdrawErr = err
	}

	var ret bool
	if err := r.withTxn(ctx, func(ctx context.Context) error {
		var err error
		ret, err = r.repository.Scene.RestoreStashBoxMatch(ctx, sceneID, input.StashBoxEndpoint, input.StashID)
		return err
	}); err != nil {
		return false, err
	}

	// the match is restored anyway, and the user is told
	if withdrawErr != nil {
		graphql.AddError(ctx, fmt.Errorf("the match was restored, but the report couldn't be taken back: %w", withdrawErr))
	}
	return ret, nil
}
