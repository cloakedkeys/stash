package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/knadh/koanf/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestConfig(path string) *Config {
	cfg := &Config{main: koanf.New("."), overrides: koanf.New(".")}
	cfg.filePath = path
	return cfg
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func TestWriteKeepsPreviousConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	// the user's own file must not be touched
	require.NoError(t, os.WriteFile(path+".bak", []byte("mine"), 0600))

	cfg := newTestConfig(path)
	cfg.SetString(Database, "db")
	cfg.SetString(Generated, "one")
	require.NoError(t, cfg.Write())
	assert.NoFileExists(t, path+previousConfigSuffix, "there was no version before")

	cfg.SetString(Generated, "two")
	require.NoError(t, cfg.Write())
	assert.Equal(t, "database: db\ngenerated: two\n", read(t, path))
	assert.Equal(t, "database: db\ngenerated: one\n", read(t, path+previousConfigSuffix))

	// writing the same again doesn't lose the previous version
	require.NoError(t, cfg.Write())
	assert.Equal(t, "database: db\ngenerated: one\n", read(t, path+previousConfigSuffix))

	// a damaged file doesn't replace it either
	require.NoError(t, os.WriteFile(path, nil, 0600))
	cfg.SetString(Generated, "three")
	require.NoError(t, cfg.Write())
	assert.Equal(t, "database: db\ngenerated: three\n", read(t, path))
	assert.Equal(t, "database: db\ngenerated: one\n", read(t, path+previousConfigSuffix))

	assert.Equal(t, "mine", read(t, path+".bak"))
}

func TestLoadRecoversConfig(t *testing.T) {
	const good = "database: db\ngenerated: here\nstash:\n  - path: /videos\n"

	tests := []struct {
		name     string
		contents []byte
		previous string
		want     string
		// number of damaged files which are kept
		damaged int
		wantErr bool
	}{
		{"fine", []byte("database: db\ngenerated: new\n"), good, "new", 0, false},
		{"empty", nil, good, "here", 0, false},
		{"only zeros", bytes.Repeat([]byte{0}, 4096), good, "here", 1, false},
		{"cut off", []byte("database: db\ngenerated: he\nstash:\n  - path: \"/vid"), good, "here", 1, false},
		{"cut off between two settings", []byte("database: db\n"), good, "here", 1, false},
		{"incomplete, like its previous version", []byte("database: db\n"), "database: other\n", "", 0, false},
		// the default is used for the first, and metadata for the second
		{"database removed", []byte("generated: new\n"), good, "new", 0, false},
		{"from a very old version", []byte("database: db\nmetadata: old\n"), good, "", 0, false},
		{"empty without a previous version", nil, "", "", 0, false},
		{"damaged without a previous version", []byte("a: \"b"), "", "", 0, true},
		{"damaged with a damaged previous version", []byte("a: \"b"), "c: \"d", "", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yml")
			require.NoError(t, os.WriteFile(path, tt.contents, 0600))
			if tt.previous != "" {
				require.NoError(t, os.WriteFile(path+previousConfigSuffix, []byte(tt.previous), 0600))
			}

			cfg := newTestConfig("")
			err := cfg.load(path)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Equal(t, string(tt.contents), read(t, path), "the file isn't changed")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.getString(Generated))
			assert.Equal(t, path, cfg.GetConfigFile())

			damaged, err := filepath.Glob(path + damagedConfigSuffix + "*")
			require.NoError(t, err)
			assert.Len(t, damaged, tt.damaged)
			for _, d := range damaged {
				assert.Equal(t, string(tt.contents), read(t, d))
			}

			recovered := tt.previous != "" && tt.want == "here"
			assert.Equal(t, recovered, cfg.GetRecoveryMessage() != "")
		})
	}
}

// A file that can't be looked at isn't a new system. Setting one up would
// remove the file.
func TestUnreadableConfigIsNotANewSystem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(path, nil, 0600))
	original := flags.configFilePath
	t.Cleanup(func() { flags.configFilePath = original })
	// neither a file nor missing
	flags.configFilePath = filepath.Join(path, "config.yml") + string([]byte{0})

	cfg := newTestConfig("")
	assert.Error(t, cfg.initConfig())
	assert.False(t, cfg.IsNewSystem())
}

func initializeWith(t *testing.T, path string) (*Config, error) {
	t.Helper()
	original, originalInstance := flags.configFilePath, instance
	t.Cleanup(func() { flags.configFilePath, instance = original, originalInstance })
	flags.configFilePath = path
	return Initialize()
}

// The file is valid, but too short. Starting must neither fail nor overwrite the
// good version with it.
func TestStartWithCutOffConfig(t *testing.T) {
	const good = "database: db\ngenerated: here\n"
	const cutOff = "database: db\n"
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte(cutOff), 0600))
	require.NoError(t, os.WriteFile(path+previousConfigSuffix, []byte(good), 0600))

	cfg, err := initializeWith(t, path)
	require.NoError(t, err)
	assert.Equal(t, "here", cfg.getString(Generated))
	assert.NotEmpty(t, cfg.GetRecoveryMessage())
	assert.Equal(t, good, read(t, path+previousConfigSuffix))

	// with nothing to restore, the file stays as it is
	require.NoError(t, os.WriteFile(path, []byte(cutOff), 0600))
	require.NoError(t, os.Remove(path+previousConfigSuffix))
	_, err = initializeWith(t, path)
	assert.ErrorAs(t, err, &MissingConfigError{})
	assert.Equal(t, cutOff, read(t, path))
}

// The environment can have everything that's needed, but not the other settings.
func TestStartWithEmptyConfigAndEnvironment(t *testing.T) {
	t.Setenv("STASH_DATABASE", "env.sqlite")
	t.Setenv("STASH_GENERATED", "env")
	const good = "stash:\n  - path: /videos\n"
	for _, damaged := range []string{"", "\n \n", "{}\n", "# comment\n"} {
		path := filepath.Join(t.TempDir(), "config.yml")
		require.NoError(t, os.WriteFile(path, []byte(damaged), 0600))
		require.NoError(t, os.WriteFile(path+previousConfigSuffix, []byte(good), 0600))
		cfg, err := initializeWith(t, path)
		require.NoError(t, err)
		assert.Len(t, cfg.GetStashPaths(), 1, "%q", damaged)
		assert.Equal(t, good, read(t, path+previousConfigSuffix), "%q", damaged)
	}
}

func TestRecoveryDoesNotFollowLink(t *testing.T) {
	dir := t.TempDir()
	path, other := filepath.Join(dir, "config.yml"), filepath.Join(dir, "other")
	require.NoError(t, os.WriteFile(path, nil, 0600))
	require.NoError(t, os.WriteFile(other, []byte("database: x\ngenerated: other\n"), 0600))
	if err := os.Symlink(other, path+previousConfigSuffix); err != nil {
		t.Skipf("links aren't available: %v", err)
	}

	cfg := newTestConfig("")
	require.NoError(t, cfg.load(path))
	assert.Empty(t, cfg.getString(Generated))
	assert.Empty(t, cfg.GetRecoveryMessage())
}

func TestConfigPathIsDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.Mkdir(dir, 0755))
	_, err := initializeWith(t, dir)
	assert.ErrorContains(t, err, "is a directory")
	assert.DirExists(t, dir)
}

func TestWriteDoesNotFollowPreviousConfigLink(t *testing.T) {
	dir := t.TempDir()
	path, other := filepath.Join(dir, "config.yml"), filepath.Join(dir, "other")
	require.NoError(t, os.WriteFile(path, []byte("database: db\ngenerated: one\n"), 0600))
	require.NoError(t, os.WriteFile(other, []byte("mine"), 0600))
	if err := os.Symlink(other, path+previousConfigSuffix); err != nil {
		t.Skipf("links aren't available: %v", err)
	}

	cfg := newTestConfig(path)
	cfg.SetString(Generated, "two")
	require.NoError(t, cfg.Write())
	assert.Equal(t, "generated: two\n", read(t, path))
	assert.Equal(t, "mine", read(t, other))
}

func TestWriteUpdatesAllNames(t *testing.T) {
	dir := t.TempDir()
	path, second := filepath.Join(dir, "config.yml"), filepath.Join(dir, "second.yml")
	require.NoError(t, os.WriteFile(path, []byte("database: db\ngenerated: one\n"), 0600))
	require.NoError(t, os.Link(path, second))

	cfg := newTestConfig(path)
	cfg.SetString(Generated, "two")
	require.NoError(t, cfg.Write())
	assert.Equal(t, "generated: two\n", read(t, path))
	assert.Equal(t, "generated: two\n", read(t, second))
	assert.Equal(t, "database: db\ngenerated: one\n", read(t, path+previousConfigSuffix))
}

// A setting that keeps Stash from starting must not get into the good version.
func TestStartWithInvalidWhitelist(t *testing.T) {
	const good = "database: db\ngenerated: here\n"
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte("generated: here\npublic_whitelist:\n  - \"*\"\n"), 0600))
	_, err := initializeWith(t, path)
	require.Error(t, err)

	require.NoError(t, os.WriteFile(path+previousConfigSuffix, []byte(good), 0600))
	cfg, err := initializeWith(t, path)
	require.NoError(t, err)
	assert.NotEmpty(t, cfg.GetRecoveryMessage())
	assert.Equal(t, good, read(t, path+previousConfigSuffix))
}

func TestConfigPathIsLinkToMissingFile(t *testing.T) {
	dir := t.TempDir()
	path, target := filepath.Join(dir, "config.yml"), filepath.Join(dir, "real.yml")
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("links aren't available: %v", err)
	}

	cfg, err := initializeWith(t, path)
	require.NoError(t, err)
	assert.True(t, cfg.IsNewSystem())
	assert.NoFileExists(t, target)

	cfg.SetString(Generated, "here")
	require.NoError(t, cfg.Write())
	info, err := os.Lstat(path)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "still a link")
	assert.Contains(t, read(t, target), "generated: here")
}

func TestMissingConfigNamesPreviousVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	cfg, err := initializeWith(t, path)
	require.NoError(t, err)
	assert.Empty(t, cfg.GetRecoveryMessage())

	require.NoError(t, os.WriteFile(path+previousConfigSuffix, []byte("database: db\ngenerated: here\n"), 0600))
	cfg, err = initializeWith(t, path)
	require.NoError(t, err)
	assert.True(t, cfg.IsNewSystem())
	assert.Contains(t, cfg.GetRecoveryMessage(), path+previousConfigSuffix)
}
