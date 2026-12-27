package studio

import (
	"context"
	"errors"
	"fmt"

	"github.com/stashapp/stash/pkg/models"
)

var (
	ErrNameMissing       = errors.New("studio name must not be blank")
	ErrEmptyAlias        = errors.New("studio alias must not be an empty string")
	ErrStudioOwnAncestor = errors.New("studio cannot be an ancestor of itself")
)

type NameExistsError struct {
	Name string
}

func (e *NameExistsError) Error() string {
	return fmt.Sprintf("studio with name '%s' already exists", e.Name)
}

type NameUsedByAliasError struct {
	Name        string
	OtherStudio string
}

func (e *NameUsedByAliasError) Error() string {
	return fmt.Sprintf("name '%s' is used as alias for '%s'", e.Name, e.OtherStudio)
}

// EnsureStudioNameUnique returns an error if the studio name provided
// is used as a name or alias of another existing tag.
func EnsureStudioNameUnique(ctx context.Context, id int, name string, qb models.StudioQueryer) error {
	// ensure name is unique
	sameNameStudio, err := ByName(ctx, qb, name)
	if err != nil {
		return err
	}

	if sameNameStudio != nil && id != sameNameStudio.ID {
		return &NameExistsError{
			Name: name,
		}
	}

	// query by alias
	sameNameStudio, err = ByAlias(ctx, qb, name)
	if err != nil {
		return err
	}

	if sameNameStudio != nil && id != sameNameStudio.ID {
		return &NameUsedByAliasError{
			Name:        name,
			OtherStudio: sameNameStudio.Name,
		}
	}

	return nil
}

func ValidateAliases(ctx context.Context, id int, aliases []string, qb models.StudioQueryer) error {
	for _, a := range aliases {
		if err := validateName(ctx, id, a, qb); err != nil {
			if errors.Is(err, ErrNameMissing) {
				return ErrEmptyAlias
			}
			return err
		}
	}

	return nil
}

func ValidateCreate(ctx context.Context, studio models.CreateStudioInput, qb models.StudioQueryer) error {
	if err := validateName(ctx, 0, studio.Name, qb); err != nil {
		return err
	}

	if studio.Aliases.Loaded() && len(studio.Aliases.List()) > 0 {
		if err := ValidateAliases(ctx, 0, studio.Aliases.List(), qb); err != nil {
			return err
		}
	}

	return nil
}

func validateName(ctx context.Context, studioID int, name string, qb models.StudioQueryer) error {
	if name == "" {
		return ErrNameMissing
	}

	if err := EnsureStudioNameUnique(ctx, studioID, name, qb); err != nil {
		return err
	}

	return nil
}

type ValidateModifyReader interface {
	models.StudioGetter
	models.StudioQueryer
	models.AliasLoader
}

// HierarchyLocker is a studio store whose write transactions can run at the
// same time, as on PostgreSQL.
type HierarchyLocker interface {
	// LockStudioHierarchy waits for any other transaction that holds the lock,
	// and holds it until the end of this one.
	LockStudioHierarchy(ctx context.Context) error
}

// LockHierarchy makes edits that change parent studios take turns, from the
// check for loops until they're saved. Otherwise two of them could each pass the
// check, and make a loop together. ValidateModify does it for a new parent. An
// edit that changes other studios before that has to do it first.
func LockHierarchy(ctx context.Context, qb interface{}) error {
	if l, ok := qb.(HierarchyLocker); ok {
		return l.LockStudioHierarchy(ctx)
	}
	return nil
}

// Checks to make sure that:
// 1. The studio exists locally
// 2. The studio is not its own ancestor
// 3. The studio's aliases are unique
// 4. The name is unique
func ValidateModify(ctx context.Context, s models.StudioPartial, qb ValidateModifyReader) error {
	if s.ParentID.Ptr() != nil {
		if err := LockHierarchy(ctx, qb); err != nil {
			return err
		}
	}

	existing, err := qb.Find(ctx, s.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("studio with id %d not found", s.ID)
	}

	newParentID := s.ParentID.Ptr()

	if newParentID != nil {
		if err := validateParent(ctx, s.ID, *newParentID, qb); err != nil {
			return err
		}
	}

	if s.Aliases != nil {
		if err := existing.LoadAliases(ctx, qb); err != nil {
			return err
		}

		effectiveAliases := s.Aliases.Apply(existing.Aliases.List())

		if err := ValidateAliases(ctx, s.ID, effectiveAliases, qb); err != nil {
			return err
		}
	}

	if s.Name.Set && s.Name.Value != existing.Name {
		if err := validateName(ctx, s.ID, s.Name.Value, qb); err != nil {
			return err
		}
	}

	return nil
}

func validateParent(ctx context.Context, studioID int, newParentID int, qb models.StudioGetter) error {
	// ensure there is no cyclic dependency. A loop of parents that is already
	// saved above the new parent ends the walk at a studio already seen; it
	// doesn't pass through this studio, so it isn't made by this change (#2217).
	seen := map[int]bool{}
	for id := newParentID; ; {
		if id == studioID {
			return ErrStudioOwnAncestor
		}
		if seen[id] {
			return nil
		}
		seen[id] = true

		parentStudio, err := qb.Find(ctx, id)
		if err != nil {
			return fmt.Errorf("error finding parent studio: %v", err)
		}

		if parentStudio == nil {
			return fmt.Errorf("studio with id %d not found", id)
		}

		if parentStudio.ParentID == nil {
			return nil
		}
		id = *parentStudio.ParentID
	}
}
