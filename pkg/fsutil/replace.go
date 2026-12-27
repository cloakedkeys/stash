package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrNotReplaceable is returned for files that can only be written directly.
// Examples are a file which is mounted into a container on its own, one in a
// directory that can't be written to, and one with several names (hard links).
var ErrNotReplaceable = errors.New("file can't be replaced")

// ReplaceFile replaces the contents of a file, or creates it. If it's
// interrupted, by a crash or a power cut, the file has either its old or its
// new contents, and never a part of them. If it fails, nothing is changed.
func ReplaceFile(path string, data []byte, perm fs.FileMode) error {
	// replace the file rather than a link to it
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	// replacing it would leave the old contents under its other names
	if several, err := hasSeveralNames(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	} else if several {
		return fmt.Errorf("%w: it has several names", ErrNotReplaceable)
	}

	return replaceWith(path, path, data, perm)
}

// WriteCopy writes data, the contents of the file original, to a file beside it.
// Only those who can read the original can read the copy. An existing copy is
// replaced, but nothing else, such as a link or a directory.
func WriteCopy(original, path string, data []byte, perm fs.FileMode) error {
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s isn't a regular file", path)
	}

	return replaceWith(original, path, data, perm)
}

// WriteNewCopy is like WriteCopy, but fails if there's anything at path.
func WriteNewCopy(original, path string, data []byte, perm fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	return writeAs(original, f, data, perm)
}

// writeAs writes data to the new file f, with the owner and permissions of the
// file original, and closes it. The file is removed if it fails.
func writeAs(original string, f *os.File, data []byte, perm fs.FileMode) (err error) {
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()

	// before there's something to read in it
	if err := copyAccess(original, f); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			err = fmt.Errorf("%w: %w", ErrNotReplaceable, err)
		}
		return fmt.Errorf("keeping the owner and permissions of the file: %w", err)
	}

	// some filesystems don't have permissions, such as network mounts
	_ = f.Chmod(perm)

	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("writing file: %w", err)
	}

	// without this, the new name can be on the disk before the contents
	if err := f.Sync(); err != nil {
		return fmt.Errorf("writing file to the disk: %w", err)
	}

	if err := f.Close(); err != nil {
		return fmt.Errorf("closing file: %w", err)
	}

	return nil
}

func replaceWith(original, path string, data []byte, perm fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		if errors.Is(err, fs.ErrPermission) || isReadOnly(err) {
			err = fmt.Errorf("%w: %w", ErrNotReplaceable, err)
		}
		return fmt.Errorf("creating temporary file: %w", err)
	}

	if err := writeAs(original, tmp, data, perm); err != nil {
		return err
	}

	if err := replaceFile(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		if canWriteInstead(err) {
			err = fmt.Errorf("%w: %w", ErrNotReplaceable, err)
		}
		return fmt.Errorf("replacing file: %w", err)
	}

	return nil
}
