package kit

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const boundCiphertextPrefix = "v2:"

// EncryptKey seals plaintext for storage with the server storage key (AES-256-GCM).
// The result is base64(nonce || ciphertext); an empty plaintext stays empty.
func EncryptKey(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	gcm, err := storageAEAD()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plaintext), nil)), nil
}

// DecryptKey opens a value produced by EncryptKey; an empty ciphertext stays empty.
func DecryptKey(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("failed to decode base64: %w", err)
	}
	gcm, err := storageAEAD()
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}
	plaintext, err := gcm.Open(nil, data[:nonceSize], data[nonceSize:], nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}
	return string(plaintext), nil
}

// SealBound seals plaintext with the server storage key and binds it to aad: the result opens only
// with the same aad, so a ciphertext copied into another row's context does not decrypt. The result
// is base64(nonce || ciphertext).
func SealBound(plaintext, aad []byte) (string, error) {
	gcm, err := storageAEAD()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, plaintext, aad)), nil
}

// OpenBound opens a value produced by SealBound with the aad it was sealed with.
func OpenBound(ciphertext string, aad []byte) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return nil, fmt.Errorf("failed to decode base64: %w", err)
	}
	gcm, err := storageAEAD()
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return nil, fmt.Errorf("ciphertext too short")
	}
	plaintext, err := gcm.Open(nil, data[:nonceSize], data[nonceSize:], aad)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt: %w", err)
	}
	return plaintext, nil
}

// SealBoundBytes is SealBound without the base64: nonce || ciphertext, for files kept on disk.
func SealBoundBytes(plaintext, aad []byte) ([]byte, error) {
	gcm, err := storageAEAD()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize(), gcm.NonceSize()+len(plaintext)+gcm.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}
	return gcm.Seal(nonce, nonce, plaintext, aad), nil
}

// OpenBoundBytes opens a value produced by SealBoundBytes with the aad it was sealed with.
func OpenBoundBytes(sealed, aad []byte) ([]byte, error) {
	gcm, err := storageAEAD()
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(sealed) < nonceSize {
		return nil, fmt.Errorf("ciphertext too short")
	}
	plaintext, err := gcm.Open(nil, sealed[:nonceSize], sealed[nonceSize:], aad)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt: %w", err)
	}
	return plaintext, nil
}

// StorageMAC authenticates message with HMAC-SHA256 under a key derived from the storage key for one
// purpose, so a MAC made for one use never verifies for another.
func StorageMAC(purpose string, message []byte) ([]byte, error) {
	key, err := storageKey()
	if err != nil {
		return nil, fmt.Errorf("failed to get storage key: %w", err)
	}
	defer zeroBytes(key)
	derive := hmac.New(sha256.New, key)
	derive.Write([]byte(purpose))
	sub := derive.Sum(nil)
	defer zeroBytes(sub)
	mac := hmac.New(sha256.New, sub)
	mac.Write(message)
	return mac.Sum(nil), nil
}

// EncryptBoundKey seals plaintext using a domain-separated key derived from the server storage key
// and authenticates (domain, rowID, column) as AES-GCM AAD so ciphertexts cannot be transplanted
// across tables, rows, or columns.
func EncryptBoundKey(plaintext, domain, rowID, column string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	gcm, err := domainStorageAEAD(domain)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}
	aad := boundKeyAAD(domain, rowID, column)
	return boundCiphertextPrefix + base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plaintext), aad)), nil
}

// DecryptBoundKey opens a ciphertext sealed by EncryptBoundKey for the exact (domain, rowID, column)
// context, while transparently opening legacy unprefixed EncryptKey ciphertexts during upgrade.
func DecryptBoundKey(ciphertext, domain, rowID, column string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	if !strings.HasPrefix(ciphertext, boundCiphertextPrefix) {
		return DecryptKey(ciphertext)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, boundCiphertextPrefix))
	if err != nil {
		return "", fmt.Errorf("failed to decode base64: %w", err)
	}
	gcm, err := domainStorageAEAD(domain)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}
	plaintext, err := gcm.Open(nil, data[:nonceSize], data[nonceSize:], boundKeyAAD(domain, rowID, column))
	if err != nil {
		return "", fmt.Errorf("failed to decrypt bound key: %w", err)
	}
	return string(plaintext), nil
}

func boundKeyAAD(domain, rowID, column string) []byte {
	return []byte(domain + ":" + rowID + ":" + column)
}

func domainStorageAEAD(domain string) (cipher.AEAD, error) {
	master, err := storageKey()
	if err != nil {
		return nil, fmt.Errorf("failed to get storage key: %w", err)
	}
	defer zeroBytes(master)
	mac := hmac.New(sha256.New, master)
	_, _ = mac.Write([]byte("hexlm:storage:v2:" + domain))
	subkey := mac.Sum(nil)
	defer zeroBytes(subkey)
	block, err := aes.NewCipher(subkey)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}
	return gcm, nil
}

func storageAEAD() (cipher.AEAD, error) {
	key, err := storageKey()
	if err != nil {
		return nil, fmt.Errorf("failed to get storage key: %w", err)
	}
	defer zeroBytes(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}
	return gcm, nil
}

// GenerateRandomKey returns length random bytes encoded as standard base64.
func GenerateRandomKey(length int) (string, error) {
	if length < 0 {
		return "", errors.New("key length cannot be negative")
	}
	key := make([]byte, length)
	if _, err := rand.Read(key); err != nil {
		return "", fmt.Errorf("failed to generate random key: %w", err)
	}
	return base64.StdEncoding.EncodeToString(key), nil
}
