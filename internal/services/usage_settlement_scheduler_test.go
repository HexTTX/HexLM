package services

import (
	"sync/atomic"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupUsageSettlementSchedulerTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}, &models.BalanceLog{}))
	return db
}

func stopUsageSettlementSchedulerAndWait(t *testing.T, scheduler *UsageSettlementScheduler) {
	t.Helper()
	scheduler.stop()
	select {
	case <-scheduler.done:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("usage settlement scheduler supervisor did not exit after stop")
	}
}

func TestUsageSettlementSchedulerRestartsAfterPanic(t *testing.T) {
	restarted := make(chan struct{}, 1)
	var attempts int32
	scheduler := newUsageSettlementScheduler(time.Millisecond, time.Millisecond, func(time.Time) error {
		if atomic.AddInt32(&attempts, 1) == 1 {
			panic("settlement panic")
		}
		restarted <- struct{}{}
		return nil
	})

	go scheduler.run()
	t.Cleanup(func() {
		stopUsageSettlementSchedulerAndWait(t, scheduler)
	})

	select {
	case <-restarted:
		require.GreaterOrEqual(t, atomic.LoadInt32(&attempts), int32(2))
	case <-time.After(250 * time.Millisecond):
		t.Fatalf("usage settlement scheduler did not restart after panic")
	}
}

func TestUsageSettlementSchedulerStopDuringPanicBackoffPreventsRestart(t *testing.T) {
	panicked := make(chan struct{}, 1)
	restarted := make(chan struct{}, 1)
	var attempts int32
	scheduler := newUsageSettlementScheduler(time.Millisecond, 30*time.Millisecond, func(time.Time) error {
		if atomic.AddInt32(&attempts, 1) == 1 {
			panicked <- struct{}{}
			panic("settlement panic")
		}
		restarted <- struct{}{}
		return nil
	})

	go scheduler.run()
	t.Cleanup(func() {
		stopUsageSettlementSchedulerAndWait(t, scheduler)
	})

	select {
	case <-panicked:
	case <-time.After(100 * time.Millisecond):
		t.Fatalf("usage settlement scheduler did not panic during test setup")
	}
	time.Sleep(5 * time.Millisecond)
	scheduler.stop()
	select {
	case <-scheduler.done:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("usage settlement scheduler supervisor did not exit after stop during panic backoff")
	}

	select {
	case <-restarted:
		t.Fatalf("usage settlement scheduler restarted after it was stopped")
	default:
	}
}

func TestUsageSettlementSchedulerStopClosesStopChannelWhenNotRunning(t *testing.T) {
	scheduler := newUsageSettlementScheduler(time.Minute, time.Millisecond, nil)

	scheduler.stop()

	select {
	case <-scheduler.stopChan:
	default:
		t.Fatalf("usage settlement scheduler stop channel was not closed")
	}
}

func TestUsageSettlementSchedulerStopWaitsForSupervisorExit(t *testing.T) {
	runStarted := make(chan struct{}, 1)
	scheduler := newUsageSettlementScheduler(time.Millisecond, time.Millisecond, func(time.Time) error {
		runStarted <- struct{}{}
		return nil
	})

	go scheduler.run()

	select {
	case <-runStarted:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("usage settlement scheduler did not start during test setup")
	}
	stopUsageSettlementSchedulerAndWait(t, scheduler)
}

func TestUsageSettlementSchedulerStopPrioritizesPendingTicks(t *testing.T) {
	const trials = 32
	for trial := 0; trial < trials; trial++ {
		t.Run("pending_tick", func(t *testing.T) {
			runStarted := make(chan struct{}, 1)
			releaseRun := make(chan struct{})
			var attempts int32
			scheduler := newUsageSettlementScheduler(time.Millisecond, time.Millisecond, func(time.Time) error {
				if atomic.AddInt32(&attempts, 1) == 1 {
					runStarted <- struct{}{}
					<-releaseRun
				}
				return nil
			})
			released := false
			release := func() {
				if !released {
					close(releaseRun)
					released = true
				}
			}
			t.Cleanup(func() {
				scheduler.stop()
				stopUsageSettlementSchedulerAndWait(t, scheduler)
			})
			t.Cleanup(release)

			go scheduler.run()
			select {
			case <-runStarted:
			case <-time.After(250 * time.Millisecond):
				t.Fatal("usage settlement scheduler did not start during test setup")
			}

			tickWindow := time.NewTicker(time.Millisecond)
			for tick := 0; tick < 5; tick++ {
				<-tickWindow.C
			}
			tickWindow.Stop()

			scheduler.stop()
			release()
			select {
			case <-scheduler.done:
			case <-time.After(250 * time.Millisecond):
				t.Fatal("usage settlement scheduler supervisor did not exit after stop")
			}
			require.Equal(t, int32(1), atomic.LoadInt32(&attempts), "stop must prevent a pending tick from starting another settlement run")
		})
	}
}

func registerUsageSettlementSchedulerForTest(t *testing.T, scheduler *UsageSettlementScheduler) {
	t.Helper()
	usageSettlementSchedulerMu.Lock()
	existing := globalUsageSettlementScheduler
	usageSettlementSchedulerMu.Unlock()
	require.Nil(t, existing)

	usageSettlementSchedulerMu.Lock()
	globalUsageSettlementScheduler = scheduler
	usageSettlementSchedulerMu.Unlock()
	t.Cleanup(func() {
		StopUsageSettlementScheduler()
		usageSettlementSchedulerMu.Lock()
		active := globalUsageSettlementScheduler
		usageSettlementSchedulerMu.Unlock()
		if active != nil {
			stopUsageSettlementSchedulerAndWait(t, active)
		}
	})
}

func TestGlobalUsageSettlementSchedulerQueuesStartDuringShutdown(t *testing.T) {
	runStarted := make(chan struct{}, 1)
	releaseRun := make(chan struct{})
	var attempts int32
	scheduler := newUsageSettlementScheduler(time.Millisecond, time.Hour, func(time.Time) error {
		if atomic.AddInt32(&attempts, 1) == 1 {
			runStarted <- struct{}{}
			<-releaseRun
		}
		return nil
	})
	registerUsageSettlementSchedulerForTest(t, scheduler)
	released := false
	release := func() {
		if !released {
			close(releaseRun)
			released = true
		}
	}
	t.Cleanup(release)

	go scheduler.run()
	select {
	case <-runStarted:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("usage settlement scheduler did not start during test setup")
	}

	StopUsageSettlementScheduler()
	StartUsageSettlementScheduler()

	usageSettlementSchedulerMu.Lock()
	active := globalUsageSettlementScheduler
	usageSettlementSchedulerMu.Unlock()
	require.Same(t, scheduler, active, "start must not replace a supervisor that is stopping")

	release()
	select {
	case <-scheduler.done:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("usage settlement scheduler supervisor did not exit after stop")
	}
	require.Equal(t, int32(1), atomic.LoadInt32(&attempts), "stopped scheduler must not run another settlement cycle")

	var replacement *UsageSettlementScheduler
	require.Eventually(t, func() bool {
		usageSettlementSchedulerMu.Lock()
		replacement = globalUsageSettlementScheduler
		usageSettlementSchedulerMu.Unlock()
		return replacement != nil && replacement != scheduler
	}, 250*time.Millisecond, time.Millisecond, "queued start must run after the prior supervisor exits")
	StopUsageSettlementScheduler()
	stopUsageSettlementSchedulerAndWait(t, replacement)
}

func TestGlobalUsageSettlementSchedulerSecondStopCancelsQueuedStart(t *testing.T) {
	runStarted := make(chan struct{}, 1)
	releaseRun := make(chan struct{})
	var attempts int32
	scheduler := newUsageSettlementScheduler(time.Millisecond, time.Hour, func(time.Time) error {
		if atomic.AddInt32(&attempts, 1) == 1 {
			runStarted <- struct{}{}
			<-releaseRun
		}
		return nil
	})
	registerUsageSettlementSchedulerForTest(t, scheduler)
	released := false
	release := func() {
		if !released {
			close(releaseRun)
			released = true
		}
	}
	t.Cleanup(release)

	go scheduler.run()
	select {
	case <-runStarted:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("usage settlement scheduler did not start during test setup")
	}

	StopUsageSettlementScheduler()
	StartUsageSettlementScheduler()
	StopUsageSettlementScheduler()

	release()
	select {
	case <-scheduler.done:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("usage settlement scheduler supervisor did not exit after stop")
	}
	require.Equal(t, int32(1), atomic.LoadInt32(&attempts), "stopped scheduler must not run another settlement cycle")

	usageSettlementSchedulerMu.Lock()
	active := globalUsageSettlementScheduler
	usageSettlementSchedulerMu.Unlock()
	require.Nil(t, active, "second stop must cancel the queued restart")
}

func TestRunUsageSettlementOnceSettlesOnlineTimeSessions(t *testing.T) {
	db := setupUsageSettlementSchedulerTestDB(t)
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	app := models.App{AppID: "app-scheduled-settle", BillingMode: "time"}
	user := models.LicenseUser{UserID: "user-scheduled-settle", AppID: app.AppID, Username: "scheduled_user", Status: models.UserStatusActive, BalanceTime: 10}
	session := models.Session{
		SessionID:       "session-scheduled-settle",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-scheduled-settle",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-3 * time.Minute),
	}
	require.NoError(t, db.Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	result, err := RunUsageSettlementOnce(db, now)
	require.NoError(t, err)
	require.Equal(t, 1, result.Scanned)
	require.Equal(t, 1, result.Settled)
	require.Equal(t, 3, result.DeductedTime)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 7, storedUser.BalanceTime)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.True(t, storedSession.LastSettledAt.Equal(now))
}

func TestRunUsageSettlementOnceAggregatesSameUserSessions(t *testing.T) {
	db := setupUsageSettlementSchedulerTestDB(t)
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	app := models.App{AppID: "app-scheduled-group", BillingMode: "time"}
	user := models.LicenseUser{UserID: "user-scheduled-group", AppID: app.AppID, Username: "scheduled_group", Status: models.UserStatusActive, BalanceTime: 10}
	sessionA := models.Session{
		SessionID:       "session-scheduled-group-a",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-scheduled-group-a",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-3 * time.Minute),
	}
	sessionB := models.Session{
		SessionID:       "session-scheduled-group-b",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-scheduled-group-b",
		Status:          models.SessionStatusOffline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&[]models.Session{sessionA, sessionB}).Error)

	result, err := RunUsageSettlementOnce(db, now)
	require.NoError(t, err)
	require.Equal(t, 2, result.Scanned)
	require.Equal(t, 2, result.Settled)
	require.Equal(t, 5, result.DeductedTime)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 5, storedUser.BalanceTime)

	var balanceLogs []models.BalanceLog
	require.NoError(t, db.Where("related_type = ? AND related_id = ?", "usage_settlement_group", user.UserID).Find(&balanceLogs).Error)
	require.Len(t, balanceLogs, 1)
	require.Equal(t, -5, balanceLogs[0].TimeChange)
}

func TestLoadDueUsageSettlementBatchLoadsRelatedAppsAndUsers(t *testing.T) {
	db := setupUsageSettlementSchedulerTestDB(t)
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	timeApp := models.App{AppID: "app-batch-time", BillingMode: "time"}
	pointsApp := models.App{AppID: "app-batch-points", BillingMode: "points"}
	activeUser := models.LicenseUser{UserID: "user-batch-active", AppID: timeApp.AppID, Username: "batch_active", Status: models.UserStatusActive, BalanceTime: 10}
	otherUser := models.LicenseUser{UserID: "user-batch-other", AppID: timeApp.AppID, Username: "batch_other", Status: models.UserStatusActive, BalanceTime: 10}
	require.NoError(t, db.Create(&timeApp).Error)
	require.NoError(t, db.Create(&pointsApp).Error)
	require.NoError(t, db.Create(&activeUser).Error)
	require.NoError(t, db.Create(&otherUser).Error)
	require.NoError(t, db.Create(&[]models.Session{
		{
			SessionID:       "session-batch-due-a",
			AppID:           timeApp.AppID,
			UserID:          activeUser.UserID,
			SessionToken:    "token-batch-due-a",
			Status:          models.SessionStatusOnline,
			LastHeartbeatAt: now,
			LastSettledAt:   now.Add(-3 * time.Minute),
		},
		{
			SessionID:       "session-batch-due-b",
			AppID:           timeApp.AppID,
			UserID:          activeUser.UserID,
			SessionToken:    "token-batch-due-b",
			Status:          models.SessionStatusOffline,
			LastHeartbeatAt: now.Add(-time.Minute),
			LastSettledAt:   now.Add(-4 * time.Minute),
		},
		{
			SessionID:       "session-batch-missing-user",
			AppID:           timeApp.AppID,
			UserID:          "missing-batch-user",
			SessionToken:    "token-batch-missing-user",
			Status:          models.SessionStatusOnline,
			LastHeartbeatAt: now,
			LastSettledAt:   now.Add(-2 * time.Minute),
		},
		{
			SessionID:       "session-batch-points",
			AppID:           pointsApp.AppID,
			UserID:          activeUser.UserID,
			SessionToken:    "token-batch-points",
			Status:          models.SessionStatusOnline,
			LastHeartbeatAt: now,
			LastSettledAt:   now.Add(-2 * time.Minute),
		},
		{
			SessionID:       "session-batch-settled",
			AppID:           timeApp.AppID,
			UserID:          otherUser.UserID,
			SessionToken:    "token-batch-settled",
			Status:          models.SessionStatusOnline,
			LastHeartbeatAt: now,
			LastSettledAt:   now,
		},
	}).Error)

	batch, err := loadDueUsageSettlementBatch(db, now, UsageSettlementBatchSize)
	require.NoError(t, err)
	require.Len(t, batch.sessions, 3)
	require.Contains(t, batch.apps, timeApp.AppID)
	require.NotContains(t, batch.apps, pointsApp.AppID)
	require.Contains(t, batch.users, usageSettlementUserKey(timeApp.AppID, activeUser.UserID))
	require.NotContains(t, batch.users, usageSettlementUserKey(timeApp.AppID, "missing-batch-user"))
	require.NotContains(t, batch.users, usageSettlementUserKey(timeApp.AppID, otherUser.UserID))
}

func TestRunUsageSettlementOnceSkipsAlreadySettledSessions(t *testing.T) {
	db := setupUsageSettlementSchedulerTestDB(t)
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	app := models.App{AppID: "app-scheduled-skip", BillingMode: "time"}
	user := models.LicenseUser{UserID: "user-scheduled-skip", AppID: app.AppID, Username: "skip_user", Status: models.UserStatusActive, BalanceTime: 10}
	session := models.Session{
		SessionID:       "session-scheduled-skip",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-scheduled-skip",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now,
	}
	require.NoError(t, db.Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	result, err := RunUsageSettlementOnce(db, now)
	require.NoError(t, err)
	require.Equal(t, 0, result.Scanned)
	require.Equal(t, 0, result.Settled)
	require.Equal(t, 0, result.DeductedTime)
}

func TestRunUsageSettlementOnceSettlesUnclosedOfflineSessions(t *testing.T) {
	db := setupUsageSettlementSchedulerTestDB(t)
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	app := models.App{AppID: "app-offline-unclosed", BillingMode: "time"}
	user := models.LicenseUser{UserID: "user-offline-unclosed", AppID: app.AppID, Username: "offline_unclosed_user", Status: models.UserStatusActive, BalanceTime: 10}
	session := models.Session{
		SessionID:       "session-offline-unclosed",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-offline-unclosed",
		Status:          models.SessionStatusOffline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	result, err := RunUsageSettlementOnce(db, now)
	require.NoError(t, err)
	require.Equal(t, 1, result.Scanned)
	require.Equal(t, 1, result.Settled)
	require.Equal(t, 2, result.DeductedTime)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 8, storedUser.BalanceTime)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)
	require.True(t, storedSession.LastSettledAt.Equal(now))
}

func TestRunUsageSettlementOnceContinuesAfterSessionFailure(t *testing.T) {
	db := setupUsageSettlementSchedulerTestDB(t)
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	app := models.App{AppID: "app-scheduler-continues", BillingMode: "time"}
	validUser := models.LicenseUser{UserID: "user-scheduler-continues", AppID: app.AppID, Username: "scheduler_continues", Status: models.UserStatusActive, BalanceTime: 10}
	badSession := models.Session{
		SessionID:       "session-scheduler-missing-user",
		AppID:           app.AppID,
		UserID:          "missing-user",
		SessionToken:    "token-scheduler-missing-user",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-3 * time.Minute),
	}
	validSession := models.Session{
		SessionID:       "session-scheduler-valid-after-failure",
		AppID:           app.AppID,
		UserID:          validUser.UserID,
		SessionToken:    "token-scheduler-valid-after-failure",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(&app).Error)
	require.NoError(t, db.Create(&validUser).Error)
	require.NoError(t, db.Create(&badSession).Error)
	require.NoError(t, db.Create(&validSession).Error)

	result, err := RunUsageSettlementOnce(db, now)
	require.NoError(t, err)
	require.Equal(t, 2, result.Scanned)
	require.Equal(t, 1, result.Failed)
	require.Equal(t, 1, result.Settled)
	require.Equal(t, 2, result.DeductedTime)
}
