package manager

import (
	"os"
	"path/filepath"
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

	names := func(files []backupFile) []string {
		var ret []string
		for _, f := range files {
			ret = append(ret, filepath.Base(f.path))
		}
		return ret
	}

	files, err := scheduledBackup.find(dir, "stash-go.sqlite.113.20260105_120000")
	require.NoError(t, err)
	assert.Equal(t, mine, names(files))

	files, err = pluginBackup.find(dir, "stash-go.sqlite.113.20260105_120000")
	require.NoError(t, err)
	assert.Equal(t, []string{"before-plugins.stash-go.sqlite.112.20250101_120000"}, names(files))

	files, err = scheduledBackup.find(dir, "postgres.32.20260105_120000.dump")
	require.NoError(t, err)
	assert.Equal(t, []string{"scheduled.postgres.32.20250101_120000.dump"}, names(files))

	files, err = scheduledBackup.find(dir, "stash-go.sqlite.113.20260105_120000")
	require.NoError(t, err)
	deleteOldBackups(files, 5)
	deleteOldBackups(files, 0)
	deleteOldBackups(files, 2)
	assert.NoFileExists(t, filepath.Join(dir, mine[2]))
	for _, name := range append(mine[:2:2], others...) {
		assert.FileExists(t, filepath.Join(dir, name))
	}
}

func TestLastBackup(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.Local)
	at := func(days int) backupFile { return backupFile{time: now.AddDate(0, 0, days)} }

	assert.True(t, lastBackup(nil, now).IsZero())
	assert.Equal(t, now.AddDate(0, 0, -1), lastBackup([]backupFile{at(-1), at(-2)}, now))
	assert.Equal(t, now.AddDate(0, 0, -2), lastBackup([]backupFile{at(300), at(-2)}, now), "the clock was wrong")
}

func TestDeleteUnfinishedBackups(t *testing.T) {
	dir := t.TempDir()
	keep := []string{
		"before-plugins.stash-go.sqlite.112.20260101_120000.tmp",
		"mine.tmp",
		"scheduled.other.sqlite.112.20260101_120000.tmp",
		"scheduled.stash-go.sqlite.112.20260101_120000",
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
	assert.Equal(t, keep, got)
}
