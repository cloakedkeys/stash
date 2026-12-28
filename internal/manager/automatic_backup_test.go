package manager

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/database"
)

func TestAutomaticBackupFiles(t *testing.T) {
	dir := t.TempDir()
	mine := []string{
		"scheduled.stash-go.sqlite.112.20260103_120000Z",
		"scheduled.stash-go.sqlite.112.20260102_120000Z",
		// from an older version
		"scheduled.stash-go.sqlite.97.20260101_120000Z",
	}
	others := []string{
		"stash-go.sqlite",
		"stash-go.sqlite.112.20250101_120000",
		"before-plugins.stash-go.sqlite.112.20250101_120000Z",
		// another database in the same directory
		"scheduled.other.sqlite.112.20250101_120000Z",
		"scheduled.postgres.32.20250101_120000Z.dump",
		// changed by the user
		"scheduled.stash-go.sqlite.112.20250101_120000Z.zip",
		"scheduled.stash-go.sqlite.112.20250101_120000Z keep",
		"my scheduled.stash-go.sqlite.112.20250101_120000Z",
		"scheduled.stash-go.sqlite.112.20259901_120000Z",
	}
	for _, name := range append(append([]string{}, mine...), others...) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0600))
	}
	require.NoError(t, os.Mkdir(filepath.Join(dir, "scheduled.stash-go.sqlite.112.20240101_120000Z"), 0755))

	now := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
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
	assert.Equal(t, []string{"before-plugins.stash-go.sqlite.112.20250101_120000Z"}, names(files))

	files, err = scheduledBackup.find(dir, "postgres.32.20260105_120000.dump", now)
	require.NoError(t, err)
	assert.Equal(t, []string{"scheduled.postgres.32.20250101_120000Z.dump"}, names(files))

	files, err = scheduledBackup.find(dir, "stash-go.sqlite.113.20260105_120000", now)
	require.NoError(t, err)
	deleteOldBackups(files, 5)
	deleteOldBackups(files, 0)
	deleteOldBackups(files, 2)
	assert.NoFileExists(t, filepath.Join(dir, mine[2]))
	for _, name := range append(mine[:2:2], others...) {
		assert.FileExists(t, filepath.Join(dir, name))
	}
}

// The clock was wrong: a backup from the future is neither the last one, nor does
// it count for the number to keep, or each new backup would be deleted.
func TestBackupsFromTheFuture(t *testing.T) {
	dir := t.TempDir()
	const future, last, older = "scheduled.stash-go.sqlite.112.20300101_120000Z", "scheduled.stash-go.sqlite.112.20260110_115900Z", "scheduled.stash-go.sqlite.112.20260109_120000Z"
	for _, name := range []string{future, last, older} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0600))
	}

	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	files, err := scheduledBackup.find(dir, "stash-go.sqlite.113.20260110_120000", now)
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Equal(t, now.Add(-time.Minute), files[0].time)

	deleteOldBackups(files, 1)
	assert.FileExists(t, filepath.Join(dir, future))
	assert.FileExists(t, filepath.Join(dir, last))
	assert.NoFileExists(t, filepath.Join(dir, older))
}

// At the end of daylight saving time, 1:10 comes after 1:50.
func TestBackupNameWithRepeatedHour(t *testing.T) {
	toronto, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Skip(err)
	}
	first := time.Date(2026, 11, 1, 5, 50, 0, 0, time.UTC).In(toronto)
	second := first.Add(20 * time.Minute)
	require.Equal(t, "01:50 01:10", first.Format("15:04")+" "+second.Format("15:04"))

	for _, example := range []string{"stash-go.sqlite.112.20261101_011000", "postgres.32.20261101_011000.dump"} {
		dir := t.TempDir()
		for _, at := range []time.Time{first, second} {
			name, err := scheduledBackup.nameAt(example, at)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0600))
		}
		files, err := scheduledBackup.find(dir, example, second)
		require.NoError(t, err)
		require.Len(t, files, 2)
		assert.True(t, files[0].time.Equal(second), "the newest one")
		assert.True(t, files[1].time.Equal(first))
	}
}

func TestDeleteUnfinishedBackups(t *testing.T) {
	dir := t.TempDir()
	keep := []string{
		"before-plugins.stash-go.sqlite.112.20260101_120000Z.tmp",
		"mine.tmp",
		"scheduled.other.sqlite.112.20260101_120000Z.tmp",
		"scheduled.stash-go.sqlite.112.20260101_120000Z",
		// PostgreSQL's ending, and not a date
		"scheduled.stash-go.sqlite.112.20260101_120000Z.dump.tmp",
		"scheduled.stash-go.sqlite.112.20259901_120000Z.tmp",
		"stash-go.sqlite.112.20260101_120000.tmp",
	}
	for _, name := range append([]string{"scheduled.stash-go.sqlite.111.20260102_120000Z.tmp"}, keep...) {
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

// The database is closed after this, but a queued task can still start.
func TestNoBackupAfterStopping(t *testing.T) {
	s := &Manager{}
	s.stopAutomaticBackups()

	// without a database, both would fail otherwise
	require.ErrorIs(t, s.backupAutomatically(pluginBackup), errBackupsStopped)
	due, err := s.scheduledBackupDue(time.Now())
	require.NoError(t, err)
	assert.False(t, due)
}

type openDatabase struct {
	database.Database
	backend database.DatabaseType
	path    string
	name    string
	backup  func(path string) error
}

func (d openDatabase) DatabaseBackend() database.DatabaseType { return d.backend }
func (d openDatabase) DatabasePath() string                   { return d.path }
func (d openDatabase) DatabaseBackupPath(string) string       { return d.name }
func (d openDatabase) Backup(path string) error               { return d.backup(path) }

// The settings can already have the path for the next start.
func TestAutomaticBackupDirectory(t *testing.T) {
	c := config.InitializeEmpty()
	dir := t.TempDir()
	c.SetConfigFile(filepath.Join(dir, "config", "config.yml"))
	c.SetString(config.Database, filepath.Join(dir, "next", "stash.sqlite"))

	s := &Manager{Config: c, Database: openDatabase{backend: database.SqliteBackend, path: filepath.Join(dir, "open", "stash.sqlite")}}
	got, err := s.automaticBackupDirectory()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "open"), got)

	for _, path := range []string{"postgres://user:secret@example.com/stash", "host=example.com password=secret sslrootcert=/etc/ssl/root.crt"} {
		s.Database = openDatabase{backend: database.PostgresBackend, path: path}
		got, err = s.automaticBackupDirectory()
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, "config"), got)
	}

	c.SetString(config.BackupDirectoryPath, filepath.Join(dir, "backups"))
	got, err = s.automaticBackupDirectory()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "backups"), got)
}

// A backup can take so long that one from the future is in the past afterwards.
func TestNewBackupIsKept(t *testing.T) {
	c := config.InitializeEmpty()
	dir := t.TempDir()
	c.SetString(config.BackupDirectoryPath, dir)
	c.SetInt(config.AutomaticBackupKeep, 1)

	const name = "stash-go.sqlite.112.20260110_120000"
	made := ""
	s := &Manager{Config: c, Database: openDatabase{backend: database.SqliteBackend, path: filepath.Join(dir, "stash-go.sqlite"), name: name, backup: func(path string) error {
		made = path
		between, err := pluginBackup.nameAt(name, time.Now().Add(time.Second))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, between), nil, 0600))
		time.Sleep(1100 * time.Millisecond)
		return os.WriteFile(path, nil, 0600)
	}}}
	require.NoError(t, s.backupAutomatically(pluginBackup))
	assert.FileExists(t, made)
}

// Everyone who can see the tasks can see their errors.
func TestBackupTaskErrorHasNoPath(t *testing.T) {
	require.NoError(t, backupTaskError(nil))
	err := backupTaskError(&os.PathError{Op: "mkdir", Path: "/private/backups", Err: os.ErrPermission})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "private")
}
