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
