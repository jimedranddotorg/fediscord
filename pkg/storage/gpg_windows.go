//go:build windows

package storage

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func storeTokenGPG(ctx context.Context, targetPath, token, passphrase string) error {
	gpgBin, err := findGPGBinary()
	if err != nil {
		return err
	}

	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating directory %s: %w", dir, err)
	}

	tmpOut, err := os.CreateTemp(dir, ".fediscord-gpg-*")
	if err != nil {
		return fmt.Errorf("creating temp GPG output: %w", err)
	}
	tmpOutPath := tmpOut.Name()
	_ = tmpOut.Close()

	cleanupOut := true
	defer func() {
		if cleanupOut {
			_ = os.Remove(tmpOutPath)
		}
	}()

	if passphrase != "" {
		inFile, err := os.CreateTemp(dir, ".fediscord-in-*")
		if err != nil {
			return fmt.Errorf("creating temp GPG input: %w", err)
		}
		inPath := inFile.Name()
		defer func() {
			_ = scrubAndRemove(inPath)
		}()

		if err := inFile.Chmod(0o600); err != nil {
			_ = inFile.Close()
			return fmt.Errorf("securing temp GPG input: %w", err)
		}
		if _, err := inFile.WriteString(token); err != nil {
			_ = inFile.Close()
			return fmt.Errorf("writing temp GPG input: %w", err)
		}
		if err := inFile.Close(); err != nil {
			return fmt.Errorf("closing temp GPG input: %w", err)
		}

		cmd := exec.CommandContext(
			ctx,
			gpgBin,
			"--batch",
			"--yes",
			"--pinentry-mode", "loopback",
			"--passphrase-fd", "0",
			"--symmetric",
			"--cipher-algo", "AES256",
			"--output", tmpOutPath,
			inPath,
		)
		cmd.Stdin = strings.NewReader(passphrase + "\n")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return fmt.Errorf("gpg encryption failed: %w (%s)", err, msg)
			}
			return fmt.Errorf("gpg encryption failed: %w", err)
		}
	} else {
		cmd := exec.CommandContext(
			ctx,
			gpgBin,
			"--symmetric",
			"--cipher-algo", "AES256",
			"--yes",
			"--output", tmpOutPath,
		)
		cmd.Stdin = strings.NewReader(token)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return fmt.Errorf("gpg encryption failed: %w (%s)", err, msg)
			}
			return fmt.Errorf("gpg encryption failed: %w", err)
		}
	}

	if err := os.Rename(tmpOutPath, targetPath); err != nil {
		return fmt.Errorf("installing GPG token: %w", err)
	}

	cleanupOut = false

	return nil
}

func retrieveTokenGPG(ctx context.Context, sourcePath, passphrase string) (string, error) {
	gpgBin, err := findGPGBinary()
	if err != nil {
		return "", err
	}

	args := []string{"--decrypt", "--quiet"}
	if passphrase != "" {
		args = append([]string{"--batch", "--pinentry-mode", "loopback", "--passphrase-fd", "0"}, args...)
	}
	args = append(args, sourcePath)

	cmd := exec.CommandContext(ctx, gpgBin, args...)
	if passphrase != "" {
		cmd.Stdin = strings.NewReader(passphrase + "\n")
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(strings.ToLower(msg), "bad session key") || strings.Contains(strings.ToLower(msg), "decryption failed") {
			return "", fmt.Errorf("%w: %s", ErrDecryptFailed, msg)
		}
		if msg != "" {
			return "", fmt.Errorf("gpg decryption failed: %w (%s)", err, msg)
		}
		return "", fmt.Errorf("gpg decryption failed: %w", err)
	}

	token := strings.TrimSpace(stdout.String())
	if token == "" {
		return "", ErrDecryptFailed
	}

	return token, nil
}
