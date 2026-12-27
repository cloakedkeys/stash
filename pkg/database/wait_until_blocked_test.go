//go:build integration

package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// waitUntilBlocked returns when another transaction waits for a lock that the
// transaction of ctx holds. On SQLite the other one can't even start.
func waitUntilBlocked(ctx context.Context, t *testing.T) {
	t.Helper()
	if IsPostgresTest() == nil {
		return
	}
	assert.Eventually(t, func() bool {
		_, rows, err := db.QuerySQL(ctx, "SELECT 1 FROM pg_locks WHERE NOT granted AND pg_backend_pid() = ANY(pg_blocking_pids(pid))", nil)
		assert.NoError(t, err)
		return len(rows) > 0
	}, 10*time.Second, 20*time.Millisecond, "the other transaction has to wait for this one")
}
