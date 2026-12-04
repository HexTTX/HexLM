package services

import (
	"context"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// AdminSessionCleanupInterval controls how often expired and excess offline admin sessions
	// are swept in the background.
	AdminSessionCleanupInterval = time.Hour
	// AdminSessionOfflineRetention keeps offline admin session history for 7 days before pruning.
	AdminSessionOfflineRetention = 7 * 24 * time.Hour
	// AdminSessionOfflineMaxPerUser bounds retained offline session rows per admin account.
	AdminSessionOfflineMaxPerUser = 10

	adminSessionCleanupSchedulerName = "admin_session_cleanup"
)

// AdminSessionCleanupResult summarizes one admin session maintenance pass.
type AdminSessionCleanupResult struct {
	Expired int64
	Pruned  int64
}

// AdminSessionExpireCutoff returns the oldest last_heartbeat_at still considered live for an
// admin console session based on the configured refresh token TTL.
func AdminSessionExpireCutoff(now time.Time) time.Time {
	if now.IsZero() {
		now = time.Now()
	}
	ttl := config.GetJWTRefreshTokenExpire()
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	return now.Add(-ttl)
}

// CleanupAdminSessions expires stale online admin console sessions and prunes offline history
// older than AdminSessionOfflineRetention or exceeding AdminSessionOfflineMaxPerUser per account.
func CleanupAdminSessions(db *gorm.DB, now time.Time) (AdminSessionCleanupResult, error) {
	db = selectServiceDB(db)
	if db == nil {
		return AdminSessionCleanupResult{}, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	var result AdminSessionCleanupResult
	err := db.Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, txErr = cleanupAdminSessionsInTx(tx, "", now)
		return txErr
	})
	return result, err
}

// CleanupAdminSessionsForUser runs the same expiry and offline-history pruning scoped to one admin.
func CleanupAdminSessionsForUser(db *gorm.DB, userID string, now time.Time) (AdminSessionCleanupResult, error) {
	db = selectServiceDB(db)
	if db == nil || userID == "" {
		return AdminSessionCleanupResult{}, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	var result AdminSessionCleanupResult
	err := db.Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, txErr = cleanupAdminSessionsInTx(tx, userID, now)
		return txErr
	})
	return result, err
}

func cleanupAdminSessionsInTx(tx *gorm.DB, userID string, now time.Time) (AdminSessionCleanupResult, error) {
	var result AdminSessionCleanupResult
	expireCutoff := AdminSessionExpireCutoff(now)

	expireQuery := tx.Model(&models.Session{}).
		Where("app_id = ? AND status = ? AND last_heartbeat_at < ?", models.AdminConsoleAppID, models.SessionStatusOnline, expireCutoff)
	if userID != "" {
		expireQuery = expireQuery.Where("user_id = ?", userID)
	}
	expired := expireQuery.Updates(map[string]any{
		"status":     models.SessionStatusOffline,
		"updated_at": now,
	})
	if expired.Error != nil {
		return result, expired.Error
	}
	result.Expired = expired.RowsAffected

	retentionCutoff := now.Add(-AdminSessionOfflineRetention)
	pruneExpiredQuery := tx.Where("app_id = ? AND status = ? AND updated_at < ?", models.AdminConsoleAppID, models.SessionStatusOffline, retentionCutoff)
	if userID != "" {
		pruneExpiredQuery = pruneExpiredQuery.Where("user_id = ?", userID)
	}
	prunedOld := pruneExpiredQuery.Delete(&models.Session{})
	if prunedOld.Error != nil {
		return result, prunedOld.Error
	}
	result.Pruned += prunedOld.RowsAffected

	var targetUsers []string
	if userID != "" {
		targetUsers = []string{userID}
	} else {
		if err := tx.Model(&models.Session{}).
			Select("user_id").
			Where("app_id = ? AND status = ?", models.AdminConsoleAppID, models.SessionStatusOffline).
			Group("user_id").
			Having("COUNT(*) > ?", AdminSessionOfflineMaxPerUser).
			Pluck("user_id", &targetUsers).Error; err != nil {
			return result, err
		}
	}

	for _, uid := range targetUsers {
		var offlineIDs []string
		if err := tx.Model(&models.Session{}).
			Where("app_id = ? AND user_id = ? AND status = ?", models.AdminConsoleAppID, uid, models.SessionStatusOffline).
			Order("updated_at DESC, created_at DESC, session_id ASC").
			Pluck("session_id", &offlineIDs).Error; err != nil {
			return result, err
		}
		if len(offlineIDs) <= AdminSessionOfflineMaxPerUser {
			continue
		}
		excess := offlineIDs[AdminSessionOfflineMaxPerUser:]
		prunedCap := tx.Where("app_id = ? AND user_id = ? AND session_id IN ?", models.AdminConsoleAppID, uid, excess).
			Delete(&models.Session{})
		if prunedCap.Error != nil {
			return result, prunedCap.Error
		}
		result.Pruned += prunedCap.RowsAffected
	}

	return result, nil
}

// RevokeAllAdminConsoleSessions marks every active admin console session offline (used when a
// forced JWT rotation invalidates all outstanding tokens).
func RevokeAllAdminConsoleSessions(db *gorm.DB) (int64, error) {
	db = selectServiceDB(db)
	if db == nil {
		return 0, nil
	}
	res := db.Model(&models.Session{}).
		Where("app_id = ? AND status = ?", models.AdminConsoleAppID, models.SessionStatusOnline).
		Updates(map[string]any{
			"status":     models.SessionStatusOffline,
			"updated_at": time.Now(),
		})
	return res.RowsAffected, res.Error
}

type adminSessionCleanupScheduler struct {
	db       *gorm.DB
	interval time.Duration
	now      func() time.Time
	stopChan chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

func newAdminSessionCleanupScheduler(db *gorm.DB, interval time.Duration, now func() time.Time) *adminSessionCleanupScheduler {
	if interval <= 0 {
		interval = AdminSessionCleanupInterval
	}
	if now == nil {
		now = time.Now
	}
	return &adminSessionCleanupScheduler{
		db:       db,
		interval: interval,
		now:      now,
		stopChan: make(chan struct{}),
		done:     make(chan struct{}),
	}
}

// StartAdminSessionCleanupScheduler starts periodic cleanup of expired and excess admin sessions.
func StartAdminSessionCleanupScheduler() {
	scheduler := newAdminSessionCleanupScheduler(selectServiceDB(), AdminSessionCleanupInterval, time.Now)
	if !serviceSchedulerWaits.begin(adminSessionCleanupSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("admin session cleanup scheduler already running")
		}
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(adminSessionCleanupSchedulerName)
		scheduler.run()
	}()
}

// StopAdminSessionCleanupScheduler requests graceful shutdown of the admin session cleanup loop.
func StopAdminSessionCleanupScheduler() {
	serviceSchedulerWaits.stop(adminSessionCleanupSchedulerName)
}

// WaitAdminSessionCleanupScheduler waits for the admin session cleanup scheduler to exit.
func WaitAdminSessionCleanupScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(adminSessionCleanupSchedulerName, ctx)
}

func (s *adminSessionCleanupScheduler) run() {
	defer close(s.done)
	s.tick()
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopChan:
			return
		case <-ticker.C:
			s.tick()
		}
	}
}

func (s *adminSessionCleanupScheduler) tick() {
	db := selectServiceDB(s.db)
	if db == nil {
		return
	}
	runAsSchedulerLeaseOwner(db, adminSessionCleanupSchedulerName, func() {
		result, err := CleanupAdminSessions(db, s.now())
		if err != nil {
			if kit.Logger != nil {
				kit.Logger.Warn("admin session cleanup pass failed", zap.Error(err))
			}
			return
		}
		if (result.Expired > 0 || result.Pruned > 0) && kit.Logger != nil {
			kit.Logger.Info("admin session cleanup pass completed",
				zap.Int64("expired", result.Expired),
				zap.Int64("pruned", result.Pruned),
			)
		}
	})
}

func (s *adminSessionCleanupScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}
