//go:build integration

package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// waitUntilBlocked returns when another transaction waits for a lock. On SQLite
// it can't even start.
func waitUntilBlocked(t *testing.T) {
	t.Helper()
	if IsPostgresTest() == nil {
		return
	}
	assert.Eventually(t, func() bool {
		waiting := false
		assert.NoError(t, withTxn(func(ctx context.Context) error {
			_, rows, err := db.QuerySQL(ctx, "SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'", nil)
			waiting = len(rows) > 0
			return err
		}))
		return waiting
	}, 5*time.Second, 20*time.Millisecond, "the other transaction has to wait")
}
