package kit

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"

	"hexlm/config"
)

// ServerSecrets are the three secrets generated at install time and kept outside the database.
//
// Losing PasswordPepper or StorageKey is unrecoverable: every password hash stops verifying and
// every encrypted column stops decrypting. Losing CardDeriveKey only stops order pages from
// showing card numbers again, because redemption looks cards up by CodeHash. All three are
// backed up apart from the database; backing them up together defeats the point.
type ServerSecrets struct {
	PasswordPepper []byte
	StorageKey     []byte
	CardDeriveKey  []byte
}

const (
	serverSecretLength       = 32
	serverSecretsFileVersion = 1
)

var (
	// ErrServerSecretsNotLoaded is returned by every helper that needs a server secret before
	// LoadServerSecrets, EnsureServerSecrets or InstallServerSecrets has run.
	ErrServerSecretsNotLoaded = errors.New("server secrets are not loaded")
	// ErrServerSecretsFileExists guards the one-time initialization from replacing secrets
	// that existing hashes and ciphertexts depend on.
	ErrServerSecretsFileExists = errors.New("server secrets file already exists")
)

type serverSecretsFile struct {
	Version        int    `json:"version"`
	PasswordPepper string `json:"password_pepper"`
	StorageKey     string `json:"storage_key"`
	CardDeriveKey  string `json:"card_derive_key"`
}

var activeServerSecrets atomic.Pointer[ServerSecrets]

// GenerateServerSecrets draws three independent 32-byte secrets from the system CSPRNG.
func GenerateServerSecrets() (*ServerSecrets, error) {
	secrets := &ServerSecrets{}
	for _, target := range []*[]byte{&secrets.PasswordPepper, &secrets.StorageKey, &secrets.CardDeriveKey} {
		value := make([]byte, serverSecretLength)
		if _, err := rand.Read(value); err != nil {
			return nil, fmt.Errorf("generate server secret: %w", err)
		}
		*target = value
	}
	return secrets, nil
}

func (secrets *ServerSecrets) validate() error {
	if secrets == nil {
		return errors.New("server secrets are empty")
	}
	named := []struct {
		name  string
		value []byte
	}{
		{"password_pepper", secrets.PasswordPepper},
		{"storage_key", secrets.StorageKey},
		{"card_derive_key", secrets.CardDeriveKey},
	}
	for _, item := range named {
		if len(item.value) != serverSecretLength {
			return fmt.Errorf("server secret %s must be %d bytes", item.name, serverSecretLength)
		}
	}
	// Identical values would mean one leak exposes two roles; a correct generator never does this.
	if bytes.Equal(secrets.PasswordPepper, secrets.StorageKey) ||
		bytes.Equal(secrets.PasswordPepper, secrets.CardDeriveKey) ||
		bytes.Equal(secrets.StorageKey, secrets.CardDeriveKey) {
		return errors.New("server secrets must be distinct")
	}
	return nil
}

func (secrets *ServerSecrets) clone() *ServerSecrets {
	return &ServerSecrets{
		PasswordPepper: append([]byte(nil), secrets.PasswordPepper...),
		StorageKey:     append([]byte(nil), secrets.StorageKey...),
		CardDeriveKey:  append([]byte(nil), secrets.CardDeriveKey...),
	}
}

// WriteServerSecretsFile creates path with owner-only permissions. It never overwrites an
// existing file: replacing the secrets would orphan every hash and ciphertext made with them.
func WriteServerSecretsFile(path string, secrets *ServerSecrets) error {
	if err := secrets.validate(); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(serverSecretsFile{
		Version:        serverSecretsFileVersion,
		PasswordPepper: base64.StdEncoding.EncodeToString(secrets.PasswordPepper),
		StorageKey:     base64.StdEncoding.EncodeToString(secrets.StorageKey),
		CardDeriveKey:  base64.StdEncoding.EncodeToString(secrets.CardDeriveKey),
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode server secrets: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create server secrets directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%w: %s", ErrServerSecretsFileExists, path)
	}
	if err != nil {
		return fmt.Errorf("create server secrets file: %w", err)
	}
	_, writeErr := file.Write(append(encoded, '\n'))
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		_ = os.Remove(path)
		return fmt.Errorf("write server secrets file: %w", writeErr)
	}
	return nil
}

// ReadServerSecretsFile parses and validates a secrets file without activating it.
func ReadServerSecretsFile(path string) (*ServerSecrets, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read server secrets file: %w", err)
	}
	var stored serverSecretsFile
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&stored); err != nil {
		return nil, fmt.Errorf("parse server secrets file %s: %w", path, err)
	}
	if stored.Version != serverSecretsFileVersion {
		return nil, fmt.Errorf("server secrets file %s has unsupported version %d", path, stored.Version)
	}
	secrets := &ServerSecrets{}
	for _, field := range []struct {
		name   string
		value  string
		target *[]byte
	}{
		{"password_pepper", stored.PasswordPepper, &secrets.PasswordPepper},
		{"storage_key", stored.StorageKey, &secrets.StorageKey},
		{"card_derive_key", stored.CardDeriveKey, &secrets.CardDeriveKey},
	} {
		if field.value == "" {
			return nil, fmt.Errorf("server secrets file %s is missing %s", path, field.name)
		}
		decoded, err := base64.StdEncoding.DecodeString(field.value)
		if err != nil {
			return nil, fmt.Errorf("server secrets file %s has an invalid %s: %w", path, field.name, err)
		}
		*field.target = decoded
	}
	if err := secrets.validate(); err != nil {
		return nil, fmt.Errorf("server secrets file %s: %w", path, err)
	}
	return secrets, nil
}

// InstallServerSecrets activates secrets for this process after validating them.
func InstallServerSecrets(secrets *ServerSecrets) error {
	if err := secrets.validate(); err != nil {
		return err
	}
	activeServerSecrets.Store(secrets.clone())
	return nil
}

// LoadServerSecrets activates the secrets file of an installed deployment. A missing or broken
// file stops startup; generating a replacement here would silently orphan existing data.
func LoadServerSecrets() error {
	path := config.GetSecretsFilePath()
	secrets, err := ReadServerSecretsFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("server secrets file %s not found; restore it from its backup, or run --init-secrets once on a deployment whose database holds no hashed or encrypted data yet: %w", path, err)
		}
		return err
	}
	return InstallServerSecrets(secrets)
}

// EnsureServerSecrets is for the installer only: it reuses a valid existing file, for example
// after an interrupted install, and otherwise generates and writes a new one.
func EnsureServerSecrets() error {
	path := config.GetSecretsFilePath()
	secrets, err := ReadServerSecretsFile(path)
	if err == nil {
		return InstallServerSecrets(secrets)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return InitServerSecretsFile(path)
}

// InitServerSecretsFile generates, writes and activates a new secrets file at path.
func InitServerSecretsFile(path string) error {
	secrets, err := GenerateServerSecrets()
	if err != nil {
		return err
	}
	if err := WriteServerSecretsFile(path, secrets); err != nil {
		return err
	}
	return InstallServerSecrets(secrets)
}

// ServerSecretsLoaded reports whether this process has active server secrets.
func ServerSecretsLoaded() bool {
	return activeServerSecrets.Load() != nil
}

// ClearServerSecrets deactivates the secrets; it exists for tests that cover the unloaded path.
func ClearServerSecrets() {
	activeServerSecrets.Store(nil)
}

func currentServerSecrets() (*ServerSecrets, error) {
	secrets := activeServerSecrets.Load()
	if secrets == nil {
		return nil, ErrServerSecretsNotLoaded
	}
	return secrets, nil
}

// storageKey returns a copy of the encryption-at-rest key that callers may zero after use.
func storageKey() ([]byte, error) {
	secrets, err := currentServerSecrets()
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), secrets.StorageKey...), nil
}

/// passwordPepper returns a copy of the pepper mixed into password hashes, contact digests and
// device fingerprints.
func passwordPepper() ([]byte, error) {
	secrets, err := currentServerSecrets()
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), secrets.PasswordPepper...), nil
}

// cardDeriveKey returns a copy of the key that derives card numbers from RedeemCodeID.
func cardDeriveKey() ([]byte, error) {
	secrets, err := currentServerSecrets()
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), secrets.CardDeriveKey...), nil
}
