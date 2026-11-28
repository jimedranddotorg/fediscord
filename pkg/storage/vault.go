package storage

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/jimed-rand/fediscord/pkg/config"
)

const (
	vaultVersion = 1
	vaultKDFName = "argon2id"
	vaultCipher  = "aes-256-gcm"

	// MinPassphraseLength is the minimum accepted length for vault passphrases.
	MinPassphraseLength = 8

	saltSize  = 16
	nonceSize = 12
	keySize   = 32

	minKDFTime   = 1
	maxKDFTime   = 20
	minMemoryKiB = 8 * 1024
	maxMemoryKiB = 512 * 1024
	minThreads   = 1
	maxThreads   = 16
)

// KDFParams configures Argon2id key derivation for the built-in encrypted vault.
type KDFParams struct {
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
}

// DefaultKDFParams returns strong Argon2id parameters suitable for interactive CLI/TUI use.
func DefaultKDFParams() KDFParams {
	return KDFParams{
		Time:      3,
		MemoryKiB: 64 * 1024,
		Threads:   4,
	}
}

type vaultEnvelope struct {
	Version    int       `json:"version"`
	KDF        string    `json:"kdf"`
	Params     KDFParams `json:"params"`
	Salt       string    `json:"salt"`
	Cipher     string    `json:"cipher"`
	Nonce      string    `json:"nonce"`
	Ciphertext string    `json:"ciphertext"`
}

// ValidatePassphrase enforces basic vault passphrase requirements.
func ValidatePassphrase(passphrase string) error {
	if len(passphrase) < MinPassphraseLength {
		return fmt.Errorf("%w: passphrase must be at least %d characters", ErrInvalidPassphrase, MinPassphraseLength)
	}

	return nil
}

func (s *Store) storeTokenVault(paths *config.Paths, token, passphrase string) error {
	if passphrase == "" {
		return fmt.Errorf("%w: passphrase cannot be empty", ErrInvalidPassphrase)
	}

	params := s.kdf
	if params.Time == 0 || params.MemoryKiB == 0 || params.Threads == 0 {
		params = DefaultKDFParams()
	}

	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("generating vault salt: %w", err)
	}

	passBytes := []byte(passphrase)
	defer clear(passBytes)

	key := argon2.IDKey(passBytes, salt, params.Time, params.MemoryKiB, params.Threads, keySize)
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return fmt.Errorf("initializing AES cipher: %w", err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("initializing AES-GCM: %w", err)
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("generating vault nonce: %w", err)
	}

	plain := []byte(token)
	defer clear(plain)

	ciphertext := aead.Seal(nil, nonce, plain, []byte(vaultCipher))

	env := vaultEnvelope{
		Version:    vaultVersion,
		KDF:        vaultKDFName,
		Params:     params,
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Cipher:     vaultCipher,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}

	encoded, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding vault envelope: %w", err)
	}
	encoded = append(encoded, '\n')

	return atomicWriteFile(paths.TokenVault, encoded, 0o600)
}

func (s *Store) retrieveTokenVault(paths *config.Paths, passphrase string) (string, error) {
	if passphrase == "" {
		return "", fmt.Errorf("%w: passphrase required to unlock vault", ErrInvalidPassphrase)
	}

	raw, err := os.ReadFile(paths.TokenVault)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("reading vault file: %w", err)
	}

	var env vaultEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", fmt.Errorf("parsing vault file: %w", err)
	}

	if err := validateVaultEnvelope(env); err != nil {
		return "", err
	}

	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil || len(salt) < saltSize || len(salt) > 64 {
		return "", fmt.Errorf("%w: invalid vault salt", ErrDecryptFailed)
	}

	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil || len(nonce) != nonceSize {
		return "", fmt.Errorf("%w: invalid vault nonce", ErrDecryptFailed)
	}

	ciphertext, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil || len(ciphertext) == 0 {
		return "", fmt.Errorf("%w: invalid vault ciphertext", ErrDecryptFailed)
	}

	passBytes := []byte(passphrase)
	defer clear(passBytes)

	key := argon2.IDKey(passBytes, salt, env.Params.Time, env.Params.MemoryKiB, env.Params.Threads, keySize)
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("initializing AES cipher: %w", err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("initializing AES-GCM: %w", err)
	}

	plaintext, err := aead.Open(nil, nonce, ciphertext, []byte(vaultCipher))
	if err != nil {
		return "", ErrDecryptFailed
	}
	defer clear(plaintext)

	token := strings.TrimSpace(string(plaintext))
	if token == "" {
		return "", ErrDecryptFailed
	}

	return token, nil
}

func validateVaultEnvelope(env vaultEnvelope) error {
	if env.Version != vaultVersion {
		return fmt.Errorf("%w: unsupported vault version %d", ErrDecryptFailed, env.Version)
	}

	if env.KDF != vaultKDFName || env.Cipher != vaultCipher {
		return fmt.Errorf("%w: unsupported vault algorithms", ErrDecryptFailed)
	}

	if env.Params.Time < minKDFTime || env.Params.Time > maxKDFTime ||
		env.Params.MemoryKiB < minMemoryKiB || env.Params.MemoryKiB > maxMemoryKiB ||
		env.Params.Threads < minThreads || env.Params.Threads > maxThreads {
		return fmt.Errorf("%w: invalid vault KDF parameters", ErrDecryptFailed)
	}

	return nil
}
