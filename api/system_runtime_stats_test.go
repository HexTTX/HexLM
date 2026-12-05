/******************************************************************************
 *  File: api/system_runtime_stats_test.go
 *  Description: Unit tests for system_runtime_stats module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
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
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"hexlm/config"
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

func TestRound2RoundsToTwoDecimalPlaces(t *testing.T) {
	tests := []struct {
		name  string
		input float64
		want  float64
	}{
		{name: "rounds up", input: 12.999, want: 13},
		{name: "rounds down", input: 12.994, want: 12.99},
		{name: "rounds negative values", input: -12.995, want: -13},
		{name: "preserves integers", input: 42, want: 42},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, round2(tt.input))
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

func TestMeasureAPILatencyUsesConfiguredListenerAndRejectsHTTPFailures(t *testing.T) {
	oldConfig := config.ConfigData
	t.Cleanup(func() { config.ConfigData = oldConfig })
	t.Setenv("PORT", "1")

	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/ping" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.WriteHeader(status)
			}))
			t.Cleanup(server.Close)

			host, portText, err := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
			require.NoError(t, err)
			port, err := strconv.Atoi(portText)
			require.NoError(t, err)
			cfg := config.DefaultConfig()
			cfg.Server.Host = host
			cfg.Server.Port = port
			config.ConfigData = cfg

			latency := measureAPILatency()
			if status == http.StatusOK {
				require.Less(t, latency, 999)
			} else {
				require.Equal(t, 999, latency)
			}
		})
	}
}

func TestMeasureAPILatencyFollowsRuntimeProbeListenerForCustomPortAndNativeTLS(t *testing.T) {
	oldConfig := config.ConfigData
	t.Cleanup(func() {
		SetRuntimeProbeListener("", false)
		config.ConfigData = oldConfig
	})

	// Deliberately point config to an unreachable port so only SetRuntimeProbeListener can succeed.
	cfg := config.DefaultConfig()
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = 1
	config.SetCurrent(cfg)

	pingHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	httpServer := httptest.NewServer(pingHandler)
	t.Cleanup(httpServer.Close)
	SetRuntimeProbeListener(strings.TrimPrefix(httpServer.URL, "http://"), false)
	require.Less(t, measureAPILatency(), 999, "custom --port listener override must be probed")

	tlsServer := httptest.NewTLSServer(pingHandler)
	t.Cleanup(tlsServer.Close)
	SetRuntimeProbeListener(strings.TrimPrefix(tlsServer.URL, "https://"), true)
	require.Less(t, measureAPILatency(), 999, "native HTTPS listener with self-signed cert must succeed on loopback self-probe")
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
	require.NotContains(t, body, "heartbeat_diagnostics")
	require.Contains(t, body, "sqlite_write_admission")
}

func TestGetAgentSystemMetricsReturnsAnEmptyMetricSet(t *testing.T) {
	response := invokeJSONHandler(t, GetAgentSystemMetrics, http.MethodGet, "/api/v1/agent/system/metrics", nil, nil)
	require.Equal(t, http.StatusOK, response.Code)

	require.Equal(t, map[string]any{
		"metrics": []any{},
	}, decodeJSONBody(t, response))
}
