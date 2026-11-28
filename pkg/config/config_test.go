package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Run("override takes precedence over env", func(t *testing.T) {
		override := t.TempDir()
		envDir := t.TempDir()
		t.Setenv(EnvConfigDir, envDir)

		paths, err := Load(override)
		if err != nil {
			t.Fatalf("Load returned unexpected error: %v", err)
		}

		if paths.Dir != override {
			t.Fatalf("Dir = %q, want %q", paths.Dir, override)
		}

		if filepath.Base(paths.TokenVault) != "discord_token.vault" {
			t.Fatalf("TokenVault = %q, unexpected filename", paths.TokenVault)
		}
	})

	t.Run("env overrides default config dir", func(t *testing.T) {
		envDir := t.TempDir()
		t.Setenv(EnvConfigDir, envDir)

		paths, err := Load("")
		if err != nil {
			t.Fatalf("Load returned unexpected error: %v", err)
		}

		if paths.Dir != envDir {
			t.Fatalf("Dir = %q, want %q", paths.Dir, envDir)
		}
	})

	t.Run("default dir ends with fediscord", func(t *testing.T) {
		t.Setenv(EnvConfigDir, "")

		paths, err := Load("")
		if err != nil {
			t.Fatalf("Load returned unexpected error: %v", err)
		}

		if filepath.Base(paths.Dir) != AppDirName {
			t.Fatalf("Dir = %q, want basename %q", paths.Dir, AppDirName)
		}
	})
}

func TestPaths_InitializeAndLegacyDir(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	cfgDir := filepath.Join(root, "fediscord")
	legacyDir := filepath.Join(root, "fediverse-discord")

	paths := NewPaths(cfgDir, legacyDir)

	if paths.HasLegacyDir() {
		t.Fatal("HasLegacyDir() = true before legacy directory exists")
	}

	if err := paths.Initialize(); err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}

	info, err := os.Stat(cfgDir)
	if err != nil || !info.IsDir() {
		t.Fatalf("expected directory %q to exist, err=%v", cfgDir, err)
	}

	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatalf("MkdirAll legacy error = %v", err)
	}

	if !paths.HasLegacyDir() {
		t.Fatal("HasLegacyDir() = false after creating legacy directory")
	}
}

func TestPaths_LoadSettings(t *testing.T) {
	t.Run("defaults without settings file", func(t *testing.T) {
		t.Setenv(EnvDiscordAuthorizeURL, "")
		t.Setenv(EnvHTTPTimeoutSeconds, "")
		t.Setenv(EnvIncompatiblePlatforms, "")

		paths := NewPaths(t.TempDir(), "")
		settings, err := paths.LoadSettings()
		if err != nil {
			t.Fatalf("LoadSettings() error = %v", err)
		}

		if settings.HTTPTimeout() != 15*time.Second {
			t.Fatalf("HTTPTimeout() = %v, want 15s", settings.HTTPTimeout())
		}

		if len(settings.IncompatiblePlatforms) == 0 {
			t.Fatal("expected default IncompatiblePlatforms to be populated")
		}
	})

	t.Run("settings file overridden by env vars", func(t *testing.T) {
		dir := t.TempDir()
		paths := NewPaths(dir, "")

		raw := `{"discord_authorize_url":"https://example.invalid/auth","http_timeout_seconds":20}`
		if err := os.WriteFile(paths.SettingsFile, []byte(raw), 0o600); err != nil {
			t.Fatalf("WriteFile error = %v", err)
		}

		t.Setenv(EnvHTTPTimeoutSeconds, "30")
		t.Setenv(EnvIncompatiblePlatforms, "Misskey, Sharkey")

		settings, err := paths.LoadSettings()
		if err != nil {
			t.Fatalf("LoadSettings() error = %v", err)
		}

		if settings.DiscordAuthorizeURL != "https://example.invalid/auth" {
			t.Fatalf("DiscordAuthorizeURL = %q, want file value", settings.DiscordAuthorizeURL)
		}

		if settings.HTTPTimeout() != 30*time.Second {
			t.Fatalf("HTTPTimeout() = %v, want 30s", settings.HTTPTimeout())
		}

		wantPlatforms := "misskey,sharkey"
		if strings.Join(settings.IncompatiblePlatforms, ",") != wantPlatforms {
			t.Fatalf("IncompatiblePlatforms = %v, want %s", settings.IncompatiblePlatforms, wantPlatforms)
		}
	})

	t.Run("invalid env timeout returns error", func(t *testing.T) {
		t.Setenv(EnvHTTPTimeoutSeconds, "not-a-number")
		paths := NewPaths(t.TempDir(), "")

		if _, err := paths.LoadSettings(); err == nil {
			t.Fatal("expected error for invalid timeout env var")
		}
	})
}
