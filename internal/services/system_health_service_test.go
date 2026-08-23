/******************************************************************************
 *  File: internal/services/system_health_service_test.go
 *  Description: Unit tests for system_health_service module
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

package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type systemHealthServiceCache struct {
	entries     map[string]string
	deleteCalls int
	failDelete  bool
}

func (c *systemHealthServiceCache) Get(key string) (string, error) {
	return c.entries[key], nil
}

func (c *systemHealthServiceCache) Set(key string, value string, _ time.Duration) error {
	if c.entries == nil {
		c.entries = make(map[string]string)
	}
	c.entries[key] = value
	return nil
}

func (c *systemHealthServiceCache) Delete(key string) error {
	c.deleteCalls++
	if c.failDelete {
		c.failDelete = false
		return errors.New("delete failed")
	}
	delete(c.entries, key)
	return nil
}

func setupSystemHealthRuntime(t *testing.T) {
	t.Helper()

	oldSecretKey := append([]byte(nil), kit.SecretKey...)
	oldCache := core.Cache
	oldRedisEnabled := core.RedisEnabled
	oldRedisClient := core.RedisClient
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	t.Cleanup(func() {
		kit.SecretKey = oldSecretKey
		core.Cache = oldCache
		core.RedisEnabled = oldRedisEnabled
		core.RedisClient = oldRedisClient
		config.ConfigData = oldConfig
	})
}

func setupSystemHealthServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	return db
}

func TestSystemHealthServiceNilDB(t *testing.T) {
	service := NewSystemHealthService(nil)

	require.Equal(t, SystemHealthStatusOutage, service.GetDatabaseStatus())
	latency, healthy := service.MeasureDBLatency()
	require.Equal(t, SystemHealthFailedLatency, latency)
	require.False(t, healthy)
}

func TestSystemHealthServicePingSuccess(t *testing.T) {
	db := setupSystemHealthServiceTestDB(t)
	service := NewSystemHealthService(db)

	require.Equal(t, SystemHealthStatusOperational, service.GetDatabaseStatus())
	latency, healthy := service.MeasureDBLatency()
	require.True(t, healthy)
	require.GreaterOrEqual(t, latency, 1)
}

func TestSystemHealthServicePingFailure(t *testing.T) {
	db := setupSystemHealthServiceTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	service := NewSystemHealthService(db)

	require.Equal(t, SystemHealthStatusDegraded, service.GetDatabaseStatus())
	latency, healthy := service.MeasureDBLatency()
	require.Equal(t, SystemHealthFailedLatency, latency)
	require.False(t, healthy)
}

func TestSystemHealthServiceReturnsAdminAndAgentSafeStatus(t *testing.T) {
	setupSystemHealthRuntime(t)
	kit.SecretKey = []byte("12345678901234567890123456789012")
	core.Cache = &systemHealthServiceCache{}
	service := NewSystemHealthService(setupSystemHealthServiceTestDB(t))

	adminStatus, err := service.GetAdminSystemHealth(context.Background())
	require.NoError(t, err)
	require.Len(t, adminStatus.Services, 4)
	require.Equal(t, []string{"api", "db", "auth", "cache"}, []string{
		adminStatus.Services[0].ID,
		adminStatus.Services[1].ID,
		adminStatus.Services[2].ID,
		adminStatus.Services[3].ID,
	})
	for _, status := range adminStatus.Services {
		require.NotEmpty(t, status.Status)
		require.GreaterOrEqual(t, status.Latency, 1)
	}

	agentStatus := service.GetAgentPortalSystemHealth()
	require.Equal(t, AgentPortalSystemHealthStatus{Services: []AgentPortalServiceStatus{{
		ID: "agent_portal", Name: "代理门户", Status: SystemHealthStatusOperational,
	}}}, agentStatus)
}

func TestRunSystemHealthCacheProbeRetriesFailedCleanup(t *testing.T) {
	cache := &systemHealthServiceCache{entries: make(map[string]string), failDelete: true}

	require.False(t, runSystemHealthCacheProbe(cache))
	require.Equal(t, 2, cache.deleteCalls)
	require.Empty(t, cache.entries)
}

func TestSystemHealthServiceRejectsCanceledAdminStatusRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := NewSystemHealthService(nil).GetAdminSystemHealth(ctx)
	require.ErrorIs(t, err, context.Canceled)

	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	_, err = NewSystemHealthService(nil).GetAdminSystemHealth(expired)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
