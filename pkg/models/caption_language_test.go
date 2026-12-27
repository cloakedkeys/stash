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
	// old codes, and both for captions without a language
	assert.Equal(t, []string{"he", "heb", "iw"}, CaptionLanguageCodes("he"))
	assert.Equal(t, []string{"ji", "yi", "yid"}, CaptionLanguageCodes("yi"))
	assert.Equal(t, []string{"fil", "tgl", "tl"}, CaptionLanguageCodes("tl"))
	assert.Equal(t, []string{"00", "und"}, CaptionLanguageCodes("00"))
	// only has a three-letter code
	assert.Equal(t, []string{"haw"}, CaptionLanguageCodes("haw"))

	// the result is the same for each of the codes in it, for all of them
	for a := 'a'; a <= 'z'; a++ {
		for b := 'a'; b <= 'z'; b++ {
			all := CaptionLanguageCodes(string([]rune{a, b}))
			for _, code := range all {
				assert.Equal(t, all, CaptionLanguageCodes(code), code)
			}
		}
	}

	for _, code := range []string{"", "Klingon", "e"} {
		assert.Nil(t, CaptionLanguageCodes(code), code)
	}

	// both codes are the same language
	for iso3, b := range bibliographicLanguageCodes {
		assert.Equal(t, CaptionLanguageCodes(iso3), CaptionLanguageCodes(b), b)
		assert.GreaterOrEqual(t, len(CaptionLanguageCodes(b)), 3, b)
	}
}
