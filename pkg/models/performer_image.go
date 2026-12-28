package models

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PerformerImage describes an alternate portrait without loading its bytes.
type PerformerImage struct {
	Checksum string `db:"image_blob"`
	Position int    `db:"position"`
	// Kind says what the picture is, such as "face". Nil if it has none.
	Kind *string `db:"kind"`
}

// MaxImageKindLength is the most characters a picture's kind can have.
const MaxImageKindLength = 32

// NormalizeImageKind returns the kind of a picture as it's stored: trimmed and
// lower-cased, or nil when it's empty. A kind has at most MaxImageKindLength
// characters: letters, digits, spaces, "-" and "_".
func NormalizeImageKind(kind *string) (*string, error) {
	if kind == nil {
		return nil, nil
	}
	ret := strings.ToLower(strings.TrimSpace(*kind))
	if ret == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(ret) > MaxImageKindLength {
		return nil, fmt.Errorf("a picture's kind can have at most %d characters", MaxImageKindLength)
	}
	for _, r := range ret {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '_' {
			return nil, fmt.Errorf("a picture's kind can only have letters, digits, spaces, - and _: %q", *kind)
		}
	}
	return &ret, nil
}
