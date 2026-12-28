package sqlite

import (
	"strings"

	"github.com/WithoutPants/sortorder/casefolded"

	"github.com/stashapp/stash/pkg/models"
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

// orderBy returns the ORDER BY clause of a list's sorts, the most important one
// first. key returns the clause of one sort and adds what it needs to the
// query.
func orderBy(sorts []models.FindSort, options sortOptions, key func(sort, direction string) (string, error)) (string, error) {
	var ret string
	for i, s := range sorts {
		// CVE-2024-32231 - ensure sort is in the list of allowed sorts
		if err := options.validateSort(s.Sort); err != nil {
			return "", err
		}

		k, err := key(s.Sort, s.GetDirection())
		if err != nil {
			return "", err
		}
		if i < len(sorts)-1 {
			k = sortBeforeAnother(k)
		}
		if i > 0 {
			k = ", " + strings.TrimPrefix(k, " ORDER BY ")
		}
		ret += k
	}
	return ret, nil
}

// sortBeforeAnother returns the ORDER BY clause of a sort that's followed by
// another one. Only its first key stays: the others are for items that it ranks
// the same, and the next sort is for those.
func sortBeforeAnother(sort string) string {
	return " ORDER BY " + strings.TrimSpace(strings.Replace(firstSortKey(sort), naturalCollation, tiedCollation, 1))
}

// firstSortKey returns the first key of an ORDER BY clause, up to the first
// comma that isn't inside brackets or quotes. A key "x IS NULL", which only
// puts empty values last, goes with the key after it.
func firstSortKey(sort string) string {
	sort = strings.TrimPrefix(sort, " ORDER BY ")
	depth := 0
	quoted := false
	start := 0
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
			if strings.HasSuffix(strings.ToUpper(strings.TrimSpace(sort[start:i])), " IS NULL") {
				start = i + 1
				continue
			}
			return sort[:i]
		}
	}
	return sort
}
