package config

import (
	"bytes"
	"fmt"
	"os"
	"time"

	"github.com/knadh/koanf/parsers/yaml"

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

// isUsableConfig returns true if data has settings. A file that wasn't written
// completely is often empty, or has only zeros after a power cut.
func isUsableConfig(data []byte) bool {
	values, err := yaml.Parser().Unmarshal(data)
	return err == nil && len(values) > 0
}

// writeConfigFile writes the config file, and keeps its previous version.
func writeConfigFile(path string, data []byte) error {
	current, err := os.ReadFile(path)
	if err == nil && bytes.Equal(current, data) {
		restrictPermissions(path)
		return nil
	}

	// never replace a good previous version with a damaged one
	if err == nil && isUsableConfig(current) {
		if err := writeFilePrivate(path+previousConfigSuffix, current); err != nil {
			logger.Warnf("could not keep the previous version of the config file: %v", err)
		}
	}

	return writeFilePrivate(path, data)
}

func writeFilePrivate(path string, data []byte) error {
	err := fsutil.ReplaceFile(path, data, configFilePerm)
	if err == nil {
		return nil
	}

	// Some files can't be replaced, such as one that's mounted into a
	// container on its own.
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

// recoverConfigFile restores the previous version of a config file that's empty
// or damaged. It returns what it did, or an empty string if the file is fine or
// if there's nothing to restore.
func recoverConfigFile(path string) (string, error) {
	current, err := os.ReadFile(path)
	if err != nil || isUsableConfig(current) {
		// reading it again reports the error
		return "", nil
	}

	previous, err := os.ReadFile(path + previousConfigSuffix)
	if err != nil || !isUsableConfig(previous) {
		return "", nil
	}

	message := fmt.Sprintf("The config file %s was empty.", path)
	if len(current) > 0 {
		damaged := path + damagedConfigSuffix + time.Now().Format("20060102-150405")
		if err := writeFilePrivate(damaged, current); err != nil {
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
