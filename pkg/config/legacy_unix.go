//go:build !darwin && !windows

package config

import (
	"os"
	"path/filepath"
)

func legacyConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, legacyDirName), nil
}
