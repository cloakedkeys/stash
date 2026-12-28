package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/posflag"
	"github.com/knadh/koanf/v2"
	"github.com/spf13/pflag"

	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models/paths"
)

type flagStruct struct {
	configFilePath string
	nobrowser      bool
}

var (
	flags flagStruct

	homeDir, _ = os.UserHomeDir()

	// map of env vars to config keys
	envBinds = map[string]string{
		"host":          Host,
		"port":          Port,
		"external_host": ExternalHost,
		"generated":     Generated,
		"metadata":      Metadata,
		"blobs":         BlobsPath,
		"cache":         Cache,
		"database":      Database,
		"stash":         Stash,
		"ui":            UILocation,
		"public_access": PublicAccess,

		"disable_customizations": DisableCustomizations,
	}
)

var errConfigNotFound = errors.New("config file not found")

func init() {
	pflag.IP("host", net.IPv4(0, 0, 0, 0), "ip address for the host")
	pflag.Int("port", 9999, "port to serve from")
	pflag.StringVarP(&flags.configFilePath, "config", "c", "", "config file to use")
	pflag.BoolVar(&flags.nobrowser, "nobrowser", false, "Don't open a browser window after launch")
	pflag.StringP("ui-location", "u", "", "path to the webui")
	pflag.Bool("disable-customizations", false, "start in troubleshooting mode, without web interface plugins and custom CSS, JavaScript and locales")
}

// Called at startup
func Initialize() (*Config, error) {
	cfg := &Config{
		main:      koanf.New("."),
		overrides: koanf.New("."),
	}

	cfg.initOverrides()

	err := cfg.initConfig()
	if err != nil {
		return nil, err
	}

	if cfg.isNewSystem {
		if cfg.Validate() == nil {
			// system has been initialised by the environment
			cfg.isNewSystem = false
		}

		cfg.setNewSystemDefaults()
	}

	if !cfg.isNewSystem {
		cfg.setExistingSystemDefaults()

		err := cfg.SetInitialConfig()
		if err != nil {
			return nil, err
		}

		// before writing, so that an incomplete file stays as it is
		err = cfg.Validate()
		if err != nil {
			return nil, err
		}
		if err := cfg.initialisePublicWhitelist(); err != nil {
			return nil, fmt.Errorf("error initializing public access whitelist: %w", err)
		}

		err = cfg.Write()
		if err != nil {
			return nil, err
		}
	}

	if err := cfg.initialisePublicWhitelist(); err != nil {
		return nil, fmt.Errorf("error initializing public access whitelist: %w", err)
	}

	instance = cfg
	return instance, nil
}

// Called by tests to initialize an empty config
func InitializeEmpty() *Config {
	cfg := &Config{
		main:      koanf.New("."),
		overrides: koanf.New("."),
	}
	instance = cfg
	return instance
}

func (i *Config) loadFromCommandLine() {
	v := i.overrides

	if err := v.Load(posflag.ProviderWithFlag(pflag.CommandLine, ".", v, func(f *pflag.Flag) (string, interface{}) {
		// ignore flags that have not been changed
		if !f.Changed {
			return "", nil
		}

		key := f.Name
		if key == "ui-location" {
			key = UILocation
		}
		return key, posflag.FlagVal(pflag.CommandLine, f)
	}), nil); err != nil {
		logger.Errorf("failed to load flags: %v", err)
	}
}

func (i *Config) loadFromEnv() {
	v := i.overrides

	if err := v.Load(env.ProviderWithValue("STASH_", ".", func(key, value string) (string, interface{}) {
		// Match unset environment variables so config values and defaults still apply.
		if value == "" {
			return "", nil
		}

		key = strings.ToLower(strings.TrimPrefix(key, "STASH_"))
		if newKey, ok := envBinds[key]; ok {
			return newKey, value
		}

		return "", nil
	}), nil); err != nil {
		logger.Errorf("failed to load envs: %v", err)
	}
}

func (i *Config) initOverrides() {
	i.loadFromCommandLine()
	i.loadFromEnv()

	// Either of them turns it on, even if the environment has false.
	if disable, err := pflag.CommandLine.GetBool("disable-customizations"); err == nil && disable {
		_ = i.overrides.Set(DisableCustomizations, true)
	}

	// An override with false would block the button in the settings.
	if !i.overrides.Bool(DisableCustomizations) {
		i.overrides.Delete(DisableCustomizations)
	}
}

func (i *Config) initConfig() error {
	configFile := ""
	envConfigFile := os.Getenv("STASH_CONFIG_FILE")

	if flags.configFilePath != "" {
		configFile = flags.configFilePath
	} else if envConfigFile != "" {
		configFile = envConfigFile
	}

	if configFile != "" {
		exists, err := fsutil.FileExists(configFile)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			// it may exist, so this must not become a new system
			return fmt.Errorf("could not read config file %q: %w", configFile, err)
		}

		if err == nil && !exists {
			return fmt.Errorf("the config file %q is a directory", configFile)
		}

		// if file does not exist, assume it is a new system
		if !exists {
			i.isNewSystem = true
			i.SetConfigFile(configFile)
			if previous := configFile + previousConfigSuffix; isRegularFile(previous) {
				// logged later, since the log isn't ready yet
				i.recoveryMessage = fmt.Sprintf("The config file %s is missing. To use its previous version, stop Stash and rename %s.", configFile, previous)
			}

			if err := checkNewConfigPath(configFile); err != nil {
				return fmt.Errorf(`could not write to provided config path "%s": %v`, configFile, err)
			}

			return nil
		} else {
			// load from provided config file
			if err := i.loadFirstFromFiles([]string{configFile}); err != nil {
				return err
			}
		}
	} else {
		// load from default locations
		if err := i.loadFirstFromFiles(defaultConfigLocations()); err != nil {
			if errors.Is(err, errConfigNotFound) {
				i.isNewSystem = true
				return nil
			}

			return err
		}
	}

	return nil
}

// defaultConfigLocations returns where the config file is looked for. The first
// one is used, so an existing installation stays where it is.
func defaultConfigLocations() []string {
	ret := []string{
		"config.yml",
		filepath.Join(homeDir, ".stash", "config.yml"),
	}

	if dir := paths.GetStashXDGDirectory(); dir != "" {
		ret = append(ret, filepath.Join(dir, "config.yml"))
	}

	return ret
}

// checkNewConfigPath returns an error if a file can't be created at path. It only
// removes a file that it has created itself.
func checkNewConfigPath(path string) error {
	mode := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	_, err := os.Lstat(path)
	isLink := err == nil
	if isLink {
		// the link exists, but not the file that it points to
		mode &^= os.O_EXCL
	}

	f, err := os.OpenFile(path, mode, configFilePerm)
	if err != nil {
		return err
	}
	f.Close()

	if isLink {
		// not the link
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
	}
	return os.Remove(path)
}

func (i *Config) loadFirstFromFiles(f []string) error {
	for _, ff := range f {
		exists, err := fsutil.FileExists(ff)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			// it may exist, so this must not become a new system
			return fmt.Errorf("could not read config file %q: %w", ff, err)
		}
		if exists {
			return i.load(ff)
		}
	}

	return errConfigNotFound
}
