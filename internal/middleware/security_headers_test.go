/******************************************************************************
 *  File: internal/middleware/security_headers_test.go
 *  Description: Unit tests for security_headers module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package middleware

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSecurityHeadersMiddlewareSetsBaselineHeaders(t *testing.T) {
	withSecurityConfig(t, config.SecurityConfig{})

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(SecurityHeadersMiddleware())
	router.GET("/health", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "nosniff", recorder.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "DENY", recorder.Header().Get("X-Frame-Options"))
	require.Equal(t, "1; mode=block", recorder.Header().Get("X-XSS-Protection"))
	require.Equal(t, "strict-origin-when-cross-origin", recorder.Header().Get("Referrer-Policy"))
	require.Equal(t, "geolocation=(), microphone=(), camera=()", recorder.Header().Get("Permissions-Policy"))
	require.Empty(t, recorder.Header().Get("Content-Security-Policy"))
	require.Empty(t, recorder.Header().Get("Strict-Transport-Security"))
}

func TestSecurityHeadersMiddlewareSetsCSPByEnvironment(t *testing.T) {
	withSecurityConfig(t, config.SecurityConfig{
		CSP: config.CSPConfig{
			Enabled:           true,
			Policy:            "default-src 'self'; frame-ancestors 'none'",
			DevelopmentPolicy: "default-src 'self'; connect-src 'self' ws://localhost:*",
		},
	})

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(SecurityHeadersMiddleware())
	router.GET("/health", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, "default-src 'self'; frame-ancestors 'none'", recorder.Header().Get("Content-Security-Policy"))

	config.ConfigData.App.Environment = "development"
	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/health", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, "default-src 'self'; connect-src 'self' ws://localhost:*", recorder.Header().Get("Content-Security-Policy"))
}

func TestSecurityHeadersMiddlewareSetsHSTSOnlyForHTTPSUnlessForced(t *testing.T) {
	withSecurityConfig(t, config.SecurityConfig{
		HSTS: config.HSTSConfig{
			Enabled:           true,
			MaxAge:            63072000,
			IncludeSubDomains: true,
			Preload:           true,
		},
	})

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(SecurityHeadersMiddleware())
	router.GET("/health", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	router.ServeHTTP(recorder, request)
	require.Empty(t, recorder.Header().Get("Strict-Transport-Security"))

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/health", nil)
	request.TLS = &tls.ConnectionState{}
	router.ServeHTTP(recorder, request)
	require.Equal(t, "max-age=63072000; includeSubDomains; preload", recorder.Header().Get("Strict-Transport-Security"))

	config.ConfigData.Server.ProxyMode = "nginx"
	config.ConfigData.Server.TrustedProxies = []string{"127.0.0.1"}
	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/health", nil)
	request.RemoteAddr = "127.0.0.1:3456"
	request.Header.Set("X-Forwarded-Proto", "https")
	router.ServeHTTP(recorder, request)
	require.Equal(t, "max-age=63072000; includeSubDomains; preload", recorder.Header().Get("Strict-Transport-Security"))

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/health", nil)
	request.RemoteAddr = "198.51.100.10:3456"
	request.Header.Set("X-Forwarded-Proto", "https")
	router.ServeHTTP(recorder, request)
	require.Empty(t, recorder.Header().Get("Strict-Transport-Security"))

	config.ConfigData.Server.TrustedProxies = []string{"127.0.0.1", "invalid"}
	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/health", nil)
	request.RemoteAddr = "127.0.0.1:3456"
	request.Header.Set("X-Forwarded-Proto", "https")
	router.ServeHTTP(recorder, request)
	require.Empty(t, recorder.Header().Get("Strict-Transport-Security"))

	config.ConfigData.Security.HSTS.Force = true
	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/health", nil)
	router.ServeHTTP(recorder, request)
	require.Equal(t, "max-age=63072000; includeSubDomains; preload", recorder.Header().Get("Strict-Transport-Security"))
}

func withSecurityConfig(t *testing.T, security config.SecurityConfig) {
	t.Helper()

	oldConfig := config.ConfigData
	cfg := config.DefaultConfig()
	cfg.Security = security
	cfg.App.Environment = "production"
	config.ConfigData = cfg
	t.Cleanup(func() {
		config.ConfigData = oldConfig
	})
}
