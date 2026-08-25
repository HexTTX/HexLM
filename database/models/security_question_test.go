package models

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSecurityAnswerHashUsesVersionedSlowVerifier(t *testing.T) {
	hash, err := HashSecurityAnswer("blue whale")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(hash, SecurityAnswerHashPrefix))

	valid, legacy := VerifySecurityAnswer("blue whale", "", hash)
	require.True(t, valid)
	require.False(t, legacy)
	valid, _ = VerifySecurityAnswer("wrong", "", hash)
	require.False(t, valid)
}

func TestSecurityAnswerVerifierSupportsLegacyOnlyWithSalt(t *testing.T) {
	legacyHash := HashAnswer("answer", "salt")
	valid, legacy := VerifySecurityAnswer("answer", "salt", legacyHash)
	require.True(t, valid)
	require.True(t, legacy)

	valid, legacy = VerifySecurityAnswer("answer", "", legacyHash)
	require.False(t, valid)
	require.False(t, legacy)
	valid, legacy = VerifySecurityAnswer("answer", "salt", "argon2-v9$hash")
	require.False(t, valid)
	require.False(t, legacy)
}
