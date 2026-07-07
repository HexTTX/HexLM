package services

import (
	"fmt"
	"sync"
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
	// UsageSettlementRestartBackoff controls how long the scheduler waits before restarting after panic.
	UsageSettlementRestartBackoff = 5 * time.Second
)

// UsageSettlementScheduler runs time-usage settlement outside the heartbeat hot path.
type UsageSettlementScheduler struct {
	ticker         *time.Ticker
	stopChan       chan struct{}
	stopOnce       sync.Once
	isRunning      bool
	interval       time.Duration
	restartBackoff time.Duration
	runOnce        func(time.Time) error
}

// UsageSettlementRunResult describes one scheduled settlement pass.
type UsageSettlementRunResult struct {
	Scanned      int
	Settled      int
	DeductedTime int
	Failed       int
}

type dueUsageSettlementBatch struct {
	sessions []models.Session
	apps     map[string]models.App
	users    map[string]models.LicenseUser
}

var globalUsageSettlementScheduler *UsageSettlementScheduler

func newUsageSettlementScheduler(interval, restartBackoff time.Duration, runOnce func(time.Time) error) *UsageSettlementScheduler {
	if interval <= 0 {
		interval = UsageSettlementCheckInterval
	}
	if restartBackoff <= 0 {
		restartBackoff = UsageSettlementRestartBackoff
	}
	if runOnce == nil {
		runOnce = func(now time.Time) error {
			_, err := RunUsageSettlementOnce(nil, now)
			return err
		}
	}
	return &UsageSettlementScheduler{
		ticker:         time.NewTicker(interval),
		stopChan:       make(chan struct{}),
		interval:       interval,
		restartBackoff: restartBackoff,
		runOnce:        runOnce,
	}
}

// StartUsageSettlementScheduler starts the background usage settlement task.
func StartUsageSettlementScheduler() {
	if globalUsageSettlementScheduler != nil && globalUsageSettlementScheduler.isRunning {
		kit.SugaredLogger.Warn("usage settlement scheduler already running")
		return
	}

	globalUsageSettlementScheduler = newUsageSettlementScheduler(UsageSettlementCheckInterval, UsageSettlementRestartBackoff, nil)

	go globalUsageSettlementScheduler.run()
	kit.SugaredLogger.Infof("usage settlement scheduler started, interval: %v", UsageSettlementCheckInterval)
}

// StopUsageSettlementScheduler stops the background usage settlement task.
func StopUsageSettlementScheduler() {
	if globalUsageSettlementScheduler != nil {
		globalUsageSettlementScheduler.stop()
	}
}

func (s *UsageSettlementScheduler) stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopChan)
		s.isRunning = false
		kit.SugaredLogger.Info("usage settlement scheduler stopped")
	})
}

func (s *UsageSettlementScheduler) run() {
	s.isRunning = true
	defer func() {
		if r := recover(); r != nil {
			s.handlePanic(r)
		}
		s.isRunning = false
		s.ticker.Stop()
	}()

	for {
		select {
		case <-s.ticker.C:
			if err := s.runOnce(time.Now()); err != nil {
				kit.SugaredLogger.Errorf("failed to run usage settlement: %v", err)
			}
		case <-s.stopChan:
			return
		}
	}
}

func (s *UsageSettlementScheduler) handlePanic(r interface{}) {
	kit.SugaredLogger.Errorf("usage settlement scheduler panicked: %v", r)
	alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
		"scheduler_panic:usage_settlement",
		"计时结算调度器崩溃",
		fmt.Sprintf("计时结算调度器 goroutine panic，将在 %s 后自动重启，在线计时用户可能短暂延迟扣费: %v", s.restartBackoff, r),
	)
	go s.restartAfterPanic()
}

func (s *UsageSettlementScheduler) restartAfterPanic() {
	select {
	case <-time.After(s.restartBackoff):
		s.ticker = time.NewTicker(s.interval)
		go s.run()
	case <-s.stopChan:
	}
}

// RunUsageSettlementOnce settles all due online time-billed sessions in one bounded pass.
func RunUsageSettlementOnce(db *gorm.DB, now time.Time) (*UsageSettlementRunResult, error) {
	selectedDB := selectServiceDB(db)
	if now.IsZero() {
		now = time.Now()
	}

	result := &UsageSettlementRunResult{}
	batch, err := loadDueUsageSettlementBatch(selectedDB, now, UsageSettlementBatchSize)
	if err != nil {
		return nil, err
	}

	settlementService := NewUsageSettlementService(selectedDB)
	for i := range batch.sessions {
		session := &batch.sessions[i]
		result.Scanned++

		app, ok := batch.apps[session.AppID]
		if !ok {
			result.Failed++
			kit.SugaredLogger.Errorf("usage settlement skipped session %s: app %s not loaded", session.SessionID, session.AppID)
			continue
		}

		user, ok := batch.users[usageSettlementUserKey(session.AppID, session.UserID)]
		if !ok {
			result.Failed++
			kit.SugaredLogger.Errorf("usage settlement skipped session %s: user %s/%s not loaded", session.SessionID, session.AppID, session.UserID)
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

func loadDueUsageSettlementBatch(db *gorm.DB, now time.Time, limit int) (*dueUsageSettlementBatch, error) {
	selectedDB := selectServiceDB(db)
	if now.IsZero() {
		now = time.Now()
	}
	if limit <= 0 {
		limit = UsageSettlementBatchSize
	}

	batch := &dueUsageSettlementBatch{
		apps:  make(map[string]models.App),
		users: make(map[string]models.LicenseUser),
	}
	if err := selectedDB.
		Model(&models.Session{}).
		Select("sessions.*").
		Joins("INNER JOIN apps ON apps.app_id = sessions.app_id").
		Where("sessions.status IN ?", []string{models.SessionStatusOnline, models.SessionStatusOffline}).
		Where("apps.billing_mode = ?", "time").
		Where("sessions.last_heartbeat_at > sessions.last_settled_at").
		Order("sessions.last_heartbeat_at ASC").
		Limit(limit).
		Find(&batch.sessions).Error; err != nil {
		return nil, err
	}
	if len(batch.sessions) == 0 {
		return batch, nil
	}

	appIDs := make([]string, 0, len(batch.sessions))
	userIDs := make([]string, 0, len(batch.sessions))
	seenApps := make(map[string]struct{}, len(batch.sessions))
	seenUsers := make(map[string]struct{}, len(batch.sessions))
	neededUsers := make(map[string]struct{}, len(batch.sessions))
	for i := range batch.sessions {
		session := batch.sessions[i]
		if _, ok := seenApps[session.AppID]; !ok {
			seenApps[session.AppID] = struct{}{}
			appIDs = append(appIDs, session.AppID)
		}
		if _, ok := seenUsers[session.UserID]; !ok {
			seenUsers[session.UserID] = struct{}{}
			userIDs = append(userIDs, session.UserID)
		}
		neededUsers[usageSettlementUserKey(session.AppID, session.UserID)] = struct{}{}
	}

	var apps []models.App
	if err := selectedDB.Where("app_id IN ?", appIDs).Find(&apps).Error; err != nil {
		return nil, err
	}
	for i := range apps {
		batch.apps[apps[i].AppID] = apps[i]
	}

	var users []models.LicenseUser
	if err := selectedDB.
		Where("app_id IN ? AND user_id IN ?", appIDs, userIDs).
		Find(&users).Error; err != nil {
		return nil, err
	}
	for i := range users {
		key := usageSettlementUserKey(users[i].AppID, users[i].UserID)
		if _, ok := neededUsers[key]; ok {
			batch.users[key] = users[i]
		}
	}

	return batch, nil
}

func usageSettlementUserKey(appID, userID string) string {
	return appID + ":" + userID
}
