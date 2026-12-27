package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/knadh/koanf/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models/paths"
)

func TestDefaultConfigLocations(t *testing.T) {
	originalHome := homeDir
	t.Cleanup(func() { homeDir = originalHome })
	originalFile := flags.configFilePath
	flags.configFilePath = ""
	t.Cleanup(func() { flags.configFilePath = originalFile })
	t.Setenv("STASH_CONFIG_FILE", "")

	setup := func(t *testing.T) (work, home, xdg string) {
		work, home, xdg = t.TempDir(), t.TempDir(), t.TempDir()
		t.Chdir(work)
		homeDir = home
		t.Setenv("XDG_CONFIG_HOME", xdg)
		return work, filepath.Join(home, ".stash"), filepath.Join(xdg, "stash")
	}
	write := func(t *testing.T, dir string) {
		require.NoError(t, os.MkdirAll(dir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yml"), []byte("generated: "+filepath.Base(dir)+"\n"), 0600))
	}
	load := func(t *testing.T) *Config {
		cfg := &Config{main: koanf.New("."), overrides: koanf.New(".")}
		require.NoError(t, cfg.initConfig())
		return cfg
	}

	t.Run("none is a new system", func(t *testing.T) {
		_, _, xdg := setup(t)
		assert.True(t, load(t).IsNewSystem())
		assert.Equal(t, xdg, paths.GetNewStashDirectory())
	})

	t.Run("the XDG directory", func(t *testing.T) {
		_, _, xdg := setup(t)
		write(t, xdg)
		cfg := load(t)
		assert.False(t, cfg.IsNewSystem())
		assert.Equal(t, filepath.Join(xdg, "config.yml"), cfg.GetConfigFile())
	})

	t.Run("an existing installation stays in the home directory", func(t *testing.T) {
		_, home, xdg := setup(t)
		write(t, xdg)
		write(t, home)
		assert.Equal(t, filepath.Join(home, "config.yml"), load(t).GetConfigFile())
	})

	t.Run("or in the working directory", func(t *testing.T) {
		work, home, xdg := setup(t)
		write(t, xdg)
		write(t, home)
		write(t, work)
		assert.Equal(t, "config.yml", load(t).GetConfigFile())
	})

	for name, value := range map[string]string{"not set": "", "relative": "config"} {
		t.Run(name, func(t *testing.T) {
			setup(t)
			t.Setenv("XDG_CONFIG_HOME", value)
			assert.Len(t, defaultConfigLocations(), 2)
			assert.Equal(t, paths.GetStashHomeDirectory(), paths.GetNewStashDirectory())
		})
	}
}
