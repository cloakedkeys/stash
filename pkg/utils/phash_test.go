package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFindDuplicatesSkip(t *testing.T) {
	// 1 and 2 are close, and 2 and 3, but 1 and 3 aren't
	find := func(skip func(a, b int) bool) [][]int {
		var hashes []*Phash
		for i, hash := range []int64{0, 1, 3} {
			hashes = append(hashes, &Phash{SceneID: i + 1, Hash: hash, Bucket: -1})
		}
		return FindDuplicates(hashes, 1, -1, skip)
	}

	assert.Equal(t, [][]int{{1, 2, 3}}, find(nil))
	assert.Equal(t, [][]int{{2, 3}}, find(func(a, b int) bool { return a+b == 3 }))
	assert.Empty(t, find(func(a, b int) bool { return a == 2 || b == 2 }), "1 and 3 don't match")
}
