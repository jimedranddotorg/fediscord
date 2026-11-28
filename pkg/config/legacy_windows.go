//go:build windows

package config

import (
	"os"
	"path/filepath"
)

func legacyConfigDir() (string, error) {
	base := os.Getenv("APPDATA")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = home
	}

	return filepath.Join(base, legacyAppName), nil
}
