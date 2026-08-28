/******************************************************************************
 *  File: internal/services/usage_settlement_scheduler.go
 *  Description: Business service for scheduler, providing UsageSettlementScheduler and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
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
	"sync"
	"time"

	"hexlm/config"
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
	stopChan       chan struct{}
	stopOnce       sync.Once
	done           chan struct{}
	interval       time.Duration
	restartBackoff time.Duration
	runOnce        func(time.Time) error
}

// UsageSettlementRunResult describes one scheduled settlement pass.
type UsageSettlementRunResult struct {
	Scanned      int
	Settled      int
	DeductedTime int
	Deferred     int
	Failed       int
}

type dueUsageSettlementBatch struct {
	sessions []models.Session
	apps     map[string]models.App
	users    map[string]models.LicenseUser
}

type dueUsageSettlementGroup struct {
	app      models.App
	user     models.LicenseUser
	sessions []*models.Session
}

var (
	globalUsageSettlementScheduler  *UsageSettlementScheduler
	usageSettlementSchedulerMu      sync.Mutex
	usageSettlementRestartRequested bool
)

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
		stopChan:       make(chan struct{}),
		done:           make(chan struct{}),
		interval:       interval,
		restartBackoff: restartBackoff,
		runOnce:        runOnce,
	}
}

// StartUsageSettlementScheduler starts the background usage settlement task.
func StartUsageSettlementScheduler() {
	usageSettlementSchedulerMu.Lock()
	if globalUsageSettlementScheduler == nil {
		scheduler := newUsageSettlementScheduler(UsageSettlementCheckInterval, UsageSettlementRestartBackoff, nil)
		globalUsageSettlementScheduler = scheduler
		usageSettlementSchedulerMu.Unlock()

		go scheduler.run()
		kit.SugaredLogger.Infof("usage settlement scheduler started, interval: %v", UsageSettlementCheckInterval)
		return
	}

	select {
	case <-globalUsageSettlementScheduler.stopChan:
		usageSettlementRestartRequested = true
		usageSettlementSchedulerMu.Unlock()
		kit.SugaredLogger.Info("usage settlement scheduler restart queued until shutdown completes")
	default:
		usageSettlementSchedulerMu.Unlock()
		kit.SugaredLogger.Warn("usage settlement scheduler already running")
	}
}

// StopUsageSettlementScheduler stops the background usage settlement task.
func StopUsageSettlementScheduler() {
	usageSettlementSchedulerMu.Lock()
	defer usageSettlementSchedulerMu.Unlock()

	if globalUsageSettlementScheduler != nil {
		select {
		case <-globalUsageSettlementScheduler.stopChan:
			usageSettlementRestartRequested = false
		default:
			globalUsageSettlementScheduler.stop()
		}
		return
	}
	usageSettlementRestartRequested = false
}

func WaitUsageSettlementScheduler(ctx context.Context) error {
	usageSettlementSchedulerMu.Lock()
	scheduler := globalUsageSettlementScheduler
	usageSettlementSchedulerMu.Unlock()
	if scheduler == nil {
		return nil
	}
	select {
	case <-scheduler.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *UsageSettlementScheduler) stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopChan)
		kit.SugaredLogger.Info("usage settlement scheduler stopped")
	})
}

func (s *UsageSettlementScheduler) run() {
	defer func() {
		var replacement *UsageSettlementScheduler

		usageSettlementSchedulerMu.Lock()
		isGlobalScheduler := globalUsageSettlementScheduler == s
		if isGlobalScheduler {
			globalUsageSettlementScheduler = nil
		}
		close(s.done)
		if isGlobalScheduler && usageSettlementRestartRequested {
			usageSettlementRestartRequested = false
			replacement = newUsageSettlementScheduler(UsageSettlementCheckInterval, UsageSettlementRestartBackoff, nil)
			globalUsageSettlementScheduler = replacement
		}
		usageSettlementSchedulerMu.Unlock()

		if replacement != nil {
			go replacement.run()
			kit.SugaredLogger.Infof("usage settlement scheduler started, interval: %v", UsageSettlementCheckInterval)
		}
	}()

	for {
		ticker := time.NewTicker(s.interval)
		panicked, panicValue := s.runSchedulingCycle(ticker)
		ticker.Stop()
		if !panicked {
			return
		}

		s.handlePanic(panicValue)
		backoff := time.NewTimer(s.restartBackoff)
		select {
		case <-backoff.C:
		case <-s.stopChan:
			if !backoff.Stop() {
				select {
				case <-backoff.C:
				default:
				}
			}
			return
		}
	}
}

func (s *UsageSettlementScheduler) runSchedulingCycle(ticker *time.Ticker) (panicked bool, panicValue interface{}) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicked = true
			panicValue = recovered
		}
	}()

	for {
		select {
		case <-ticker.C:
			select {
			case <-s.stopChan:
				return
			default:
			}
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
}

// RunUsageSettlementOnce settles all due online time-billed sessions in one bounded pass.
func RunUsageSettlementOnce(db *gorm.DB, now time.Time) (*UsageSettlementRunResult, error) {
	selectedDB := selectServiceDB(db)
	if now.IsZero() {
		now = time.Now()
	}
	isSQLite := config.GetDatabaseType() == "sqlite"

	result := &UsageSettlementRunResult{}
	batch, err := loadDueUsageSettlementBatch(selectedDB, now, UsageSettlementBatchSize)
	if err != nil {
		return nil, err
	}

	settlementService := NewUsageSettlementService(selectedDB)
	groups, failedSessions := groupDueUsageSettlementBatch(batch)
	recordFailedUsageSettlementSessions(selectedDB, failedSessions, now, result)

	for i := range groups {
		settlement, deferred, err := settleUsageSettlementGroup(settlementService, groups[i], now, isSQLite)
		result.Scanned += len(groups[i].sessions)
		if deferred {
			result.Deferred += len(groups[i].sessions)
			continue
		}
		if err != nil {
			result.Failed += len(groups[i].sessions)
			kit.SugaredLogger.Errorf("usage settlement failed for app/user %s/%s: %v", groups[i].app.AppID, groups[i].user.UserID, err)
			continue
		}
		accumulateUsageSettlementResult(result, settlement)
	}

	return result, nil
}

func recordFailedUsageSettlementSessions(db *gorm.DB, sessions []models.Session, now time.Time, result *UsageSettlementRunResult) {
	for i := range sessions {
		session := sessions[i]
		result.Scanned++
		result.Failed++
		if err := advanceFailedUsageSettlementCursor(db, &session, now); err != nil {
			kit.SugaredLogger.Errorf("usage settlement failed to advance session %s cursor: %v", session.SessionID, err)
		}
		kit.SugaredLogger.Errorf("usage settlement skipped session %s: missing app/user for %s/%s", session.SessionID, session.AppID, session.UserID)
	}
}

func settleUsageSettlementGroup(settlementService *UsageSettlementService, group dueUsageSettlementGroup, now time.Time, isSQLite bool) (*UsageSettlementResult, bool, error) {
	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationUsageSettlement)
	if !acquired {
		return nil, true, nil
	}

	transactionStartedAt := time.Now()
	released := false
	releaseAfterTransaction := func() {
		if released {
			return
		}
		if isSQLite {
			kit.RecordSQLiteWriteAdmissionTransaction(kit.SQLiteWriteAdmissionOperationUsageSettlement, time.Since(transactionStartedAt))
		}
		release()
		released = true
	}

	var settlement *UsageSettlementResult
	var err error
	func() {
		defer releaseAfterTransaction()
		settlement, err = settlementService.settleTimeUsageGroupWithTriggerAfterCommit(&group.app, group.sessions, &group.user, now, "scheduler", releaseAfterTransaction)
	}()
	return settlement, false, err
}

func accumulateUsageSettlementResult(result *UsageSettlementRunResult, settlement *UsageSettlementResult) {
	if settlement == nil {
		return
	}
	result.Settled += settlement.SettledSessions
	if settlement.DeductedTime > 0 {
		result.DeductedTime += settlement.DeductedTime
	}
}

func advanceFailedUsageSettlementCursor(db *gorm.DB, session *models.Session, now time.Time) error {
	if db == nil || session == nil || session.SessionID == "" {
		return nil
	}
	settledUntil := session.LastHeartbeatAt
	if settledUntil.IsZero() || settledUntil.After(now) {
		settledUntil = now
	}
	query := db.Model(&models.Session{}).
		Where("session_id = ? AND app_id = ? AND user_id = ?", session.SessionID, session.AppID, session.UserID)
	if session.LastSettledAt.IsZero() {
		query = query.Where("last_settled_at IS NULL OR last_settled_at = ?", session.LastSettledAt)
	} else {
		query = query.Where("last_settled_at = ?", session.LastSettledAt)
	}
	result := query.Update("last_settled_at", settledUntil)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		session.LastSettledAt = settledUntil
	}
	return nil
}

func loadDueUsageSettlementBatch(db *gorm.DB, now time.Time, limit int) (*dueUsageSettlementBatch, error) {
	selectedDB := selectServiceDB(db)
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
		Where("sessions.last_settled_at IS NULL OR sessions.last_heartbeat_at > sessions.last_settled_at").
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

func groupDueUsageSettlementBatch(batch *dueUsageSettlementBatch) ([]dueUsageSettlementGroup, []models.Session) {
	if batch == nil || len(batch.sessions) == 0 {
		return nil, nil
	}

	groups := make([]dueUsageSettlementGroup, 0)
	groupIndexByKey := make(map[string]int, len(batch.sessions))
	failedSessions := make([]models.Session, 0)
	for i := range batch.sessions {
		session := &batch.sessions[i]
		app, appOK := batch.apps[session.AppID]
		user, userOK := batch.users[usageSettlementUserKey(session.AppID, session.UserID)]
		if !appOK || !userOK {
			failedSessions = append(failedSessions, *session)
			continue
		}

		key := usageSettlementUserKey(session.AppID, session.UserID)
		groupIndex, ok := groupIndexByKey[key]
		if !ok {
			groupIndex = len(groups)
			groupIndexByKey[key] = groupIndex
			groups = append(groups, dueUsageSettlementGroup{
				app:      app,
				user:     user,
				sessions: make([]*models.Session, 0, 1),
			})
		}
		groups[groupIndex].sessions = append(groups[groupIndex].sessions, session)
	}

	return groups, failedSessions
}
