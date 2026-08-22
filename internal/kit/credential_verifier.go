package kit

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
)

const CredentialVerifierVersion = "v1"

// NewCredentialVerifier returns a random salt and verifier without retaining
// the original credential.
func NewCredentialVerifier(credential string) (salt, verifier string, err error) {
	if credential == "" {
		return "", "", errors.New("credential is empty")
	}

	saltBytes := make([]byte, 16)
	if _, err := rand.Read(saltBytes); err != nil {
		return "", "", err
	}

	salt = hex.EncodeToString(saltBytes)
	return salt, credentialVerifier(credential, salt), nil
}

// VerifyCredentialVerifier compares a credential against a persisted verifier
// without exposing a prefix-dependent timing signal.
func VerifyCredentialVerifier(credential, salt, verifier string) bool {
	if credential == "" || salt == "" || len(verifier) != sha256.Size*2 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(credentialVerifier(credential, salt)), []byte(verifier)) == 1
}

// EncodeCredentialVerifier formats a versioned verifier for fields that must
// keep a credential kind and its verifier in one database column.
func EncodeCredentialVerifier(kind, credential string) (string, error) {
	if kind == "" {
		return "", errors.New("credential kind is empty")
	}
	if strings.Contains(kind, ":") {
		return "", errors.New("credential kind contains separator")
	}

	salt, verifier, err := NewCredentialVerifier(credential)
	if err != nil {
		return "", err
	}
	return kind + ":" + CredentialVerifierVersion + ":" + salt + ":" + verifier, nil
}

// VerifyEncodedCredential verifies a versioned credential verifier.
func VerifyEncodedCredential(encoded, kind, credential string) bool {
	if !IsEncodedCredentialVerifier(encoded, kind) {
		return false
	}
	parts := strings.Split(encoded, ":")
	return VerifyCredentialVerifier(credential, parts[2], parts[3])
}

// IsEncodedCredentialVerifier reports whether encoded has the complete current
// verifier format without attempting to validate a credential.
func IsEncodedCredentialVerifier(encoded, kind string) bool {
	parts := strings.Split(encoded, ":")
	if len(parts) != 4 || parts[0] != kind || parts[1] != CredentialVerifierVersion {
		return false
	}
	if len(parts[2]) != 32 || len(parts[3]) != sha256.Size*2 {
		return false
	}
	_, saltErr := hex.DecodeString(parts[2])
	_, verifierErr := hex.DecodeString(parts[3])
	return saltErr == nil && verifierErr == nil
}

// MaskCardCredential preserves a stable identifier without retaining a usable
// card credential in audit records.
func MaskCardCredential(cardCode string) string {
	if cardCode == "" {
		return cardCode
	}
	if len(cardCode) <= 4 {
		return "****"
	}
	if len(cardCode) <= 8 {
		return cardCode[:4] + "****"
	}
	return cardCode[:4] + "****" + cardCode[len(cardCode)-4:]
}

func credentialVerifier(credential, salt string) string {
	digest := sha256.Sum256([]byte(credential + ":" + salt))
	return hex.EncodeToString(digest[:])
}
