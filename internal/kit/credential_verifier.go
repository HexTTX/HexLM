/******************************************************************************
 *  File: internal/kit/credential_verifier.go
 *  Description: Shared utilities for credential, exposing NewCredentialVerifier, VerifyCredentialVerifier, VerifyCredentialVerifierVersioned
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-19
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
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"

	"golang.org/x/crypto/pbkdf2"
)

const CredentialVerifierVersion = "v2"
const legacyCredentialVerifierVersion = "v1"
const credentialVerifierIterations = 120000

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
	return VerifyCredentialVerifierVersioned(credential, salt, verifier, CredentialVerifierVersion) ||
		VerifyCredentialVerifierVersioned(credential, salt, verifier, legacyCredentialVerifierVersion)
}

// VerifyCredentialVerifierVersioned verifies a persisted verifier using the
// algorithm declared by its version field. Unknown versions are rejected.
func VerifyCredentialVerifierVersioned(credential, salt, verifier, version string) bool {
	if credential == "" || salt == "" || len(verifier) != sha256.Size*2 {
		return false
	}
	var expected string
	switch version {
	case CredentialVerifierVersion:
		expected = credentialVerifier(credential, salt)
	case legacyCredentialVerifierVersion:
		expected = legacyCredentialVerifier(credential, salt)
	default:
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(verifier)) == 1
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
	return VerifyCredentialVerifierVersioned(credential, parts[2], parts[3], parts[1])
}

// IsEncodedCredentialVerifier reports whether encoded has the complete current
// verifier format without attempting to validate a credential.
func IsEncodedCredentialVerifier(encoded, kind string) bool {
	parts := strings.Split(encoded, ":")
	if len(parts) != 4 || parts[0] != kind || (parts[1] != CredentialVerifierVersion && parts[1] != legacyCredentialVerifierVersion) {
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
	digest := pbkdf2.Key([]byte(credential), []byte(salt), credentialVerifierIterations, sha256.Size, sha256.New)
	return hex.EncodeToString(digest)
}

func legacyCredentialVerifier(credential, salt string) string {
	digest := sha256.Sum256([]byte(credential + ":" + salt))
	return hex.EncodeToString(digest[:])
}
