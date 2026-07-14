package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestClientAccountLoginRateLimitUsesPressureTestOverrideOnlyInPressureMode(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")

	rate, burst := clientAccountLoginRateLimit()

	require.Equal(t, 5*time.Millisecond, rate)
	require.Equal(t, 400, burst)
}
