package dlna

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Each rating from 1 to 100 is in exactly one folder, and whole stars are in
// their own.
func TestRatingFolderCriterion(t *testing.T) {
	for rating := 1; rating <= 100; rating++ {
		var folders []int
		for stars := 1; stars <= 5; stars++ {
			c := ratingFolderCriterion(stars)
			if rating >= c.Value && rating <= *c.Value2 {
				folders = append(folders, stars)
			}
		}

		want := rating / 20
		if want == 0 {
			want = 1
		}
		assert.Equal(t, []int{want}, folders, "rating %d", rating)
	}
}
