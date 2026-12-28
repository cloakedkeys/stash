package models

import "context"

// PerformerGetter provides methods to get performers by ID.
type PerformerGetter interface {
	// TODO - rename this to Find and remove existing method
	FindMany(ctx context.Context, ids []int) ([]*Performer, error)
	Find(ctx context.Context, id int) (*Performer, error)
}

// PerformerFinder provides methods to find performers.
type PerformerFinder interface {
	PerformerGetter
	FindBySceneID(ctx context.Context, sceneID int) ([]*Performer, error)
	FindByAudioID(ctx context.Context, audioID int) ([]*Performer, error)
	FindByImageID(ctx context.Context, imageID int) ([]*Performer, error)
	FindByGalleryID(ctx context.Context, galleryID int) ([]*Performer, error)
	FindByStashID(ctx context.Context, stashID StashID) ([]*Performer, error)
	FindByStashIDStatus(ctx context.Context, hasStashID bool, stashboxEndpoint string) ([]*Performer, error)
	FindByNames(ctx context.Context, names []string, nocase bool) ([]*Performer, error)
}

// PerformerQueryer provides methods to query performers.
type PerformerQueryer interface {
	Query(ctx context.Context, performerFilter *PerformerFilterType, findFilter *FindFilterType) ([]*Performer, int, error)
	QueryCount(ctx context.Context, performerFilter *PerformerFilterType, findFilter *FindFilterType) (int, error)
}

type PerformerAutoTagQueryer interface {
	PerformerQueryer
	AliasLoader

	// TODO - this interface is temporary until the filter schema can fully
	// support the query needed
	QueryForAutoTag(ctx context.Context, words []string) ([]*Performer, error)
}

// PerformerCounter provides methods to count performers.
type PerformerCounter interface {
	OCount(ctx context.Context, performerID int, scope *StudioScopeInput) (int, error)
	Count(ctx context.Context) (int, error)
	CountByTagID(ctx context.Context, tagID int) (int, error)
}

// PerformerCreator provides methods to create performers.
type PerformerCreator interface {
	Create(ctx context.Context, newPerformer *CreatePerformerInput) error
}

// PerformerUpdater provides methods to update performers.
type PerformerUpdater interface {
	Update(ctx context.Context, updatedPerformer *UpdatePerformerInput) error
	UpdatePartial(ctx context.Context, id int, updatedPerformer PerformerPartial) (*Performer, error)
	UpdateImage(ctx context.Context, performerID int, image []byte) error
}

// PerformerDestroyer provides methods to destroy performers.
type PerformerDestroyer interface {
	Destroy(ctx context.Context, id int) error
}

type PerformerFinderCreator interface {
	PerformerFinder
	PerformerCreator
}

type PerformerCreatorUpdater interface {
	PerformerCreator
	PerformerUpdater
}

// PerformerReader provides all methods to read performers.
type PerformerReader interface {
	PerformerFinder
	PerformerQueryer
	PerformerAutoTagQueryer
	PerformerCounter

	AliasLoader
	StashIDLoader
	TagIDLoader
	URLLoader

	CustomFieldsReader

	All(ctx context.Context) ([]*Performer, error)
	GetImage(ctx context.Context, performerID int) ([]byte, error)
	HasImage(ctx context.Context, performerID int) (bool, error)
	GetAlternateImages(ctx context.Context, performerID int) ([]PerformerImage, error)
	GetAlternateImagesBulk(ctx context.Context, performerIDs []int) ([][]PerformerImage, error)
	// GetAlternateImage returns an error if the checksum is not an alternate of this performer.
	GetAlternateImage(ctx context.Context, performerID int, checksum string) ([]byte, error)
	// GetImageByKind returns the first other picture of a kind by position, or nil if there's none.
	GetImageByKind(ctx context.Context, performerID int, kind string) ([]byte, error)
	// GetAlternateImageKinds returns every kind that other pictures have, sorted.
	GetAlternateImageKinds(ctx context.Context) ([]string, error)
}

// PerformerWriter provides all methods to modify performers.
type PerformerWriter interface {
	PerformerCreator
	PerformerUpdater
	PerformerDestroyer

	// AddAlternateImage returns false when the bytes already belong to the primary or an alternate.
	AddAlternateImage(ctx context.Context, performerID int, image []byte) (bool, error)
	// SetAlternateImageKind sets what an alternate is; nil or empty clears it. It returns an error
	// when the kind isn't allowed (NormalizeImageKind) or the checksum is not an alternate of this performer.
	SetAlternateImageKind(ctx context.Context, performerID int, checksum string, kind *string) error
	// RemoveAlternateImage returns an error when the checksum is not an alternate of this performer.
	RemoveAlternateImage(ctx context.Context, performerID int, checksum string) error
	// SetPrimaryImage exchanges an alternate with the primary, retaining its position for the old primary.
	SetPrimaryImage(ctx context.Context, performerID int, checksum string) error
	// ReorderAlternateImages requires every alternate checksum exactly once.
	ReorderAlternateImages(ctx context.Context, performerID int, checksums []string) error

	Merge(ctx context.Context, source []int, destination int) error
}

// PerformerReaderWriter provides all performer methods.
type PerformerReaderWriter interface {
	PerformerReader
	PerformerWriter
}
