/******************************************************************************
 *  File: internal/kit/response_i18n_boundary_test.go
 *  Description: Unit tests for response_i18n_boundary module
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

package kit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBusinessErrorKeepsChineseWithoutLocaleMiddleware(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		ParamError(c)
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/error", nil)
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, CodeParamError, response.Code)
	require.Equal(t, "参数错误", response.Message)
}

func TestBusinessErrorCodeIncludesReason(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		BusinessErrorCode(c, CodeAppAuthFailed)
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/error", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, CodeAppAuthFailed, response.Code)
	require.NotEmpty(t, response.Message)
	require.Equal(t, ReasonAppAuthFailed, response.Reason)
}
