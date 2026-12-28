package scene

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/stashapp/stash/pkg/models"
)

var errHiddenScenes = errors.New("the file is also used by scenes that this account can't see")

// ReleasePrimaryFile prepares the scenes which have a file as their primary
// file for deleting it. The next file of a scene becomes its primary file. If
// there's no other one, the scene is left without a file, and without a title
// it gets the name of the file, so that it can still be told what it was.
//
// The file must be deleted in the same transaction. Returns the scenes as they
// were before.
func (s *Service) ReleasePrimaryFile(ctx context.Context, fileID models.FileID) ([]*models.Scene, error) {
	if err := s.lockFile(ctx, fileID); err != nil {
		return nil, err
	}

	scenes, err := s.Repository.FindByPrimaryFileID(allScenes(ctx), fileID)
	if err != nil {
		return nil, fmt.Errorf("finding scenes of file %d: %w", fileID, err)
	}

	// also the ones that have it as another file, as they lose it as well
	all, err := s.Repository.FindByFileID(allScenes(ctx), fileID)
	if err != nil {
		return nil, fmt.Errorf("finding scenes of file %d: %w", fileID, err)
	}
	visible, err := s.Repository.FindByFileID(ctx, fileID)
	if err != nil {
		return nil, fmt.Errorf("finding scenes of file %d: %w", fileID, err)
	}
	if len(visible) != len(all) {
		return nil, errHiddenScenes
	}

	for _, scene := range scenes {
		if err := s.releasePrimaryFile(ctx, scene, fileID); err != nil {
			return nil, fmt.Errorf("updating scene %d: %w", scene.ID, err)
		}
	}

	return scenes, nil
}

func (s *Service) releasePrimaryFile(ctx context.Context, scene *models.Scene, fileID models.FileID) error {
	if err := scene.LoadFiles(ctx, s.Repository); err != nil {
		return err
	}

	// this also sets the time of the update
	partial := models.NewScenePartial()

	var next *models.VideoFile
	for _, f := range scene.Files.List() {
		if f.ID != fileID {
			next = f
			break
		}
	}

	switch {
	case next != nil:
		partial.PrimaryFileID = &next.ID
	case scene.Title == "":
		name := filepath.Base(scene.Path)
		partial.Title = models.NewOptionalString(strings.TrimSuffix(name, filepath.Ext(name)))
	}

	_, err := s.Repository.UpdatePartial(ctx, scene.ID, partial)
	return err
}
