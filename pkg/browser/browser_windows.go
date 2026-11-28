//go:build windows

package browser

import (
	"context"
	"fmt"
	"os/exec"
)

func openPlatformURL(ctx context.Context, rawURL string) error {
	cmd := exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", rawURL)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("launching browser with rundll32: %w (%s)", err, string(out))
	}

	return nil
}
