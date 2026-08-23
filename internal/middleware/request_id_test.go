/******************************************************************************
 *  File: internal/middleware/request_id_test.go
 *  Description: Unit tests for request_id module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-31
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
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRequestIDMiddlewareGeneratesHeaderAndContextValue(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RequestIDMiddleware())
	router.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"request_id": GetRequestID(c)})
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/ping", nil)
	router.ServeHTTP(recorder, request)

	requestID := recorder.Header().Get("X-Request-ID")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.NotEmpty(t, requestID)
	require.JSONEq(t, `{"request_id":"`+requestID+`"}`, recorder.Body.String())
}

func TestRequestIDMiddlewareReusesIncomingHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RequestIDMiddleware())
	router.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"request_id": GetRequestID(c)})
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/ping", nil)
	request.Header.Set("X-Request-ID", "req-from-client")
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "req-from-client", recorder.Header().Get("X-Request-ID"))
	require.JSONEq(t, `{"request_id":"req-from-client"}`, recorder.Body.String())
}

func TestRequestIDMiddlewareRejectsUntrustedIncomingValues(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RequestIDMiddleware())
	router.GET("/ping", func(c *gin.Context) {
		c.String(http.StatusOK, GetRequestID(c))
	})

	for _, incoming := range []string{"bad value", "bad\nvalue", strings.Repeat("a", maxRequestIDLength+1), "用户-1"} {
		t.Run(incoming, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/ping", nil)
			request.Header.Set("X-Request-ID", incoming)
			router.ServeHTTP(recorder, request)

			generated := recorder.Header().Get("X-Request-ID")
			require.NotEqual(t, incoming, generated)
			require.NotEmpty(t, generated)
			require.Equal(t, generated, recorder.Body.String())
		})
	}
}
