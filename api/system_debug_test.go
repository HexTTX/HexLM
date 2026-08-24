/******************************************************************************
 *  File: api/system_debug_test.go
 *  Description: Handler regression tests for system debugging snapshots
 ******************************************************************************/

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetSystemDebugReturnsRuntimeSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)

	metricsMutex.Lock()
	originalCachedCPU := cachedCPUPercent
	cachedCPUPercent = 12.345
	metricsMutex.Unlock()
	t.Cleanup(func() {
		metricsMutex.Lock()
		cachedCPUPercent = originalCachedCPU
		metricsMutex.Unlock()
	})

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/v1/system/debug", nil)

	GetSystemDebug(context)

	require.Equal(t, http.StatusOK, recorder.Code)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	require.Equal(t, runtime.GOOS, payload["platform"])
	require.Equal(t, runtime.GOARCH, payload["arch"])
	require.Equal(t, isWindows, payload["isWindows"])
	require.Equal(t, float64(os.Getpid()), payload["pid"])
	require.Equal(t, float64(runtime.NumCPU()), payload["numCPU"])
	require.Equal(t, 12.35, payload["cachedCPU"])
	require.Greater(t, payload["goroutine"], float64(0))

	if memory, present := payload["memory"].(map[string]any); present {
		require.Greater(t, memory["total_bytes"], float64(0))
		require.NotEmpty(t, memory["available"])
	}
	if disk, present := payload["disk"].(map[string]any); present {
		require.NotEmpty(t, disk["path"])
		require.GreaterOrEqual(t, disk["total_gb"], float64(0))
	}
	if processMemory, present := payload["process_memory_mb"]; present {
		require.GreaterOrEqual(t, processMemory, float64(0))
	}
}
