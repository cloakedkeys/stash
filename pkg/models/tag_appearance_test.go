package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeTagColor(t *testing.T) {
	for in, want := range map[string]string{"": "", "  ": "", "#a1b2c3": "#a1b2c3", "#ABCDEF": "#abcdef", " #000000 ": "#000000"} {
		got, err := NormalizeTagColor(in)
		assert.NoError(t, err, in)
		assert.Equal(t, want, got)
	}
	for _, in := range []string{"red", "#fff", "a1b2c3", "#a1b2c3ff", "#gggggg", "#a1b2c3;}", "url(x)"} {
		_, err := NormalizeTagColor(in)
		assert.Error(t, err, in)
	}
}
