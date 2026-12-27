package image

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
)

type MergeOptions struct {
	// IncludeOCounter adds every user's O-count of the sources
	IncludeOCounter bool
	// DeleteSourceFiles deletes the files of the sources, instead of moving
	// them to the destination
	DeleteSourceFiles bool
}

// Merge merges the sources into the destination, and destroys them. The
// destination gets their files, galleries, and every user's rating, favorite
// and O-count, and custom fields that it doesn't have. Other details are up to
// the caller. It returns the sources, and the galleries that lost or got an
// image.
//
// Files are only deleted once the caller commits the file deleter. The caller
// then calls MergeFinished, once the destination is as it will stay.
func (s *Service) Merge(ctx context.Context, sourceIDs []int, destinationID int, fileDeleter *FileDeleter, galleries models.GalleryGetter, options MergeOptions) ([]*models.Image, []int, error) {
	sourceIDs = sliceutil.AppendUniques(nil, sourceIDs)
	if len(sourceIDs) == 0 {
		return nil, nil, errors.New("no images to merge")
	}
	if slices.Contains(sourceIDs, destinationID) {
		return nil, nil, errors.New("destination image cannot be in source list")
	}

	// Another merge of the same images waits, so that none reads files or
	// galleries that the other one moves.
	if err := s.Repository.LockForMerge(ctx, append([]int{destinationID}, sourceIDs...)); err != nil {
		return nil, nil, fmt.Errorf("locking images: %w", err)
	}

	dest, err := s.Repository.Find(ctx, destinationID)
	if err != nil {
		return nil, nil, fmt.Errorf("finding destination image: %w", err)
	}
	if dest == nil {
		return nil, nil, fmt.Errorf("image with id %d not found", destinationID)
	}
	if err := s.loadForMerge(ctx, dest); err != nil {
		return nil, nil, err
	}

	sources, err := s.Repository.FindMany(ctx, sourceIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("finding source images: %w", err)
	}
	// one that this user can't see is left out
	if len(sources) != len(sourceIDs) {
		return nil, nil, errors.New("not all of the source images were found")
	}
	for _, src := range sources {
		if err := s.loadForMerge(ctx, src); err != nil {
			return nil, nil, err
		}
	}

	if options.DeleteSourceFiles && len(dest.Files.List()) == 0 {
		return nil, nil, errors.New("the destination image has no file, so deleting the files of the others would leave none")
	}

	partial, err := s.mergedPartial(ctx, dest, sources)
	if err != nil {
		return nil, nil, err
	}
	added, err := mergedGalleries(ctx, dest, sources, galleries, !options.DeleteSourceFiles)
	if err != nil {
		return nil, nil, err
	}
	if len(added) > 0 {
		partial.GalleryIDs = &models.UpdateIDs{IDs: added, Mode: models.RelationshipUpdateModeAdd}
	}
	// every gallery of a source has one image less, or the destination instead
	var galleryIDs []int
	for _, src := range sources {
		galleryIDs = sliceutil.AppendUniques(galleryIDs, src.GalleryIDs.List())
	}

	if !options.DeleteSourceFiles {
		if partial.PrimaryFileID, err = s.moveFiles(ctx, dest, sources); err != nil {
			return nil, nil, err
		}
	}

	if err := s.Repository.MergeUserData(ctx, destinationID, sourceIDs, options.IncludeOCounter); err != nil {
		return nil, nil, fmt.Errorf("merging user data: %w", err)
	}
	if _, err := s.Repository.UpdatePartial(ctx, destinationID, partial); err != nil {
		return nil, nil, fmt.Errorf("updating image: %w", err)
	}

	for _, src := range sources {
		// generated files are deleted by MergeFinished, if no image uses them
		const deleteGenerated = false
		const destroyFileEntry = false
		if err := s.Destroy(ctx, src, fileDeleter, deleteGenerated, options.DeleteSourceFiles, destroyFileEntry); err != nil {
			return nil, nil, fmt.Errorf("deleting image %d: %w", src.ID, err)
		}
	}

	return sources, galleryIDs, nil
}

func (s *Service) loadForMerge(ctx context.Context, i *models.Image) error {
	if err := i.LoadFiles(ctx, s.Repository); err != nil {
		return err
	}
	return i.LoadGalleryIDs(ctx, s.Repository)
}

// MergeFinished checks that the destination is still there with a file, once
// files in zips are removed: a zip that becomes empty takes its images with it,
// and the database can list a file in it that's gone already. It also deletes
// the generated files of the sources, if deleteGenerated, unless an image has a
// file with their checksum.
func (s *Service) MergeFinished(ctx context.Context, destinationID int, sources []*models.Image, fileDeleter *FileDeleter, deleteGenerated bool) error {
	dest, err := s.Repository.Find(ctx, destinationID)
	if err != nil {
		return fmt.Errorf("finding destination image: %w", err)
	}
	if dest == nil {
		return errors.New("the destination image would be deleted with its zip file, since its file isn't in it anymore. Scan the zip file first")
	}
	if err := dest.LoadFiles(ctx, s.Repository); err != nil {
		return err
	}
	if len(dest.Files.List()) == 0 {
		return errors.New("the destination image would have no file left")
	}

	if !deleteGenerated {
		return nil
	}
	done := map[string]bool{}
	for _, src := range sources {
		if src.Checksum == "" || done[src.Checksum] {
			continue
		}
		done[src.Checksum] = true
		users, err := s.Repository.FindByFingerprints(ctx, []models.Fingerprint{{Type: models.FingerprintTypeMD5, Fingerprint: src.Checksum}})
		if err != nil {
			return fmt.Errorf("finding images with checksum %s: %w", src.Checksum, err)
		}
		if len(users) > 0 {
			continue
		}
		if err := fileDeleter.MarkGeneratedFiles(src); err != nil {
			return err
		}
	}
	return nil
}

// mergedPartial returns the custom fields that only the sources have. Names
// are compared as they are stored, where case matters.
func (s *Service) mergedPartial(ctx context.Context, dest *models.Image, sources []*models.Image) (models.ImagePartial, error) {
	partial := models.NewImagePartial()

	existing, err := s.Repository.GetCustomFields(ctx, dest.ID)
	if err != nil {
		return partial, err
	}
	names := map[string]bool{}
	for name := range existing {
		names[name] = true
	}

	added := map[string]interface{}{}
	for _, src := range sources {
		fields, err := s.Repository.GetCustomFields(ctx, src.ID)
		if err != nil {
			return partial, err
		}
		for name, value := range fields {
			if !names[name] {
				names[name] = true
				added[name] = value
			}
		}
	}
	if len(added) > 0 {
		partial.CustomFields = models.CustomFieldsInput{Partial: added}
	}
	return partial, nil
}

// mergedGalleries returns the galleries that the destination gets. An image is
// in the gallery of its folder or zip because of its file, so it only gets
// those if the files move as well.
func mergedGalleries(ctx context.Context, dest *models.Image, sources []*models.Image, qb models.GalleryGetter, filesMove bool) ([]int, error) {
	var ids []int
	for _, src := range sources {
		ids = sliceutil.AppendUniques(ids, src.GalleryIDs.List())
	}
	ids = sliceutil.Exclude(ids, dest.GalleryIDs.List())
	if filesMove || len(ids) == 0 {
		return ids, nil
	}

	galleries, err := qb.FindMany(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("finding galleries: %w", err)
	}
	var ret []int
	for _, g := range galleries {
		if g.IsUserCreated() {
			ret = append(ret, g.ID)
		}
	}
	return ret, nil
}

// moveFiles adds the files of the sources to the destination. It returns the
// new primary file if the destination had no file.
func (s *Service) moveFiles(ctx context.Context, dest *models.Image, sources []*models.Image) (*models.FileID, error) {
	has := map[models.FileID]bool{}
	for _, f := range dest.Files.List() {
		has[f.Base().ID] = true
	}

	var primary *models.FileID
	for _, src := range sources {
		for _, f := range src.Files.List() {
			id := f.Base().ID
			if has[id] {
				continue
			}
			if len(has) == 0 {
				primary = &id
			}
			has[id] = true
			if err := s.Repository.AddFileID(ctx, dest.ID, id); err != nil {
				return nil, fmt.Errorf("moving files to destination image: %w", err)
			}
		}
	}
	return primary, nil
}
