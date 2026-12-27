package config

import (
	"bytes"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/fsutil"
)

// withFullDisk runs fn while no file can be larger than 64 KiB.
func withFullDisk(t *testing.T, fn func() error) error {
	signal.Ignore(syscall.SIGXFSZ)
	defer signal.Reset(syscall.SIGXFSZ)
	var limit syscall.Rlimit
	require.NoError(t, syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit))
	small := limit
	small.Cur = 64 << 10
	require.NoError(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &small))
	err := fn()
	require.NoError(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit))
	return err
}

// This one can only be written directly, and there's no room for a copy either.
func TestFailedWriteKeepsConfigWithSeveralNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	old := "database: db\ngenerated: " + strings.Repeat("o", 100<<10) + "\n"
	require.NoError(t, os.WriteFile(path, []byte(old), 0600))
	require.NoError(t, os.Link(path, path+".second"))

	cfg := newTestConfig(path)
	cfg.SetString(Generated, strings.Repeat("n", 100<<10))
	require.Error(t, withFullDisk(t, cfg.Write))
	assert.Equal(t, old, read(t, path))
}

// There's room, but something else is where the copy belongs.
func TestNoDirectWriteWithoutCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	const old = "database: db\ngenerated: old\n"
	require.NoError(t, os.WriteFile(path, []byte(old), 0600))
	require.NoError(t, os.Link(path, path+".second"))
	require.NoError(t, os.Mkdir(path+previousConfigSuffix, 0755))

	cfg := newTestConfig(path)
	cfg.SetString(Generated, "new")
	require.Error(t, cfg.Write())
	assert.Equal(t, old, read(t, path))
}

// A file that can't be written completely, as with a full disk, must not cost
// the old one.
func TestFailedWriteKeepsConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0600))

	err := withFullDisk(t, func() error {
		return writeFilePrivate(path, bytes.Repeat([]byte("n"), 100<<10))
	})

	require.Error(t, err)
	assert.NotErrorIs(t, err, fsutil.ErrNotReplaceable)
	assert.Equal(t, "old", read(t, path))
	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temporary files are left")
}
