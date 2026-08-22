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
