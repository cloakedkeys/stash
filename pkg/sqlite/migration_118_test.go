//go:build integration

package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DF-7: migration 118 gives performers' other pictures a kind, which existing
// ones don't have, and adds studios' other pictures. Down takes both away
// again and keeps the performers' pictures.
func TestMigration118TypedPictures(t *testing.T) {
	ctx := context.Background()
	db := NewDatabase()
	db.dbPath = filepath.Join(t.TempDir(), "stash-go.sqlite")
	m, err := NewMigrator(db)
	require.NoError(t, err)
	defer m.Close()
	for version := uint(1); version < 118; version++ {
		require.NoErrorf(t, m.RunMigration(ctx, version), "schema %d", version)
	}
	for _, q := range []string{
		"INSERT INTO blobs (checksum, blob) VALUES ('a', NULL), ('b', NULL)",
		"INSERT INTO performers (id, name, created_at, updated_at) VALUES (1, 'one', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO performer_images (performer_id, image_blob, position) VALUES (1, 'a', 0), (1, 'b', 1)",
		"INSERT INTO studios (id, name, created_at, updated_at) VALUES (1, 'one', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
	} {
		_, err := m.conn.Exec(q)
		require.NoError(t, err, q)
	}

	require.NoError(t, m.RunMigration(ctx, 118))

	type row struct {
		Blob     string  `db:"image_blob"`
		Position int     `db:"position"`
		Kind     *string `db:"kind"`
	}
	var rows []row
	require.NoError(t, m.conn.Select(&rows, "SELECT image_blob, position, kind FROM performer_images ORDER BY position"))
	assert.Equal(t, []row{{"a", 0, nil}, {"b", 1, nil}}, rows)
	_, err = m.conn.Exec("INSERT INTO studio_images (studio_id, image_blob, position, kind) VALUES (1, 'a', 0, 'icon')")
	require.NoError(t, err)

	migration, err := m.getMigrate()
	require.NoError(t, err)
	require.NoError(t, migration.Steps(-1))
	var count int
	require.NoError(t, m.conn.Get(&count, "SELECT COUNT(*) FROM performer_images"))
	assert.Equal(t, 2, count)
	_, err = m.conn.Exec("SELECT kind FROM performer_images")
	assert.Error(t, err)
	_, err = m.conn.Exec("SELECT 1 FROM studio_images")
	assert.Error(t, err)
}
