package kit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTOTPRFC6238AndReplayProtection(t *testing.T) {
	// RFC 6238 SHA-1 test secret "12345678901234567890" -> Base32 GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	at := time.Unix(59, 0).UTC()
	code, err := GenerateTOTPCode(secret, at)
	require.NoError(t, err)
	require.Equal(t, "287082", code)

	step, ok := VerifyTOTPCode(secret, code, at, 1, 0)
	require.True(t, ok)
	require.Equal(t, int64(1), step)

	// Reusing the same step must be rejected.
	_, ok = VerifyTOTPCode(secret, code, at, 1, step)
	require.False(t, ok)

	// Adjacent step within ±1 skew succeeds (step 1 -> step 2).
	nextAt := time.Unix(75, 0).UTC()
	nextCode, err := GenerateTOTPCode(secret, nextAt)
	require.NoError(t, err)
	nextStep, ok := VerifyTOTPCode(secret, nextCode, at, 1, step)
	require.True(t, ok)
	require.Equal(t, int64(2), nextStep)

	uri := BuildTOTPURI("HexLM", "admin", secret)
	require.Contains(t, uri, "otpauth://totp/HexLM:admin?")
	require.Contains(t, uri, "secret="+secret)
	require.Contains(t, uri, "issuer=HexLM")
}

func TestRecoveryCodesGenerationAndHashing(t *testing.T) {
	codes, err := GenerateRecoveryCodes(RecoveryCodeCount)
	require.NoError(t, err)
	require.Len(t, codes, RecoveryCodeCount)
	for _, c := range codes {
		require.Len(t, c, 9)
		require.Equal(t, byte('-'), c[4])
	}
	require.Equal(t, HashRecoveryCode(codes[0]), HashRecoveryCode("  "+codes[0][:4]+" "+codes[0][5:]+"  "))
}
