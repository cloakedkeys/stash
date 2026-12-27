package studio

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
)

// ErrMergeIntoChild is returned if the destination of a merge is below one of
// the sources, since it would become its own parent.
var ErrMergeIntoChild = errors.New("cannot merge a studio into one of its child studios: merge the child into the parent instead")

type MergeReaderWriter interface {
	models.StudioReaderWriter
	models.StudioMerger
}

// Merge merges the source studios into the destination. Everything that
// belongs to the sources moves to the destination, and the sources are deleted:
//
//   - names and aliases become aliases, and tags, URLs and stash IDs are added.
//     On the same stash-box, the destination's ID stays;
//   - details, picture, parent studio and custom fields are only taken if the
//     destination has none, from the first source that has one.
func Merge(ctx context.Context, sources []int, destination int, qb MergeReaderWriter) error {
	if len(sources) == 0 {
		return errors.New("no studios to merge")
	}

	if err := qb.LockForMerge(ctx, append([]int{destination}, sources...)); err != nil {
		return err
	}

	dest, err := qb.Find(ctx, destination)
	if err != nil {
		return fmt.Errorf("finding studio: %w", err)
	}
	if dest == nil {
		return fmt.Errorf("studio with id %d not found", destination)
	}

	// this also makes sure that they exist
	srcs, err := qb.FindMany(ctx, sources)
	if err != nil {
		return fmt.Errorf("finding source studios: %w", err)
	}
	if len(srcs) != len(sources) || slices.Contains(srcs, nil) {
		return errors.New("not all of the source studios were found")
	}

	for _, id := range sources {
		if dest.ParentID == nil {
			break
		}
		err := validateParent(ctx, id, *dest.ParentID, qb)
		if errors.Is(err, ErrStudioOwnAncestor) {
			return ErrMergeIntoChild
		}
		if err != nil {
			return err
		}
	}

	update, image, err := mergedDetails(ctx, dest, srcs, qb)
	if err != nil {
		return err
	}

	// the names of the sources can only be used once these are gone
	if err := qb.Merge(ctx, sources, destination); err != nil {
		return fmt.Errorf("merging studios: %w", err)
	}

	if update.ParentID, err = mergedParent(ctx, dest, srcs, qb); err != nil {
		return err
	}
	if err := ValidateModify(ctx, *update, qb); err != nil {
		return err
	}
	if _, err := qb.UpdatePartial(ctx, *update); err != nil {
		return fmt.Errorf("updating studio: %w", err)
	}
	if len(image) > 0 {
		if err := qb.UpdateImage(ctx, destination, image); err != nil {
			return fmt.Errorf("updating studio image: %w", err)
		}
	}

	return nil
}

func loadDetails(ctx context.Context, s *models.Studio, qb MergeReaderWriter) error {
	if err := s.LoadAliases(ctx, qb); err != nil {
		return err
	}
	if err := s.LoadURLs(ctx, qb); err != nil {
		return err
	}
	if err := s.LoadTagIDs(ctx, qb); err != nil {
		return err
	}
	return s.LoadStashIDs(ctx, qb)
}

// mergedDetails returns the update of the destination, and its new picture if
// it had none.
func mergedDetails(ctx context.Context, dest *models.Studio, srcs []*models.Studio, qb MergeReaderWriter) (*models.StudioPartial, []byte, error) {
	if err := loadDetails(ctx, dest, qb); err != nil {
		return nil, nil, err
	}

	details := dest.Details
	aliases := slices.Clone(dest.Aliases.List())
	urls := slices.Clone(dest.URLs.List())
	tagIDs := slices.Clone(dest.TagIDs.List())
	stashIDs := slices.Clone(dest.StashIDs.List())

	// names with other capitals are other fields
	fields, err := qb.GetCustomFields(ctx, dest.ID)
	if err != nil {
		return nil, nil, err
	}
	newFields := map[string]interface{}{}

	hasImage, err := qb.HasImage(ctx, dest.ID)
	if err != nil {
		return nil, nil, err
	}
	var image []byte

	for _, src := range srcs {
		if err := loadDetails(ctx, src, qb); err != nil {
			return nil, nil, err
		}

		if details == "" {
			details = src.Details
		}
		aliases = append(append(aliases, src.Name), src.Aliases.List()...)
		urls = sliceutil.AppendUniques(urls, src.URLs.List())
		tagIDs = sliceutil.AppendUniques(tagIDs, src.TagIDs.List())
		stashIDs = append(stashIDs, otherEndpoints(stashIDs, src.StashIDs.List())...)

		srcFields, err := qb.GetCustomFields(ctx, src.ID)
		if err != nil {
			return nil, nil, err
		}
		for name, value := range srcFields {
			_, inDest := fields[name]
			_, inOther := newFields[name]
			if !inDest && !inOther {
				newFields[name] = value
			}
		}

		if !hasImage && len(image) == 0 {
			if image, err = qb.GetImage(ctx, src.ID); err != nil {
				return nil, nil, err
			}
		}
	}

	const set = models.RelationshipUpdateModeSet
	ret := models.NewStudioPartial()
	ret.ID = dest.ID
	ret.Details = models.NewOptionalString(details)
	ret.Aliases = &models.UpdateStrings{Values: stringslice.UniqueExcludeFold(aliases, dest.Name), Mode: set}
	ret.URLs = &models.UpdateStrings{Values: urls, Mode: set}
	ret.TagIDs = &models.UpdateIDs{IDs: tagIDs, Mode: set}
	ret.StashIDs = &models.UpdateStashIDs{StashIDs: stashIDs, Mode: set}
	ret.CustomFields = models.CustomFieldsInput{Partial: newFields}
	return &ret, image, nil
}

// otherEndpoints returns the stash IDs of endpoints that existing doesn't have.
func otherEndpoints(existing, stashIDs []models.StashID) []models.StashID {
	var ret []models.StashID
	for _, s := range stashIDs {
		if !slices.ContainsFunc(existing, func(e models.StashID) bool { return e.Endpoint == s.Endpoint }) {
			ret = append(ret, s)
		}
	}
	return ret
}

// mergedParent returns the parent studio of the first source that has one, if
// the destination has none. The sources must be merged already.
func mergedParent(ctx context.Context, dest *models.Studio, srcs []*models.Studio, qb models.StudioGetter) (models.OptionalInt, error) {
	if dest.ParentID != nil {
		return models.OptionalInt{}, nil
	}

	for _, src := range srcs {
		if src.ParentID == nil || slices.ContainsFunc(srcs, func(s *models.Studio) bool { return s.ID == *src.ParentID }) {
			continue
		}
		switch err := validateParent(ctx, dest.ID, *src.ParentID, qb); {
		case err == nil:
			return models.NewOptionalInt(*src.ParentID), nil
		case !errors.Is(err, ErrStudioOwnAncestor):
			return models.OptionalInt{}, err
		}
	}
	return models.OptionalInt{}, nil
}
