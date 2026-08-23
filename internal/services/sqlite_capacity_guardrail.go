/******************************************************************************
 *  File: internal/services/sqlite_capacity_guardrail.go
 *  Description: Business service for guardrail, providing SQLiteCapacityGuardrailScheduler and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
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
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"gorm.io/gorm"
)

const (
	DefaultSQLiteOnlineSessionsWarning             int64   = 800
	DefaultSQLiteDueSettlementsWarning             int64   = 500
	DefaultSQLiteMemoryCacheUsageWarningPercentage float64 = 80
	SQLiteCapacityGuardrailCheckInterval                   = time.Minute
)

// SQLiteCapacityGuardrailScheduler periodically emits SQLite capacity warning alerts.
type SQLiteCapacityGuardrailScheduler struct {
	interval time.Duration
	stopChan chan struct{}
	stopOnce sync.Once
	runOnce  func(time.Time) error
}

// SQLiteCapacityThresholds defines lightweight SQLite capacity warning thresholds.
type SQLiteCapacityThresholds struct {
	OnlineSessionsWarning             int64
	DueSettlementsWarning             int64
	MemoryCacheUsageWarningPercentage float64
}

// SQLiteCapacitySnapshot describes runtime pressure signals for SQLite deployments.
type SQLiteCapacitySnapshot struct {
	DatabaseType     string
	OnlineSessions   int64
	DueSettlements   int64
	MemoryCacheStats core.MemoryCachePressureStats
	CapturedAt       time.Time
}

// SQLiteCapacityWarning describes one crossed SQLite capacity threshold.
type SQLiteCapacityWarning struct {
	Code      string
	Threshold string
	Current   string
	Title     string
	Message   string
}

// DefaultSQLiteCapacityThresholds returns conservative warning thresholds for 1C1G SQLite deployments.
func DefaultSQLiteCapacityThresholds() SQLiteCapacityThresholds {
	return SQLiteCapacityThresholds{
		OnlineSessionsWarning:             DefaultSQLiteOnlineSessionsWarning,
		DueSettlementsWarning:             DefaultSQLiteDueSettlementsWarning,
		MemoryCacheUsageWarningPercentage: DefaultSQLiteMemoryCacheUsageWarningPercentage,
	}
}

func newSQLiteCapacityGuardrailScheduler(interval time.Duration, runOnce func(time.Time) error) *SQLiteCapacityGuardrailScheduler {
	if interval <= 0 {
		interval = SQLiteCapacityGuardrailCheckInterval
	}
	if runOnce == nil {
		runOnce = func(now time.Time) error {
			_, warnings, err := CheckSQLiteCapacityGuardrails(nil, config.GetDatabaseType(), now, DefaultSQLiteCapacityThresholds())
			if err != nil {
				return err
			}
			if len(warnings) > 0 && kit.SugaredLogger != nil {
				kit.SugaredLogger.Warnf("[容量] SQLite 容量保护触发 %d 条告警", len(warnings))
			}
			return nil
		}
	}
	return &SQLiteCapacityGuardrailScheduler{
		interval: interval,
		stopChan: make(chan struct{}),
		runOnce:  runOnce,
	}
}

// StartSQLiteCapacityGuardrailScheduler starts runtime SQLite capacity checks.
func StartSQLiteCapacityGuardrailScheduler() {
	if strings.ToLower(strings.TrimSpace(config.GetDatabaseType())) != "sqlite" {
		return
	}
	scheduler := newSQLiteCapacityGuardrailScheduler(SQLiteCapacityGuardrailCheckInterval, nil)
	if !serviceSchedulerWaits.begin("sqlite_capacity_guardrail", func() { scheduler.stop() }) {
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish("sqlite_capacity_guardrail")
		scheduler.run()
	}()
}

// StopSQLiteCapacityGuardrailScheduler stops runtime SQLite capacity checks.
func StopSQLiteCapacityGuardrailScheduler() {
	serviceSchedulerWaits.stop("sqlite_capacity_guardrail")
}

func WaitSQLiteCapacityGuardrailScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait("sqlite_capacity_guardrail", ctx)
}

func (s *SQLiteCapacityGuardrailScheduler) run() {
	s.runAndLog(time.Now())
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			select {
			case <-s.stopChan:
				return
			default:
			}
			s.runAndLog(time.Now())
		case <-s.stopChan:
			return
		}
	}
}

func (s *SQLiteCapacityGuardrailScheduler) runAndLog(now time.Time) {
	if err := s.runOnce(now); err != nil && kit.SugaredLogger != nil {
		kit.SugaredLogger.Warnf("[容量] SQLite 容量检查失败: %v", err)
	}
}

func (s *SQLiteCapacityGuardrailScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}

// BuildSQLiteCapacitySnapshot counts the DB-backed pressure signals used by SQLite guardrails.
func BuildSQLiteCapacitySnapshot(db *gorm.DB, databaseType string, now time.Time) (SQLiteCapacitySnapshot, error) {
	selectedDB := selectServiceDB(db)
	if now.IsZero() {
		now = time.Now()
	}

	snapshot := SQLiteCapacitySnapshot{
		DatabaseType:     strings.ToLower(strings.TrimSpace(databaseType)),
		MemoryCacheStats: core.GetMemoryCachePressureStats(),
		CapturedAt:       now,
	}
	if snapshot.DatabaseType == "" {
		snapshot.DatabaseType = "sqlite"
	}
	if selectedDB == nil {
		return snapshot, errors.New("sqlite capacity snapshot requires database")
	}

	var err error
	if snapshot.OnlineSessions, err = core.CountLiveOnlineSessions(selectedDB, snapshot.DatabaseType, now); err != nil {
		return snapshot, err
	}
	if err := selectedDB.Model(&models.Session{}).
		Joins("INNER JOIN apps ON apps.app_id = sessions.app_id").
		Where("sessions.status IN ?", []string{models.SessionStatusOnline, models.SessionStatusOffline}).
		Where("apps.billing_mode = ?", "time").
		Where("sessions.last_heartbeat_at > sessions.last_settled_at").
		Count(&snapshot.DueSettlements).Error; err != nil {
		return snapshot, err
	}

	return snapshot, nil
}

// EvaluateSQLiteCapacityWarnings returns warning events when SQLite crosses configured capacity thresholds.
func EvaluateSQLiteCapacityWarnings(snapshot SQLiteCapacitySnapshot, thresholds SQLiteCapacityThresholds) []SQLiteCapacityWarning {
	if strings.ToLower(strings.TrimSpace(snapshot.DatabaseType)) != "sqlite" {
		return nil
	}
	thresholds = normalizeSQLiteCapacityThresholds(thresholds)

	warnings := make([]SQLiteCapacityWarning, 0, 3)
	if snapshot.OnlineSessions >= thresholds.OnlineSessionsWarning {
		warnings = append(warnings, SQLiteCapacityWarning{
			Code:      "online_sessions",
			Threshold: strconv.FormatInt(thresholds.OnlineSessionsWarning, 10),
			Current:   strconv.FormatInt(snapshot.OnlineSessions, 10),
			Title:     "SQLite online sessions are near capacity",
			Message:   "SQLite mode is carrying too many online sessions for lightweight deployment.",
		})
	}
	if snapshot.DueSettlements >= thresholds.DueSettlementsWarning {
		warnings = append(warnings, SQLiteCapacityWarning{
			Code:      "due_settlements",
			Threshold: strconv.FormatInt(thresholds.DueSettlementsWarning, 10),
			Current:   strconv.FormatInt(snapshot.DueSettlements, 10),
			Title:     "SQLite usage settlement backlog is near capacity",
			Message:   "SQLite mode has too many due usage settlements waiting for the writer path.",
		})
	}
	if snapshot.MemoryCacheStats.Enabled && snapshot.MemoryCacheStats.UsagePercent >= thresholds.MemoryCacheUsageWarningPercentage {
		warnings = append(warnings, SQLiteCapacityWarning{
			Code:      "memory_cache_usage",
			Threshold: formatSQLiteCapacityPercentage(thresholds.MemoryCacheUsageWarningPercentage),
			Current:   formatSQLiteCapacityPercentage(snapshot.MemoryCacheStats.UsagePercent),
			Title:     "Memory cache usage is near capacity",
			Message:   "SQLite lightweight mode is relying on a memory cache that is close to its configured capacity.",
		})
	}

	return warnings
}

// EmitSQLiteCapacityAlerts sends warning alerts for crossed SQLite capacity guardrails.
func EmitSQLiteCapacityAlerts(snapshot SQLiteCapacitySnapshot, warnings []SQLiteCapacityWarning) {
	for _, warning := range warnings {
		alert.SendEvent("runtime.sqlite_capacity", alert.LevelWarning,
			"runtime.sqlite_capacity:"+warning.Code,
			warning.Title,
			warning.Message,
			alert.Field{Key: "database_type", Value: snapshot.DatabaseType},
			alert.Field{Key: "code", Value: warning.Code},
			alert.Field{Key: "current", Value: warning.Current},
			alert.Field{Key: "threshold", Value: warning.Threshold},
			alert.Field{Key: "online_sessions", Value: strconv.FormatInt(snapshot.OnlineSessions, 10)},
			alert.Field{Key: "due_settlements", Value: strconv.FormatInt(snapshot.DueSettlements, 10)},
			alert.Field{Key: "memory_cache_usage_percent", Value: formatSQLiteCapacityPercentage(snapshot.MemoryCacheStats.UsagePercent)},
			alert.Field{Key: "captured_at", Value: snapshot.CapturedAt.Format(time.RFC3339)},
		)
	}
}

// CheckSQLiteCapacityGuardrails builds a snapshot, evaluates thresholds and emits warning alerts.
func CheckSQLiteCapacityGuardrails(db *gorm.DB, databaseType string, now time.Time, thresholds SQLiteCapacityThresholds) (SQLiteCapacitySnapshot, []SQLiteCapacityWarning, error) {
	snapshot, err := BuildSQLiteCapacitySnapshot(db, databaseType, now)
	if err != nil {
		return snapshot, nil, err
	}
	warnings := EvaluateSQLiteCapacityWarnings(snapshot, thresholds)
	EmitSQLiteCapacityAlerts(snapshot, warnings)
	return snapshot, warnings, nil
}

func normalizeSQLiteCapacityThresholds(thresholds SQLiteCapacityThresholds) SQLiteCapacityThresholds {
	defaults := DefaultSQLiteCapacityThresholds()
	if thresholds.OnlineSessionsWarning <= 0 {
		thresholds.OnlineSessionsWarning = defaults.OnlineSessionsWarning
	}
	if thresholds.DueSettlementsWarning <= 0 {
		thresholds.DueSettlementsWarning = defaults.DueSettlementsWarning
	}
	if thresholds.MemoryCacheUsageWarningPercentage <= 0 ||
		math.IsNaN(thresholds.MemoryCacheUsageWarningPercentage) ||
		math.IsInf(thresholds.MemoryCacheUsageWarningPercentage, 0) {
		thresholds.MemoryCacheUsageWarningPercentage = defaults.MemoryCacheUsageWarningPercentage
	}
	return thresholds
}

func formatSQLiteCapacityPercentage(value float64) string {
	return fmt.Sprintf("%.1f", value)
}
