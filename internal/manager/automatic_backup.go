package manager

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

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

	backupTimeFormat = "20060102_150405"
)

// backupNameRegexp matches the end of the names that the databases use: the
// version of the database, the time, and the ending for PostgreSQL.
var backupNameRegexp = regexp.MustCompile(`^(.+)\.\d+\.(\d{8}_\d{6})(\.dump)?$`)

// Several requests can change plugins at the same time.
var automaticBackupMutex sync.Mutex

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

type backupFile struct {
	path string
	time time.Time
}

// find returns the backups of this kind for a database, the newest first.
// example is a name that the database would use now.
func (k automaticBackup) find(dir, example string) ([]backupFile, error) {
	want := backupNameRegexp.FindStringSubmatch(example)
	if want == nil {
		return nil, fmt.Errorf("unexpected backup name %q", example)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var ret []backupFile
	for _, e := range entries {
		m := backupNameRegexp.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() || m[1] != string(k)+"."+want[1] || m[3] != want[3] {
			continue
		}

		t, err := time.ParseInLocation(backupTimeFormat, m[2], time.Local)
		if err != nil {
			continue
		}
		ret = append(ret, backupFile{path: filepath.Join(dir, e.Name()), time: t})
	}

	slices.SortFunc(ret, func(a, b backupFile) int { return b.time.Compare(a.time) })
	return ret, nil
}

// lastBackup returns the time of the newest backup, or zero if there's none. It
// ignores backups from the future, in case the clock was wrong. Otherwise there
// wouldn't be another one until then.
func lastBackup(files []backupFile, now time.Time) time.Time {
	for _, f := range files {
		if !f.time.After(now) {
			return f.time
		}
	}
	return time.Time{}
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
	const unfinished = ".tmp"
	want := backupNameRegexp.FindStringSubmatch(example)
	entries, err := os.ReadDir(dir)
	if err != nil || want == nil {
		return
	}

	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), unfinished)
		m := backupNameRegexp.FindStringSubmatch(name)
		if !ok || m == nil || !e.Type().IsRegular() || m[1] != string(k)+"."+want[1] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			logger.Warnf("could not delete unfinished backup: %v", err)
		}
	}
}

func (s *Manager) automaticBackupDirectory() (string, error) {
	dir := s.Config.GetBackupDirectoryPathOrDefault()
	if dir == "" {
		dir = "."
	}
	if err := fsutil.EnsureDir(dir); err != nil {
		return "", fmt.Errorf("could not create backup directory %v: %w", dir, err)
	}
	return dir, nil
}

// backupAutomatically makes a backup of the database, without the blobs, then
// deletes older ones of the same kind.
func (s *Manager) backupAutomatically(kind automaticBackup) error {
	automaticBackupMutex.Lock()
	defer automaticBackupMutex.Unlock()

	dir, err := s.automaticBackupDirectory()
	if err != nil {
		return err
	}

	name := s.Database.DatabaseBackupPath("")
	path := filepath.Join(dir, string(kind)+"."+name)
	kind.deleteUnfinished(dir, name)
	// SQLite makes it beside the database first
	if db := s.Database.DatabasePath(); isRegularFile(db) {
		kind.deleteUnfinished(filepath.Dir(db), name)
	}

	if err := s.Database.Backup(path); err != nil {
		return err
	}
	logger.Infof("Backed up the database to %s", path)

	files, err := kind.find(dir, name)
	if err != nil {
		return err
	}
	deleteOldBackups(files, s.Config.GetAutomaticBackupKeep())
	return nil
}

// BackupBeforePlugins makes a backup of the database if the setting for backups
// before installing or updating plugins is on.
func (s *Manager) BackupBeforePlugins() error {
	if !s.Config.GetBackupBeforePlugins() {
		return nil
	}

	logger.Info("Backing up the database before changing plugins")
	return s.backupAutomatically(pluginBackup)
}

// scheduledBackupDue returns true if the last scheduled backup is older than the
// interval in the settings. The files of the backups are the only record of it.
func (s *Manager) scheduledBackupDue(now time.Time) (bool, error) {
	interval := time.Duration(s.Config.GetScheduledBackupHours()) * time.Hour
	if interval <= 0 || s.Config.IsNewSystem() || s.Database.Ready() != nil {
		return false, nil
	}

	dir, err := s.automaticBackupDirectory()
	if err != nil {
		return false, err
	}
	files, err := scheduledBackup.find(dir, s.Database.DatabaseBackupPath(""))
	if err != nil {
		return false, err
	}

	return now.Sub(lastBackup(files, now)) >= interval, nil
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
		case now := <-ticker.C:
			if now.Before(retryAt) {
				continue
			}

			due, err := s.scheduledBackupDue(now)
			if err == nil && due {
				err = s.JobManager.AddAndWait(ctx, "Backing up database...", job.MakeJobExec(func(context.Context, *job.Progress) error {
					return s.backupAutomatically(scheduledBackup)
				}))
			}
			if err != nil && ctx.Err() == nil {
				logger.Errorf("scheduled backup failed: %v", err)
				retryAt = now.Add(backupRetryInterval)
			}
		}
	}
}
