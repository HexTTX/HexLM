/******************************************************************************
 *  File: internal/services/login_log_retention.go
 *  Description: Database authentication-log retention service and scheduler
 ******************************************************************************/

package services

import (
	"context"
	"errors"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	LoginLogRetentionCheckInterval = 24 * time.Hour
	loginLogRetentionSchedulerName = "login_log_retention"
)

var (
	ErrLoginLogRetentionDatabaseRequired = errors.New("login log retention database is required")
	ErrLoginLogRetentionBusy             = errors.New("login log retention write admission is busy")
)

// LoginLogRetentionResult describes one bounded retention pass.
type LoginLogRetentionResult struct {
	Disabled         bool
	RetentionDays    int
	Cutoff           time.Time
	LoginLogsDeleted int64
}

// LoginLogRetentionService removes authentication audit rows beyond the
// configured retention window.
type LoginLogRetentionService struct {
	db  *gorm.DB
	now func() time.Time
}

func NewLoginLogRetentionService(db ...*gorm.DB) *LoginLogRetentionService {
	return newLoginLogRetentionService(selectServiceDB(db...), time.Now)
}

func newLoginLogRetentionService(db *gorm.DB, now func() time.Time) *LoginLogRetentionService {
	if now == nil {
		now = time.Now
	}
	return &LoginLogRetentionService{db: db, now: now}
}

// CleanupConfigured performs one transactional cleanup pass.
func (s *LoginLogRetentionService) CleanupConfigured() (LoginLogRetentionResult, error) {
	retentionDays := config.GetAuditLogRetentionDays()
	result := LoginLogRetentionResult{RetentionDays: retentionDays}
	if retentionDays <= 0 {
		result.Disabled = true
		return result, nil
	}
	if s == nil || s.db == nil {
		return result, ErrLoginLogRetentionDatabaseRequired
	}
	now := s.now()
	if now.IsZero() {
		now = time.Now()
	}
	result.Cutoff = now.AddDate(0, 0, -retentionDays)

	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationAuditLogRetention)
	if !acquired {
		return result, ErrLoginLogRetentionBusy
	}
	defer release()

	err := s.db.Transaction(func(tx *gorm.DB) error {
		loginResult := tx.Unscoped().Where("created_at < ?", result.Cutoff).Delete(&models.LoginLog{})
		if loginResult.Error != nil {
			return loginResult.Error
		}
		result.LoginLogsDeleted = loginResult.RowsAffected
		return nil
	})
	return result, err
}

type loginLogRetentionScheduler struct {
	service  *LoginLogRetentionService
	interval time.Duration
	stopChan chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

func newLoginLogRetentionScheduler(service *LoginLogRetentionService, interval time.Duration) *loginLogRetentionScheduler {
	if interval <= 0 {
		interval = LoginLogRetentionCheckInterval
	}
	return &loginLogRetentionScheduler{
		service: service, interval: interval,
		stopChan: make(chan struct{}), done: make(chan struct{}),
	}
}

// StartLoginLogRetentionScheduler starts periodic database audit cleanup.
func StartLoginLogRetentionScheduler() {
	scheduler := newLoginLogRetentionScheduler(NewLoginLogRetentionService(nil), config.GetAuditLogCleanupInterval())
	if !serviceSchedulerWaits.begin(loginLogRetentionSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("login log retention scheduler already running")
		}
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(loginLogRetentionSchedulerName)
		scheduler.run()
	}()
}

// StopLoginLogRetentionScheduler requests graceful scheduler shutdown.
func StopLoginLogRetentionScheduler() {
	serviceSchedulerWaits.stop(loginLogRetentionSchedulerName)
}

// WaitLoginLogRetentionScheduler waits for the retention scheduler to stop.
func WaitLoginLogRetentionScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(loginLogRetentionSchedulerName, ctx)
}

func (s *loginLogRetentionScheduler) run() {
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

// tick runs one pass on one instance only: the others would delete the same rows again.
func (s *loginLogRetentionScheduler) tick() {
	if s.service == nil || s.service.db == nil {
		s.process()
		return
	}
	runAsSchedulerLeaseOwner(s.service.db, loginLogRetentionSchedulerName, s.process)
}

// purgeBootNonces drops the first authentication nonces past the boot window. It runs whether or
// not audit retention is on: a frame that old already fails the timestamp check, so its row
// guards nothing.
func (s *loginLogRetentionScheduler) purgeBootNonces() {
	if s.service == nil || s.service.db == nil {
		return
	}
	cutoff := s.service.now().Add(-config.GetTerminalBootWindow())
	if _, err := NewBootNonceService(s.service.db).Purge(cutoff); err != nil && kit.Logger != nil {
		kit.Logger.Warn("boot nonce purge failed", zap.Error(err))
	}
}

const staleDeviceChainRetentionDays = 90

// purgeStaleDeviceChains drops expired or revoked device chains older than 90 days so
// reissue_credentials does not grow unboundedly across monthly chain renewals.
func (s *loginLogRetentionScheduler) purgeStaleDeviceChains() {
	if s.service == nil || s.service.db == nil || !s.service.db.Migrator().HasTable(&models.ReissueCredential{}) {
		return
	}
	cutoff := s.service.now().AddDate(0, 0, -staleDeviceChainRetentionDays)
	if _, err := NewDeviceChainService(s.service.db).PurgeStaleChains(cutoff); err != nil && kit.Logger != nil {
		kit.Logger.Warn("stale device chain purge failed", zap.Error(err))
	}
}

func (s *loginLogRetentionScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}

func (s *loginLogRetentionScheduler) wait(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *loginLogRetentionScheduler) process() {
	s.purgeBootNonces()
	s.purgeStaleDeviceChains()
	result, err := s.service.CleanupConfigured()
	if err != nil {
		if errors.Is(err, ErrLoginLogRetentionBusy) {
			return
		}
		if kit.Logger != nil {
			kit.Logger.Warn("login log retention pass failed", zap.Error(err))
		}
		return
	}
	if result.LoginLogsDeleted == 0 {
		return
	}
	if kit.Logger != nil {
		kit.Logger.Info("login log retention pass completed",
			zap.Int("retention_days", result.RetentionDays),
			zap.Int64("login_logs_deleted", result.LoginLogsDeleted),
		)
	}
}
