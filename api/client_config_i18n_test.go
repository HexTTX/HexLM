/******************************************************************************
 *  File: api/client_config_i18n_test.go
 *  Description: Unit tests for client_config_i18n module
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

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClientGetConfigUsesEnglishForLocalizedParamError(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/public/client/config", middleware.LocaleMiddleware(), ClientGetConfig)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/public/client/config", nil)
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response kit.BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, kit.CodeParamError, response.Code)
	require.Equal(t, "Missing app ID", response.Message)
	require.Equal(t, kit.ReasonInvalidParams, response.Reason)
}

func TestClientGetConfigKeepsChineseDefaultParamError(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/public/client/config", middleware.LocaleMiddleware(), ClientGetConfig)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/public/client/config", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response kit.BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, kit.CodeParamError, response.Code)
	require.Equal(t, "缺少应用ID", response.Message)
	require.Equal(t, kit.ReasonInvalidParams, response.Reason)
}
