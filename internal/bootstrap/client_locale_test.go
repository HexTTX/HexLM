/******************************************************************************
 *  File: internal/bootstrap/client_locale_test.go
 *  Description: Unit tests for client_locale module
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

package bootstrap

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClientRouteLocaleMiddlewareEnablesEnglishBusinessErrors(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	client := router.Group("/client")
	client.Use(testClientLocaleMiddleware())
	client.GET("/error", func(c *gin.Context) {
		kit.ParamError(c)
	})
	router.GET("/admin/error", func(c *gin.Context) {
		kit.ParamError(c)
	})

	clientRecorder := httptest.NewRecorder()
	clientRequest := httptest.NewRequest(http.MethodGet, "/client/error", nil)
	clientRequest.Header.Set("Accept-Language", "en-US,en;q=0.9")
	router.ServeHTTP(clientRecorder, clientRequest)

	var clientResponse kit.BusinessResponse
	require.NoError(t, json.Unmarshal(clientRecorder.Body.Bytes(), &clientResponse))
	require.Equal(t, "Invalid parameters", clientResponse.Message)

	adminRecorder := httptest.NewRecorder()
	adminRequest := httptest.NewRequest(http.MethodGet, "/admin/error", nil)
	adminRequest.Header.Set("Accept-Language", "en-US,en;q=0.9")
	router.ServeHTTP(adminRecorder, adminRequest)

	var adminResponse kit.BusinessResponse
	require.NoError(t, json.Unmarshal(adminRecorder.Body.Bytes(), &adminResponse))
	require.Equal(t, "参数错误", adminResponse.Message)
}

func testClientLocaleMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		kit.SetLocaleToContext(c, "en-US")
		c.Next()
	}
}
