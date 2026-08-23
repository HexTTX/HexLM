/******************************************************************************
 *  File: internal/kit/shop_crypto.go
 *  Description: Shared utilities for shop / cryptography, exposing DeriveShopDomainKey, EncryptShopSecret, DecryptShopSecret
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	shopCryptoEnvelopeVersion     = "shop-v1"
	shopEncryptionKeyDomainPrefix = "encryption/"
	shopDigestKeyDomainPrefix     = "digest/"
)

// DeriveShopDomainKey derives an isolated key from the configured master key.
// The returned key is a copy owned by the caller and must not be persisted.
func DeriveShopDomainKey(domain string) ([]byte, error) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return nil, errors.New("shop crypto domain is empty")
	}

	master, err := GetMasterKey()
	if err != nil {
		return nil, err
	}
	defer zeroBytes(master)

	mac := hmac.New(sha256.New, master)
	_, _ = io.WriteString(mac, "hexlm/shop/")
	_, _ = io.WriteString(mac, domain)
	return mac.Sum(nil), nil
}

// EncryptShopSecret encrypts a value with an isolated AES-GCM domain key.
func EncryptShopSecret(plaintext, domain string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	key, err := DeriveShopDomainKey(shopEncryptionKeyDomainPrefix + domain)
	if err != nil {
		return "", err
	}
	defer zeroBytes(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create shop cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create shop GCM: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate shop nonce: %w", err)
	}
	aad := shopCryptoAAD(domain)
	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), aad)
	envelope := make([]byte, 0, len(nonce)+len(ciphertext))
	envelope = append(envelope, nonce...)
	envelope = append(envelope, ciphertext...)
	return shopCryptoEnvelopeVersion + ":" + base64.RawURLEncoding.EncodeToString(envelope), nil
}

// DecryptShopSecret decrypts a value previously produced by EncryptShopSecret.
func DecryptShopSecret(ciphertext, domain string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	prefix := shopCryptoEnvelopeVersion + ":"
	if !strings.HasPrefix(ciphertext, prefix) {
		return "", errors.New("unsupported shop cipher envelope")
	}
	encoded := strings.TrimPrefix(ciphertext, prefix)
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("invalid shop cipher envelope")
	}

	key, err := DeriveShopDomainKey(shopEncryptionKeyDomainPrefix + domain)
	if err != nil {
		return "", err
	}
	defer zeroBytes(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create shop cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create shop GCM: %w", err)
	}
	if len(data) < gcm.NonceSize()+gcm.Overhead() {
		return "", errors.New("shop cipher envelope is too short")
	}
	nonce, body := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, body, shopCryptoAAD(domain))
	if err != nil {
		return "", errors.New("invalid shop cipher envelope")
	}
	return string(plaintext), nil
}

// ShopDomainDigest returns a keyed, stable digest suitable for equality lookup.
func ShopDomainDigest(value, domain string) (string, error) {
	key, err := DeriveShopDomainKey(shopDigestKeyDomainPrefix + domain)
	if err != nil {
		return "", err
	}
	defer zeroBytes(key)
	mac := hmac.New(sha256.New, key)
	_, _ = io.WriteString(mac, value)
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// ShopTokenHash hashes a bearer token for persistence. The raw token is never
// needed to look up a session after this function returns.
func ShopTokenHash(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

// ConstantTimeStringEqual compares two strings without an early-exit timing
// signal when they have the same length.
func ConstantTimeStringEqual(left, right string) bool {
	if len(left) != len(right) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

// GenerateShopGenerationID creates a non-secret, high-entropy generation ID.
func GenerateShopGenerationID() (string, error) {
	value := make([]byte, 24)
	if _, err := io.ReadFull(rand.Reader, value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

// DeriveShopRecoveryCode deterministically derives a six-digit code for a
// generation. Only the caller that sends or verifies it should see the code.
func DeriveShopRecoveryCode(orderID, generationID string, expiresAt time.Time) (string, error) {
	if strings.TrimSpace(orderID) == "" || strings.TrimSpace(generationID) == "" || expiresAt.IsZero() {
		return "", errors.New("recovery code context is incomplete")
	}
	key, err := DeriveShopDomainKey("recovery-code")
	if err != nil {
		return "", err
	}
	defer zeroBytes(key)
	mac := hmac.New(sha256.New, key)
	_, _ = io.WriteString(mac, orderID)
	_, _ = mac.Write([]byte("|"))
	_, _ = io.WriteString(mac, generationID)
	_, _ = mac.Write([]byte("|"))
	_, _ = io.WriteString(mac, expiresAt.UTC().Format(time.RFC3339Nano))
	digest := mac.Sum(nil)
	value := binary.BigEndian.Uint32(digest[:4]) % 1_000_000
	return fmt.Sprintf("%06d", value), nil
}

// NormalizeShopBuyerEmail trims surrounding space and lowercases only the
// domain, preserving the local part exactly as entered.
func NormalizeShopBuyerEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return "", errors.New("email is required")
	}
	if !utf8.ValidString(email) || len(email) > 128 || strings.ContainsAny(email, "\r\n\t ") {
		return "", errors.New("invalid email")
	}
	if strings.Count(email, "@") != 1 {
		return "", errors.New("invalid email")
	}
	parts := strings.SplitN(email, "@", 2)
	local, domain := parts[0], parts[1]
	if local == "" || domain == "" || strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return "", errors.New("invalid email")
	}
	domain = strings.ToLower(domain)
	if strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") || !strings.Contains(domain, ".") {
		return "", errors.New("invalid email")
	}
	for _, r := range domain {
		if r != '.' && r != '-' && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return "", errors.New("invalid email")
		}
	}
	return local + "@" + domain, nil
}

// MaskShopBuyerEmail returns a bounded preview safe for logs and admin DTOs.
func MaskShopBuyerEmail(email string) string {
	parts := strings.SplitN(email, "@", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "***"
	}
	runes := []rune(parts[0])
	keep := 1
	if len(runes) > 4 {
		keep = 2
	}
	return string(runes[:keep]) + "***@" + parts[1]
}

func shopCryptoAAD(domain string) []byte {
	return []byte(shopCryptoEnvelopeVersion + ":" + strings.TrimSpace(domain))
}

func zeroBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}
