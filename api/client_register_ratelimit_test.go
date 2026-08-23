/******************************************************************************
 *  File: api/client_register_ratelimit_test.go
 *  Description: Unit tests for client_register_ratelimit module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-14
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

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
	rate, burst := clientRegisterRateLimitFor("198.51.100.99")

	require.Equal(t, time.Minute, rate)
	require.Equal(t, 1, burst)
}

func TestClientRegisterRateLimitUsesPressureTestOverrideOnlyForAllowedSource(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_MODE", "capacity")
	t.Setenv("PRESSURE_TEST_ENABLED", "true")
	t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
	t.Setenv("PRESSURE_TEST_RUN_ID", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

	rate, burst := clientRegisterRateLimitFor("203.0.113.9")

	require.Equal(t, 5*time.Millisecond, rate)
	require.Equal(t, 400, burst)

	rate, burst = clientRegisterRateLimitFor("203.0.113.10")
	require.Equal(t, time.Minute, rate)
	require.Equal(t, 1, burst)
}

func TestClientRegisterRateLimitRejectsSecondRequestFromSameIP(t *testing.T) {
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.InitRateLimiter(true, "token_bucket", 100, 10, time.Minute)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/client/register", nil)
	c.Request.RemoteAddr = "198.51.100.99:1234"
	rate, burst := clientRegisterRateLimitFor(c.ClientIP())

	allowed, errMsg := checkRateLimit(c, rate, burst)
	require.True(t, allowed, errMsg)

	allowed, errMsg = checkRateLimit(c, rate, burst)
	require.False(t, allowed)
	require.NotEmpty(t, errMsg)
}
