package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jimed-rand/fediscord/pkg/config"
)

func fastTestStore() *Store {
	return NewStoreWithKDF(KDFParams{
		Time:      1,
		MemoryKiB: 8 * 1024,
		Threads:   1,
	})
}

func TestStore_VaultRoundTripAndPermissions(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	paths := config.NewPaths(dir, "")
	store := fastTestStore()

	const wantToken = "token-secret-abc.123"
	const pass = "correct-horse-battery"

	if err := store.StoreToken(t.Context(), paths, BackendVault, `"`+wantToken+`"`, pass); err != nil {
		t.Fatalf("StoreToken error = %v", err)
	}

	info, err := os.Stat(paths.TokenVault)
	if err != nil {
		t.Fatalf("Stat vault error = %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("vault permissions = %o, want 0600", perm)
	}

	if _, err := os.Stat(paths.LegacyPlainToken); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no plain-text token file, got err=%v", err)
	}

	got, err := store.RetrieveToken(t.Context(), paths, pass)
	if err != nil {
		t.Fatalf("RetrieveToken error = %v", err)
	}
	if got != wantToken {
		t.Fatalf("RetrieveToken = %q, want %q", got, wantToken)
	}

	if _, err := store.RetrieveToken(t.Context(), paths, "wrong-passphrase"); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for wrong passphrase, got %v", err)
	}
}

func TestStore_SwitchEncryptionPreservesStateOnFailure(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	paths := config.NewPaths(dir, "")
	store := fastTestStore()

	const wantToken = "secret-token-xyz"
	const pass1 = "first-passphrase"
	const pass2 = "second-passphrase"

	if err := store.StoreToken(t.Context(), paths, BackendVault, wantToken, pass1); err != nil {
		t.Fatalf("StoreToken error = %v", err)
	}

	// Attempt rotation with wrong current passphrase; existing vault and preference must stay intact.
	if err := store.SwitchEncryption(t.Context(), paths, BackendVault, "wrong-current", pass2); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed, got %v", err)
	}

	backend, err := store.ActiveBackend(paths)
	if err != nil || backend != BackendVault {
		t.Fatalf("ActiveBackend = %v (err=%v), want BackendVault", backend, err)
	}

	got, err := store.RetrieveToken(t.Context(), paths, pass1)
	if err != nil || got != wantToken {
		t.Fatalf("existing token corrupted after failed switch: got=%q err=%v", got, err)
	}

	// Successful passphrase rotation.
	if err := store.SwitchEncryption(t.Context(), paths, BackendVault, pass1, pass2); err != nil {
		t.Fatalf("SwitchEncryption error = %v", err)
	}

	got, err = store.RetrieveToken(t.Context(), paths, pass2)
	if err != nil || got != wantToken {
		t.Fatalf("rotated token mismatch: got=%q err=%v", got, err)
	}
}

func TestStore_GPGRoundTripAndSwitch(t *testing.T) {
	t.Parallel()

	if !IsGPGAvailable() {
		t.Skip("gpg not installed in environment")
	}

	dir := t.TempDir()
	paths := config.NewPaths(dir, "")
	store := fastTestStore()

	const wantToken = "gpg-secret-token-456"
	const gpgPass = "gpg-loopback-passphrase"
	const vaultPass = "vault-passphrase-123"

	if err := store.StoreToken(t.Context(), paths, BackendGPG, wantToken, gpgPass); err != nil {
		t.Fatalf("StoreToken(BackendGPG) error = %v", err)
	}

	got, err := store.RetrieveToken(t.Context(), paths, gpgPass)
	if err != nil {
		t.Fatalf("RetrieveToken(GPG) error = %v", err)
	}
	if got != wantToken {
		t.Fatalf("got %q, want %q", got, wantToken)
	}

	// Switch GPG -> Vault and verify GPG file is removed.
	if err := store.SwitchEncryption(t.Context(), paths, BackendVault, gpgPass, vaultPass); err != nil {
		t.Fatalf("SwitchEncryption(GPG->Vault) error = %v", err)
	}

	if fileExists(paths.TokenGPG) {
		t.Fatal("expected old GPG token file to be removed after switch to vault")
	}

	got, err = store.RetrieveToken(t.Context(), paths, vaultPass)
	if err != nil || got != wantToken {
		t.Fatalf("RetrieveToken(Vault after switch) = %q, err=%v", got, err)
	}
}

func TestStore_LegacyPlainTokenBlockedAndMigrated(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	cfgDir := filepath.Join(root, "fediscord")
	legacyDir := filepath.Join(root, "fediverse-discord")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}

	legacyPaths := config.NewPaths(legacyDir, "")
	if err := os.WriteFile(legacyPaths.LegacyPlainToken, []byte("legacy-token-789\n"), 0o600); err != nil {
		t.Fatalf("WriteFile token error = %v", err)
	}
	if err := os.WriteFile(legacyPaths.HandleFile, []byte("alice@mastodon.social\n"), 0o600); err != nil {
		t.Fatalf("WriteFile handle error = %v", err)
	}

	paths := config.NewPaths(cfgDir, legacyDir)
	store := fastTestStore()

	if _, err := store.RetrieveToken(t.Context(), paths, ""); !errors.Is(err, ErrLegacyPlainToken) {
		t.Fatalf("expected ErrLegacyPlainToken, got %v", err)
	}

	res, err := store.MigrateLegacy(t.Context(), paths, BackendVault, "migration-passphrase")
	if err != nil {
		t.Fatalf("MigrateLegacy error = %v", err)
	}
	if !res.EncryptedPlainToken || !res.MigratedHandle {
		t.Fatalf("unexpected migration result: %+v", res)
	}

	if fileExists(legacyPaths.LegacyPlainToken) || fileExists(paths.LegacyPlainToken) {
		t.Fatal("expected legacy plain-text token files to be removed after migration")
	}

	got, err := store.RetrieveToken(t.Context(), paths, "migration-passphrase")
	if err != nil || got != "legacy-token-789" {
		t.Fatalf("RetrieveToken after migration = %q, err=%v", got, err)
	}

	handle, err := store.RetrieveHandle(paths)
	if err != nil || handle != "alice@mastodon.social" {
		t.Fatalf("RetrieveHandle after migration = %q, err=%v", handle, err)
	}
}

func TestStore_DefaultKDFParamsSmoke(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	paths := config.NewPaths(dir, "")
	store := NewStore()

	if err := store.StoreToken(t.Context(), paths, BackendVault, "prod-token-999", "strong-passphrase"); err != nil {
		t.Fatalf("StoreToken error = %v", err)
	}

	got, err := store.RetrieveToken(t.Context(), paths, "strong-passphrase")
	if err != nil || got != "prod-token-999" {
		t.Fatalf("RetrieveToken = %q, err=%v", got, err)
	}
}
