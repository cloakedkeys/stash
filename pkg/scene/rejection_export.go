package scene

import (
	"context"
	"fmt"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/jsonschema"
)

// RejectionExportReader reads what a scene was found not to be.
type RejectionExportReader interface {
	models.SceneDuplicateRejectionReader
	models.SceneStashBoxRejectionReader
	FindMany(ctx context.Context, ids []int) ([]*models.Scene, error)
}

// GetRejectedStashIDsJSON returns the stash-box scenes that the scene isn't.
func GetRejectedStashIDsJSON(ctx context.Context, reader models.SceneStashBoxRejectionReader, s *models.Scene) ([]jsonschema.RejectedStashID, error) {
	rejected, err := reader.GetManyStashBoxRejections(ctx, []int{s.ID})
	if err != nil {
		return nil, err
	}

	var ret []jsonschema.RejectedStashID
	for _, r := range rejected[0] {
		ret = append(ret, jsonschema.RejectedStashID{Endpoint: r.Endpoint, StashID: r.StashID})
	}
	return ret, nil
}

// GetNotDuplicateOfJSON returns the scenes that the scene isn't a duplicate
// of, by their primary files. Scenes without a file can't be found again, so
// they are left out.
func GetNotDuplicateOfJSON(ctx context.Context, reader RejectionExportReader, s *models.Scene) ([]jsonschema.SceneFileRef, error) {
	others, err := reader.GetManyNotDuplicateOf(ctx, []int{s.ID})
	if err != nil {
		return nil, err
	}
	if len(others[0]) == 0 {
		return nil, nil
	}

	scenes, err := reader.FindMany(ctx, others[0])
	if err != nil {
		return nil, fmt.Errorf("getting scenes that aren't duplicates: %w", err)
	}

	var ret []jsonschema.SceneFileRef
	for _, o := range scenes {
		if o == nil || o.Path == "" {
			continue
		}
		ret = append(ret, jsonschema.SceneFileRef{
			Path:      o.Path,
			StartTime: o.StartTime,
			EndTime:   o.EndTime,
		})
	}
	return ret, nil
}
