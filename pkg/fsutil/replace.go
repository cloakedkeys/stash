package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ReplaceFile replaces the contents of a file, or creates it. If it's
// interrupted, by a crash or a power cut, the file has either its old or its
// new contents, and never a part of them.
//
// It needs to create another file in the same directory, and fails without
// changing anything if it can't, or if the file can't be replaced. A file that
// is mounted into a container on its own is an example for that.
func ReplaceFile(path string, data []byte, perm fs.FileMode) (err error) {
	// replace the file rather than a link to it
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("creating temporary file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("writing temporary file: %w", err)
	}

	if err := copyOwner(path, tmp); err != nil {
		return fmt.Errorf("keeping the owner of the file: %w", err)
	}

	// some filesystems don't have permissions, such as network mounts
	_ = tmp.Chmod(perm)

	// without this, the new name can be on the disk before the contents
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("writing temporary file to the disk: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temporary file: %w", err)
	}

	if err := replaceFile(tmp.Name(), path); err != nil {
		return fmt.Errorf("replacing file: %w", err)
	}

	return nil
}
