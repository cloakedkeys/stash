package postgres

import "strings"

// tiedCollation is the same collation as naturalCollation. It's written in
// another way for tieKey, which must not use these keys: SQLite doesn't either.
const tiedCollation = `collate "natural_ci"`

// sortBeforeAnother returns the ORDER BY clause of a sort that's followed by
// another one. Only its first key stays: the others are for items that it ranks
// the same, and the next sort is for those.
func sortBeforeAnother(sort string) string {
	return " ORDER BY " + strings.TrimSpace(strings.Replace(sortKeys(sort)[0], naturalCollation, tiedCollation, 1))
}
