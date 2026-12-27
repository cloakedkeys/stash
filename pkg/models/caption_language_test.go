package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCaptionLanguageCodes(t *testing.T) {
	for _, code := range []string{"cs", "ces", "cze", "CS"} {
		assert.Equal(t, []string{"ces", "cs", "cze"}, CaptionLanguageCodes(code), code)
	}
	assert.Equal(t, []string{"en", "eng"}, CaptionLanguageCodes("en"))
	// only has a three-letter code
	assert.Equal(t, []string{"fil"}, CaptionLanguageCodes("fil"))

	for _, code := range []string{"", "00", "Klingon", "e"} {
		assert.Nil(t, CaptionLanguageCodes(code), code)
	}

	// both codes are the same language
	for iso3, b := range bibliographicLanguageCodes {
		assert.Equal(t, CaptionLanguageCodes(iso3), CaptionLanguageCodes(b), b)
		assert.Len(t, CaptionLanguageCodes(b), 3, b)
	}
}
