package scene

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

// On 32-bit systems, the number of pairs would be too large.
func TestDuplicatePairsTooMany(t *testing.T) {
	many := make([]int, 70000)
	for i := range many {
		many[i] = i + 1
	}
	_, err := DuplicatePairs(many, nil)
	require.Error(t, err)
	_, err = DuplicatePairs(many[:1], many[1:])
	require.Error(t, err)
	_, err = DuplicatePairs(many[1:], many[:1])
	require.Error(t, err)
}

func TestWithoutRejected(t *testing.T) {
	pair := models.NewScenePair
	for _, tt := range []struct {
		name     string
		groups   [][]int
		rejected []models.ScenePair
		want     [][]int
	}{
		{"nothing rejected", [][]int{{1, 2}, {3, 4, 5}}, nil, [][]int{{1, 2}, {3, 4, 5}}},
		{"other scenes", [][]int{{1, 2}}, []models.ScenePair{pair(1, 9), pair(8, 9)}, [][]int{{1, 2}}},
		{"a pair", [][]int{{1, 2}, {3, 4}}, []models.ScenePair{pair(2, 1)}, [][]int{{3, 4}}},
		{"one of three pairs", [][]int{{3, 1, 2}}, []models.ScenePair{pair(1, 2)}, [][]int{{3, 1, 2}}},
		{"two of three pairs", [][]int{{3, 1, 2}}, []models.ScenePair{pair(1, 2), pair(1, 3)}, [][]int{{3, 2}}},
		{"all pairs", [][]int{{1, 2, 3}}, []models.ScenePair{pair(1, 2), pair(1, 3), pair(2, 3)}, [][]int{}},
		{"four into two groups", [][]int{{1, 2, 3, 4}}, []models.ScenePair{pair(1, 2), pair(1, 4), pair(3, 2), pair(3, 4)}, [][]int{{1, 3}, {2, 4}}},
		{"four in a chain", [][]int{{1, 2, 3, 4}}, []models.ScenePair{pair(1, 3), pair(1, 4), pair(2, 4)}, [][]int{{1, 2, 3, 4}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var groups [][]*models.Scene
			for _, ids := range tt.groups {
				var group []*models.Scene
				for _, id := range ids {
					group = append(group, &models.Scene{ID: id})
				}
				groups = append(groups, group)
			}
			got := [][]int{}
			for _, group := range WithoutRejected(groups, tt.rejected) {
				var ids []int
				for _, s := range group {
					ids = append(ids, s.ID)
				}
				got = append(got, ids)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDuplicatePairs(t *testing.T) {
	got, err := DuplicatePairs([]int{3, 1, 2}, nil)
	require.NoError(t, err)
	assert.Equal(t, []models.ScenePair{{1, 3}, {2, 3}, {1, 2}}, got)

	got, err = DuplicatePairs([]int{3}, []int{1, 4})
	require.NoError(t, err)
	assert.Equal(t, []models.ScenePair{{1, 3}, {3, 4}}, got)

	// 100 scenes make 4950 pairs, and 101 make 5050
	var ids []int
	for i := 1; i <= 101; i++ {
		ids = append(ids, i)
	}
	got, err = DuplicatePairs(ids[:100], nil)
	require.NoError(t, err)
	assert.Len(t, got, 4950)

	for name, in := range map[string][2][]int{
		"too many":        {ids, nil},
		"none":            {nil, nil},
		"one":             {{1}, nil},
		"twice":           {{1, 2, 1}, nil},
		"with itself":     {{1, 2}, {3, 1}},
		"only the others": {nil, {1, 2}},
	} {
		_, err := DuplicatePairs(in[0], in[1])
		require.Error(t, err, name)
	}
}
