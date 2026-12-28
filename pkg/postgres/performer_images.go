package postgres

import (
	"context"

	"github.com/stashapp/stash/pkg/models"
)

func (qb *PerformerStore) alternateImages() objectImages {
	return objectImages{table: "performer_images", idColumn: "performer_id", objectTable: performerTable, blobStore: qb.blobStore}
}

// GetAlternateImages loads only references, never blob data.
func (qb *PerformerStore) GetAlternateImages(ctx context.Context, performerID int) ([]models.PerformerImage, error) {
	return qb.alternateImages().get(ctx, performerID)
}

// GetAlternateImagesBulk returns ordered references aligned to the requested IDs, without blobs.
func (qb *PerformerStore) GetAlternateImagesBulk(ctx context.Context, performerIDs []int) ([][]models.PerformerImage, error) {
	return qb.alternateImages().getBulk(ctx, performerIDs)
}

func (qb *PerformerStore) GetAlternateImage(ctx context.Context, performerID int, checksum string) ([]byte, error) {
	return qb.alternateImages().getImage(ctx, performerID, checksum)
}

// GetImageByKind returns the first other picture of a kind, or nil if there's none.
func (qb *PerformerStore) GetImageByKind(ctx context.Context, performerID int, kind string) ([]byte, error) {
	return qb.alternateImages().getImageByKind(ctx, performerID, kind)
}

// GetAlternateImageKinds returns every kind the performers' other pictures have.
func (qb *PerformerStore) GetAlternateImageKinds(ctx context.Context) ([]string, error) {
	return qb.alternateImages().kinds(ctx)
}

// Serialize reference changes for one performer, including appending positions.
func (qb *PerformerStore) lockImageReferences(ctx context.Context, performerID int) (*string, error) {
	return qb.alternateImages().lock(ctx, performerID)
}

func (qb *PerformerStore) AddAlternateImage(ctx context.Context, performerID int, image []byte) (bool, error) {
	return qb.alternateImages().add(ctx, performerID, image)
}

func (qb *PerformerStore) SetAlternateImageKind(ctx context.Context, performerID int, checksum string, kind *string) error {
	return qb.alternateImages().setKind(ctx, performerID, checksum, kind)
}

func (qb *PerformerStore) RemoveAlternateImage(ctx context.Context, performerID int, checksum string) error {
	return qb.alternateImages().remove(ctx, performerID, checksum)
}

func (qb *PerformerStore) SetPrimaryImage(ctx context.Context, performerID int, checksum string) error {
	return qb.alternateImages().setPrimary(ctx, performerID, checksum)
}

func (qb *PerformerStore) ReorderAlternateImages(ctx context.Context, performerID int, checksums []string) error {
	return qb.alternateImages().reorder(ctx, performerID, checksums)
}

func (qb *PerformerStore) mergeImageReferences(ctx context.Context, source []int, destination int) error {
	return qb.alternateImages().merge(ctx, source, destination)
}
