package api

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"hexlm/database/core"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRuntimeProbeURLNormalizesPort(t *testing.T) {
	tests := []struct {
		name string
		port string
		want string
	}{
		{name: "valid port", port: "18080", want: "http://127.0.0.1:18080/ping"},
		{name: "minimum port", port: "1", want: "http://127.0.0.1:1/ping"},
		{name: "maximum port", port: "65535", want: "http://127.0.0.1:65535/ping"},
		{name: "host injection", port: "80@attacker.example", want: "http://127.0.0.1:8080/ping"},
		{name: "signed port", port: "+80", want: "http://127.0.0.1:8080/ping"},
		{name: "whitespace", port: " 8080", want: "http://127.0.0.1:8080/ping"},
		{name: "empty port", port: "", want: "http://127.0.0.1:8080/ping"},
		{name: "negative port", port: "-1", want: "http://127.0.0.1:8080/ping"},
		{name: "zero port", port: "0", want: "http://127.0.0.1:8080/ping"},
		{name: "oversized port", port: "65536", want: "http://127.0.0.1:8080/ping"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, runtimeProbeURL(tt.port))
		})
	}
}

func TestRuntimeProbeHTTPClientDoesNotFollowRedirects(t *testing.T) {
	var externalCalls atomic.Int32
	externalServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		externalCalls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(externalServer.Close)

	redirectServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, externalServer.URL, http.StatusFound)
	}))
	t.Cleanup(redirectServer.Close)

	response, err := runtimeProbeHTTPClient().Get(redirectServer.URL)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, response.Body.Close()) })
	require.Equal(t, http.StatusFound, response.StatusCode)
	require.Zero(t, externalCalls.Load())
}

func TestGetSystemMetricsIncludesDatabaseRuntimeSnapshot(t *testing.T) {
	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:system-runtime-stats?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	core.DB = db
	t.Cleanup(func() {
		core.DB = oldDB
		require.NoError(t, sqlDB.Close())
	})

	response := invokeJSONHandler(t, GetSystemMetrics, http.MethodGet, "/api/v1/admin/system/metrics", nil, nil)
	require.Equal(t, http.StatusOK, response.Code)

	body := decodeJSONBody(t, response)
	database, ok := body["database"].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, true, database["available"])
	require.Equal(t, "sqlite", database["database_type"])
	require.Contains(t, body, "heartbeat_diagnostics")
	require.Contains(t, body, "sqlite_write_admission")
}

func TestGetAgentSystemMetricsOmitsHeartbeatDiagnostics(t *testing.T) {
	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:agent-system-runtime-stats?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	core.DB = db
	t.Cleanup(func() {
		core.DB = oldDB
		require.NoError(t, sqlDB.Close())
	})

	response := invokeJSONHandler(t, GetAgentSystemMetrics, http.MethodGet, "/api/v1/agent/system/metrics", nil, nil)
	require.Equal(t, http.StatusOK, response.Code)

	body := decodeJSONBody(t, response)
	database, ok := body["database"].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, true, database["available"])
	require.NotContains(t, body, "heartbeat_diagnostics")
	require.NotContains(t, body, "sqlite_write_admission")
}
