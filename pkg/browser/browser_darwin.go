//go:build darwin

package browser

import (
	"context"
	"fmt"
	"os/exec"
)

func openPlatformURL(ctx context.Context, rawURL string) error {
	cmd := exec.CommandContext(ctx, "open", rawURL)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("launching browser with open: %w (%s)", err, string(out))
	}

	return nil
}
