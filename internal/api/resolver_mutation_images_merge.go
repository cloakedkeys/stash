package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/plugin"
	"github.com/stashapp/stash/pkg/plugin/hook"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
	"github.com/stashapp/stash/pkg/utils"
)

func (r *mutationResolver) ImagesMerge(ctx context.Context, input ImagesMergeInput) (*models.Image, error) {
	sourceIDs, err := stringslice.StringSliceToIntSlice(input.Source)
	if err != nil {
		return nil, fmt.Errorf("converting source ids: %w", err)
	}
	destID, err := strconv.Atoi(input.Destination)
	if err != nil {
		return nil, fmt.Errorf("converting destination id: %w", err)
	}

	deleteGenerated := utils.IsTrue(input.DeleteGenerated)
	deleteFiles := utils.IsTrue(input.DeleteSourceFiles)
	fileDeleter := &image.FileDeleter{
		Deleter: file.NewDeleterWithTrash(manager.GetInstance().Config.GetDeleteTrashPath()),
		Paths:   manager.GetInstance().Paths,
	}

	var sources []*models.Image
	if err := r.withTxn(ctx, func(ctx context.Context) error {
		var galleryIDs []int
		sources, galleryIDs, err = r.imageService.Merge(ctx, sourceIDs, destID, fileDeleter, r.repository.Gallery, image.MergeOptions{
			IncludeOCounter:   utils.IsTrue(input.OCounter),
			DeleteSourceFiles: deleteFiles,
		})
		if err != nil {
			return err
		}
		for _, id := range galleryIDs {
			if err := r.galleryService.Updated(ctx, id); err != nil {
				return fmt.Errorf("updating gallery %d: %w", id, err)
			}
		}

		if input.Values != nil {
			values := *input.Values
			values.ID = input.Destination
			translator := changesetTranslator{inputMap: getNamedUpdateInputMap(ctx, "input.values")}
			if _, err := r.imageUpdate(ctx, values, translator); err != nil {
				return err
			}
		}

		// images in a zip are removed from it once per zip, after all of them are marked
		if err := r.galleryService.PrepareZipRewrites(ctx, fileDeleter, deleteGenerated); err != nil {
			return err
		}
		return r.imageService.MergeFinished(ctx, destID, sources, fileDeleter, deleteGenerated)
	}); err != nil {
		fileDeleter.Rollback()
		return nil, err
	}

	fileDeleter.Commit()

	for _, src := range sources {
		r.hookExecutor.ExecutePostHooks(ctx, src.ID, hook.ImageDestroyPost, plugin.ImagesDestroyInput{
			ImagesDestroyInput: models.ImagesDestroyInput{
				Ids:             input.Source,
				DeleteFile:      &deleteFiles,
				DeleteGenerated: &deleteGenerated,
			},
			Checksum: src.Checksum,
			Path:     src.Path,
		}, nil)
	}
	r.hookExecutor.ExecutePostHooks(ctx, destID, hook.ImageUpdatePost, input, nil)
	return r.getImage(ctx, destID)
}
