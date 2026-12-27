//go:build !windows

package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// hasSeveralNames returns true if the file has hard links.
func hasSeveralNames(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && !info.IsDir() && stat.Nlink > 1, nil
}

func isReadOnly(err error) bool {
	return errors.Is(err, syscall.EROFS)
}

// canWriteInstead returns true if a file can't be replaced because of what it
// is or where it is, and not because of a problem with the disk.
func canWriteInstead(err error) bool {
	for _, e := range []error{syscall.EBUSY, syscall.EXDEV, syscall.EPERM, syscall.EACCES} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// createLike creates a file, with the owner and group of the file original if
// there is one.
func createLike(original, path string, perm fs.FileMode) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return nil, err
	}

	if err := copyOwner(original, f); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("keeping the owner of the file: %w", err)
	}

	return f, nil
}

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
