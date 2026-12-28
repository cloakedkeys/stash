//go:build integration

package postgres

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A scene's performers stay, with empty credits, after the upgrade, and going
// back removes the credits and nothing else.
func TestScenePerformerCreditsMigration(t *testing.T) {
	config.InitializeEmpty()
	ctx := context.Background()
	db := NewDatabase()
	db.dbPath = migrationFixture(t)
	m, err := NewMigrator(db)
	require.NoError(t, err)
	defer m.Close()
	for version := uint(1); version < 38; version++ {
		require.NoErrorf(t, m.RunMigration(ctx, version), "schema %d", version)
	}
	for _, q := range []string{
		"INSERT INTO performers (id,name,created_at,updated_at) VALUES (901,'Existing performer',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
		"INSERT INTO tags (id,name,created_at,updated_at) VALUES (902,'Existing tag',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
		"INSERT INTO scenes (id,title,created_at,updated_at) VALUES (903,'Existing scene',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
		"INSERT INTO performers_scenes (performer_id,scene_id) VALUES (901,903)",
	} {
		_, err = m.conn.Exec(q)
		require.NoError(t, err, q)
	}

	require.NoError(t, m.RunMigration(ctx, 38))

	var row struct {
		PerformerID int            `db:"performer_id"`
		CreditedAs  sql.NullString `db:"credited_as"`
		Role        sql.NullString `db:"role"`
		Main        sql.NullBool   `db:"main"`
	}
	require.NoError(t, m.conn.Get(&row, "SELECT performer_id, credited_as, role, main FROM performers_scenes WHERE scene_id=903"))
	assert.Equal(t, 901, row.PerformerID)
	assert.False(t, row.CreditedAs.Valid)
	assert.False(t, row.Role.Valid)
	assert.False(t, row.Main.Valid)

	_, err = m.conn.Exec("INSERT INTO performers_scenes_tags (scene_id,performer_id,tag_id) VALUES (903,901,902)")
	require.NoError(t, err)

	migration, err := m.getMigrate()
	require.NoError(t, err)
	require.NoError(t, migration.Steps(-1))

	var count int
	require.NoError(t, m.conn.Get(&count, "SELECT count(*) FROM information_schema.tables WHERE table_schema=current_schema() AND table_name='performers_scenes_tags'"))
	assert.Zero(t, count)
	for _, column := range []string{"credited_as", "role", "main"} {
		require.NoError(t, m.conn.Get(&count, "SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='performers_scenes' AND column_name=$1", column))
		assert.Zero(t, count, column)
	}
	require.NoError(t, m.conn.Get(&count, "SELECT count(*) FROM performers_scenes WHERE scene_id=903 AND performer_id=901"))
	assert.Equal(t, 1, count)
}
