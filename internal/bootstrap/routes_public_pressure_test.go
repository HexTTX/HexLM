/******************************************************************************
 *  File: internal/bootstrap/routes_public_pressure_test.go
 *  Description: Unit tests for routes_public_pressure module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-17
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const pressureTestRunID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestHealthPreflightReturnsResolvedClientIPOnlyForTheActiveRun(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_MODE", "capacity")
	t.Setenv("PRESSURE_TEST_ENABLED", "true")
	t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
	t.Setenv("PRESSURE_TEST_RUN_ID", pressureTestRunID)

	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.InitRateLimiter(true, "token_bucket", 100, 100, time.Minute)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	registerHealthRoutes(router)

	request := httptest.NewRequest(http.MethodGet, "/health?pressure_preflight="+pressureTestRunID, nil)
	request.RemoteAddr = "203.0.113.9:4321"
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"status":"ok","client_ip":"203.0.113.9"}`, recorder.Body.String())
}

func TestHealthPreflightDoesNotExposeClientIPWithoutAnActiveRun(t *testing.T) {
	t.Setenv("APP_ENV", "production")

	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.InitRateLimiter(true, "token_bucket", 100, 100, time.Minute)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	registerHealthRoutes(router)

	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	request.RemoteAddr = "203.0.113.9:4321"
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.NotContains(t, recorder.Body.String(), "client_ip")
	require.Contains(t, recorder.Body.String(), "timestamp")
}
