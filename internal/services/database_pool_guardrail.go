/******************************************************************************
 *  File: internal/services/database_pool_guardrail.go
 *  Description: Business service for database / guardrail, providing DatabasePoolSnapshot and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-27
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
	"strconv"
	"strings"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
)

const (
	DefaultDatabasePoolUsageWarningPercentage = 80
	DatabasePoolGuardrailCheckInterval        = time.Minute
)

// DatabasePoolSnapshot contains the pool counters used to evaluate server database pressure.
type DatabasePoolSnapshot struct {
	DatabaseType       string
	MaxOpenConnections int
	InUseConnections   int
	WaitCount          int64
	WaitDurationMS     int64
	CapturedAt         time.Time
}

// DatabasePoolWarning describes one crossed server database pool threshold.
type DatabasePoolWarning struct {
	Code      string
	Threshold string
	Current   string
	Title     string
	Message   string
}

// DatabasePoolGuardrail evaluates server database pool pressure across sampling intervals.
type DatabasePoolGuardrail struct {
	previousWaitCount      int64
	previousWaitDurationMS int64
	hasPrevious            bool
	waitGrowthStreak       int
}

// DatabasePoolGuardrailScheduler periodically samples server database pool pressure.
type DatabasePoolGuardrailScheduler struct {
	interval time.Duration
	stopChan chan struct{}
	stopOnce sync.Once
	runOnce  func(time.Time)
}

func NewDatabasePoolGuardrail() *DatabasePoolGuardrail {
	return &DatabasePoolGuardrail{}
}

func newDatabasePoolGuardrailScheduler(interval time.Duration, runOnce func(time.Time)) *DatabasePoolGuardrailScheduler {
	if interval <= 0 {
		interval = DatabasePoolGuardrailCheckInterval
	}
	if runOnce == nil {
		guardrail := NewDatabasePoolGuardrail()
		runOnce = func(now time.Time) {
			CheckDatabasePoolGuardrail(guardrail, config.GetDatabaseType(), now)
		}
	}
	return &DatabasePoolGuardrailScheduler{
		interval: interval,
		stopChan: make(chan struct{}),
		runOnce:  runOnce,
	}
}

// StartDatabasePoolGuardrailScheduler starts pool alerts for MySQL and PostgreSQL deployments.
func StartDatabasePoolGuardrailScheduler() {
	if !isServerDatabase(config.GetDatabaseType()) {
		return
	}
	scheduler := newDatabasePoolGuardrailScheduler(DatabasePoolGuardrailCheckInterval, nil)
	if !serviceSchedulerWaits.begin("database_pool_guardrail", func() { scheduler.stop() }) {
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish("database_pool_guardrail")
		scheduler.run()
	}()
}

// StopDatabasePoolGuardrailScheduler stops server database pool alerts.
func StopDatabasePoolGuardrailScheduler() {
	serviceSchedulerWaits.stop("database_pool_guardrail")
}

func WaitDatabasePoolGuardrailScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait("database_pool_guardrail", ctx)
}

func (s *DatabasePoolGuardrailScheduler) run() {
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

func (s *DatabasePoolGuardrailScheduler) runAndLog(now time.Time) {
	if s.runOnce == nil {
		return
	}
	s.runOnce(now)
}

func (s *DatabasePoolGuardrailScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}

// BuildDatabasePoolSnapshot maps the shared runtime counters into a guardrail snapshot.
func BuildDatabasePoolSnapshot(stats core.DatabaseRuntimeStats, databaseType string, now time.Time) DatabasePoolSnapshot {
	if now.IsZero() {
		now = time.Now()
	}
	if strings.TrimSpace(databaseType) == "" {
		databaseType = stats.DatabaseType
	}
	return DatabasePoolSnapshot{
		DatabaseType:       strings.ToLower(strings.TrimSpace(databaseType)),
		MaxOpenConnections: stats.MaxOpenConnections,
		InUseConnections:   stats.InUseConnections,
		WaitCount:          stats.WaitCount,
		WaitDurationMS:     stats.WaitDurationMS,
		CapturedAt:         now,
	}
}

// CheckDatabasePoolGuardrail evaluates and emits alerts from the shared runtime pool snapshot.
func CheckDatabasePoolGuardrail(guardrail *DatabasePoolGuardrail, databaseType string, now time.Time) []DatabasePoolWarning {
	if guardrail == nil {
		guardrail = NewDatabasePoolGuardrail()
	}
	snapshot := BuildDatabasePoolSnapshot(core.GetDatabaseRuntimeStats(), databaseType, now)
	warnings := guardrail.Evaluate(snapshot)
	EmitDatabasePoolAlerts(snapshot, warnings)
	if len(warnings) > 0 && kit.SugaredLogger != nil {
		kit.SugaredLogger.Warnf("[容量] 数据库连接池保护触发 %d 条告警", len(warnings))
	}
	return warnings
}

// Evaluate returns warnings for MySQL and PostgreSQL pools without issuing database queries.
func (g *DatabasePoolGuardrail) Evaluate(snapshot DatabasePoolSnapshot) []DatabasePoolWarning {
	if !isServerDatabase(snapshot.DatabaseType) {
		g.reset()
		return nil
	}

	warnings := make([]DatabasePoolWarning, 0, 2)
	if snapshot.MaxOpenConnections > 0 && snapshot.InUseConnections*100 >= snapshot.MaxOpenConnections*DefaultDatabasePoolUsageWarningPercentage {
		usagePercentage := snapshot.InUseConnections * 100 / snapshot.MaxOpenConnections
		warnings = append(warnings, DatabasePoolWarning{
			Code:      "in_use_ratio",
			Threshold: fmt.Sprintf("%d%%", DefaultDatabasePoolUsageWarningPercentage),
			Current:   fmt.Sprintf("%d%%", usagePercentage),
			Title:     "Database pool usage is near capacity",
			Message:   "The shared database pool is close to its configured connection limit.",
		})
	}

	if g.hasPrevious && snapshot.WaitCount > g.previousWaitCount && snapshot.WaitDurationMS > g.previousWaitDurationMS {
		g.waitGrowthStreak++
	} else if g.hasPrevious {
		g.waitGrowthStreak = 0
	}
	if g.waitGrowthStreak >= 2 {
		warnings = append(warnings, DatabasePoolWarning{
			Code:      "wait_growth",
			Threshold: "two consecutive growing samples",
			Current:   fmt.Sprintf("wait_count=%d, wait_duration_ms=%d", snapshot.WaitCount, snapshot.WaitDurationMS),
			Title:     "Database pool waits are growing",
			Message:   "Database pool wait counters increased in two consecutive sampling intervals.",
		})
	}

	g.previousWaitCount = snapshot.WaitCount
	g.previousWaitDurationMS = snapshot.WaitDurationMS
	g.hasPrevious = true
	return warnings
}

// EmitDatabasePoolAlerts sends warning alerts for crossed server database pool guardrails.
func EmitDatabasePoolAlerts(snapshot DatabasePoolSnapshot, warnings []DatabasePoolWarning) {
	for _, warning := range warnings {
		alert.SendEvent("runtime.database_pool", alert.LevelWarning,
			"runtime.database_pool:"+warning.Code,
			warning.Title,
			warning.Message,
			alert.Field{Key: "database_type", Value: strings.ToLower(strings.TrimSpace(snapshot.DatabaseType))},
			alert.Field{Key: "code", Value: warning.Code},
			alert.Field{Key: "current", Value: warning.Current},
			alert.Field{Key: "threshold", Value: warning.Threshold},
			alert.Field{Key: "max_open_connections", Value: strconv.Itoa(snapshot.MaxOpenConnections)},
			alert.Field{Key: "in_use_connections", Value: strconv.Itoa(snapshot.InUseConnections)},
			alert.Field{Key: "wait_count", Value: strconv.FormatInt(snapshot.WaitCount, 10)},
			alert.Field{Key: "wait_duration_ms", Value: strconv.FormatInt(snapshot.WaitDurationMS, 10)},
			alert.Field{Key: "captured_at", Value: snapshot.CapturedAt.Format(time.RFC3339)},
		)
	}
}

func (g *DatabasePoolGuardrail) reset() {
	g.previousWaitCount = 0
	g.previousWaitDurationMS = 0
	g.hasPrevious = false
	g.waitGrowthStreak = 0
}

func isServerDatabase(databaseType string) bool {
	switch strings.ToLower(strings.TrimSpace(databaseType)) {
	case "mysql", "postgres", "postgresql":
		return true
	default:
		return false
	}
}
