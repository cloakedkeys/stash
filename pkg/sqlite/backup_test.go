package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A failed backup must not leave a file that looks like a good one.
func TestBackupIsCompleteOrMissing(t *testing.T) {
	names := func(dir string) (ret []string) {
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		for _, e := range entries {
			ret = append(ret, e.Name())
		}
		return ret
	}

	dir, other := t.TempDir(), t.TempDir()
	db := NewDatabase()
	require.NoError(t, db.Open(context.Background(), filepath.Join(dir, "stash.sqlite")))
	defer db.Close()

	for _, to := range []string{dir, other} {
		path := filepath.Join(to, "backup")
		require.NoError(t, db.Backup(path))
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(data[:16]), "SQLite format 3")
		assert.NoFileExists(t, path+".tmp")

		// never replaces one
		require.Error(t, db.Backup(path))
		again, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, data, again)
	}

	// each step fails: writing it, and moving it to a directory that's missing
	require.NoError(t, os.WriteFile(filepath.Join(dir, "x.tmp"), []byte("in the way"), 0600))
	before := names(dir)
	for _, to := range []string{dir, other} {
		require.Error(t, db.Backup(filepath.Join(to, "x")))
		assert.NoFileExists(t, filepath.Join(to, "x"))
	}
	data, err := os.ReadFile(filepath.Join(dir, "x.tmp"))
	require.NoError(t, err)
	assert.Equal(t, "in the way", string(data), "somebody else's file")
	require.Error(t, db.Backup(filepath.Join(other, "missing", "y")))
	assert.Equal(t, before, names(dir))
}
