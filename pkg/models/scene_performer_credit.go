package models

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/stashapp/stash/pkg/sliceutil"
)

// ScenePerformerCreditMaxLength is the most characters a credited name or a
// role may have.
const ScenePerformerCreditMaxLength = 255

// ScenePerformerCredit is what one performer was in one scene. Nil values
// weren't given: a performer without a credited name is credited under their
// own name.
type ScenePerformerCredit struct {
	PerformerID int     `json:"performer_id"`
	CreditedAs  *string `json:"credited_as"`
	Role        *string `json:"role"`
	Main        *bool   `json:"main"`
	// tags that apply to this performer in the scene, and not to the others
	TagIDs []int `json:"tag_ids"`
}

// PerformerCreditCriterionInput matches scenes where a single performer's
// credit meets every part of it.
type PerformerCreditCriterionInput struct {
	// one of these performers...
	PerformerIds []string `json:"performer_ids"`
	// ...has all of these tags on their credit
	TagIds []string `json:"tag_ids"`
	// a tag on the scene itself counts too
	IncludeSceneTags *bool                 `json:"include_scene_tags"`
	Role             *StringCriterionInput `json:"role"`
	CreditedAs       *StringCriterionInput `json:"credited_as"`
	Main             *bool                 `json:"main"`
}

type ScenePerformerCreditInput struct {
	PerformerID string   `json:"performer_id"`
	CreditedAs  *string  `json:"credited_as"`
	Role        *string  `json:"role"`
	Main        *bool    `json:"main"`
	TagIds      []string `json:"tag_ids"`
}

// IsEmpty reports whether the credit says nothing more than that the performer
// is in the scene.
func (c ScenePerformerCredit) IsEmpty() bool {
	return c.CreditedAs == nil && c.Role == nil && c.Main == nil && len(c.TagIDs) == 0
}

// normalizeCreditText trims s. An empty string is nil.
func normalizeCreditText(field string, s *string) (*string, error) {
	if s == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(v) > ScenePerformerCreditMaxLength {
		return nil, fmt.Errorf("%s must be at most %d characters", field, ScenePerformerCreditMaxLength)
	}
	return &v, nil
}

// Normalize trims the credited name and the role, stores an empty one as nil,
// refuses one that is too long and removes repeated tags.
func (c ScenePerformerCredit) Normalize() (ScenePerformerCredit, error) {
	var err error
	if c.CreditedAs, err = normalizeCreditText("credited_as", c.CreditedAs); err != nil {
		return c, err
	}
	if c.Role, err = normalizeCreditText("role", c.Role); err != nil {
		return c, err
	}
	c.TagIDs = sliceutil.Unique(c.TagIDs)
	return c, nil
}

// NormalizeScenePerformerCredits normalizes each credit. A performer may be
// given only once.
func NormalizeScenePerformerCredits(credits []ScenePerformerCredit) ([]ScenePerformerCredit, error) {
	ret := make([]ScenePerformerCredit, len(credits))
	seen := make(map[int]bool, len(credits))
	for i, c := range credits {
		if seen[c.PerformerID] {
			return nil, fmt.Errorf("performer with id %d is given more than once", c.PerformerID)
		}
		seen[c.PerformerID] = true

		var err error
		if ret[i], err = c.Normalize(); err != nil {
			return nil, fmt.Errorf("performer with id %d: %w", c.PerformerID, err)
		}
	}
	return ret, nil
}

// ScenePerformerCreditPerformerIDs returns the performers the credits are for.
func ScenePerformerCreditPerformerIDs(credits []ScenePerformerCredit) []int {
	ret := make([]int, len(credits))
	for i, c := range credits {
		ret[i] = c.PerformerID
	}
	return ret
}

type ScenePerformerCreditReader interface {
	// GetManyPerformerCredits returns the credit of every performer in each
	// scene, ordered by performer id. A performer without one has an empty
	// credit.
	GetManyPerformerCredits(ctx context.Context, sceneIDs []int) ([][]ScenePerformerCredit, error)
	// GetPerformerRoles returns the roles in use, the most used first.
	GetPerformerRoles(ctx context.Context) ([]string, error)
}

type ScenePerformerCreditWriter interface {
	// SetPerformerCredits makes credits the scene's performers. Performers not
	// in it leave the scene, and the credits of those in it replace theirs.
	SetPerformerCredits(ctx context.Context, sceneID int, credits []ScenePerformerCredit) error
}
