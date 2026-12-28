package sqlite

import (
	"strings"

	"github.com/WithoutPants/sortorder/casefolded"
)

const (
	naturalCollation = "COLLATE NATURAL_CI"
	// tiedCollation is like naturalCollation, but it finds names equal, so that
	// the next sort can order them. NATURAL_CI never does. That can't change,
	// since it would change the order of items with the same name.
	tiedCollation = "COLLATE NATURAL_CI_TIED"
)

func compareNaturalTied(a, b string) int {
	switch {
	case casefolded.NaturalLess(a, b):
		return -1
	case casefolded.NaturalLess(b, a):
		return 1
	default:
		return 0
	}
}

// sortBeforeAnother returns the ORDER BY clause of a sort that's followed by
// another one. Only its first key stays: the others are for items that it ranks
// the same, and the next sort is for those.
func sortBeforeAnother(sort string) string {
	return " ORDER BY " + strings.TrimSpace(strings.Replace(firstSortKey(sort), naturalCollation, tiedCollation, 1))
}

// firstSortKey returns the first key of an ORDER BY clause, up to the first
// comma that isn't inside brackets or quotes.
func firstSortKey(sort string) string {
	sort = strings.TrimPrefix(sort, " ORDER BY ")
	depth := 0
	quoted := false
	for i, c := range sort {
		switch {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ',' && depth == 0:
			return sort[:i]
		}
	}
	return sort
}
