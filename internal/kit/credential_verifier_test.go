/******************************************************************************
 *  File: internal/kit/credential_verifier_test.go
 *  Description: Unit tests for credential_verifier module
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
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEncodedCredentialVerifierValidatesCredentialWithoutPersistingPlaintext(t *testing.T) {
	encoded, err := EncodeCredentialVerifier("RESET", "token-123")
	require.NoError(t, err)
	require.NotContains(t, encoded, "token-123")
	require.True(t, IsEncodedCredentialVerifier(encoded, "RESET"))
	require.True(t, VerifyEncodedCredential(encoded, "RESET", "token-123"))
	require.False(t, VerifyEncodedCredential(encoded, "RESET", "wrong-token"))
	require.False(t, VerifyEncodedCredential(encoded, "MANUAL", "token-123"))
}

func TestEncodedCredentialVerifierRejectsMalformedValues(t *testing.T) {
	for _, encoded := range []string{
		"",
		"RESET:token-123",
		"RESET:v1:not-hex-0123456789abcdef012345:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		"RESET:v1:0123456789abcdef0123456789abcdef:too-short",
		"RESET:v3:0123456789abcdef0123456789abcdef:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	} {
		require.False(t, IsEncodedCredentialVerifier(encoded, "RESET"), encoded)
		require.False(t, VerifyEncodedCredential(encoded, "RESET", "token-123"), encoded)
	}

	// A well-formed v2 verifier is structurally valid even when it does not
	// match this credential.
	v2 := "RESET:v2:0123456789abcdef0123456789abcdef:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	require.True(t, IsEncodedCredentialVerifier(v2, "RESET"))
	require.False(t, VerifyEncodedCredential(v2, "RESET", "token-123"))
}

func TestEncodedCredentialVerifierAcceptsLegacyV1(t *testing.T) {
	salt := "0123456789abcdef0123456789abcdef"
	encoded := "RESET:v1:" + salt + ":" + legacyCredentialVerifier("token-123", salt)
	require.True(t, IsEncodedCredentialVerifier(encoded, "RESET"))
	require.True(t, VerifyEncodedCredential(encoded, "RESET", "token-123"))
}

func TestEncodeCredentialVerifierRejectsKindsContainingSeparator(t *testing.T) {
	encoded, err := EncodeCredentialVerifier("RESET:unexpected", "token-123")

	require.Error(t, err)
	require.Empty(t, encoded)
}

func TestMaskCardCredentialPreservesStableNonReplayableIdentifier(t *testing.T) {
	require.Equal(t, "CARD****1234", MaskCardCredential("CARD-CODE-1234"))
	require.Equal(t, "****", MaskCardCredential("1234"))
	require.Equal(t, "CARD****", MaskCardCredential("CARD1234"))
	require.Equal(t, "CARD****1234", MaskCardCredential("CARD****1234"))
	require.NotEqual(t, "CARD****SECRET", MaskCardCredential("CARD****SECRET"))
}

func TestVerifyCredentialVerifierTriesCurrentThenLegacy(t *testing.T) {
	salt := "0123456789abcdef0123456789abcdef"
	v2 := credentialVerifier("token-123", salt)
	v1 := legacyCredentialVerifier("token-123", salt)

	// v2 verifier matches via the current version.
	require.True(t, VerifyCredentialVerifier("token-123", salt, v2))
	// v1 verifier matches via the legacy fallback.
	require.True(t, VerifyCredentialVerifier("token-123", salt, v1))
	// A wrong credential matches neither.
	require.False(t, VerifyCredentialVerifier("token-456", salt, v2))
	// Empty credential is rejected in both attempts.
	require.False(t, VerifyCredentialVerifier("", salt, v2))
}

func TestVerifyCredentialVerifierVersionedRejectsUnknownVersion(t *testing.T) {
	salt := "0123456789abcdef0123456789abcdef"
	v2 := credentialVerifier("token-123", salt)
	// An unknown version string is rejected even when the verifier matches.
	require.False(t, VerifyCredentialVerifierVersioned("token-123", salt, v2, "v9"))
}
