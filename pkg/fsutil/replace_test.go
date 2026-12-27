package fsutil

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	for _, contents := range []string{"new file", "longer contents than before", "short"} {
		require.NoError(t, ReplaceFile(path, []byte(contents), 0600))
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, contents, string(got))
	}

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temporary files are left")
}

func TestReplaceFileKeepsLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere", "real.yml")
	link := filepath.Join(dir, "config.yml")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0755))
	require.NoError(t, os.WriteFile(target, []byte("old"), 0600))
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("links aren't available: %v", err)
	}

	require.NoError(t, ReplaceFile(link, []byte("new"), 0600))

	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "still a link")
	got, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "new", string(got))
}

func TestReplaceFileKeepsDanglingLink(t *testing.T) {
	link := filepath.Join(t.TempDir(), "config.yml")
	if err := os.Symlink("missing.yml", link); err != nil {
		t.Skipf("links aren't available: %v", err)
	}
	assert.ErrorIs(t, ReplaceFile(link, []byte("new"), 0600), ErrNotReplaceable)
	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "still a link")
}

func TestReplaceFileFailureChangesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing", "config.yml")
	assert.Error(t, ReplaceFile(path, []byte("new"), 0600))

	// a directory can't be replaced by a file
	path = filepath.Join(dir, "directory")
	require.NoError(t, os.Mkdir(path, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(path, "x"), nil, 0600))
	assert.Error(t, ReplaceFile(path, []byte("new"), 0600))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temporary files are left")
}

// Someone who reads the file at any moment gets one of the versions.
func TestReplaceFileWhileReading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	versions := [][]byte{bytes.Repeat([]byte("a"), 300_000), bytes.Repeat([]byte("b"), 500_000)}
	require.NoError(t, ReplaceFile(path, versions[0], 0600))

	stop := make(chan struct{})
	done := make(chan [2]int)
	go func() {
		var reads [2]int
		defer func() { done <- reads }()
		for {
			select {
			case <-stop:
				return
			default:
			}
			got, err := os.ReadFile(path)
			if err != nil {
				// Windows doesn't let anyone open a file while it's replaced
				if runtime.GOOS != "windows" {
					t.Errorf("reading: %v", err)
				}
				continue
			}
			switch {
			case bytes.Equal(got, versions[0]):
				reads[0]++
			case bytes.Equal(got, versions[1]):
				reads[1]++
			default:
				t.Errorf("read %d bytes", len(got))
				return
			}
		}
	}()

	replaced := 0
	for i := 0; i < 60; i++ {
		if err := ReplaceFile(path, versions[(i+1)%2], 0600); err == nil {
			replaced++
		} else if runtime.GOOS != "windows" {
			t.Errorf("replacing: %v", err)
		}
	}
	close(stop)
	reads := <-done
	assert.NotZero(t, reads[0])
	assert.NotZero(t, reads[1])
	assert.Greater(t, replaced, 1)
}

func TestCopiesReplaceNothingElse(t *testing.T) {
	dir := t.TempDir()
	original, path := filepath.Join(dir, "original"), filepath.Join(dir, "copy")
	require.NoError(t, os.WriteFile(original, []byte("o"), 0600))

	require.NoError(t, WriteNewCopy(original, path, []byte("one"), 0600))
	assert.ErrorIs(t, WriteNewCopy(original, path, []byte("two"), 0600), os.ErrExist)
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "one", string(got))

	require.NoError(t, os.Mkdir(filepath.Join(dir, "directory"), 0755))
	assert.Error(t, WriteCopy(original, filepath.Join(dir, "directory"), []byte("two"), 0600))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 3, "no temporary files are left")
}

func TestReplaceFileWithSeveralNames(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "one")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0600))
	require.NoError(t, os.Link(path, filepath.Join(dir, "two")))
	assert.ErrorIs(t, ReplaceFile(path, []byte("new"), 0600), ErrNotReplaceable)
}

func TestCopyIsNotADirectory(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "original")
	require.NoError(t, os.WriteFile(original, nil, 0600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "copy"), 0755))
	err := WriteCopy(original, filepath.Join(dir, "copy"), []byte("x"), 0600)
	assert.Error(t, err)
	assert.NotErrorIs(t, err, ErrNoNewFiles)
}
