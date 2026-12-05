/******************************************************************************
 *  File: api/system_health_test.go
 *  Description: Unit tests for system_health module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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
	"bytes"
	"errors"
	"net/http"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type systemHealthCache struct {
	entries        map[string]string
	setErr         error
	getErr         error
	deleteErr      error
	returnMismatch bool
	deleteCalls    int
}

func (c *systemHealthCache) Set(key string, value string, _ time.Duration) error {
	if c.setErr != nil {
		return c.setErr
	}
	if c.entries == nil {
		c.entries = make(map[string]string)
	}
	c.entries[key] = value
	return nil
}

func (c *systemHealthCache) Get(key string) (string, error) {
	if c.getErr != nil {
		return "", c.getErr
	}
	value, ok := c.entries[key]
	if !ok {
		return "", errors.New("health probe key not found")
	}
	if c.returnMismatch {
		return "\"unexpected\"", nil
	}
	return value, nil
}

func (c *systemHealthCache) Delete(key string) error {
	c.deleteCalls++
	if c.deleteErr != nil {
		return c.deleteErr
	}
	delete(c.entries, key)
	return nil
}

func setupSystemHealthTest(t *testing.T) {
	t.Helper()

	oldSecretKey := kit.GetSecretKey()
	oldCache := core.Cache
	oldRedisEnabled := core.RedisEnabled
	oldRedisClient := core.RedisClient
	oldConfig := config.ConfigData

	config.ConfigData = config.DefaultConfig()
	t.Cleanup(func() {
		kit.SetSecretKeyBytes(oldSecretKey)
		core.Cache = oldCache
		core.RedisEnabled = oldRedisEnabled
		core.RedisClient = oldRedisClient
		config.ConfigData = oldConfig
	})
}

func requireServiceStatus(t *testing.T, services []ServiceStatus, serviceID string) ServiceStatus {
	t.Helper()

	for _, service := range services {
		if service.ID == serviceID {
			return service
		}
	}

	t.Fatalf("service %q not found", serviceID)
	return ServiceStatus{}
}

func TestAuthHealthReportsOutageForMissingSecretKey(t *testing.T) {
	setupSystemHealthTest(t)
	kit.SetSecretKeyBytes(nil)

	auth := requireServiceStatus(t, getServiceStatuses(), "auth")

	require.Equal(t, "outage", auth.Status)
}

func TestAuthHealthReportsOperationalForValidSecretKey(t *testing.T) {
	setupSystemHealthTest(t)
	kit.SetSecretKeyBytes(bytes.Repeat([]byte("a"), 32))

	auth := requireServiceStatus(t, getServiceStatuses(), "auth")

	require.Equal(t, "operational", auth.Status)
	require.GreaterOrEqual(t, auth.Latency, 1)
}

func TestCacheHealthReportsRuntimeAvailability(t *testing.T) {
	tests := []struct {
		name            string
		cache           *systemHealthCache
		redisConfigured bool
		redisRequired   bool
		breaker         string
		wantStatus      string
		wantDeleteCalls int
	}{
		{
			name:       "missing cache facade",
			wantStatus: "outage",
		},
		{
			name:            "cache write fails",
			cache:           &systemHealthCache{setErr: errors.New("write failed")},
			wantStatus:      "outage",
			wantDeleteCalls: 0,
		},
		{
			name:            "cache read fails after write",
			cache:           &systemHealthCache{getErr: errors.New("read failed")},
			wantStatus:      "outage",
			wantDeleteCalls: 1,
		},
		{
			name:            "cache value mismatch",
			cache:           &systemHealthCache{returnMismatch: true},
			wantStatus:      "outage",
			wantDeleteCalls: 1,
		},
		{
			name:            "cache delete fails",
			cache:           &systemHealthCache{deleteErr: errors.New("delete failed")},
			wantStatus:      "outage",
			wantDeleteCalls: 2,
		},
		{
			name:            "memory cache is operational when redis disabled",
			cache:           &systemHealthCache{},
			wantStatus:      "operational",
			wantDeleteCalls: 1,
		},
		{
			name:            "a single server running on memory after losing redis is degraded",
			cache:           &systemHealthCache{},
			redisConfigured: true,
			breaker:         kit.BreakerFallback,
			wantStatus:      "degraded",
			wantDeleteCalls: 1,
		},
		{
			name:            "required redis that is not configured is outage",
			cache:           &systemHealthCache{},
			redisRequired:   true,
			wantStatus:      "outage",
			wantDeleteCalls: 1,
		},
		{
			name:            "an open breaker is outage",
			cache:           &systemHealthCache{},
			redisConfigured: true,
			breaker:         kit.BreakerOpen,
			wantStatus:      "outage",
			wantDeleteCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupSystemHealthTest(t)
			config.ConfigData.Redis.Enabled = tt.redisConfigured
			config.ConfigData.Redis.Required = tt.redisRequired
			if tt.cache == nil {
				core.Cache = nil
			} else {
				core.Cache = tt.cache
			}
			core.RedisEnabled = false
			core.RedisClient = nil
			useSharedBreaker(t, tt.breaker)

			cache := requireServiceStatus(t, getServiceStatuses(), "cache")

			require.Equal(t, tt.wantStatus, cache.Status)
			if tt.cache != nil {
				require.Equal(t, tt.wantDeleteCalls, tt.cache.deleteCalls)
			}
		})
	}
}

func TestGetSystemServicesReportsDependencyProbeStatuses(t *testing.T) {
	setupSystemHealthTest(t)
	kit.SetSecretKeyBytes(bytes.Repeat([]byte("a"), 32))
	core.Cache = &systemHealthCache{}

	response := invokeJSONHandler(t, GetSystemServices, http.MethodGet, "/api/v1/admin/system/services", nil, nil)
	require.Equal(t, http.StatusOK, response.Code)

	services, ok := decodeJSONBody(t, response)["services"].([]any)
	require.True(t, ok)
	statuses := make(map[string]string, len(services))
	for _, rawService := range services {
		service, ok := rawService.(map[string]any)
		require.True(t, ok)
		id, ok := service["id"].(string)
		require.True(t, ok)
		status, ok := service["status"].(string)
		require.True(t, ok)
		statuses[id] = status
	}

	require.Equal(t, "operational", statuses["auth"])
	require.Equal(t, "operational", statuses["cache"])
}

// useSharedBreaker installs a shared backend whose breaker stands as given: closed is memory only,
// open and fallback come from a Redis that has gone away.
func useSharedBreaker(t *testing.T, breaker string) {
	t.Helper()
	previous := kit.Shared()
	t.Cleanup(func() { kit.SetShared(previous) })
	if breaker == "" || breaker == kit.BreakerClosed {
		kit.SetShared(kit.NewSharedBackend(kit.SharedOptions{}))
		return
	}
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	server.Close()
	backend := kit.NewSharedBackend(kit.SharedOptions{
		Client: client, Shape: "single", Threshold: 1, Wait: time.Millisecond, Probe: 5 * time.Millisecond,
	})
	if breaker == kit.BreakerOpen {
		backend = kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi", Threshold: 1})
	}
	t.Cleanup(backend.Close)
	kit.SetShared(backend)
	backend.OpenNow(errors.New("gone"))
	require.Eventually(t, func() bool { return backend.Status().Breaker == breaker }, time.Second, 5*time.Millisecond)
}
