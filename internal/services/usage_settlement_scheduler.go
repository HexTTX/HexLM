package services

import (
	"fmt"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"gorm.io/gorm"
)

const (
	// UsageSettlementCheckInterval controls how often unsettled time sessions are billed.
	UsageSettlementCheckInterval = time.Minute
	// UsageSettlementBatchSize limits one scheduled pass to keep the task bounded.
	UsageSettlementBatchSize = 500
)

// UsageSettlementScheduler runs time-usage settlement outside the heartbeat hot path.
type UsageSettlementScheduler struct {
	ticker    *time.Ticker
	stopChan  chan struct{}
	isRunning bool
}

// UsageSettlementRunResult describes one scheduled settlement pass.
type UsageSettlementRunResult struct {
	Scanned      int
	Settled      int
	DeductedTime int
	Failed       int
}

var globalUsageSettlementScheduler *UsageSettlementScheduler

// StartUsageSettlementScheduler starts the background usage settlement task.
func StartUsageSettlementScheduler() {
	if globalUsageSettlementScheduler != nil && globalUsageSettlementScheduler.isRunning {
		kit.SugaredLogger.Warn("usage settlement scheduler already running")
		return
	}

	globalUsageSettlementScheduler = &UsageSettlementScheduler{
		ticker:   time.NewTicker(UsageSettlementCheckInterval),
		stopChan: make(chan struct{}),
	}

	go globalUsageSettlementScheduler.run()
	kit.SugaredLogger.Infof("usage settlement scheduler started, interval: %v", UsageSettlementCheckInterval)
}

// StopUsageSettlementScheduler stops the background usage settlement task.
func StopUsageSettlementScheduler() {
	if globalUsageSettlementScheduler != nil && globalUsageSettlementScheduler.isRunning {
		close(globalUsageSettlementScheduler.stopChan)
		globalUsageSettlementScheduler.isRunning = false
		kit.SugaredLogger.Info("usage settlement scheduler stopped")
	}
}

func (s *UsageSettlementScheduler) run() {
	s.isRunning = true
	defer func() {
		if r := recover(); r != nil {
			kit.SugaredLogger.Errorf("usage settlement scheduler panicked: %v", r)
			alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
				"scheduler_panic:usage_settlement",
				"计时结算调度器崩溃",
				fmt.Sprintf("计时结算调度器 goroutine panic，已停止，在线计时用户将不会自动扣费，需运维介入: %v", r),
			)
		}
		s.isRunning = false
		s.ticker.Stop()
	}()

	for {
		select {
		case <-s.ticker.C:
			if _, err := RunUsageSettlementOnce(nil, time.Now()); err != nil {
				kit.SugaredLogger.Errorf("failed to run usage settlement: %v", err)
			}
		case <-s.stopChan:
			return
		}
	}
}

// RunUsageSettlementOnce settles all due online time-billed sessions in one bounded pass.
func RunUsageSettlementOnce(db *gorm.DB, now time.Time) (*UsageSettlementRunResult, error) {
	selectedDB := selectServiceDB(db)
	if now.IsZero() {
		now = time.Now()
	}

	result := &UsageSettlementRunResult{}
	var sessions []models.Session
	if err := selectedDB.
		Model(&models.Session{}).
		Select("sessions.*").
		Joins("INNER JOIN apps ON apps.app_id = sessions.app_id").
		Where("sessions.status IN ?", []string{models.SessionStatusOnline, models.SessionStatusOffline}).
		Where("apps.billing_mode = ?", "time").
		Where("sessions.last_heartbeat_at > sessions.last_settled_at").
		Order("sessions.last_heartbeat_at ASC").
		Limit(UsageSettlementBatchSize).
		Find(&sessions).Error; err != nil {
		return nil, err
	}

	settlementService := NewUsageSettlementService(selectedDB)
	for i := range sessions {
		session := &sessions[i]
		result.Scanned++

		var app models.App
		if err := selectedDB.Where("app_id = ?", session.AppID).First(&app).Error; err != nil {
			result.Failed++
			kit.SugaredLogger.Errorf("usage settlement skipped session %s: load app failed: %v", session.SessionID, err)
			continue
		}

		var user models.LicenseUser
		if err := selectedDB.Where("user_id = ? AND app_id = ?", session.UserID, session.AppID).First(&user).Error; err != nil {
			result.Failed++
			kit.SugaredLogger.Errorf("usage settlement skipped session %s: load user failed: %v", session.SessionID, err)
			continue
		}

		settlement, err := settlementService.SettleTimeUsageWithTrigger(&app, session, &user, now, "scheduler")
		if err != nil {
			result.Failed++
			kit.SugaredLogger.Errorf("usage settlement failed for session %s: %v", session.SessionID, err)
			continue
		}
		if settlement.DeductedTime > 0 {
			result.Settled++
			result.DeductedTime += settlement.DeductedTime
		}
	}

	return result, nil
}
