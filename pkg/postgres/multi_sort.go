package postgres

import (
	"strings"

	"github.com/stashapp/stash/pkg/models"
)

// tiedCollation is like naturalCollation, but it finds names that differ only in
// capitals equal, so that the next sort orders them, as NATURAL_CI_TIED does on
// SQLite. tieKey doesn't use these keys: SQLite doesn't either.
const tiedCollation = `COLLATE natural_ci_tied`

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
// the same, and the next sort is for those. A key "x IS NULL", which only puts
// empty values last, goes with the key after it.
func sortBeforeAnother(sort string) string {
	keys := sortKeys(sort)
	n := 1
	for n < len(keys) && strings.HasSuffix(strings.ToUpper(strings.TrimSpace(keys[n-1])), " IS NULL") {
		n++
	}
	return " ORDER BY " + strings.TrimSpace(strings.Replace(strings.Join(keys[:n], ","), naturalCollation, tiedCollation, 1))
}
