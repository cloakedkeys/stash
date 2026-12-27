package models

import (
	"slices"
	"strings"

	"golang.org/x/text/language"
)

// bibliographicLanguageCodes are the three-letter codes which are named after
// the English name of a language, by its other three-letter code. Subtitle
// files use both kinds.
var bibliographicLanguageCodes = map[string]string{
	"sqi": "alb", "hye": "arm", "eus": "baq", "mya": "bur", "zho": "chi",
	"ces": "cze", "nld": "dut", "fra": "fre", "kat": "geo", "deu": "ger",
	"ell": "gre", "isl": "ice", "mkd": "mac", "mri": "mao", "msa": "may",
	"fas": "per", "ron": "rum", "slk": "slo", "bod": "tib", "cym": "wel",
}

// oldLanguageCodes are codes which were replaced by another one, by the current
// two-letter code. Filipino is the standard form of Tagalog, and browsers show
// the same name for both.
var oldLanguageCodes = map[string][]string{
	"he": {"iw"},
	"id": {"in"},
	"jv": {"jw"},
	"ro": {"mo", "mol"},
	"tl": {"fil"},
	"yi": {"ji"},
}

// unknownLanguageCodes are for captions without a language: the code that Stash
// uses, and the standard one.
var unknownLanguageCodes = []string{"00", "und"}

// CaptionLanguageCodes returns all codes a caption in the same language can
// have, in lower case. For example cs, ces and cze for any of them.
// Returns nil if code isn't a language.
func CaptionLanguageCodes(code string) []string {
	code = strings.ToLower(strings.TrimSpace(code))
	if slices.Contains(unknownLanguageCodes, code) {
		return slices.Clone(unknownLanguageCodes)
	}

	known := code
	for iso3, b := range bibliographicLanguageCodes {
		if b == code {
			known = iso3
		}
	}

	base, err := language.ParseBase(known)
	if err != nil {
		return nil
	}

	short := base.String()
	for current, old := range oldLanguageCodes {
		if slices.Contains(old, code) || slices.Contains(old, short) {
			short = current
		}
	}
	if base, err = language.ParseBase(short); err != nil {
		return nil
	}

	iso3 := base.ISO3()
	ret := append([]string{code, short, iso3}, oldLanguageCodes[short]...)
	if b, ok := bibliographicLanguageCodes[iso3]; ok {
		ret = append(ret, b)
	}

	slices.Sort(ret)
	return slices.Compact(ret)
}
