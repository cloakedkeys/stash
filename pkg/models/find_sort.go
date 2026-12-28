package models

import (
	"errors"
	"fmt"
	"strings"
)

// MaxFindSorts is how many sorts a list can have.
const MaxFindSorts = 3

// FindSort is one of several sorts of a list.
type FindSort struct {
	Sort      string             `json:"sort"`
	Direction *SortDirectionEnum `json:"direction,omitempty"`
}

// GetDirection returns the direction, which is ascending by default.
func (s FindSort) GetDirection() string {
	return FindFilterType{Direction: s.Direction}.GetDirection()
}

// GetSorts returns the sorts of the list, the most important one first. It's
// Sorts if there are any, or else Sort and Direction. It's empty if the list
// isn't sorted.
func (ff *FindFilterType) GetSorts() ([]FindSort, error) {
	if ff == nil {
		return nil, nil
	}
	if len(ff.Sorts) == 0 {
		if ff.Sort == nil || *ff.Sort == "" {
			return nil, nil
		}
		return []FindSort{{Sort: *ff.Sort, Direction: ff.Direction}}, nil
	}

	if len(ff.Sorts) > MaxFindSorts {
		return nil, fmt.Errorf("a list can have up to %d sorts", MaxFindSorts)
	}
	for i, s := range ff.Sorts {
		// a random order leaves nothing to sort for the next one
		if i < len(ff.Sorts)-1 && (s.Sort == "random" || strings.HasPrefix(s.Sort, "random_")) {
			return nil, errors.New("a random sort must be the last one")
		}
	}
	return ff.Sorts, nil
}

// GetSortsOr is GetSorts for a list that is always sorted: defaultSort is its
// sort when it has none. An empty Sort stays empty, so that it's still
// rejected as before.
func (ff *FindFilterType) GetSortsOr(defaultSort string) ([]FindSort, error) {
	if ff == nil {
		return []FindSort{{Sort: defaultSort}}, nil
	}
	if len(ff.Sorts) == 0 {
		return []FindSort{{Sort: ff.GetSort(defaultSort), Direction: ff.Direction}}, nil
	}
	return ff.GetSorts()
}
