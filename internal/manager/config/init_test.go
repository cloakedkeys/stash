package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/knadh/koanf/v2"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUILocationFlag(t *testing.T) {
	original := pflag.CommandLine
	t.Cleanup(func() { pflag.CommandLine = original })
	ui := original.Lookup("ui-location")
	require.NotNil(t, ui)
	for _, flag := range []string{"--ui-location", "-u"} {
		t.Run(flag, func(t *testing.T) {
			pflag.CommandLine = pflag.NewFlagSet("stash", pflag.ContinueOnError)
			pflag.StringP(ui.Name, ui.Shorthand, ui.DefValue, ui.Usage)
			dir := filepath.Join(t.TempDir(), "custom ui")
			require.NoError(t, pflag.CommandLine.Parse([]string{flag, dir}))

			cfg := &Config{main: koanf.New("."), overrides: koanf.New(".")}
			require.NoError(t, cfg.main.Set(UILocation, "saved"))
			cfg.loadFromCommandLine()
			assert.Equal(t, dir, cfg.GetUILocation())
			assert.Equal(t, "saved", cfg.main.String(UILocation))
		})
	}
}

func TestLoadFromEnvEmpty(t *testing.T) {
	for name, key := range envBinds {
		t.Run(name, func(t *testing.T) {
			t.Setenv("STASH_"+strings.ToUpper(name), "")

			for _, source := range []string{"unset", "config", "command line"} {
				t.Run(source, func(t *testing.T) {
					cfg := &Config{main: koanf.New("."), overrides: koanf.New(".")}
					want := ""
					if source != "unset" {
						want = "configured-value"
						require.NoError(t, cfg.main.Set(key, want))
					}
					if source == "command line" {
						want = "flag-value"
						require.NoError(t, cfg.overrides.Set(key, want))
					}

					cfg.loadFromEnv()

					assert.Equal(t, source == "command line", cfg.HasOverride(key))
					assert.Equal(t, want, cfg.getString(key))
				})
			}
		})
	}
}

func TestLoadFromEnvEmptyDatabaseUsesDefault(t *testing.T) {
	t.Setenv("STASH_DATABASE", "")
	cfg := &Config{main: koanf.New("."), overrides: koanf.New(".")}
	cfg.SetConfigFile(filepath.Join(t.TempDir(), "config.yml"))
	cfg.loadFromEnv()
	cfg.setDefaultValues()

	assert.Equal(t, cfg.GetDefaultDatabaseFilePath(), cfg.GetDatabasePath())
	assert.False(t, cfg.HasOverride(Database))
}

func TestLoadFromEnvNonEmpty(t *testing.T) {
	for name, key := range envBinds {
		t.Run(name, func(t *testing.T) {
			// Only the empty string is ignored; false, zero and whitespace remain values.
			for _, value := range []string{"env-value", "false", "0", " "} {
				t.Run(value, func(t *testing.T) {
					t.Setenv("STASH_"+strings.ToUpper(name), value)
					cfg := &Config{main: koanf.New("."), overrides: koanf.New(".")}
					require.NoError(t, cfg.main.Set(key, "configured-value"))
					require.NoError(t, cfg.overrides.Set(key, "flag-value"))

					cfg.loadFromEnv()

					assert.True(t, cfg.HasOverride(key))
					assert.Equal(t, value, cfg.getString(key))
				})
			}
		})
	}
}

func TestDisableCustomizationsAtStart(t *testing.T) {
	original := pflag.CommandLine
	t.Cleanup(func() { pflag.CommandLine = original })
	flag := original.Lookup("disable-customizations")
	require.NotNil(t, flag)

	tests := []struct {
		name  string
		args  []string
		env   string
		saved bool
		want  bool
		// true if it can't be turned off in the settings
		wantOverride bool
	}{
		{"nothing set", nil, "", false, false, false},
		{"turned on in the settings", nil, "", true, true, false},
		{"flag", []string{"--disable-customizations"}, "", false, true, true},
		{"flag, off", []string{"--disable-customizations=false"}, "", true, true, false},
		{"environment", nil, "true", false, true, true},
		{"environment, as a number", nil, "1", false, true, true},
		{"flag, with the environment off", []string{"--disable-customizations"}, "false", false, true, true},
		{"environment, off", nil, "false", false, false, false},
		{"environment, off, turned on in the settings", nil, "false", true, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pflag.CommandLine = pflag.NewFlagSet("stash", pflag.ContinueOnError)
			pflag.Bool(flag.Name, false, flag.Usage)
			require.NoError(t, pflag.CommandLine.Parse(tt.args))
			t.Setenv("STASH_DISABLE_CUSTOMIZATIONS", tt.env)

			cfg := &Config{main: koanf.New("."), overrides: koanf.New(".")}
			require.NoError(t, cfg.main.Set(DisableCustomizations, tt.saved))
			cfg.initOverrides()

			assert.Equal(t, tt.want, cfg.GetDisableCustomizations())
			assert.Equal(t, tt.wantOverride, cfg.HasOverride(DisableCustomizations))
			// the config file keeps the choice from the settings
			assert.Equal(t, tt.saved, cfg.main.Bool(DisableCustomizations))
		})
	}
}
