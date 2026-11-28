//go:build !windows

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

	tmp, err := os.CreateTemp(dir, ".fediscord-gpg-*")
	if err != nil {
		return fmt.Errorf("creating temp GPG output: %w", err)
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	args := []string{
		"--symmetric",
		"--cipher-algo", "AES256",
		"--yes",
		"--output", tmpPath,
	}

	var passPipeR *os.File
	if passphrase != "" {
		pr, pw, pipeErr := os.Pipe()
		if pipeErr != nil {
			return fmt.Errorf("creating passphrase pipe: %w", pipeErr)
		}
		passPipeR = pr

		go func() {
			_, _ = pw.WriteString(passphrase + "\n")
			_ = pw.Close()
		}()

		args = append([]string{"--batch", "--pinentry-mode", "loopback", "--passphrase-fd", "3"}, args...)
	}

	cmd := exec.CommandContext(ctx, gpgBin, args...)
	cmd.Stdin = strings.NewReader(token)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if passPipeR != nil {
		cmd.ExtraFiles = []*os.File{passPipeR}
	}

	runErr := cmd.Run()
	if passPipeR != nil {
		_ = passPipeR.Close()
	}
	if runErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("gpg encryption failed: %w (%s)", runErr, msg)
		}
		return fmt.Errorf("gpg encryption failed: %w", runErr)
	}

	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return fmt.Errorf("setting GPG token permissions: %w", err)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("installing GPG token: %w", err)
	}

	cleanup = false

	return nil
}

func retrieveTokenGPG(ctx context.Context, sourcePath, passphrase string) (string, error) {
	gpgBin, err := findGPGBinary()
	if err != nil {
		return "", err
	}

	args := []string{"--decrypt", "--quiet"}

	var passPipeR *os.File
	if passphrase != "" {
		pr, pw, pipeErr := os.Pipe()
		if pipeErr != nil {
			return "", fmt.Errorf("creating passphrase pipe: %w", pipeErr)
		}
		passPipeR = pr

		go func() {
			_, _ = pw.WriteString(passphrase + "\n")
			_ = pw.Close()
		}()

		args = append([]string{"--batch", "--pinentry-mode", "loopback", "--passphrase-fd", "3"}, args...)
	}

	args = append(args, sourcePath)
	cmd := exec.CommandContext(ctx, gpgBin, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if passPipeR != nil {
		cmd.ExtraFiles = []*os.File{passPipeR}
	}

	runErr := cmd.Run()
	if passPipeR != nil {
		_ = passPipeR.Close()
	}
	if runErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(strings.ToLower(msg), "bad session key") || strings.Contains(strings.ToLower(msg), "decryption failed") {
			return "", fmt.Errorf("%w: %s", ErrDecryptFailed, msg)
		}
		if msg != "" {
			return "", fmt.Errorf("gpg decryption failed: %w (%s)", runErr, msg)
		}
		return "", fmt.Errorf("gpg decryption failed: %w", runErr)
	}

	token := strings.TrimSpace(stdout.String())
	if token == "" {
		return "", ErrDecryptFailed
	}

	return token, nil
}
