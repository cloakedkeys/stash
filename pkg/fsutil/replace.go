package fsutil

import (
	"crypto/rand"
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

// ErrNoNewFiles is returned if no file can be created in a directory, because of
// its permissions or a filesystem that's read-only.
var ErrNoNewFiles = errors.New("can't create files in the directory")

// ReplaceFile replaces the contents of a file, or creates it. If it's
// interrupted, by a crash or a power cut, the file has either its old or its
// new contents, and never a part of them. If it fails, nothing is changed.
func ReplaceFile(path string, data []byte, perm fs.FileMode) error {
	// replace the file rather than a link to it
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	} else if _, err := os.Lstat(path); err == nil {
		// writing it creates the file that the link points to
		return fmt.Errorf("%w: it's a link to a file that doesn't exist", ErrNotReplaceable)
	}

	// such as a device
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%w: it isn't a regular file", ErrNotReplaceable)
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
	f, err := createLike(original, path, perm)
	if err != nil {
		return err
	}
	return writeAndClose(f, data)
}

// writeAndClose writes data to the new file f. The file is removed if it fails.
func writeAndClose(f *os.File, data []byte) (err error) {
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()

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
	tmpName := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp-"+rand.Text())
	tmp, err := createLike(original, tmpName, perm)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) || isReadOnly(err) {
			err = fmt.Errorf("%w: %w: %w", ErrNotReplaceable, ErrNoNewFiles, err)
		}
		return fmt.Errorf("creating temporary file: %w", err)
	}

	if err := writeAndClose(tmp, data); err != nil {
		return err
	}

	// a copy gets the permissions of the original, and not of the copy before
	replace := os.Rename
	if original == path {
		replace = replaceFile
	}
	if err := replace(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		if canWriteInstead(err) {
			err = fmt.Errorf("%w: %w", ErrNotReplaceable, err)
		}
		return fmt.Errorf("replacing file: %w", err)
	}

	return nil
}
