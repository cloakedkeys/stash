//go:build !windows

package fsutil

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Such as /dev/null
func TestReplaceFileKeepsSpecialFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe")
	require.NoError(t, syscall.Mkfifo(path, 0600))
	assert.ErrorIs(t, ReplaceFile(path, []byte("new"), 0600), ErrNotReplaceable)
	info, err := os.Lstat(path)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeNamedPipe)
}

func TestReplaceFileInReadOnlyDirectory(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write everywhere")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0600))
	require.NoError(t, os.Chmod(dir, 0500))
	defer func() { _ = os.Chmod(dir, 0700) }()

	assert.ErrorIs(t, ReplaceFile(path, []byte("new"), 0600), ErrNotReplaceable)
	assert.ErrorIs(t, WriteCopy(path, path+".copy", []byte("old"), 0600), ErrNoNewFiles)
}
