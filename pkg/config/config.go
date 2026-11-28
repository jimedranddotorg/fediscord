// Package config resolves fediscord configuration paths and runtime settings.
package config

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// AppDirName is the configuration directory name under the OS user config folder.
	AppDirName = "fediscord"

	// EnvConfigDir overrides the configuration directory path.
	EnvConfigDir = "FEDISCORD_CONFIG_DIR"

	// EnvDiscordAuthorizeURL overrides the Discord connections authorize endpoint URL.
	EnvDiscordAuthorizeURL = "FEDISCORD_DISCORD_AUTHORIZE_URL"

	// EnvFediverseScheme overrides the URL scheme used when probing Fediverse instances.
	EnvFediverseScheme = "FEDISCORD_FEDIVERSE_SCHEME"

	// EnvHTTPTimeoutSeconds overrides the HTTP client timeout in seconds.
	EnvHTTPTimeoutSeconds = "FEDISCORD_HTTP_TIMEOUT_SECONDS"

	// EnvTokenGuideURL overrides the external Discord token retrieval guide URL.
	EnvTokenGuideURL = "FEDISCORD_TOKEN_GUIDE_URL"

	// EnvIncompatiblePlatforms overrides the comma-separated list of incompatible server identifiers.
	EnvIncompatiblePlatforms = "FEDISCORD_INCOMPATIBLE_PLATFORMS"

	legacyAppName = "fediverse-discord"
	legacyDirName = ".fediverse-discord"

	defaultDiscordAuthorizeURL = "https://discord.com/api/v9/connections/mastodon/authorize"
	defaultFediverseScheme     = "https"
	defaultHTTPTimeoutSeconds  = 15
	defaultMaxResponseBytes    = 1024 * 1024
	defaultTokenGuideURL       = "https://gist.github.com/MarvNC/e601f3603df22f36ebd3102c501116c6"
)

// Paths holds resolved file paths inside the fediscord configuration directory.
type Paths struct {
	Dir                  string
	LegacyDir            string
	TokenVault           string
	TokenGPG             string
	LegacyPlainToken     string
	HandleFile           string
	BackendFile          string
	LegacyEncryptionFlag string
	SettingsFile         string
}

// Settings holds externalized operational configuration for API requests and validation.
type Settings struct {
	DiscordAuthorizeURL   string   `json:"discord_authorize_url"`
	FediverseScheme       string   `json:"fediverse_scheme"`
	HTTPTimeoutSeconds    int      `json:"http_timeout_seconds"`
	MaxResponseBytes      int64    `json:"max_response_bytes"`
	TokenGuideURL         string   `json:"token_guide_url"`
	IncompatiblePlatforms []string `json:"incompatible_platforms"`
}

// DefaultSettings returns the default operational settings for fediscord.
func DefaultSettings() Settings {
	return Settings{
		DiscordAuthorizeURL:   defaultDiscordAuthorizeURL,
		FediverseScheme:       defaultFediverseScheme,
		HTTPTimeoutSeconds:    defaultHTTPTimeoutSeconds,
		MaxResponseBytes:      defaultMaxResponseBytes,
		TokenGuideURL:         defaultTokenGuideURL,
		IncompatiblePlatforms: []string{"misskey", "firefish", "calckey", "foundkey", "sharkey", "iceshrimp"},
	}
}

// HTTPTimeout returns the configured request timeout duration.
func (s Settings) HTTPTimeout() time.Duration {
	if s.HTTPTimeoutSeconds <= 0 {
		return defaultHTTPTimeoutSeconds * time.Second
	}

	return time.Duration(s.HTTPTimeoutSeconds) * time.Second
}

// Load resolves configuration paths using the optional override, FEDISCORD_CONFIG_DIR, or os.UserConfigDir.
func Load(overrideDir string) (*Paths, error) {
	dir, err := resolveConfigDir(overrideDir)
	if err != nil {
		return nil, fmt.Errorf("resolving config directory: %w", err)
	}

	legacyDir, _ := legacyConfigDir()

	return NewPaths(dir, legacyDir), nil
}

// NewPaths constructs a Paths value rooted at dir with an optional legacy directory path.
func NewPaths(dir, legacyDir string) *Paths {
	cleanDir := filepath.Clean(dir)

	var cleanLegacy string
	if legacyDir != "" {
		cleanLegacy = filepath.Clean(legacyDir)
	}

	return &Paths{
		Dir:                  cleanDir,
		LegacyDir:            cleanLegacy,
		TokenVault:           filepath.Join(cleanDir, "discord_token.vault"),
		TokenGPG:             filepath.Join(cleanDir, "discord_token.enc"),
		LegacyPlainToken:     filepath.Join(cleanDir, "discord_token.txt"),
		HandleFile:           filepath.Join(cleanDir, "fediverse_handle.txt"),
		BackendFile:          filepath.Join(cleanDir, "encryption_backend"),
		LegacyEncryptionFlag: filepath.Join(cleanDir, ".use_encryption"),
		SettingsFile:         filepath.Join(cleanDir, "settings.json"),
	}
}

func resolveConfigDir(overrideDir string) (string, error) {
	if chosen := cmp.Or(strings.TrimSpace(overrideDir), strings.TrimSpace(os.Getenv(EnvConfigDir))); chosen != "" {
		abs, err := filepath.Abs(chosen)
		if err != nil {
			return "", err
		}

		return abs, nil
	}

	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(base, AppDirName), nil
}

// Initialize creates the configuration directory with owner-only permissions.
func (p *Paths) Initialize() error {
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	return nil
}

// HasLegacyDir reports whether a distinct legacy fediverse-discord directory exists on disk.
func (p *Paths) HasLegacyDir() bool {
	if p.LegacyDir == "" || p.LegacyDir == p.Dir {
		return false
	}

	info, err := os.Stat(p.LegacyDir)
	if err != nil {
		return false
	}

	return info.IsDir()
}

// LoadSettings reads settings.json if present and applies FEDISCORD_* environment overrides.
func (p *Paths) LoadSettings() (Settings, error) {
	cfg := DefaultSettings()

	data, err := os.ReadFile(p.SettingsFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, fmt.Errorf("reading settings file: %w", err)
	}

	if err == nil && len(strings.TrimSpace(string(data))) > 0 {
		var fileCfg Settings
		if err := json.Unmarshal(data, &fileCfg); err != nil {
			return cfg, fmt.Errorf("parsing settings file: %w", err)
		}

		mergeSettings(&cfg, fileCfg)
	}

	if err := applyEnvSettings(&cfg); err != nil {
		return cfg, err
	}

	return cfg, nil
}

func mergeSettings(dst *Settings, src Settings) {
	if v := strings.TrimSpace(src.DiscordAuthorizeURL); v != "" {
		dst.DiscordAuthorizeURL = v
	}

	if v := strings.TrimSpace(src.FediverseScheme); v != "" {
		dst.FediverseScheme = v
	}

	if src.HTTPTimeoutSeconds > 0 {
		dst.HTTPTimeoutSeconds = src.HTTPTimeoutSeconds
	}

	if src.MaxResponseBytes > 0 {
		dst.MaxResponseBytes = src.MaxResponseBytes
	}

	if v := strings.TrimSpace(src.TokenGuideURL); v != "" {
		dst.TokenGuideURL = v
	}

	if len(src.IncompatiblePlatforms) > 0 {
		dst.IncompatiblePlatforms = cleanPlatformList(src.IncompatiblePlatforms)
	}
}

func applyEnvSettings(cfg *Settings) error {
	if v := strings.TrimSpace(os.Getenv(EnvDiscordAuthorizeURL)); v != "" {
		cfg.DiscordAuthorizeURL = v
	}

	if v := strings.TrimSpace(os.Getenv(EnvFediverseScheme)); v != "" {
		cfg.FediverseScheme = v
	}

	if v := strings.TrimSpace(os.Getenv(EnvHTTPTimeoutSeconds)); v != "" {
		secs, err := strconv.Atoi(v)
		if err != nil || secs <= 0 {
			return fmt.Errorf("invalid %s value %q: must be a positive integer", EnvHTTPTimeoutSeconds, v)
		}

		cfg.HTTPTimeoutSeconds = secs
	}

	if v := strings.TrimSpace(os.Getenv(EnvTokenGuideURL)); v != "" {
		cfg.TokenGuideURL = v
	}

	if v := strings.TrimSpace(os.Getenv(EnvIncompatiblePlatforms)); v != "" {
		var parts []string
		for item := range strings.SplitSeq(v, ",") {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				parts = append(parts, strings.ToLower(trimmed))
			}
		}

		if len(parts) > 0 {
			cfg.IncompatiblePlatforms = parts
		}
	}

	return nil
}

func cleanPlatformList(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, strings.ToLower(trimmed))
		}
	}

	return out
}
