/******************************************************************************
 *  File: internal/services/session_service_test.go
 *  Description: Unit tests for session_service module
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
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type recordingCache struct {
	mu      sync.RWMutex
	deleted []string
	set     map[string]string
}

func (c *recordingCache) Get(key string) (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.set != nil {
		if value, ok := c.set[key]; ok {
			return value, nil
		}
	}
	return "", errors.New("cache miss")
}

func (c *recordingCache) Set(key string, value string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.set == nil {
		c.set = make(map[string]string)
	}
	c.set[key] = value
	return nil
}

func (c *recordingCache) Delete(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.set != nil {
		delete(c.set, key)
	}
	c.deleted = append(c.deleted, key)
	return nil
}

func TestRecordingCacheSupportsConcurrentAccess(t *testing.T) {
	const workers = 8
	const iterations = 200

	cache := &recordingCache{}
	start := make(chan struct{})
	errs := make(chan error, workers)
	var workersWG sync.WaitGroup

	for worker := 0; worker < workers; worker++ {
		workersWG.Add(1)
		go func(worker int) {
			defer workersWG.Done()
			<-start

			for iteration := 0; iteration < iterations; iteration++ {
				key := fmt.Sprintf("session-%d", iteration%4)
				if err := cache.Set(key, fmt.Sprintf("worker-%d", worker), time.Minute); err != nil {
					errs <- err
					return
				}
				_, _ = cache.Get(key)
				if err := cache.Delete(key); err != nil {
					errs <- err
					return
				}
			}
		}(worker)
	}

	close(start)
	workersWG.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	require.Len(t, cache.deleted, workers*iterations)
}

func setupSessionServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	oldDB := core.DB
	oldCache := core.Cache
	oldLogger := kit.Logger
	t.Cleanup(func() {
		core.DB = oldDB
		core.Cache = oldCache
		kit.Logger = oldLogger
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}, &models.Card{}, &models.UnbindLog{}, &models.BalanceLog{}, &models.BillingOperation{}))
	core.DB = db
	core.Cache = nil
	kit.Logger = zap.NewNop()
	return db
}

func TestSessionServiceDoesNotKeepLegacyHeartbeatBillingHelper(t *testing.T) {
	source, err := os.ReadFile("session_service.go")
	require.NoError(t, err)

	require.NotContains(t, string(source), "deductHeartbeatTime")
	require.NotContains(t, string(source), "心跳扣费")
}

func TestSessionServiceDoesNotExposeHeartbeatResurrectionHelper(t *testing.T) {
	source, err := os.ReadFile("session_service.go")
	require.NoError(t, err)

	require.NotContains(t, string(source), "func (s *SessionService) UpdateHeartbeat")
}

func TestBillingOperationErrorMessagePreservesUnexpectedErrors(t *testing.T) {
	err := errors.New("database deadlock")
	require.Equal(t, "database deadlock", billingOperationErrorMessage(err))
	require.Equal(t, ErrSessionInsufficientBalance.Error(), billingOperationErrorMessage(ErrSessionInsufficientBalance))
}

func TestSessionServiceDeductPoints(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{AppID: "app-deduct-points", UserID: "owner-deduct-points"}
	user := &models.LicenseUser{
		UserID:        "user-deduct-points",
		AppID:         app.AppID,
		Username:      "deduct_user",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)

	result, err := service.DeductPoints(user, 4)
	require.NoError(t, err)
	require.Equal(t, 4, result.Deducted)
	require.Equal(t, 6, result.BalancePoints)
	require.Equal(t, 6, user.BalancePoints)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 6, storedUser.BalancePoints)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ?", user.UserID).First(&balanceLog).Error)
	require.Equal(t, "owner-deduct-points", balanceLog.UserID)
	require.Equal(t, app.AppID, balanceLog.AppID)
	require.Equal(t, models.BalanceLogTypeDeduct, balanceLog.Type)
	require.Equal(t, -4, balanceLog.PointsChange)
	require.Equal(t, 10, balanceLog.BeforePoints)
	require.Equal(t, 6, balanceLog.AfterPoints)
	require.Equal(t, "client_deduct", balanceLog.RelatedType)
}

func TestSessionServiceDeductPointsDoesNotChargeUnlimitedPointsUser(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{AppID: "app-deduct-unlimited", UserID: "owner-deduct-unlimited"}
	user := &models.LicenseUser{
		UserID:            "user-deduct-unlimited",
		AppID:             app.AppID,
		Username:          "deduct_unlimited",
		Status:            models.UserStatusActive,
		IsUnlimitedPoints: true,
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)

	result, err := service.DeductPointsIdempotent(user, 4, "op-deduct-unlimited")
	require.NoError(t, err)
	require.Zero(t, result.Deducted)
	require.Zero(t, result.BalancePoints)

	second, err := service.DeductPointsIdempotent(user, 4, "op-deduct-unlimited")
	require.NoError(t, err)
	require.Zero(t, second.Deducted)
	require.Zero(t, second.BalancePoints)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.True(t, storedUser.IsUnlimitedPoints)
	require.Zero(t, storedUser.BalancePoints)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("license_user_id = ?", user.UserID).Count(&balanceLogCount).Error)
	require.Zero(t, balanceLogCount)

	var operation models.BillingOperation
	require.NoError(t, db.Where("idempotency_key = ?", "op-deduct-unlimited").First(&operation).Error)
	require.Equal(t, models.BillingOperationStatusSuccess, operation.Status)
	require.Zero(t, operation.Amount)
}

func TestSessionServiceDeductPointsIdempotentReturnsOriginalResult(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{AppID: "app-deduct-idempotent", UserID: "owner-deduct-idempotent"}
	user := &models.LicenseUser{
		UserID:        "user-deduct-idempotent",
		AppID:         app.AppID,
		Username:      "deduct_idempotent",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)

	first, err := service.DeductPointsIdempotent(user, 4, "op-deduct-points")
	require.NoError(t, err)
	require.Equal(t, 6, first.BalancePoints)

	second, err := service.DeductPointsIdempotent(user, 4, "op-deduct-points")
	require.NoError(t, err)
	require.Equal(t, 4, second.Deducted)
	require.Equal(t, 6, second.BalancePoints)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 6, storedUser.BalancePoints)

	var balanceLogs []models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ?", user.UserID).Find(&balanceLogs).Error)
	require.Len(t, balanceLogs, 1)
	require.Equal(t, "owner-deduct-idempotent", balanceLogs[0].UserID)
	require.Equal(t, models.BalanceLogTypeDeduct, balanceLogs[0].Type)
	require.Equal(t, -4, balanceLogs[0].PointsChange)
	require.Equal(t, 10, balanceLogs[0].BeforePoints)
	require.Equal(t, 6, balanceLogs[0].AfterPoints)
	require.Equal(t, "client_deduct", balanceLogs[0].RelatedType)
	require.NotEmpty(t, balanceLogs[0].RelatedID)
}

func TestSessionServiceDeductPointsUsesCurrentDatabaseBalance(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	user := &models.LicenseUser{
		UserID:        "user-deduct-current-balance",
		AppID:         "app-deduct-current-balance",
		Username:      "deduct_current_balance",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Model(&models.LicenseUser{}).
		Where("user_id = ?", user.UserID).
		Update("balance_points", 2).Error)

	result, err := service.DeductPoints(user, 4)
	require.ErrorIs(t, err, ErrSessionInsufficientBalance)
	require.Nil(t, result)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 2, storedUser.BalancePoints)
}

func TestSessionServiceDeductPointsInsufficientBalance(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	user := &models.LicenseUser{
		UserID:        "user-deduct-insufficient",
		AppID:         "app-deduct-insufficient",
		Username:      "deduct_insufficient_user",
		Status:        models.UserStatusActive,
		BalancePoints: 3,
	}
	require.NoError(t, db.Create(user).Error)

	result, err := service.DeductPoints(user, 4)
	require.ErrorIs(t, err, ErrSessionInsufficientBalance)
	require.Nil(t, result)
}

func TestSessionServiceKickSessionDeletesSessionCache(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	cache := &recordingCache{}
	core.Cache = cache
	service := NewSessionService(db)
	session := &models.Session{
		SessionID:    "session-kick-cache",
		AppID:        "app-kick-cache",
		UserID:       "user-kick-cache",
		SessionToken: "token-kick-cache",
		Status:       models.SessionStatusOnline,
	}
	require.NoError(t, db.Create(session).Error)

	require.NoError(t, service.KickSession(session.SessionID))

	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-kick-cache")
}

func TestSessionServiceKickUserSessionsDeletesSessionCaches(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	cache := &recordingCache{}
	core.Cache = cache
	service := NewSessionService(db)
	sessions := []models.Session{
		{SessionID: "session-kick-user-a", AppID: "app-kick-user", UserID: "user-kick-user", SessionToken: "token-kick-user-a", Status: models.SessionStatusOnline},
		{SessionID: "session-kick-user-b", AppID: "app-kick-user", UserID: "user-kick-user", SessionToken: "token-kick-user-b", Status: models.SessionStatusOnline},
		{SessionID: "session-kick-user-other-app", AppID: "app-kick-user-other", UserID: "user-kick-user", SessionToken: "token-kick-user-other-app", Status: models.SessionStatusOnline},
	}
	require.NoError(t, db.Create(&sessions).Error)

	count, err := service.KickUserSessions("user-kick-user", "app-kick-user")
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-kick-user-a")
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-kick-user-b")
	var otherAppSession models.Session
	require.NoError(t, db.Where("session_id = ?", "session-kick-user-other-app").First(&otherAppSession).Error)
	require.Equal(t, models.SessionStatusOnline, otherAppSession.Status)
}

func TestSessionServiceCreateSessionDeletesCacheForConcurrentKickedSessions(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	cache := &recordingCache{}
	core.Cache = cache
	service := NewSessionService(db)
	app := &models.App{AppID: "app-create-kick-cache", AllowMultiInstance: false, AllowMultiDevice: true}
	user := &models.LicenseUser{UserID: "user-create-kick-cache", AppID: app.AppID, Username: "create_kick_cache"}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-create-kick-cache-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-create-kick-cache-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-create-kick-cache",
		LastHeartbeatAt: time.Now(),
	}).Error)
	ctx := gin.CreateTestContextOnly(httptest.NewRecorder(), gin.New())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/client/login", nil)

	_, err := service.CreateSession(user, app, ctx, "device-create-kick-cache", "Windows")
	require.NoError(t, err)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-create-kick-cache-old")
}

func TestSessionServiceCreateSessionIgnoresStaleOnlineRowsForMaxInstances(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{
		AppID:              "app-create-stale-max",
		AllowMultiDevice:   true,
		AllowMultiInstance: true,
		MaxInstances:       1,
		HeartbeatInterval:  60,
	}
	user := &models.LicenseUser{UserID: "user-create-stale-max", AppID: app.AppID, Username: "create_stale_max"}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)
	staleSession := models.Session{
		SessionID:       "session-create-stale-max-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-create-stale-max-old",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now().Add(-10 * time.Minute),
	}
	require.NoError(t, db.Create(&staleSession).Error)
	ctx := gin.CreateTestContextOnly(httptest.NewRecorder(), gin.New())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/client/login", nil)

	_, err := service.CreateSession(user, app, ctx, "device-create-stale-max-new", "Windows")
	require.NoError(t, err)

	var storedStale models.Session
	require.NoError(t, db.Where("session_id = ?", staleSession.SessionID).First(&storedStale).Error)
	require.Equal(t, models.SessionStatusOnline, storedStale.Status)
}

func TestSessionServiceCreateSessionFailsClosedWhenInstanceCountFails(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{
		AppID:              "app-create-count-error",
		AllowMultiDevice:   true,
		AllowMultiInstance: true,
		MaxInstances:       1,
		HeartbeatInterval:  60,
	}
	user := &models.LicenseUser{UserID: "user-create-count-error", AppID: app.AppID, Username: "create_count_error"}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)

	countErr := errors.New("session count failed")
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("test:session_count_error", func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "sessions" {
			_ = tx.AddError(countErr)
		}
	}))

	ctx := gin.CreateTestContextOnly(httptest.NewRecorder(), gin.New())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/client/login", nil)

	session, err := service.CreateSession(user, app, ctx, "device-create-count-error", "Windows")
	require.ErrorIs(t, err, countErr)
	require.Nil(t, session)
}

func TestSessionServiceListAdminSessionsFiltersAndPaginates(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	apps := []models.App{
		{AppID: "app-admin-list-a", UserID: "owner-admin-list", Name: "App A"},
		{AppID: "app-admin-list-b", UserID: "owner-admin-list", Name: "App B"},
		{AppID: "app-admin-list-other", UserID: "other-owner", Name: "Other App"},
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&apps).Error)

	users := []models.LicenseUser{
		{UserID: "user-admin-list-a", AppID: "app-admin-list-a", Username: "alpha_user"},
		{UserID: "user-admin-list-b", AppID: "app-admin-list-a", Username: "bravo_user"},
		{UserID: "user-admin-list-c", AppID: "app-admin-list-b", Username: "charlie_user"},
		{UserID: "user-admin-list-other", AppID: "app-admin-list-other", Username: "alpha_other"},
	}
	require.NoError(t, db.Create(&users).Error)

	sessions := []models.Session{
		{SessionID: "session-admin-list-a", AppID: "app-admin-list-a", UserID: "user-admin-list-a", SessionToken: "token-admin-list-a", Status: models.SessionStatusOnline, DeviceID: "alpha-device", IP: "10.0.0.1", LastHeartbeatAt: now.Add(-30 * time.Second)},
		{SessionID: "session-admin-list-b", AppID: "app-admin-list-a", UserID: "user-admin-list-b", SessionToken: "token-admin-list-b", Status: models.SessionStatusOnline, DeviceID: "bravo-device", IP: "10.0.0.2", LastHeartbeatAt: now.Add(-90 * time.Second)},
		{SessionID: "session-admin-list-c", AppID: "app-admin-list-b", UserID: "user-admin-list-c", SessionToken: "token-admin-list-c", Status: models.SessionStatusOnline, DeviceID: "charlie-device", IP: "10.0.0.3", LastHeartbeatAt: now.Add(-4 * time.Minute)},
		{SessionID: "session-admin-list-offline", AppID: "app-admin-list-b", UserID: "user-admin-list-c", SessionToken: "token-admin-list-offline", Status: models.SessionStatusOffline, DeviceID: "alpha-offline", IP: "10.0.0.4", LastHeartbeatAt: now.Add(-5 * time.Minute)},
		{SessionID: "session-admin-list-other", AppID: "app-admin-list-other", UserID: "user-admin-list-other", SessionToken: "token-admin-list-other", Status: models.SessionStatusOnline, DeviceID: "alpha-other", IP: "10.0.0.5", LastHeartbeatAt: now},
	}
	require.NoError(t, db.Create(&sessions).Error)

	result, err := service.ListAdminSessions("owner-admin-list", AdminSessionFilters{Status: "online"}, 1, 1, now)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "session-admin-list-a", result.Items[0].SessionID)
	require.Equal(t, "alpha_user", result.Items[0].Username)
	require.Equal(t, "内网地址", result.Items[0].Location)

	result, err = service.ListAdminSessions("owner-admin-list", AdminSessionFilters{Status: "online"}, 2, 1, now)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "session-admin-list-b", result.Items[0].SessionID)

	result, err = service.ListAdminSessions("owner-admin-list", AdminSessionFilters{Status: "offline"}, 1, 20, now)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "session-admin-list-c", result.Items[0].SessionID)
	require.Equal(t, models.SessionStatusOffline, result.Items[0].Status)

	result, err = service.ListAdminSessions("owner-admin-list", AdminSessionFilters{}, 1, 20, now)
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Total)
	require.Len(t, result.Items, 3)
	require.Equal(t, "session-admin-list-a", result.Items[0].SessionID)
	require.Equal(t, "session-admin-list-b", result.Items[1].SessionID)
	require.Equal(t, "session-admin-list-c", result.Items[2].SessionID)
	require.Equal(t, models.SessionStatusOffline, result.Items[2].Status)

	result, err = service.ListAdminSessions("owner-admin-list", AdminSessionFilters{Keyword: "alpha"}, 1, 20, now)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 2)
	require.Equal(t, "session-admin-list-a", result.Items[0].SessionID)
	require.Equal(t, "session-admin-list-offline", result.Items[1].SessionID)

	result, err = service.ListAdminSessions("owner-admin-list", AdminSessionFilters{AppID: "app-admin-list-a"}, 1, 20, now)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 2)
}

func TestSessionServiceGetAdminSessionStats(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	apps := []models.App{
		{AppID: "app-admin-stats-a", UserID: "owner-admin-stats", Name: "App A"},
		{AppID: "app-admin-stats-other", UserID: "other-owner", Name: "Other App"},
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&apps).Error)

	users := []models.LicenseUser{
		{UserID: "user-admin-stats-a", AppID: "app-admin-stats-a", Username: "stats_a"},
		{UserID: "user-admin-stats-b", AppID: "app-admin-stats-a", Username: "stats_b"},
		{UserID: "user-admin-stats-c", AppID: "app-admin-stats-a", Username: "stats_c"},
		{UserID: "user-admin-stats-other", AppID: "app-admin-stats-other", Username: "stats_other"},
	}
	require.NoError(t, db.Create(&users).Error)

	sessions := []models.Session{
		{SessionID: "session-admin-stats-online", AppID: "app-admin-stats-a", UserID: "user-admin-stats-a", SessionToken: "token-admin-stats-online", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-30 * time.Second)},
		{SessionID: "session-admin-stats-stale", AppID: "app-admin-stats-a", UserID: "user-admin-stats-b", SessionToken: "token-admin-stats-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)},
		{SessionID: "session-admin-stats-offline", AppID: "app-admin-stats-a", UserID: "user-admin-stats-c", SessionToken: "token-admin-stats-offline", Status: models.SessionStatusOffline, LastHeartbeatAt: now.Add(-5 * time.Minute)},
		{SessionID: "session-admin-stats-other", AppID: "app-admin-stats-other", UserID: "user-admin-stats-other", SessionToken: "token-admin-stats-other", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-admin-stats-other-stale", AppID: "app-admin-stats-other", UserID: "user-admin-stats-other-stale", SessionToken: "token-admin-stats-other-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)},
	}
	require.NoError(t, db.Create(&sessions).Error)

	stats, err := service.GetAdminSessionStats("owner-admin-stats", "", now)
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(1), stats.Online)
	require.Equal(t, int64(2), stats.Offline)
	require.Equal(t, stats.Online, stats.PeakToday)
}

func TestSessionServiceFindLicenseUserByNumericID(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	user := &models.LicenseUser{UserID: "1", AppID: "app-numeric-user", Username: "numeric_user"}
	require.NoError(t, db.Create(user).Error)

	found, err := service.FindLicenseUserByNumericID(1)
	require.NoError(t, err)
	require.Equal(t, user.UserID, found.UserID)
	require.Equal(t, user.AppID, found.AppID)
}

func TestSessionServiceCleanAdminOfflineSessions(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	apps := []models.App{
		{AppID: "app-admin-clean-a", UserID: "owner-admin-clean", Name: "App A"},
		{AppID: "app-admin-clean-other", UserID: "other-owner", Name: "Other App"},
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&apps).Error)

	sessions := []models.Session{
		{SessionID: "session-admin-clean-old", AppID: "app-admin-clean-a", UserID: "user-admin-clean", SessionToken: "token-admin-clean-old", Status: models.SessionStatusOffline, LastHeartbeatAt: now.AddDate(0, 0, -8)},
		{SessionID: "session-admin-clean-fresh", AppID: "app-admin-clean-a", UserID: "user-admin-clean", SessionToken: "token-admin-clean-fresh", Status: models.SessionStatusOffline, LastHeartbeatAt: now.AddDate(0, 0, -6)},
		{SessionID: "session-admin-clean-online", AppID: "app-admin-clean-a", UserID: "user-admin-clean", SessionToken: "token-admin-clean-online", Status: models.SessionStatusOnline, LastHeartbeatAt: now.AddDate(0, 0, -8)},
		{SessionID: "session-admin-clean-other", AppID: "app-admin-clean-other", UserID: "user-admin-clean", SessionToken: "token-admin-clean-other", Status: models.SessionStatusOffline, LastHeartbeatAt: now.AddDate(0, 0, -8)},
	}
	require.NoError(t, db.Create(&sessions).Error)

	result, err := service.CleanAdminOfflineSessions("owner-admin-clean", "", now)
	require.NoError(t, err)
	require.True(t, result.HasApps)
	require.Equal(t, int64(1), result.Deleted)

	var remaining []models.Session
	require.NoError(t, db.Order("session_id").Find(&remaining).Error)
	require.Len(t, remaining, 3)
	require.Equal(t, "session-admin-clean-fresh", remaining[0].SessionID)
	require.Equal(t, "session-admin-clean-online", remaining[1].SessionID)
	require.Equal(t, "session-admin-clean-other", remaining[2].SessionID)

	emptyResult, err := service.CleanAdminOfflineSessions("owner-admin-clean-empty", "", now)
	require.NoError(t, err)
	require.False(t, emptyResult.HasApps)
	require.Equal(t, int64(0), emptyResult.Deleted)
}

func TestSessionServiceUnbindDeviceClearsDeviceAndOfflineSessions(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "app-unbind-free",
		BillingMode:     "time",
		MaxUnbindsDaily: 3,
	}
	user := &models.LicenseUser{
		UserID:           "user-unbind-free",
		AppID:            app.AppID,
		Username:         "unbind_user",
		Status:           models.UserStatusActive,
		DeviceID:         "device-old",
		UnbindCountToday: 0,
		BalanceTime:      10,
	}
	session := &models.Session{
		SessionID:       "session-unbind-free",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-unbind-free",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	err := service.UnbindDevice(app, user, now)
	require.NoError(t, err)
	require.Empty(t, user.DeviceID)
	require.Equal(t, 1, user.UnbindCountToday)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Empty(t, storedUser.DeviceID)
	require.Equal(t, 1, storedUser.UnbindCountToday)
	require.NotNil(t, storedUser.LastUnbindAt)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)
}

func TestSessionServiceUnbindDeviceDeductsPointCost(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "app-unbind-points",
		BillingMode:     "points",
		MaxUnbindsDaily: 3,
		UnbindCost:      4,
	}
	user := &models.LicenseUser{
		UserID:           "user-unbind-points",
		AppID:            app.AppID,
		Username:         "unbind_points_user",
		Status:           models.UserStatusActive,
		DeviceID:         "device-old",
		UnbindCountToday: 0,
		BalancePoints:    10,
	}
	require.NoError(t, db.Create(user).Error)

	err := service.UnbindDevice(app, user, now)
	require.NoError(t, err)
	require.Equal(t, 6, user.BalancePoints)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 6, storedUser.BalancePoints)
}

func TestSessionServiceUnbindDeviceQuotaExhausted(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "app-unbind-limited",
		BillingMode:     "time",
		MaxUnbindsDaily: 1,
	}
	lastUnbindAt := now.Add(-time.Hour)
	user := &models.LicenseUser{
		UserID:           "user-unbind-limited",
		AppID:            app.AppID,
		Username:         "unbind_limited_user",
		Status:           models.UserStatusActive,
		DeviceID:         "device-old",
		UnbindCountToday: 1,
		LastUnbindAt:     &lastUnbindAt,
		BalanceTime:      10,
	}
	require.NoError(t, db.Create(user).Error)

	err := service.UnbindDevice(app, user, now)
	require.ErrorIs(t, err, ErrSessionUnbindQuotaExhausted)
}

func TestSessionServiceUnbindDeviceInsufficientBalance(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "app-unbind-insufficient",
		BillingMode:     "points",
		MaxUnbindsDaily: 3,
		UnbindCost:      5,
	}
	user := &models.LicenseUser{
		UserID:           "user-unbind-insufficient",
		AppID:            app.AppID,
		Username:         "unbind_insufficient_user",
		Status:           models.UserStatusActive,
		DeviceID:         "device-old",
		UnbindCountToday: 0,
		BalancePoints:    3,
	}
	require.NoError(t, db.Create(user).Error)

	err := service.UnbindDevice(app, user, now)
	require.ErrorIs(t, err, ErrSessionInsufficientBalance)
}

func TestSessionServiceUnbindDeviceRejectsConcurrentBalanceChange(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "app-unbind-stale-balance",
		BillingMode:     "points",
		MaxUnbindsDaily: 3,
		UnbindCost:      5,
	}
	user := &models.LicenseUser{
		UserID:           "user-unbind-stale-balance",
		AppID:            app.AppID,
		Username:         "unbind_stale_balance_user",
		Status:           models.UserStatusActive,
		DeviceID:         "device-old",
		UnbindCountToday: 0,
		BalancePoints:    10,
	}
	require.NoError(t, db.Create(user).Error)

	injected := false
	callbackName := "test:unbind_concurrent_balance_change"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if injected || tx.Statement.Schema == nil || tx.Statement.Schema.Name != "LicenseUser" {
			return
		}
		if _, ok := tx.Statement.Dest.(map[string]interface{}); !ok {
			return
		}
		injected = true
		require.NoError(t, tx.Session(&gorm.Session{SkipHooks: true}).
			Model(&models.LicenseUser{}).
			Where("user_id = ?", user.UserID).
			UpdateColumn("balance_points", 3).Error)
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Update().Remove(callbackName))
	})

	err := service.UnbindDevice(app, user, now)
	require.ErrorIs(t, err, ErrSessionInsufficientBalance)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "device-old", storedUser.DeviceID)
	require.Equal(t, 10, storedUser.BalancePoints)
	require.Equal(t, 0, storedUser.UnbindCountToday)
}

func TestSessionServiceUnbindDeviceUsesCurrentQuotaCount(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "app-unbind-stale-quota",
		BillingMode:     "time",
		MaxUnbindsDaily: 3,
	}
	lastUnbindAt := now.Add(-time.Hour)
	user := &models.LicenseUser{
		UserID:           "user-unbind-stale-quota",
		AppID:            app.AppID,
		Username:         "unbind_stale_quota_user",
		Status:           models.UserStatusActive,
		DeviceID:         "device-old",
		UnbindCountToday: 0,
		LastUnbindAt:     &lastUnbindAt,
		BalanceTime:      10,
	}
	require.NoError(t, db.Create(user).Error)

	injected := false
	callbackName := "test:unbind_concurrent_quota_change"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if injected || tx.Statement.Schema == nil || tx.Statement.Schema.Name != "LicenseUser" {
			return
		}
		if _, ok := tx.Statement.Dest.(map[string]interface{}); !ok {
			return
		}
		injected = true
		require.NoError(t, tx.Session(&gorm.Session{SkipHooks: true}).
			Model(&models.LicenseUser{}).
			Where("user_id = ?", user.UserID).
			UpdateColumn("unbind_count_today", 2).Error)
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Update().Remove(callbackName))
	})

	err := service.UnbindDevice(app, user, now)
	require.NoError(t, err)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Empty(t, storedUser.DeviceID)
	require.Equal(t, 3, storedUser.UnbindCountToday)
	require.Equal(t, 3, user.UnbindCountToday)
}

func TestSessionServiceDoesNotKeepDeadValidateSessionHelper(t *testing.T) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, "session_service.go", nil, 0)
	require.NoError(t, err)

	found := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == "ValidateSession" {
			found = true
			break
		}
	}
	require.False(t, found, "dead ValidateSession helper should be removed")
}
