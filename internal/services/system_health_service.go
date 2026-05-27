package services

import (
	"time"

	"gorm.io/gorm"
)

const (
	SystemHealthStatusOperational = "operational"
	SystemHealthStatusDegraded    = "degraded"
	SystemHealthStatusOutage      = "outage"
	SystemHealthFailedLatency     = 999
)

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
	if s.db == nil {
		return SystemHealthStatusOutage
	}

	sqlDB, err := s.db.DB()
	if err != nil {
		return SystemHealthStatusOutage
	}

	if err := sqlDB.Ping(); err != nil {
		return SystemHealthStatusDegraded
	}

	return SystemHealthStatusOperational
}

// MeasureDBLatency 测量数据库延迟。healthy 表示本次 ping 是否成功。
func (s *SystemHealthService) MeasureDBLatency() (int, bool) {
	start := time.Now()
	if s.db == nil {
		return SystemHealthFailedLatency, false
	}

	sqlDB, err := s.db.DB()
	if err != nil {
		return SystemHealthFailedLatency, false
	}

	if err := sqlDB.Ping(); err != nil {
		return SystemHealthFailedLatency, false
	}

	latency := int(time.Since(start).Milliseconds())
	if latency < 1 {
		latency = 1
	}
	return latency, true
}
