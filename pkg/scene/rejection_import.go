package scene

import (
	"context"
	"fmt"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/jsonschema"
)

type NotDuplicateImporterReaderWriter interface {
	FindByPrimaryFileID(ctx context.Context, fileID models.FileID) ([]*models.Scene, error)
	RejectDuplicates(ctx context.Context, pairs []models.ScenePair) (int, error)
}

// NotDuplicateImporter stores which imported scenes aren't duplicates. It runs
// once every scene is in, because a scene can name one imported after it.
type NotDuplicateImporter struct {
	ReaderWriter NotDuplicateImporterReaderWriter
	FileFinder   models.FileFinder
}

// Import stores that the scene isn't a duplicate of the scenes it names. It
// returns those it couldn't find.
func (i *NotDuplicateImporter) Import(ctx context.Context, sceneID int, refs []jsonschema.SceneFileRef) ([]jsonschema.SceneFileRef, error) {
	var missing []jsonschema.SceneFileRef
	seen := map[models.ScenePair]bool{}
	var pairs []models.ScenePair

	for _, ref := range refs {
		others, err := i.find(ctx, ref)
		if err != nil {
			return nil, err
		}

		found := false
		for _, id := range others {
			if id == sceneID {
				continue
			}
			found = true
			p := models.NewScenePair(sceneID, id)
			if !seen[p] {
				seen[p] = true
				pairs = append(pairs, p)
			}
		}
		if !found {
			missing = append(missing, ref)
		}
	}

	if _, err := i.ReaderWriter.RejectDuplicates(ctx, pairs); err != nil {
		return nil, err
	}
	return missing, nil
}

// find returns the scenes with this primary file that use the same part of it.
func (i *NotDuplicateImporter) find(ctx context.Context, ref jsonschema.SceneFileRef) ([]int, error) {
	if ref.Path == "" {
		return nil, nil
	}

	f, err := i.FileFinder.FindByPath(ctx, ref.Path, true)
	if err != nil {
		return nil, fmt.Errorf("finding file %q: %w", ref.Path, err)
	}
	if f == nil {
		return nil, nil
	}

	scenes, err := i.ReaderWriter.FindByPrimaryFileID(ctx, f.Base().ID)
	if err != nil {
		return nil, err
	}

	var ret []int
	for _, s := range scenes {
		if sameSeconds(s.StartTime, ref.StartTime) && sameSeconds(s.EndTime, ref.EndTime) {
			ret = append(ret, s.ID)
		}
	}
	return ret, nil
}
