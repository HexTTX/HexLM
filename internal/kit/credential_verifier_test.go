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
		"RESET:v2:0123456789abcdef0123456789abcdef:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		"RESET:v1:not-hex-0123456789abcdef012345:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		"RESET:v1:0123456789abcdef0123456789abcdef:too-short",
	} {
		require.False(t, IsEncodedCredentialVerifier(encoded, "RESET"), encoded)
		require.False(t, VerifyEncodedCredential(encoded, "RESET", "token-123"), encoded)
	}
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
