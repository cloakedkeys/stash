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

// CaptionLanguageCodes returns all codes a caption in the same language can
// have, in lower case. For example cs, ces and cze for any of them.
// Returns nil if code isn't a language.
func CaptionLanguageCodes(code string) []string {
	code = strings.ToLower(strings.TrimSpace(code))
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

	iso3 := base.ISO3()
	ret := []string{code, base.String(), iso3}
	if b, ok := bibliographicLanguageCodes[iso3]; ok {
		ret = append(ret, b)
	}

	slices.Sort(ret)
	return slices.Compact(ret)
}
