// Package storage persists credentials using built-in Go passphrase encryption or GPG.
// Unencrypted plain-text token storage is intentionally unsupported; legacy plain-text
// files are surfaced only for migration to encrypted storage and removal.
package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jimed-rand/fediscord/pkg/config"
	"github.com/jimed-rand/fediscord/pkg/discord"
)

var (
	// ErrNotFound indicates no stored credential or handle was found.
	ErrNotFound = errors.New("storage: credential not found")

	// ErrLegacyPlainToken indicates an unencrypted legacy discord_token.txt exists and must be migrated.
	ErrLegacyPlainToken = errors.New("storage: unencrypted legacy token detected; migrate to encrypted storage")

	// ErrGPGAvailableRequired indicates GPG encryption is configured or requested but gpg/gpg2 is not in PATH.
	ErrGPGAvailableRequired = errors.New("storage: gpg or gpg2 executable not found in PATH")

	// ErrInvalidBackend indicates an unrecognized encryption backend name.
	ErrInvalidBackend = errors.New("storage: unknown encryption backend")

	// ErrInvalidPassphrase indicates a missing or invalid passphrase.
	ErrInvalidPassphrase = errors.New("storage: invalid passphrase")

	// ErrDecryptFailed indicates decryption failed due to a wrong passphrase or corrupted data.
	ErrDecryptFailed = errors.New("storage: decryption failed; verify your passphrase")
)

// Backend identifies how the Discord token is encrypted at rest.
type Backend string

const (
	// BackendUnknown indicates no encryption backend has been selected yet.
	BackendUnknown Backend = ""

	// BackendVault uses built-in Argon2id + AES-256-GCM encryption in Go.
	BackendVault Backend = "vault"

	// BackendGPG uses external gpg symmetric AES-256 encryption.
	BackendGPG Backend = "gpg"
)

// Label returns a human-friendly description of the backend.
func (b Backend) Label() string {
	switch b {
	case BackendVault:
		return "Built-in Passphrase Vault (Argon2id + AES-256-GCM)"
	case BackendGPG:
		return "GPG Symmetric (AES-256)"
	default:
		return "Not configured"
	}
}

// ParseBackend parses a backend identifier string.
func ParseBackend(raw string) (Backend, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "vault", "passphrase", "builtin":
		return BackendVault, nil
	case "gpg":
		return BackendGPG, nil
	default:
		return BackendUnknown, fmt.Errorf("%w %q: expected \"vault\" or \"gpg\"", ErrInvalidBackend, raw)
	}
}

// Status summarizes stored configuration state on disk without decrypting any secrets.
type Status struct {
	ActiveBackend       Backend
	HasVaultToken       bool
	HasGPGToken         bool
	HasHandle           bool
	Handle              string
	HasLegacyPlainToken bool
	HasLegacyDir        bool
	GPGAvailable        bool
}

// HasToken reports whether an encrypted token exists on disk.
func (s Status) HasToken() bool {
	return s.HasVaultToken || s.HasGPGToken
}

// MigrationResult describes what was migrated from legacy storage.
type MigrationResult struct {
	MovedDir            bool
	EncryptedPlainToken bool
	MigratedHandle      bool
	MigratedGPGToken    bool
	RemovedLegacyFiles  []string
}

// Store manages encrypted token and handle persistence.
type Store struct {
	kdf KDFParams
}

// NewStore creates a Store using default production Argon2id parameters.
func NewStore() *Store {
	return &Store{kdf: DefaultKDFParams()}
}

// NewStoreWithKDF creates a Store with explicit Argon2id parameters (primarily for tests).
func NewStoreWithKDF(kdf KDFParams) *Store {
	return &Store{kdf: kdf}
}

// Inspect reads metadata and non-secret files without triggering decryption.
func (s *Store) Inspect(paths *config.Paths) Status {
	status := Status{
		HasVaultToken:       fileExists(paths.TokenVault),
		HasGPGToken:         fileExists(paths.TokenGPG),
		HasLegacyPlainToken: fileExists(paths.LegacyPlainToken) || legacyPlainExists(paths),
		HasLegacyDir:        paths.HasLegacyDir(),
		GPGAvailable:        IsGPGAvailable(),
	}

	if handle, err := s.RetrieveHandle(paths); err == nil && handle != "" {
		status.HasHandle = true
		status.Handle = handle
	}

	backend, err := s.ActiveBackend(paths)
	if err == nil {
		status.ActiveBackend = backend
	}

	return status
}

// ActiveBackend resolves the active encryption backend from stored preference or token files.
func (s *Store) ActiveBackend(paths *config.Paths) (Backend, error) {
	if data, err := os.ReadFile(paths.BackendFile); err == nil {
		if b, parseErr := ParseBackend(string(data)); parseErr == nil {
			if b == BackendGPG && fileExists(paths.TokenVault) && !fileExists(paths.TokenGPG) {
				return BackendVault, nil
			}
			if b == BackendVault && fileExists(paths.TokenGPG) && !fileExists(paths.TokenVault) {
				return BackendGPG, nil
			}
			return b, nil
		}
	}

	if fileExists(paths.TokenVault) {
		return BackendVault, nil
	}

	if fileExists(paths.TokenGPG) {
		return BackendGPG, nil
	}

	if data, err := os.ReadFile(paths.LegacyEncryptionFlag); err == nil {
		if strings.TrimSpace(string(data)) == "true" {
			return BackendGPG, nil
		}
	}

	return BackendUnknown, ErrNotFound
}

// SetBackendPreference records the preferred encryption backend with 0600 permissions.
func (s *Store) SetBackendPreference(paths *config.Paths, backend Backend) error {
	if backend != BackendVault && backend != BackendGPG {
		return fmt.Errorf("%w: %q", ErrInvalidBackend, backend)
	}

	return atomicWriteFile(paths.BackendFile, []byte(string(backend)+"\n"), 0o600)
}

// StoreToken encrypts and persists the Discord token using the selected backend.
func (s *Store) StoreToken(ctx context.Context, paths *config.Paths, backend Backend, token, passphrase string) error {
	cleanToken, err := discord.SanitizeToken(token)
	if err != nil {
		return err
	}

	switch backend {
	case BackendVault:
		if err := ValidatePassphrase(passphrase); err != nil {
			return err
		}
		if err := s.storeTokenVault(paths, cleanToken, passphrase); err != nil {
			return err
		}
		if err := s.SetBackendPreference(paths, BackendVault); err != nil {
			return err
		}
		if err := removeIfExists(paths.TokenGPG); err != nil {
			return fmt.Errorf("removing superseded GPG token: %w", err)
		}
	case BackendGPG:
		if !IsGPGAvailable() {
			return ErrGPGAvailableRequired
		}
		if err := storeTokenGPG(ctx, paths.TokenGPG, cleanToken, passphrase); err != nil {
			return err
		}
		if err := s.SetBackendPreference(paths, BackendGPG); err != nil {
			return err
		}
		if err := removeIfExists(paths.TokenVault); err != nil {
			return fmt.Errorf("removing superseded vault token: %w", err)
		}
	default:
		return fmt.Errorf("%w: %q", ErrInvalidBackend, backend)
	}

	if err := scrubAndRemove(paths.LegacyPlainToken); err != nil {
		return fmt.Errorf("removing legacy plain-text token: %w", err)
	}
	_ = removeIfExists(paths.LegacyEncryptionFlag)

	return nil
}

// RetrieveToken decrypts and returns the stored Discord token using the active encrypted backend.
func (s *Store) RetrieveToken(ctx context.Context, paths *config.Paths, passphrase string) (string, error) {
	if fileExists(paths.TokenVault) {
		return s.retrieveTokenVault(paths, passphrase)
	}

	if fileExists(paths.TokenGPG) {
		if !IsGPGAvailable() {
			return "", ErrGPGAvailableRequired
		}
		return retrieveTokenGPG(ctx, paths.TokenGPG, passphrase)
	}

	if fileExists(paths.LegacyPlainToken) || legacyPlainExists(paths) {
		return "", ErrLegacyPlainToken
	}

	return "", ErrNotFound
}

// SwitchEncryption atomically re-encrypts the stored token under targetBackend and newPassphrase.
// The stored backend preference and original token file remain untouched if decryption or re-encryption fails.
func (s *Store) SwitchEncryption(
	ctx context.Context,
	paths *config.Paths,
	targetBackend Backend,
	currentPassphrase string,
	newPassphrase string,
) error {
	if targetBackend != BackendVault && targetBackend != BackendGPG {
		return fmt.Errorf("%w: %q", ErrInvalidBackend, targetBackend)
	}
	if targetBackend == BackendGPG && !IsGPGAvailable() {
		return ErrGPGAvailableRequired
	}
	if targetBackend == BackendVault {
		if err := ValidatePassphrase(newPassphrase); err != nil {
			return err
		}
	}

	hasToken := fileExists(paths.TokenVault) || fileExists(paths.TokenGPG)
	if !hasToken {
		if fileExists(paths.LegacyPlainToken) || legacyPlainExists(paths) {
			return ErrLegacyPlainToken
		}
		return s.SetBackendPreference(paths, targetBackend)
	}

	token, err := s.RetrieveToken(ctx, paths, currentPassphrase)
	if err != nil {
		return err
	}

	tokenBytes := []byte(token)
	defer clear(tokenBytes)

	switch targetBackend {
	case BackendVault:
		if err := s.storeTokenVault(paths, token, newPassphrase); err != nil {
			return err
		}
		if err := s.SetBackendPreference(paths, BackendVault); err != nil {
			return err
		}
		if err := removeIfExists(paths.TokenGPG); err != nil {
			return fmt.Errorf("removing previous GPG token: %w", err)
		}
	case BackendGPG:
		if err := storeTokenGPG(ctx, paths.TokenGPG, token, newPassphrase); err != nil {
			return err
		}
		if err := s.SetBackendPreference(paths, BackendGPG); err != nil {
			return err
		}
		if err := removeIfExists(paths.TokenVault); err != nil {
			return fmt.Errorf("removing previous vault token: %w", err)
		}
	}

	_ = removeIfExists(paths.LegacyEncryptionFlag)

	return nil
}

// StoreHandle persists the Fediverse handle with owner-only permissions.
func (s *Store) StoreHandle(paths *config.Paths, handle string) error {
	return atomicWriteFile(paths.HandleFile, []byte(strings.TrimSpace(handle)+"\n"), 0o600)
}

// RetrieveHandle reads the stored Fediverse handle.
func (s *Store) RetrieveHandle(paths *config.Paths) (string, error) {
	data, err := os.ReadFile(paths.HandleFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrNotFound
		}
		return "", err
	}

	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return "", ErrNotFound
	}

	return trimmed, nil
}

// DeleteAll removes the entire configuration directory and any legacy plain-text token.
func (s *Store) DeleteAll(paths *config.Paths) error {
	_ = scrubAndRemove(paths.LegacyPlainToken)

	if err := os.RemoveAll(paths.Dir); err != nil {
		return fmt.Errorf("removing config directory: %w", err)
	}

	return nil
}

// MigrateLegacy imports configuration from LegacyDir (~/.fediverse-discord) and encrypts
// any legacy plain-text discord_token.txt into targetBackend before wiping plain-text files.
func (s *Store) MigrateLegacy(
	ctx context.Context,
	paths *config.Paths,
	targetBackend Backend,
	passphrase string,
) (MigrationResult, error) {
	var result MigrationResult

	if err := paths.Initialize(); err != nil {
		return result, err
	}

	if paths.HasLegacyDir() {
		legacyPaths := config.NewPaths(paths.LegacyDir, "")

		if !fileExists(paths.HandleFile) && fileExists(legacyPaths.HandleFile) {
			data, err := os.ReadFile(legacyPaths.HandleFile)
			if err != nil {
				return result, fmt.Errorf("reading legacy handle: %w", err)
			}
			if err := atomicWriteFile(paths.HandleFile, data, 0o600); err != nil {
				return result, fmt.Errorf("copying legacy handle: %w", err)
			}
			result.MigratedHandle = true
		}

		if !fileExists(paths.TokenGPG) && !fileExists(paths.TokenVault) && fileExists(legacyPaths.TokenGPG) {
			data, err := os.ReadFile(legacyPaths.TokenGPG)
			if err != nil {
				return result, fmt.Errorf("reading legacy GPG token: %w", err)
			}
			if err := atomicWriteFile(paths.TokenGPG, data, 0o600); err != nil {
				return result, fmt.Errorf("copying legacy GPG token: %w", err)
			}
			_ = s.SetBackendPreference(paths, BackendGPG)
			result.MigratedGPGToken = true
		}

		if !fileExists(paths.LegacyPlainToken) && fileExists(legacyPaths.LegacyPlainToken) {
			data, err := os.ReadFile(legacyPaths.LegacyPlainToken)
			if err != nil {
				return result, fmt.Errorf("reading legacy plain-text token: %w", err)
			}
			if err := atomicWriteFile(paths.LegacyPlainToken, data, 0o600); err != nil {
				return result, fmt.Errorf("staging legacy token for encryption: %w", err)
			}
		}

		if err := scrubAndRemove(legacyPaths.LegacyPlainToken); err == nil {
			result.RemovedLegacyFiles = append(result.RemovedLegacyFiles, legacyPaths.LegacyPlainToken)
		}
		result.MovedDir = true
	}

	if fileExists(paths.LegacyPlainToken) {
		rawToken, err := os.ReadFile(paths.LegacyPlainToken)
		if err != nil {
			return result, fmt.Errorf("reading legacy plain-text token: %w", err)
		}
		defer clear(rawToken)

		if err := s.StoreToken(ctx, paths, targetBackend, string(rawToken), passphrase); err != nil {
			return result, fmt.Errorf("encrypting legacy token: %w", err)
		}
		result.EncryptedPlainToken = true
		result.RemovedLegacyFiles = append(result.RemovedLegacyFiles, paths.LegacyPlainToken)
	}

	_ = removeIfExists(paths.LegacyEncryptionFlag)

	return result, nil
}

func legacyPlainExists(paths *config.Paths) bool {
	if !paths.HasLegacyDir() {
		return false
	}

	return fileExists(filepath.Join(paths.LegacyDir, "discord_token.txt"))
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return !info.IsDir()
}

func removeIfExists(path string) error {
	if path == "" {
		return nil
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}

func scrubAndRemove(path string) error {
	if !fileExists(path) {
		return nil
	}

	info, err := os.Stat(path)
	if err == nil && info.Size() > 0 && info.Size() <= 1024*1024 {
		zeros := make([]byte, info.Size())
		if f, openErr := os.OpenFile(path, os.O_WRONLY, 0o600); openErr == nil {
			_, _ = f.Write(zeros)
			_ = f.Sync()
			_ = f.Close()
		}
	}

	return removeIfExists(path)
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating directory %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".fediscord-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("setting temp file permissions: %w", err)
	}

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing temp file: %w", err)
	}

	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("syncing temp file: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replacing target file: %w", err)
	}

	cleanup = false

	return nil
}
