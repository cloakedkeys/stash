package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/v2"

	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/logger"
)

const (
	// previousConfigSuffix is for the version of the config file before the
	// last change. It isn't .bak, because users have their own files with it.
	previousConfigSuffix = ".previous"
	damagedConfigSuffix  = ".damaged-"

	// config files have passwords and keys
	configFilePerm = 0600
)

// rawConfig is the contents of a config file, as a provider for koanf.
type rawConfig []byte

func (c rawConfig) ReadBytes() ([]byte, error) { return c, nil }

func (c rawConfig) Read() (map[string]interface{}, error) {
	return nil, errors.New("rawConfig needs a parser")
}

// isCompleteConfig returns true if data has settings, and all that are needed to
// start, together with the environment and the defaults. A file that wasn't
// written completely is often empty, has only zeros, or ends too early. One that
// ends between two settings that aren't needed can't be told from a changed one.
func (i *Config) isCompleteConfig(path string, data []byte) bool {
	c := &Config{main: koanf.New("."), overrides: i.overrides, filePath: path}
	if err := c.main.Load(rawConfig(data), yaml.Parser()); err != nil || len(c.main.Keys()) == 0 {
		return false
	}
	c.setDefaultValues()
	return c.Validate() == nil && c.initialisePublicWhitelist() == nil
}

// writeConfigFile writes the config file, and keeps its previous version.
func (i *Config) writeConfigFile(path string, data []byte) error {
	current, err := os.ReadFile(path)
	if err == nil && bytes.Equal(current, data) {
		restrictPermissions(path)
		return nil
	}

	// never replace a good previous version with a damaged one
	var copyErr error
	if err == nil && i.isCompleteConfig(path, current) {
		if copyErr = fsutil.WriteCopy(path, path+previousConfigSuffix, current, configFilePerm); copyErr != nil {
			logger.Warnf("could not keep the previous version of the config file: %v", copyErr)
		}
	}

	if copyErr != nil && !errors.Is(copyErr, fsutil.ErrNoNewFiles) {
		// Such as with a full disk. Writing directly could then destroy the only
		// good version. Where there can't be a copy at all, like next to a file
		// that's mounted into a container, saving still has to work.
		return fsutil.ReplaceFile(path, data, configFilePerm)
	}
	return writeFilePrivate(path, data)
}

func writeFilePrivate(path string, data []byte) error {
	err := fsutil.ReplaceFile(path, data, configFilePerm)
	if !errors.Is(err, fsutil.ErrNotReplaceable) {
		// With any other error, such as a full disk, writing it directly would
		// destroy the file.
		return err
	}

	logger.Debugf("writing %s directly: %v", path, err)
	if err := os.WriteFile(path, data, configFilePerm); err != nil {
		return err
	}
	restrictPermissions(path)
	return nil
}

// restrictPermissions tightens the permissions of a file from an earlier
// version. It only logs a failure, since some filesystems (e.g. a network
// mount) don't support permissions.
func restrictPermissions(path string) {
	if err := os.Chmod(path, configFilePerm); err != nil {
		logger.Warnf("error setting permissions on %v: %v", path, err)
	}
}

func isRegularFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// recoverConfigFile restores the previous version of a config file that's empty
// or damaged. It returns what it did, or an empty string if the file is fine or
// if there's nothing to restore.
func (i *Config) recoverConfigFile(path string) (string, error) {
	current, err := os.ReadFile(path)
	if err != nil || i.isCompleteConfig(path, current) {
		// reading it again reports the error
		return "", nil
	}

	// it's never a link, unless somebody else made it
	if !isRegularFile(path + previousConfigSuffix) {
		return "", nil
	}

	previous, err := os.ReadFile(path + previousConfigSuffix)
	if err != nil || !i.isCompleteConfig(path, previous) {
		return "", nil
	}

	message := fmt.Sprintf("The config file %s was empty.", path)
	if len(current) > 0 {
		damaged := path + damagedConfigSuffix + time.Now().Format("20060102-150405.000")
		if err := fsutil.WriteNewCopy(path, damaged, current, configFilePerm); err != nil {
			return "", fmt.Errorf("keeping the damaged config file: %w", err)
		}
		message = fmt.Sprintf("The config file %s was damaged. It was kept as %s.", path, damaged)
	}

	if err := writeFilePrivate(path, previous); err != nil {
		return "", fmt.Errorf("restoring the previous config file: %w", err)
	}

	return message + " Its previous version is used, without the last change.", nil
}

// GetRecoveryMessage returns a message for the user if the config file had to
// be restored when starting. Otherwise, it's empty.
func (i *Config) GetRecoveryMessage() string {
	return i.recoveryMessage
}
