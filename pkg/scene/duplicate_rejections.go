package scene

import (
	"errors"
	"fmt"

	"github.com/stashapp/stash/pkg/models"
)

// MaxDuplicatePairs is how many pairs of scenes one request can have.
const MaxDuplicatePairs = 5000

// WithoutRejected leaves out what isn't a duplicate, from groups where every
// scene matches every other one. Scenes that are still connected without the
// rejected pairs stay together, also by way of another scene.
//
// It changes nothing in groups of scenes that are only similar, if
// FindDuplicates had the same pairs.
func WithoutRejected(groups [][]*models.Scene, rejected []models.ScenePair) [][]*models.Scene {
	if len(rejected) == 0 {
		return groups
	}

	isRejected := models.ScenePairFilter(rejected)

	ret := make([][]*models.Scene, 0, len(groups))
	for _, group := range groups {
		for left := group; len(left) > 0; {
			// scenes in connected are already compared with those in left, up to i
			connected := []*models.Scene{left[0]}
			left = left[1:]
			for i := 0; i < len(connected); i++ {
				var others []*models.Scene
				for _, s := range left {
					if isRejected(connected[i].ID, s.ID) {
						others = append(others, s)
					} else {
						connected = append(connected, s)
					}
				}
				left = others
			}
			if len(connected) > 1 {
				ret = append(ret, inOrderOf(group, connected))
			}
		}
	}
	return ret
}

// inOrderOf returns the scenes in the order they have in group.
func inOrderOf(group, scenes []*models.Scene) []*models.Scene {
	in := make(map[int]bool, len(scenes))
	for _, s := range scenes {
		in[s.ID] = true
	}
	ret := make([]*models.Scene, 0, len(scenes))
	for _, s := range group {
		if in[s.ID] {
			ret = append(ret, s)
		}
	}
	return ret
}

// DuplicatePairs returns every pair of the scenes, or if there are others, each
// of the scenes with each of the others.
func DuplicatePairs(sceneIDs, otherIDs []int) ([]models.ScenePair, error) {
	// so many can't be fine, and the number of pairs could be too large for an int
	if max(len(sceneIDs), len(otherIDs)) > MaxDuplicatePairs {
		return nil, fmt.Errorf("only %d pairs of scenes are allowed at once", MaxDuplicatePairs)
	}

	seen := map[int]bool{}
	for _, id := range append(append([]int{}, sceneIDs...), otherIDs...) {
		if seen[id] {
			return nil, fmt.Errorf("scene %d is given more than once", id)
		}
		seen[id] = true
	}

	count := len(sceneIDs) * (len(sceneIDs) - 1) / 2
	if len(otherIDs) > 0 {
		count = len(sceneIDs) * len(otherIDs)
	}
	if count == 0 {
		return nil, errors.New("at least two scenes are needed")
	}
	if count > MaxDuplicatePairs {
		return nil, fmt.Errorf("these are %d pairs of scenes, and only %d are allowed at once", count, MaxDuplicatePairs)
	}

	ret := make([]models.ScenePair, 0, count)
	for i, a := range sceneIDs {
		others := otherIDs
		if len(others) == 0 {
			others = sceneIDs[i+1:]
		}
		for _, b := range others {
			ret = append(ret, models.NewScenePair(a, b))
		}
	}
	return ret, nil
}
