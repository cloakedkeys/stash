//go:build integration

package sqlite

import (
	"context"
	"testing"

	"github.com/stashapp/stash/pkg/database"
	"github.com/stretchr/testify/require"
)

func TestPendingMigrationAllowsStartupReads(t *testing.T) {
	ctx := context.Background()
	db := NewDatabase()
	require.NoError(t, db.Open(ctx, createSchema100Database(t)))
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	var needed *database.MigrationNeededError
	_, err := db.Begin(ctx, true)
	require.ErrorAs(t, err, &needed)

	reader, release, err := db.WithDatabase(ctx)
	require.NoError(t, err)
	defer release()
	tx, err := db.Begin(reader, false)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Rollback(tx)) }()

	var name string
	require.NoError(t, dbWrapper.Get(tx, &name, "SELECT name FROM tags"))
	require.Equal(t, "kept", name)
}
