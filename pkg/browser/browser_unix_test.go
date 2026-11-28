//go:build !darwin && !windows

package browser

import (
	"errors"
	"testing"
)

func TestFindUnixLauncher(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		browserEnv string
		available  map[string]string
		want       string
		wantErr    bool
	}{
		{
			name:       "prefers first valid entry in BROWSER",
			browserEnv: "missing-browser:firefox:chromium",
			available: map[string]string{
				"firefox":  "/usr/local/bin/firefox",
				"xdg-open": "/usr/local/bin/xdg-open",
			},
			want: "/usr/local/bin/firefox",
		},
		{
			name:       "ignores whitespace entries with args in BROWSER",
			browserEnv: "firefox --new-window",
			available: map[string]string{
				"xdg-open": "/usr/local/bin/xdg-open",
			},
			want: "/usr/local/bin/xdg-open",
		},
		{
			name: "falls back to xdg-open on Linux and BSD desktops",
			available: map[string]string{
				"xdg-open": "/usr/local/bin/xdg-open",
			},
			want: "/usr/local/bin/xdg-open",
		},
		{
			name:      "returns clear error when no launcher exists",
			available: map[string]string{},
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lookPath := func(name string) (string, error) {
				if p, ok := tt.available[name]; ok {
					return p, nil
				}
				return "", errors.New("not found")
			}

			got, err := findUnixLauncher(tt.browserEnv, lookPath)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.want {
				t.Fatalf("findUnixLauncher = %q, want %q", got, tt.want)
			}
		})
	}
}
