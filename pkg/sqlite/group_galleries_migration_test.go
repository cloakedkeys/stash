//go:build integration

package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DF-8: the groups_galleries migration can be undone and done again, and its
// links go with their group or gallery.
func TestGroupGalleriesMigrationDownAndUp(t *testing.T) {
	ctx := context.Background()
	db := NewDatabase()
	require.NoError(t, db.Open(ctx, filepath.Join(t.TempDir(), "stash-go.sqlite")))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	conn := db.writeDB

	exists := func() bool {
		var n int
		require.NoError(t, conn.Get(&n, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'groups_galleries'"))
		return n == 1
	}
	run := func(file string) {
		body, err := migrationsBox.ReadFile("migrations/" + file)
		require.NoError(t, err)
		_, err = conn.Exec(string(body))
		require.NoError(t, err, file)
	}

	require.True(t, exists())
	run("119_group_galleries.down.sql")
	assert.False(t, exists())
	run("119_group_galleries.up.sql")
	require.True(t, exists())

	for _, q := range []string{
		"INSERT INTO groups (id, name, created_at, updated_at) VALUES (1, 'g1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP), (2, 'g2', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO galleries (id, title, created_at, updated_at) VALUES (1, 'a', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP), (2, 'b', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO groups_galleries (group_id, gallery_id, gallery_index) VALUES (1, 1, 300), (2, 1, NULL), (2, 2, 1)",
		"DELETE FROM groups WHERE id = 1",
		"DELETE FROM galleries WHERE id = 2",
	} {
		_, err := conn.Exec(q)
		require.NoError(t, err, q)
	}
	var left []int
	require.NoError(t, conn.Select(&left, "SELECT group_id FROM groups_galleries"))
	assert.Equal(t, []int{2}, left)

	_, err := conn.Exec("INSERT INTO groups_galleries (group_id, gallery_id) VALUES (2, 1)")
	assert.Error(t, err, "a gallery is in a group once")
}
