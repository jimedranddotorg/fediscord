//go:build !darwin && !windows

package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func openPlatformURL(ctx context.Context, rawURL string) error {
	launcher, err := findUnixLauncher(os.Getenv("BROWSER"), exec.LookPath)
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, launcher, rawURL)
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		return fmt.Errorf("launching browser with %s: %w (%s)", launcher, runErr, strings.TrimSpace(string(out)))
	}

	return nil
}

func findUnixLauncher(browserEnv string, lookPath func(string) (string, error)) (string, error) {
	if strings.TrimSpace(browserEnv) != "" {
		for candidate := range strings.SplitSeq(browserEnv, ":") {
			name := strings.TrimSpace(candidate)
			if name == "" || strings.ContainsAny(name, " \t\r\n") {
				continue
			}
			if path, err := lookPath(name); err == nil && path != "" {
				return path, nil
			}
		}
	}

	for _, fallback := range []string{"xdg-open", "sensible-browser", "x-www-browser"} {
		if path, err := lookPath(fallback); err == nil && path != "" {
			return path, nil
		}
	}

	return "", errors.New("no browser launcher found ($BROWSER, xdg-open, sensible-browser); copy the URL manually")
}
