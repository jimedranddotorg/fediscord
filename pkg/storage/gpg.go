package storage

import (
	"os/exec"
)

func findGPGBinary() (string, error) {
	for _, name := range []string{"gpg", "gpg2"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}

	return "", ErrGPGAvailableRequired
}

// IsGPGAvailable reports whether gpg or gpg2 is available on PATH.
func IsGPGAvailable() bool {
	_, err := findGPGBinary()
	return err == nil
}
