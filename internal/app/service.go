// Package app coordinates fediscord configuration, validation, encryption, and Discord linking workflows.
package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/atotto/clipboard"

	"github.com/jimed-rand/fediscord/pkg/browser"
	"github.com/jimed-rand/fediscord/pkg/config"
	"github.com/jimed-rand/fediscord/pkg/discord"
	"github.com/jimed-rand/fediscord/pkg/fediverse"
	"github.com/jimed-rand/fediscord/pkg/storage"
)

// Option customizes a Service instance.
type Option func(*Service)

// WithStore overrides the credential storage implementation.
func WithStore(store *storage.Store) Option {
	return func(s *Service) {
		if store != nil {
			s.store = store
		}
	}
}

// WithFediverseClient overrides the Fediverse API client.
func WithFediverseClient(client *fediverse.Client) Option {
	return func(s *Service) {
		if client != nil {
			s.fediverse = client
		}
	}
}

// WithDiscordClient overrides the Discord API client.
func WithDiscordClient(client *discord.Client) Option {
	return func(s *Service) {
		if client != nil {
			s.discord = client
		}
	}
}

// WithBrowserOpener overrides browser launching (primarily for tests).
func WithBrowserOpener(fn func(context.Context, string) error) Option {
	return func(s *Service) {
		if fn != nil {
			s.openURL = fn
		}
	}
}

// WithClipboardWriter overrides clipboard writing (primarily for tests).
func WithClipboardWriter(fn func(string) error) Option {
	return func(s *Service) {
		if fn != nil {
			s.copyClipboard = fn
		}
	}
}

// StatusView represents non-secret configuration state ready for display or JSON output.
type StatusView struct {
	ConfigDir           string          `json:"config_dir"`
	LegacyDir           string          `json:"legacy_dir,omitempty"`
	HasLegacyDir        bool            `json:"has_legacy_dir"`
	HasToken            bool            `json:"has_token"`
	Backend             storage.Backend `json:"encryption_backend"`
	BackendLabel        string          `json:"encryption_backend_label"`
	HasHandle           bool            `json:"has_handle"`
	Handle              string          `json:"handle,omitempty"`
	Instance            string          `json:"instance,omitempty"`
	HasLegacyPlainToken bool            `json:"has_legacy_plain_token"`
	GPGAvailable        bool            `json:"gpg_available"`
	TokenVaultPath      string          `json:"token_vault_path"`
	TokenGPGPath        string          `json:"token_gpg_path"`
	HandlePath          string          `json:"handle_path"`
	BackendPath         string          `json:"backend_path"`
	SettingsPath        string          `json:"settings_path"`
}

// CheckResult holds the result of validating a handle and probing its instance.
type CheckResult struct {
	Handle     string                 `json:"handle"`
	Instance   string                 `json:"instance"`
	Info       fediverse.InstanceInfo `json:"instance_info"`
	Compatible bool                   `json:"compatible"`
	Warning    string                 `json:"warning,omitempty"`
}

// SetupInput holds all inputs needed to persist an initial or updated full configuration.
type SetupInput struct {
	Token      string
	Handle     string
	Backend    storage.Backend
	Passphrase string
}

// URLResult contains the generated authorization URL and browser/clipboard outcomes.
type URLResult struct {
	Handle  string `json:"handle"`
	URL     string `json:"url"`
	Opened  bool   `json:"opened"`
	OpenErr string `json:"open_error,omitempty"`
}

// Service orchestrates all fediscord domain operations behind a clean seam.
type Service struct {
	paths         *config.Paths
	settings      config.Settings
	version       string
	store         *storage.Store
	fediverse     *fediverse.Client
	discord       *discord.Client
	openURL       func(context.Context, string) error
	copyClipboard func(string) error
}

// New constructs a Service using the given paths, settings, and version string.
func New(paths *config.Paths, settings config.Settings, version string, opts ...Option) *Service {
	svc := &Service{
		paths:    paths,
		settings: settings,
		version:  version,
		store:    storage.NewStore(),
		fediverse: fediverse.NewClient(fediverse.ClientConfig{
			Scheme:                settings.FediverseScheme,
			UserAgent:             "fediscord/" + version,
			MaxResponseBytes:      settings.MaxResponseBytes,
			IncompatiblePlatforms: settings.IncompatiblePlatforms,
		}),
		discord: discord.NewClient(discord.ClientConfig{
			AuthorizeURL:     settings.DiscordAuthorizeURL,
			UserAgent:        "fediscord/" + version,
			MaxResponseBytes: settings.MaxResponseBytes,
		}),
		openURL:       browser.Open,
		copyClipboard: clipboard.WriteAll,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}

	return svc
}

// Paths returns the resolved configuration paths.
func (s *Service) Paths() *config.Paths {
	return s.paths
}

// Settings returns the active operational settings.
func (s *Service) Settings() config.Settings {
	return s.settings
}

// Version returns the embedded application version string.
func (s *Service) Version() string {
	return s.version
}

// Status returns non-secret configuration state without decrypting the Discord token.
func (s *Service) Status() StatusView {
	st := s.store.Inspect(s.paths)

	view := StatusView{
		ConfigDir:           s.paths.Dir,
		HasLegacyDir:        st.HasLegacyDir,
		HasToken:            st.HasToken(),
		Backend:             st.ActiveBackend,
		BackendLabel:        st.ActiveBackend.Label(),
		HasHandle:           st.HasHandle,
		Handle:              st.Handle,
		Instance:            fediverse.ExtractInstance(st.Handle),
		HasLegacyPlainToken: st.HasLegacyPlainToken,
		GPGAvailable:        st.GPGAvailable,
		TokenVaultPath:      s.paths.TokenVault,
		TokenGPGPath:        s.paths.TokenGPG,
		HandlePath:          s.paths.HandleFile,
		BackendPath:         s.paths.BackendFile,
		SettingsPath:        s.paths.SettingsFile,
	}

	if st.HasLegacyDir {
		view.LegacyDir = s.paths.LegacyDir
	}

	return view
}

// ActiveBackend returns the configured or detected encryption backend.
func (s *Service) ActiveBackend() (storage.Backend, error) {
	return s.store.ActiveBackend(s.paths)
}

// ValidateToken validates and sanitizes a raw Discord user token.
func (s *Service) ValidateToken(raw string) (string, error) {
	return discord.SanitizeToken(raw)
}

// ValidateHandle validates and normalizes a Fediverse handle.
func (s *Service) ValidateHandle(raw string) (string, error) {
	return fediverse.ValidateHandle(raw)
}

// ValidateVaultPassphrase validates a passphrase for the built-in encrypted vault.
func (s *Service) ValidateVaultPassphrase(passphrase string) error {
	return storage.ValidatePassphrase(passphrase)
}

// CheckHandle validates rawHandle and probes the target instance's /api/v1/instance endpoint.
// If handle syntax is invalid, CheckHandle returns an error. If the remote probe fails or
// reports an incompatible platform, Compatible is false and Warning explains why.
func (s *Service) CheckHandle(ctx context.Context, rawHandle string) (CheckResult, error) {
	normalized, err := fediverse.ValidateHandle(rawHandle)
	if err != nil {
		return CheckResult{}, err
	}

	instance := fediverse.ExtractInstance(normalized)
	result := CheckResult{
		Handle:   normalized,
		Instance: instance,
	}

	info, probeErr := s.fediverse.CheckInstance(ctx, instance)
	result.Info = info
	if probeErr != nil {
		result.Compatible = false
		result.Warning = probeErr.Error()
		return result, nil
	}

	result.Compatible = true
	return result, nil
}

// SaveSetup validates all setup fields before writing anything to disk.
func (s *Service) SaveSetup(ctx context.Context, input SetupInput) (string, error) {
	cleanToken, err := discord.SanitizeToken(input.Token)
	if err != nil {
		return "", err
	}

	normalizedHandle, err := fediverse.ValidateHandle(input.Handle)
	if err != nil {
		return "", err
	}

	if input.Backend == storage.BackendVault {
		if err := storage.ValidatePassphrase(input.Passphrase); err != nil {
			return "", err
		}
	}

	if err := s.paths.Initialize(); err != nil {
		return "", err
	}

	if err := s.store.StoreToken(ctx, s.paths, input.Backend, cleanToken, input.Passphrase); err != nil {
		return "", err
	}

	if err := s.store.StoreHandle(s.paths, normalizedHandle); err != nil {
		return "", err
	}

	return normalizedHandle, nil
}

// UpdateToken encrypts and replaces the stored Discord token using the active backend.
func (s *Service) UpdateToken(ctx context.Context, backend storage.Backend, rawToken, passphrase string) error {
	if err := s.paths.Initialize(); err != nil {
		return err
	}

	return s.store.StoreToken(ctx, s.paths, backend, rawToken, passphrase)
}

// UpdateHandle validates, normalizes, and stores a replacement Fediverse handle.
func (s *Service) UpdateHandle(rawHandle string) (string, error) {
	normalized, err := fediverse.ValidateHandle(rawHandle)
	if err != nil {
		return "", err
	}

	if err := s.paths.Initialize(); err != nil {
		return "", err
	}

	if err := s.store.StoreHandle(s.paths, normalized); err != nil {
		return "", err
	}

	return normalized, nil
}

// SwitchEncryption atomically changes the encryption backend or rotates the vault passphrase.
func (s *Service) SwitchEncryption(
	ctx context.Context,
	target storage.Backend,
	currentPassphrase string,
	newPassphrase string,
) error {
	return s.store.SwitchEncryption(ctx, s.paths, target, currentPassphrase, newPassphrase)
}

// GenerateURL decrypts the stored token, requests the Discord connection authorization URL,
// and optionally opens it in the user's browser (simple-access mode).
func (s *Service) GenerateURL(ctx context.Context, passphrase string, openInBrowser bool) (URLResult, error) {
	handle, err := s.store.RetrieveHandle(s.paths)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return URLResult{}, fmt.Errorf("no Fediverse handle configured: %w", err)
		}
		return URLResult{}, err
	}

	token, err := s.store.RetrieveToken(ctx, s.paths, passphrase)
	if err != nil {
		return URLResult{}, err
	}

	tokenBuf := []byte(token)
	defer clear(tokenBuf)

	authURL, err := s.discord.GenerateConnectionURL(ctx, handle, token)
	if err != nil {
		return URLResult{}, err
	}

	res := URLResult{
		Handle: handle,
		URL:    authURL,
	}

	if openInBrowser {
		if openErr := s.openURL(ctx, authURL); openErr != nil {
			res.OpenErr = openErr.Error()
		} else {
			res.Opened = true
		}
	}

	return res, nil
}

// OpenURL opens a previously generated HTTPS authorization URL in the user's browser.
func (s *Service) OpenURL(ctx context.Context, rawURL string) error {
	if _, err := browser.ValidateURL(rawURL); err != nil {
		return err
	}

	return s.openURL(ctx, rawURL)
}

// CopyURL copies the generated URL to the system clipboard.
func (s *Service) CopyURL(rawURL string) error {
	if _, err := browser.ValidateURL(rawURL); err != nil {
		return err
	}

	return s.copyClipboard(rawURL)
}

// MigrateLegacy migrates legacy ~/.fediverse-discord data and encrypts plain-text tokens.
func (s *Service) MigrateLegacy(ctx context.Context, targetBackend storage.Backend, passphrase string) (storage.MigrationResult, error) {
	return s.store.MigrateLegacy(ctx, s.paths, targetBackend, passphrase)
}

// Reset deletes all stored fediscord configuration files and directories.
func (s *Service) Reset() error {
	return s.store.DeleteAll(s.paths)
}
