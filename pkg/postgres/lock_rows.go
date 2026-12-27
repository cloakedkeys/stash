package postgres

import (
	"context"
	"fmt"
)

// lockRows locks rows of a table until the end of the transaction, always in the
// same order. Something that reads an object to change or delete it afterwards
// has to do it first, or it doesn't see what another transaction changes
// in between.
//
// SQLite needs none of this: it writes one transaction at a time.
func lockRows(ctx context.Context, table string, ids []int) error {
	if len(ids) == 0 {
		return nil
	}

	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	if _, err := dbWrapper.Exec(ctx, "SELECT id FROM "+table+" WHERE id IN "+getInBinding(len(ids))+" ORDER BY id FOR UPDATE", args...); err != nil {
		return fmt.Errorf("locking %s: %w", table, err)
	}
	return nil
}
