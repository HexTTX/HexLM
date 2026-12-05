/******************************************************************************
 *  File: internal/services/system_health_service.go
 *  Description: Business service for system / health / service, providing SystemHealthServiceStatus and related types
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
	"fmt"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

const (
	SystemHealthStatusOperational = "operational"
	SystemHealthStatusDegraded    = "degraded"
	SystemHealthStatusOutage      = "outage"
	SystemHealthFailedLatency     = 999
)

// SystemHealthServiceStatus is a non-sensitive dependency health summary.
// It intentionally omits runtime configuration and diagnostic error details.
type SystemHealthServiceStatus struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Latency int    `json:"latency"`
}

// AdminSystemHealthStatus contains the dependency status an administrator can
// query through a trusted management surface.
type AdminSystemHealthStatus struct {
	Services []SystemHealthServiceStatus `json:"services"`
}

// AgentPortalServiceStatus contains the only system availability information
// exposed to an agent: whether its own portal is available.
type AgentPortalServiceStatus struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// AgentPortalSystemHealthStatus is intentionally separate from the
// administrator status to make infrastructure metrics impossible to expose by
// accident through an agent result.
type AgentPortalSystemHealthStatus struct {
	Services []AgentPortalServiceStatus `json:"services"`
}

// SystemHealthService 管理系统健康探测。
type SystemHealthService struct {
	db *gorm.DB
}

// NewSystemHealthService 创建系统健康探测服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewSystemHealthService(db ...*gorm.DB) *SystemHealthService {
	selectedDB := selectServiceDB(db...)
	return &SystemHealthService{db: selectedDB}
}

// GetDatabaseStatus 检查数据库状态。
func (s *SystemHealthService) GetDatabaseStatus() string {
	status, _, _ := s.measureDatabase()
	return status
}

func (s *SystemHealthService) measureDatabase() (string, int, bool) {
	return s.measureDatabaseContext(context.Background())
}

func (s *SystemHealthService) measureDatabaseContext(ctx context.Context) (string, int, bool) {
	if s.db == nil {
		return SystemHealthStatusOutage, SystemHealthFailedLatency, false
	}
	if ctx == nil {
		ctx = context.Background()
	}

	sqlDB, err := s.db.DB()
	if err != nil {
		return SystemHealthStatusOutage, SystemHealthFailedLatency, false
	}

	start := time.Now()
	if err := sqlDB.PingContext(ctx); err != nil {
		return SystemHealthStatusDegraded, SystemHealthFailedLatency, false
	}

	latency := int(time.Since(start).Milliseconds())
	if latency < 1 {
		latency = 1
	}
	return SystemHealthStatusOperational, latency, true
}

// MeasureDBLatency 测量数据库延迟。healthy 表示本次 ping 是否成功。
func (s *SystemHealthService) MeasureDBLatency() (int, bool) {
	_, latency, healthy := s.measureDatabase()
	return latency, healthy
}

// MeasureAuthHealth verifies that the active JWT key can serve authentication.
func (s *SystemHealthService) MeasureAuthHealth() (string, int) {
	start := time.Now()
	finish := func(status string) (string, int) {
		latency := int(time.Since(start).Microseconds()) / 1000
		if latency < 1 {
			latency = 1
		}
		return status, latency
	}

	if len(kit.GetSecretKey()) == 0 {
		return finish(SystemHealthStatusOutage)
	}

	probeID := fmt.Sprintf("system-health-probe-%d", time.Now().UnixNano())
	token, err := kit.GenerateTokenWithSession(probeID, "system-health-probe", "health", "")
	if err != nil {
		return finish(SystemHealthStatusOutage)
	}

	claims, err := kit.ParseToken(token)
	if err != nil || claims.UserID != probeID {
		return finish(SystemHealthStatusOutage)
	}

	return finish(SystemHealthStatusOperational)
}

// MeasureCacheHealth verifies that the active cache facade can serve a round trip.
func (s *SystemHealthService) MeasureCacheHealth() (string, int) {
	start := time.Now()
	if core.Cache == nil {
		return finishSystemHealthProbe(start, SystemHealthStatusOutage)
	}
	if !runSystemHealthCacheProbe(core.Cache) {
		return finishSystemHealthProbe(start, SystemHealthStatusOutage)
	}
	return finishSystemHealthProbe(start, systemHealthCacheDependencyStatus())
}

func runSystemHealthCacheProbe(cache core.CacheInterface) bool {
	probeID := fmt.Sprintf("%d", time.Now().UnixNano())
	key := "system-health-probe:" + probeID
	value := fmt.Sprintf("%q", "system-health-probe:"+probeID)
	if err := cache.Set(key, value, time.Minute); err != nil {
		return false
	}

	cleanupNeeded := true
	defer func() {
		if cleanupNeeded {
			_ = cache.Delete(key)
		}
	}()

	stored, err := cache.Get(key)
	if err != nil || stored != value {
		return false
	}

	if err := cache.Delete(key); err != nil {
		return false
	}
	cleanupNeeded = false
	return true
}

// systemHealthCacheDependencyStatus reads the shared backend's breaker: open is an outage, a single
// server running on memory after losing Redis is degraded.
func systemHealthCacheDependencyStatus() string {
	if config.IsRedisRequired() && !config.IsRedisEnabled() {
		return SystemHealthStatusOutage
	}
	switch kit.Shared().Status().Breaker {
	case kit.BreakerOpen:
		return SystemHealthStatusOutage
	case kit.BreakerFallback:
		return SystemHealthStatusDegraded
	}
	return SystemHealthStatusOperational
}

func finishSystemHealthProbe(start time.Time, status string) (string, int) {
	latency := int(time.Since(start).Microseconds()) / 1000
	if latency < 1 {
		latency = 1
	}
	return status, latency
}

// GetAdminSystemHealth returns a concise dependency summary. Reaching this
// service already proves the API request path is available, so the API entry
// reports that established fact without exposing host diagnostics.
func (s *SystemHealthService) GetAdminSystemHealth(ctx context.Context) (AdminSystemHealthStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return AdminSystemHealthStatus{}, err
	}

	dbStatus, dbLatency, dbHealthy := s.measureDatabaseContext(ctx)
	if err := ctx.Err(); err != nil {
		return AdminSystemHealthStatus{}, err
	}
	if !dbHealthy && dbStatus == SystemHealthStatusOperational {
		dbStatus = SystemHealthStatusDegraded
	}
	authStatus, authLatency := s.MeasureAuthHealth()
	if err := ctx.Err(); err != nil {
		return AdminSystemHealthStatus{}, err
	}
	cacheStatus, cacheLatency := s.MeasureCacheHealth()
	if err := ctx.Err(); err != nil {
		return AdminSystemHealthStatus{}, err
	}

	return AdminSystemHealthStatus{Services: []SystemHealthServiceStatus{
		{ID: "api", Name: "API 服务", Status: SystemHealthStatusOperational, Latency: 1},
		{ID: "db", Name: "数据库", Status: dbStatus, Latency: dbLatency},
		{ID: "auth", Name: "认证服务", Status: authStatus, Latency: authLatency},
		{ID: "cache", Name: "缓存服务", Status: cacheStatus, Latency: cacheLatency},
	}}, nil
}

// GetAgentPortalSystemHealth returns the agent-safe status surface only.
func (s *SystemHealthService) GetAgentPortalSystemHealth() AgentPortalSystemHealthStatus {
	return AgentPortalSystemHealthStatus{Services: []AgentPortalServiceStatus{{
		ID:     "agent_portal",
		Name:   "代理门户",
		Status: SystemHealthStatusOperational,
	}}}
}
