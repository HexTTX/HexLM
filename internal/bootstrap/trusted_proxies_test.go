/******************************************************************************
 *  File: internal/bootstrap/trusted_proxies_test.go
 *  Description: Unit tests for trusted_proxies module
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

package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestConfigureTrustedProxiesDirectModeIgnoresForwardedFor(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Server.ProxyMode = "direct"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	router := gin.New()
	configureTrustedProxies(router)
	router.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = "198.51.100.10:3456"
	req.Header.Set("X-Forwarded-For", "203.0.113.8")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "198.51.100.10", resp.Body.String())
}

func TestConfigureTrustedProxiesUsesForwardedForFromConfiguredProxy(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Server.ProxyMode = "nginx"
	config.ConfigData.Server.TrustedProxies = []string{"127.0.0.1"}
	t.Cleanup(func() { config.ConfigData = oldConfig })

	router := gin.New()
	configureTrustedProxies(router)
	router.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = "127.0.0.1:3456"
	req.Header.Set("X-Forwarded-For", "203.0.113.8")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "203.0.113.8", resp.Body.String())
}

func TestConfigureTrustedProxiesAutoModeFailsClosed(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Server.ProxyMode = "auto"
	config.ConfigData.Server.TrustedProxies = []string{"127.0.0.1"}
	t.Cleanup(func() { config.ConfigData = oldConfig })

	router := gin.New()
	configureTrustedProxies(router)
	router.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = "127.0.0.1:3456"
	req.Header.Set("X-Forwarded-For", "203.0.113.8")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	require.Equal(t, "127.0.0.1", resp.Body.String())
}
