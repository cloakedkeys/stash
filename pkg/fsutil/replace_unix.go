//go:build !windows

package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// copyOwner gives f the owner and group of the file at path, if there is one.
func copyOwner(path string, f *os.File) error {
	old, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}

	info, err := f.Stat()
	if err != nil {
		return err
	}

	from, ok := old.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	to, ok := info.Sys().(*syscall.Stat_t)
	if !ok || (from.Uid == to.Uid && from.Gid == to.Gid) {
		return nil
	}

	return f.Chown(int(from.Uid), int(from.Gid))
}

func replaceFile(from, to string) error {
	if err := os.Rename(from, to); err != nil {
		return err
	}

	// the new name is in the directory, which has to reach the disk as well.
	// The file is already replaced, so this isn't an error.
	if dir, err := os.Open(filepath.Dir(to)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}

	return nil
}
