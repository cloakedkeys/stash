//go:build integration

package postgres

import (
	"context"
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DF-8: the groups_galleries migration can be undone and done again, and its
// links go with their group or gallery.
func TestGroupGalleriesMigrationDownAndUp(t *testing.T) {
	ctx := context.Background()
	config.InitializeEmpty()
	db := NewDatabase()
	require.NoError(t, db.Open(ctx, migrationFixture(t)))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	conn := db.writeDB

	exists := func() bool {
		var n int
		require.NoError(t, conn.Get(&n, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'groups_galleries'"))
		return n == 1
	}
	run := func(file string) {
		body, err := migrationsBox.ReadFile("migrations/" + file)
		require.NoError(t, err)
		_, err = conn.Exec(string(body))
		require.NoError(t, err, file)
	}

	require.True(t, exists())
	run("40_group_galleries.down.sql")
	assert.False(t, exists())
	run("40_group_galleries.up.sql")
	require.True(t, exists())

	for _, q := range []string{
		"INSERT INTO groups (id, name, created_at, updated_at) VALUES (9001, 'g1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP), (9002, 'g2', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO galleries (id, title, created_at, updated_at) VALUES (9001, 'a', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP), (9002, 'b', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO groups_galleries (group_id, gallery_id, gallery_index) VALUES (9001, 9001, 300), (9002, 9001, NULL), (9002, 9002, 1)",
		"DELETE FROM groups WHERE id = 9001",
		"DELETE FROM galleries WHERE id = 9002",
	} {
		_, err := conn.Exec(q)
		require.NoError(t, err, q)
	}
	var left []int
	require.NoError(t, conn.Select(&left, "SELECT group_id FROM groups_galleries"))
	assert.Equal(t, []int{9002}, left)

	_, err := conn.Exec("INSERT INTO groups_galleries (group_id, gallery_id) VALUES (9002, 9001)")
	assert.Error(t, err, "a gallery is in a group once")
}
