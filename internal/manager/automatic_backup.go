package manager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/pkg/database"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
)

// automaticBackup is a kind of backup that Stash makes by itself. Its files
// start with its name, and only those are deleted when there are too many.
type automaticBackup string

const (
	scheduledBackup automaticBackup = "scheduled"
	pluginBackup    automaticBackup = "before-plugins"
)

const (
	backupCheckInterval = time.Minute
	// after a failure, such as a full disk
	backupRetryInterval = time.Hour

	// In UTC, unlike the names that the databases use. Otherwise one hour is there
	// twice at the end of daylight saving time.
	backupTimeFormat = "20060102_150405Z"
)

var (
	// databaseNameRegexp matches the names that the databases use: the name and the
	// version of the database, the time, and the ending for PostgreSQL.
	databaseNameRegexp = regexp.MustCompile(`^(.+)\.(\d+)\.\d{8}_\d{6}(\.dump)?$`)
	// backupNameRegexp matches the names of automatic backups.
	backupNameRegexp = regexp.MustCompile(`^(.+)\.\d+\.(\d{8}_\d{6}Z)(\.dump)?$`)
)

// Several requests can change plugins at the same time. It's also held while the
// database is used for a backup, see stopAutomaticBackups.
var automaticBackupMutex sync.Mutex

var (
	errBackupsStopped = errors.New("the server is shutting down")
	errBackupFailed   = errors.New("the reason is in the log")
)

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

type backupFile struct {
	path string
	time time.Time
}

// nameAt returns the name of a backup of this kind. example is a name that the
// database would use now.
func (k automaticBackup) nameAt(example string, now time.Time) (string, error) {
	m := databaseNameRegexp.FindStringSubmatch(example)
	if m == nil {
		return "", fmt.Errorf("unexpected backup name %q", example)
	}
	return fmt.Sprintf("%s.%s.%s.%s%s", k, m[1], m[2], now.UTC().Format(backupTimeFormat), m[3]), nil
}

// timeOf returns the time in the name of a backup of this kind for a database,
// or false if it isn't one. example is a name that the database would use now.
func (k automaticBackup) timeOf(name, example string) (time.Time, bool) {
	want := databaseNameRegexp.FindStringSubmatch(example)
	m := backupNameRegexp.FindStringSubmatch(name)
	if want == nil || m == nil || m[1] != string(k)+"."+want[1] || m[3] != want[3] {
		return time.Time{}, false
	}

	t, err := time.Parse(backupTimeFormat, m[2])
	return t, err == nil
}

// find returns the backups of this kind for a database, the newest first. It
// ignores backups from the future, in case the clock was wrong. Otherwise there
// wouldn't be another one until then, or new ones would be deleted as the oldest.
func (k automaticBackup) find(dir, example string, now time.Time) ([]backupFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var ret []backupFile
	for _, e := range entries {
		t, ok := k.timeOf(e.Name(), example)
		if !ok || !e.Type().IsRegular() || t.After(now) {
			continue
		}
		ret = append(ret, backupFile{path: filepath.Join(dir, e.Name()), time: t})
	}

	slices.SortFunc(ret, func(a, b backupFile) int { return b.time.Compare(a.time) })
	return ret, nil
}

// deleteOldBackups deletes all but the newest backups.
func deleteOldBackups(files []backupFile, keep int) {
	if keep < 1 || len(files) <= keep {
		return
	}

	for _, f := range files[keep:] {
		if err := os.Remove(f.path); err != nil {
			logger.Warnf("could not delete old backup: %v", err)
			continue
		}
		logger.Infof("Deleted old backup %s", f.path)
	}
}

// deleteUnfinished deletes parts of backups, which are left if Stash was stopped
// in the middle of one. No other backup of this kind may be running.
func (k automaticBackup) deleteUnfinished(dir, example string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	for _, e := range entries {
		name, unfinished := strings.CutSuffix(e.Name(), ".tmp")
		if _, ok := k.timeOf(name, example); !ok || !unfinished || !e.Type().IsRegular() {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			logger.Warnf("could not delete unfinished backup: %v", err)
		}
	}
}

func (s *Manager) automaticBackupDirectory() (string, error) {
	dir := s.Config.GetBackupDirectoryPath()
	if dir == "" {
		// Of the open database. Another one in the settings is only used after a
		// restart. PostgreSQL has a connection string instead of a file.
		if s.Database.DatabaseBackend() == database.PostgresBackend {
			dir = s.Config.GetConfigPath()
		} else {
			dir = filepath.Dir(s.Database.DatabasePath())
		}
	}
	if dir == "" {
		dir = "."
	}
	if err := fsutil.EnsureDir(dir); err != nil {
		return "", fmt.Errorf("could not create backup directory %v: %w", dir, err)
	}
	return dir, nil
}

// stopAutomaticBackups waits for a backup that's running. None starts after it.
func (s *Manager) stopAutomaticBackups() {
	automaticBackupMutex.Lock()
	defer automaticBackupMutex.Unlock()
	s.backupsStopped = true
}

// backupAutomatically makes a backup of the database, without the blobs, then
// deletes older ones of the same kind.
func (s *Manager) backupAutomatically(kind automaticBackup) error {
	automaticBackupMutex.Lock()
	defer automaticBackupMutex.Unlock()
	if s.backupsStopped {
		return errBackupsStopped
	}

	dir, err := s.automaticBackupDirectory()
	if err != nil {
		return err
	}

	name := s.Database.DatabaseBackupPath("")
	path := ""
	var started time.Time
	// the names only have seconds
	for path == "" || isRegularFile(path) {
		if path != "" {
			time.Sleep(100 * time.Millisecond)
		}
		started = time.Now()
		file, err := kind.nameAt(name, started)
		if err != nil {
			return err
		}
		path = filepath.Join(dir, file)
	}
	kind.deleteUnfinished(dir, name)
	// SQLite makes it beside the database first
	if db := s.Database.DatabasePath(); isRegularFile(db) {
		kind.deleteUnfinished(filepath.Dir(db), name)
	}

	if err := s.Database.Backup(path); err != nil {
		return err
	}
	logger.Infof("Backed up the database to %s", path)

	// Not the time now, or one with a time between could count as newer than this
	// one, if the clock was wrong before.
	files, err := kind.find(dir, name, started)
	if err != nil {
		return err
	}
	deleteOldBackups(files, s.Config.GetAutomaticBackupKeep())
	return nil
}

// backupTaskError logs why a backup failed, and returns the error for the task.
// Users who can't see the paths in the settings can see that one.
func backupTaskError(err error) error {
	if err == nil {
		return nil
	}
	logger.Errorf("could not back up the database: %v", err)
	return errBackupFailed
}

// BackupBeforePlugins makes a backup of the database if the setting for backups
// before installing or updating plugins is on.
func (s *Manager) BackupBeforePlugins() error {
	if !s.Config.GetBackupBeforePlugins() {
		return nil
	}

	logger.Info("Backing up the database before changing plugins")
	return backupTaskError(s.backupAutomatically(pluginBackup))
}

// scheduledBackupDue returns true if the last scheduled backup is older than the
// interval in the settings. The files of the backups are the only record of it.
func (s *Manager) scheduledBackupDue(now time.Time) (bool, error) {
	automaticBackupMutex.Lock()
	defer automaticBackupMutex.Unlock()
	if s.backupsStopped {
		return false, nil
	}

	hours := s.Config.GetScheduledBackupHours()
	if hours <= 0 || s.Config.IsNewSystem() || s.Database.Ready() != nil {
		return false, nil
	}

	dir, err := s.automaticBackupDirectory()
	if err != nil {
		return false, err
	}
	files, err := scheduledBackup.find(dir, s.Database.DatabaseBackupPath(""), now)
	if err != nil {
		return false, err
	}

	return len(files) == 0 || now.Sub(files[0].time).Hours() >= float64(hours), nil
}

// runScheduledBackups makes the backups until ctx is done. A backup waits for
// the tasks before it, so it can't run during an upgrade of the database.
func (s *Manager) runScheduledBackups(ctx context.Context) {
	ticker := time.NewTicker(backupCheckInterval)
	defer ticker.Stop()

	var retryAt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// not the time of the tick, which is old after waiting for a backup
			if time.Now().Before(retryAt) {
				continue
			}

			due, err := s.scheduledBackupDue(time.Now())
			if err == nil && due {
				err = s.JobManager.AddAndWait(ctx, "Backing up database...", job.MakeJobExec(func(context.Context, *job.Progress) error {
					// it may have been turned off while waiting for other tasks
					if due, err := s.scheduledBackupDue(time.Now()); err != nil || !due {
						return backupTaskError(err)
					}
					return backupTaskError(s.backupAutomatically(scheduledBackup))
				}))
			}
			if err != nil && ctx.Err() == nil {
				logger.Errorf("scheduled backup failed: %v", err)
				retryAt = time.Now().Add(backupRetryInterval)
			}
		}
	}
}
