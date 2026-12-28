package postgres

import "strings"

// tiedCollation is like naturalCollation, but it finds names that differ only in
// capitals equal, so that the next sort orders them, as NATURAL_CI_TIED does on
// SQLite. tieKey doesn't use these keys: SQLite doesn't either.
const tiedCollation = `COLLATE natural_ci_tied`

// sortBeforeAnother returns the ORDER BY clause of a sort that's followed by
// another one. Only its first key stays: the others are for items that it ranks
// the same, and the next sort is for those.
func sortBeforeAnother(sort string) string {
	return " ORDER BY " + strings.TrimSpace(strings.Replace(sortKeys(sort)[0], naturalCollation, tiedCollation, 1))
}
