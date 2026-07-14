package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClientRegisterRateLimitIsStrictPerIP(t *testing.T) {
	rate, burst := clientRegisterRateLimit()

	require.Equal(t, time.Minute, rate)
	require.Equal(t, 1, burst)
}

func TestClientRegisterRateLimitUsesPressureTestOverrideOnlyInPressureMode(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")

	rate, burst := clientRegisterRateLimit()

	require.Equal(t, 5*time.Millisecond, rate)
	require.Equal(t, 400, burst)
}

func TestClientRegisterRateLimitRejectsSecondRequestFromSameIP(t *testing.T) {
	oldLimiter := kit.GlobalRateLimiter
	t.Cleanup(func() { kit.GlobalRateLimiter = oldLimiter })
	kit.InitRateLimiter(true, "token_bucket", 100, 10, time.Minute)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/client/register", nil)
	c.Request.RemoteAddr = "198.51.100.99:1234"
	rate, burst := clientRegisterRateLimit()

	allowed, errMsg := checkRateLimit(c, rate, burst)
	require.True(t, allowed, errMsg)

	allowed, errMsg = checkRateLimit(c, rate, burst)
	require.False(t, allowed)
	require.NotEmpty(t, errMsg)
}
