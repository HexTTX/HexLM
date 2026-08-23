/******************************************************************************
 *  File: internal/middleware/install_test.go
 *  Description: Unit tests for install module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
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
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/core"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestInstallGuardMatchesInstallPathBySegment(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousInstalled := core.IsRuntimeInstalled()
	core.SetRuntimeInstalled(false)
	t.Cleanup(func() { core.SetRuntimeInstalled(previousInstalled) })

	router := gin.New()
	router.Use(InstallGuard())
	router.GET("/*path", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	for _, path := range []string{"/api/install", "/api/install/status"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			require.Equal(t, http.StatusNoContent, response.Code)
		})
	}

	for _, path := range []string{"/api/installXYZ", "/api/install-legacy/status"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			require.Equal(t, http.StatusServiceUnavailable, response.Code)
			require.Contains(t, response.Body.String(), "install_required")
		})
	}
}
