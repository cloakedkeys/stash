package manager

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAutomaticBackupFiles(t *testing.T) {
	dir := t.TempDir()
	mine := []string{
		"scheduled.stash-go.sqlite.112.20260103_120000",
		"scheduled.stash-go.sqlite.112.20260102_120000",
		// from an older version
		"scheduled.stash-go.sqlite.97.20260101_120000",
	}
	others := []string{
		"stash-go.sqlite",
		"stash-go.sqlite.112.20250101_120000",
		"before-plugins.stash-go.sqlite.112.20250101_120000",
		// another database in the same directory
		"scheduled.other.sqlite.112.20250101_120000",
		"scheduled.postgres.32.20250101_120000.dump",
		// changed by the user
		"scheduled.stash-go.sqlite.112.20250101_120000.zip",
		"scheduled.stash-go.sqlite.112.20250101_120000 keep",
		"my scheduled.stash-go.sqlite.112.20250101_120000",
		"scheduled.stash-go.sqlite.112.20259901_120000",
	}
	for _, name := range append(append([]string{}, mine...), others...) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0600))
	}
	require.NoError(t, os.Mkdir(filepath.Join(dir, "scheduled.stash-go.sqlite.112.20240101_120000"), 0755))

	now := time.Date(2026, 1, 5, 12, 0, 0, 0, time.Local)
	names := func(files []backupFile) []string {
		var ret []string
		for _, f := range files {
			ret = append(ret, filepath.Base(f.path))
		}
		return ret
	}

	files, err := scheduledBackup.find(dir, "stash-go.sqlite.113.20260105_120000", now)
	require.NoError(t, err)
	assert.Equal(t, mine, names(files))

	files, err = pluginBackup.find(dir, "stash-go.sqlite.113.20260105_120000", now)
	require.NoError(t, err)
	assert.Equal(t, []string{"before-plugins.stash-go.sqlite.112.20250101_120000"}, names(files))

	files, err = scheduledBackup.find(dir, "postgres.32.20260105_120000.dump", now)
	require.NoError(t, err)
	assert.Equal(t, []string{"scheduled.postgres.32.20250101_120000.dump"}, names(files))

	files, err = scheduledBackup.find(dir, "stash-go.sqlite.113.20260105_120000", now)
	require.NoError(t, err)
	made := filepath.Join(dir, mine[0])
	deleteOldBackups(slices.Clone(files), made, 5)
	deleteOldBackups(slices.Clone(files), made, 0)
	deleteOldBackups(slices.Clone(files), made, 2)
	assert.NoFileExists(t, filepath.Join(dir, mine[2]))
	for _, name := range append(mine[:2:2], others...) {
		assert.FileExists(t, filepath.Join(dir, name))
	}
}

// The clock was wrong: a backup from the future is neither the last one, nor does
// it count for the number to keep, or each new backup would be deleted.
func TestBackupsFromTheFuture(t *testing.T) {
	dir := t.TempDir()
	const future, last, older = "scheduled.stash-go.sqlite.112.20300101_120000", "scheduled.stash-go.sqlite.112.20260110_115900", "scheduled.stash-go.sqlite.112.20260109_120000"
	for _, name := range []string{future, last, older} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0600))
	}

	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.Local)
	files, err := scheduledBackup.find(dir, "stash-go.sqlite.113.20260110_120000", now)
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Equal(t, now.Add(-time.Minute), files[0].time)

	deleteOldBackups(slices.Clone(files), filepath.Join(dir, last), 1)
	assert.FileExists(t, filepath.Join(dir, future))
	assert.FileExists(t, filepath.Join(dir, last))
	assert.NoFileExists(t, filepath.Join(dir, older))
}

// At the end of daylight saving time, 1:10 comes after 1:50.
func TestJustMadeBackupIsKept(t *testing.T) {
	dir := t.TempDir()
	const made, before = "before-plugins.stash-go.sqlite.112.20261101_011000", "before-plugins.stash-go.sqlite.112.20261101_015000"
	for _, name := range []string{made, before} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0600))
	}

	files, err := pluginBackup.find(dir, "stash-go.sqlite.112.20261101_011000", time.Date(2026, 11, 2, 0, 0, 0, 0, time.Local))
	require.NoError(t, err)
	deleteOldBackups(files, filepath.Join(dir, made), 1)
	assert.FileExists(t, filepath.Join(dir, made))
	assert.NoFileExists(t, filepath.Join(dir, before))
}

func TestDeleteUnfinishedBackups(t *testing.T) {
	dir := t.TempDir()
	keep := []string{
		"before-plugins.stash-go.sqlite.112.20260101_120000.tmp",
		"mine.tmp",
		"scheduled.other.sqlite.112.20260101_120000.tmp",
		"scheduled.stash-go.sqlite.112.20260101_120000",
		// PostgreSQL's ending, and not a date
		"scheduled.stash-go.sqlite.112.20260101_120000.dump.tmp",
		"scheduled.stash-go.sqlite.112.20259901_120000.tmp",
		"stash-go.sqlite.112.20260101_120000.tmp",
	}
	for _, name := range append([]string{"scheduled.stash-go.sqlite.111.20260102_120000.tmp"}, keep...) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0600))
	}

	scheduledBackup.deleteUnfinished(dir, "stash-go.sqlite.113.20260105_120000")
	var got []string
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		got = append(got, e.Name())
	}
	assert.ElementsMatch(t, keep, got)
}
