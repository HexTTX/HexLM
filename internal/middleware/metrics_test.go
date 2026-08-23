/******************************************************************************
 *  File: internal/middleware/metrics_test.go
 *  Description: Unit tests for metrics module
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

func TestRequestMetricsCleansUpAfterDownstreamPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	monitor := core.GetLoadMonitor()
	before := monitor.GetStats()

	router := gin.New()
	router.Use(gin.Recovery(), RequestMetrics())
	router.GET("/panic", func(*gin.Context) { panic("boom") })

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	after := monitor.GetStats()
	require.Equal(t, before.ActiveRequests, after.ActiveRequests)
}
