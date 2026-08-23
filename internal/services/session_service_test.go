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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type recordingCache struct {
	mu      sync.RWMutex
	deleted []string
	set     map[string]string
}

func deferredHeartbeatPersistenceQueued(sessionID string) bool {
	buffer := &globalHeartbeatWriteBack
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	_, ok := buffer.pending[sessionID]
	return ok
}

func heartbeatWriteBackIdle() bool {
	buffer := &globalHeartbeatWriteBack
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return !buffer.running && len(buffer.pending) == 0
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
	t.Cleanup(func() {
		require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)
	})
	return db
}

func TestSessionServiceBuildSessionAuthContextSuccess(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := models.App{AppID: "app-session-auth-ok", Name: "Session Auth", HeartbeatInterval: 60}
	user := models.LicenseUser{
		UserID:   "user-session-auth-ok",
		AppID:    app.AppID,
		Username: "session_auth_ok",
		Status:   models.UserStatusActive,
	}
	session := models.Session{
		SessionID:       "session-auth-ok",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-session-auth-ok",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	result, err := service.BuildSessionAuthContext(session.SessionToken)
	require.NoError(t, err)
	require.Empty(t, result.Failure)
	require.Equal(t, app.AppID, result.App.AppID)
	require.Equal(t, session.SessionID, result.Session.SessionID)
	require.Equal(t, user.UserID, result.User.UserID)
}

func TestSessionServiceBuildSessionAuthContextReusesProvidedApp(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := models.App{AppID: "app-session-auth-reuse", Name: "Session Reuse", HeartbeatInterval: 60}
	user := models.LicenseUser{UserID: "user-session-auth-reuse", AppID: app.AppID, Username: "session_auth_reuse", Status: models.UserStatusActive}
	session := models.Session{
		SessionID:       "session-auth-reuse",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-session-auth-reuse",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	appQueryErr := errors.New("unexpected app lookup")
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("test:app_query_error", func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "apps" {
			_ = tx.AddError(appQueryErr)
		}
	}))

	result, err := service.BuildSessionAuthContext(session.SessionToken, &app)
	require.NoError(t, err)
	require.Empty(t, result.Failure)
	require.Equal(t, app.AppID, result.App.AppID)
	require.Equal(t, user.UserID, result.User.UserID)
}

func TestSessionServiceBuildSessionAuthContextCachesRuntimeUser(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	cache := &recordingCache{}
	core.Cache = cache

	app := models.App{AppID: "app-session-auth-user-cache", Name: "Session User Cache", HeartbeatInterval: 60}
	user := models.LicenseUser{
		UserID:        "user-session-auth-user-cache",
		AppID:         app.AppID,
		Username:      "session_auth_user_cache",
		Status:        models.UserStatusActive,
		BalanceTime:   300,
		BalancePoints: 20,
	}
	session := models.Session{
		SessionID:       "session-auth-user-cache",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-session-auth-user-cache",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	first, err := service.BuildSessionAuthContext(session.SessionToken, &app)
	require.NoError(t, err)
	require.Empty(t, first.Failure)
	require.Equal(t, user.UserID, first.User.UserID)

	userQueryErr := errors.New("unexpected license user lookup")
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("test:user_query_error", func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "license_users" {
			_ = tx.AddError(userQueryErr)
		}
	}))

	second, err := service.BuildSessionAuthContext(session.SessionToken, &app)
	require.NoError(t, err)
	require.Empty(t, second.Failure)
	require.Equal(t, user.UserID, second.User.UserID)
	require.Equal(t, user.BalancePoints, second.User.BalancePoints)
}

func TestSessionServiceBuildSessionAuthContextMarksTimeoutOffline(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	cache := &recordingCache{set: map[string]string{heartbeatFreshCachePrefix + "token-session-auth-timeout": `"not-a-time"`}}
	core.Cache = cache
	service := NewSessionService(db)
	app := models.App{AppID: "app-session-auth-timeout", Name: "Session Auth Timeout", HeartbeatInterval: 1}
	user := models.LicenseUser{
		UserID:   "user-session-auth-timeout",
		AppID:    app.AppID,
		Username: "session_auth_timeout",
		Status:   models.UserStatusActive,
	}
	session := models.Session{
		SessionID:       "session-auth-timeout",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-session-auth-timeout",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now().Add(-5 * time.Second),
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)
	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()
	require.True(t, deferHeartbeatPersistence(db, &session, time.Now().UTC()))
	t.Cleanup(func() { discardDeferredHeartbeatPersistence(session.SessionToken) })

	result, err := service.BuildSessionAuthContext(session.SessionToken)
	require.NoError(t, err)
	require.Equal(t, SessionAuthFailureTimeout, result.Failure)
	require.Equal(t, models.SessionStatusOffline, result.Session.Status)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)
	require.Contains(t, cache.deleted, heartbeatFreshCachePrefix+session.SessionToken)
	require.False(t, deferredHeartbeatPersistenceQueued(session.SessionID))
}

func TestSessionServiceBuildSessionAuthContextMissingUser(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := models.App{AppID: "app-session-auth-missing-user", Name: "Session Auth Missing User", HeartbeatInterval: 60}
	session := models.Session{
		SessionID:       "session-auth-missing-user",
		AppID:           app.AppID,
		UserID:          "missing-user",
		SessionToken:    "token-session-auth-missing-user",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&session).Error)

	result, err := service.BuildSessionAuthContext(session.SessionToken)
	require.NoError(t, err)
	require.Equal(t, SessionAuthFailureMissingUser, result.Failure)
	require.Equal(t, app.AppID, result.App.AppID)
	require.Equal(t, session.SessionID, result.Session.SessionID)
	require.Nil(t, result.User)
}

func TestSessionServiceBuildSessionAuthContextBannedUser(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := models.App{AppID: "app-session-auth-banned", Name: "Session Auth Banned", HeartbeatInterval: 60}
	user := models.LicenseUser{
		UserID:   "user-session-auth-banned",
		AppID:    app.AppID,
		Username: "session_auth_banned",
		Status:   models.UserStatusBanned,
	}
	session := models.Session{
		SessionID:       "session-auth-banned",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-session-auth-banned",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	result, err := service.BuildSessionAuthContext(session.SessionToken)
	require.NoError(t, err)
	require.Equal(t, SessionAuthFailureBannedUser, result.Failure)
	require.Equal(t, user.UserID, result.User.UserID)
}

func TestSessionServiceBuildSessionAuthContextRejectsInactiveUserStatuses(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    string
		allow     bool
		wantError SessionAuthFailure
	}{
		{name: "frozen", status: models.UserStatusFrozen, wantError: SessionAuthFailureFrozenUser},
		{name: "hidden", status: models.UserStatusHidden, wantError: SessionAuthFailureHiddenUser},
		{name: "expired blocked", status: models.UserStatusExpired, wantError: SessionAuthFailureExpiredUser},
		{name: "expired allowed", status: models.UserStatusExpired, allow: true, wantError: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := setupSessionServiceTestDB(t)
			service := NewSessionService(db)
			app := models.App{AppID: "app-session-auth-" + tc.name, Name: "Session Auth " + tc.name, HeartbeatInterval: 60, AllowExpiredLogin: tc.allow}
			user := models.LicenseUser{
				UserID:   "user-session-auth-" + tc.name,
				AppID:    app.AppID,
				Username: "session_auth_" + tc.name,
				Status:   tc.status,
			}
			session := models.Session{
				SessionID:       "session-auth-" + tc.name,
				AppID:           app.AppID,
				UserID:          user.UserID,
				SessionToken:    "token-session-auth-" + tc.name,
				Status:          models.SessionStatusOnline,
				LastHeartbeatAt: time.Now(),
			}
			require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
			require.NoError(t, db.Create(&user).Error)
			require.NoError(t, db.Create(&session).Error)

			result, err := service.BuildSessionAuthContext(session.SessionToken)
			require.NoError(t, err)
			require.Equal(t, tc.wantError, result.Failure)
			require.Equal(t, user.UserID, result.User.UserID)
		})
	}
}

func TestSessionServiceBuildSessionAuthContextLoadsOnlyRuntimeUserFields(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := models.App{AppID: "app-session-auth-slim-user", Name: "Session Auth Slim User", HeartbeatInterval: 60}
	user := models.LicenseUser{
		UserID:        "user-session-auth-slim-user",
		AppID:         app.AppID,
		Username:      "session_auth_slim_user",
		PasswordHash:  "sensitive-password-hash",
		Email:         "sensitive@example.test",
		Phone:         "13800138000",
		Status:        models.UserStatusActive,
		BalanceTime:   123,
		BalancePoints: 456,
	}
	session := models.Session{
		SessionID:       "session-auth-slim-user",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-session-auth-slim-user",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	result, err := service.BuildSessionAuthContext(session.SessionToken)
	require.NoError(t, err)
	require.Empty(t, result.Failure)
	require.Equal(t, user.UserID, result.User.UserID)
	require.Equal(t, user.AppID, result.User.AppID)
	require.Equal(t, user.Status, result.User.Status)
	require.Equal(t, user.BalanceTime, result.User.BalanceTime)
	require.Equal(t, user.BalancePoints, result.User.BalancePoints)
	require.Empty(t, result.User.PasswordHash)
	require.Empty(t, result.User.Email)
	require.Empty(t, result.User.Phone)
}

func TestSessionServiceProcessHeartbeatDoesNotDeductTimeAndRefreshesSession(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat", BillingMode: "time", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:      "user-heartbeat",
		AppID:       app.AppID,
		Username:    "heartbeat_user",
		Status:      models.UserStatusActive,
		BalanceTime: 10,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-3 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, int64(1778061600), result.ServerTime)
	require.Equal(t, string(models.SessionStatusOnline), result.SessionStatus)
	require.Equal(t, 10, user.BalanceTime)
	require.Equal(t, models.UserStatusActive, user.Status)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 10, storedUser.BalanceTime)
	require.Equal(t, models.UserStatusActive, storedUser.Status)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, "127.0.0.1", storedSession.IP)
	require.True(t, storedSession.LastHeartbeatAt.Equal(now))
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

func TestSessionServiceProcessHeartbeatRefreshesSessionCache(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	cache := &recordingCache{}
	core.Cache = cache

	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat-cache", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:        "user-heartbeat-cache",
		AppID:         app.AppID,
		Username:      "heartbeat_cache_user",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-cache",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-cache",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-1 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	_, err := service.ProcessHeartbeat(app, session, user, "10.0.0.8", now)
	require.NoError(t, err)

	cachedJSON, ok := cache.set[core.SessionCachePrefix+session.SessionToken]
	require.True(t, ok, "heartbeat should refresh the cached session token entry")

	var cachedSession models.Session
	require.NoError(t, json.Unmarshal([]byte(cachedJSON), &cachedSession))
	require.Equal(t, "10.0.0.8", cachedSession.IP)
	require.True(t, cachedSession.LastHeartbeatAt.Equal(now))
}

func TestSessionServiceProcessHeartbeatThrottlesDatabaseRefreshWhenCacheAvailable(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	cache := &recordingCache{}
	core.Cache = cache

	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	previousHeartbeat := now.Add(-30 * time.Second)
	app := &models.App{AppID: "app-heartbeat-throttle", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:        "user-heartbeat-throttle",
		AppID:         app.AppID,
		Username:      "heartbeat_throttle_user",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-throttle",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-throttle",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: previousHeartbeat,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)
	persistedAt, err := json.Marshal(previousHeartbeat.UTC().Format(time.RFC3339Nano))
	require.NoError(t, err)
	require.NoError(t, cache.Set(heartbeatPersistKey(session), string(persistedAt), heartbeatPersistCacheTTL))

	_, err = service.ProcessHeartbeat(app, session, user, "10.0.0.9", now)
	require.NoError(t, err)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.True(t, storedSession.LastHeartbeatAt.Equal(previousHeartbeat), "recent heartbeat should not force a database write")
	require.Empty(t, storedSession.IP)

	cachedJSON, ok := cache.set[core.SessionCachePrefix+session.SessionToken]
	require.True(t, ok, "heartbeat should still refresh cache even when database write is throttled")
	var cachedSession models.Session
	require.NoError(t, json.Unmarshal([]byte(cachedJSON), &cachedSession))
	require.True(t, cachedSession.LastHeartbeatAt.Equal(now))
	require.Equal(t, "10.0.0.9", cachedSession.IP)
}

func TestSessionServiceProcessHeartbeatPersistsBeforeSessionCacheMayExpire(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	core.Cache = &recordingCache{}

	initialHeartbeat := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat-freshness", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:        "user-heartbeat-freshness",
		AppID:         app.AppID,
		Username:      "heartbeat_freshness_user",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-freshness",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-freshness",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: initialHeartbeat,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	firstHeartbeat := initialHeartbeat.Add(time.Minute)
	_, err := service.ProcessHeartbeat(app, session, user, "10.0.0.20", firstHeartbeat)
	require.NoError(t, err)

	secondHeartbeat := firstHeartbeat.Add(time.Minute)
	_, err = service.ProcessHeartbeat(app, session, user, "10.0.0.21", secondHeartbeat)
	require.NoError(t, err)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.True(t, storedSession.LastHeartbeatAt.Equal(secondHeartbeat), "database fallback must remain fresh before a session cache entry can expire")
}

func TestSessionServiceProcessHeartbeatPersistsAfterThrottleWindowDespiteCacheRefresh(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	core.Cache = &recordingCache{}

	initialHeartbeat := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat-periodic", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:        "user-heartbeat-periodic",
		AppID:         app.AppID,
		Username:      "heartbeat_periodic_user",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-periodic",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-periodic",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: initialHeartbeat,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	_, err := service.ProcessHeartbeat(app, session, user, "10.0.0.10", initialHeartbeat.Add(time.Minute))
	require.NoError(t, err)
	_, err = service.ProcessHeartbeat(app, session, user, "10.0.0.11", initialHeartbeat.Add(2*time.Minute))
	require.NoError(t, err)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.True(t, storedSession.LastHeartbeatAt.Equal(initialHeartbeat.Add(2*time.Minute)))
	require.Equal(t, "10.0.0.11", storedSession.IP)

	_, err = service.ProcessHeartbeat(app, session, user, "10.0.0.12", initialHeartbeat.Add(3*time.Minute))
	require.NoError(t, err)
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.True(t, storedSession.LastHeartbeatAt.Equal(initialHeartbeat.Add(3*time.Minute)))
	require.Equal(t, "10.0.0.12", storedSession.IP)
}

func TestSessionServiceProcessHeartbeatSkipsBusySQLitePersistenceButRefreshesCache(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	cache := &recordingCache{}
	core.Cache = cache

	initialHeartbeat := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat-admission", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{UserID: "user-heartbeat-admission", AppID: app.AppID, Username: "heartbeat_admission_user", Status: models.UserStatusActive, BalancePoints: 10}
	session := &models.Session{SessionID: "session-heartbeat-admission", AppID: app.AppID, UserID: user.UserID, SessionToken: "token-heartbeat-admission", Status: models.SessionStatusOnline, LastHeartbeatAt: initialHeartbeat}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	_, err := service.ProcessHeartbeat(app, session, user, "10.0.0.13", initialHeartbeat.Add(2*time.Minute))
	require.NoError(t, err)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.True(t, storedSession.LastHeartbeatAt.Equal(initialHeartbeat))
	require.Contains(t, cache.set, core.SessionCachePrefix+session.SessionToken)
}

func TestSessionAuthKeepsAcceptedHeartbeatFreshWhenSQLitePersistenceIsDeferred(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	core.Cache = &recordingCache{}
	service := NewSessionService(db)

	now := time.Now().UTC()
	app := &models.App{AppID: "app-heartbeat-freshness", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{UserID: "user-heartbeat-freshness", AppID: app.AppID, Username: "heartbeat_freshness_user", Status: models.UserStatusActive, BalancePoints: 10}
	session := &models.Session{SessionID: "session-heartbeat-freshness", AppID: app.AppID, UserID: user.UserID, SessionToken: "token-heartbeat-freshness", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	_, err := service.ProcessHeartbeat(app, session, user, "10.0.0.14", now)
	require.NoError(t, err)
	core.DeleteSessionCache(session.SessionToken)

	context, err := NewSessionService(db).BuildSessionAuthContext(session.SessionToken, app)
	require.NoError(t, err)
	require.Empty(t, context.Failure)
}

func TestProcessHeartbeatFlushesDeferredPersistenceAfterWriteAdmissionReleases(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)
	core.Cache = &recordingCache{}
	service := NewSessionService(db)

	now := time.Now().UTC()
	app := &models.App{AppID: "app-heartbeat-flush", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{UserID: "user-heartbeat-flush", AppID: app.AppID, Username: "heartbeat_flush_user", Status: models.UserStatusActive, BalancePoints: 10}
	session := &models.Session{SessionID: "session-heartbeat-flush", AppID: app.AppID, UserID: user.UserID, SessionToken: "token-heartbeat-flush", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	_, err := service.ProcessHeartbeat(app, session, user, "10.0.0.15", now)
	require.NoError(t, err)
	release()

	require.Eventually(t, func() bool {
		var stored models.Session
		if err := db.Where("session_id = ?", session.SessionID).First(&stored).Error; err != nil {
			return false
		}
		return stored.LastHeartbeatAt.Equal(now)
	}, time.Second, 10*time.Millisecond)
	require.Eventually(t, func() bool {
		persistedAt, persistErr := heartbeatPersistedAt(session)
		return persistErr == nil && persistedAt.Equal(now)
	}, time.Second, 10*time.Millisecond)
}

func TestDrainDeferredHeartbeatPersistenceFlushesPendingWrite(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)

	now := time.Now().UTC()
	session := &models.Session{
		SessionID:       "session-heartbeat-drain",
		SessionToken:    "token-heartbeat-drain",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-time.Minute),
	}
	require.NoError(t, db.Create(session).Error)

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	require.True(t, deferHeartbeatPersistence(db, session, now))

	drained := make(chan error, 1)
	go func() {
		drained <- DrainDeferredHeartbeatPersistence(context.Background())
	}()

	release()
	require.NoError(t, <-drained)

	var stored models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&stored).Error)
	require.True(t, stored.LastHeartbeatAt.Equal(now))
	require.True(t, heartbeatWriteBackIdle())
}

func TestDrainDeferredHeartbeatPersistenceHonorsDeadline(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)

	session := &models.Session{
		SessionID:    "session-heartbeat-drain-deadline",
		SessionToken: "token-heartbeat-drain-deadline",
		Status:       models.SessionStatusOnline,
	}
	require.NoError(t, db.Create(session).Error)

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	require.True(t, deferHeartbeatPersistence(db, session, time.Now().UTC()))

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, DrainDeferredHeartbeatPersistence(ctx), context.DeadlineExceeded)

	release()
	require.Eventually(t, heartbeatWriteBackIdle, time.Second, 10*time.Millisecond)
	buffer := &globalHeartbeatWriteBack
	buffer.mu.Lock()
	buffer.stopping = false
	buffer.mu.Unlock()
}

func TestDrainDeferredHeartbeatPersistenceReturnsPromptlyAfterDeadlineEvenIfRunDoneBlocks(t *testing.T) {
	buffer := &globalHeartbeatWriteBack
	buffer.mu.Lock()
	buffer.pending = make(map[string]pendingHeartbeatWrite)
	buffer.running = true
	buffer.stopping = false
	buffer.runDone = make(chan struct{})
	buffer.runCtx = context.Background()
	buffer.cancel = func() {}
	buffer.mu.Unlock()
	t.Cleanup(func() {
		buffer.mu.Lock()
		buffer.pending = make(map[string]pendingHeartbeatWrite)
		buffer.running = false
		buffer.stopping = false
		buffer.runDone = nil
		buffer.runCtx = nil
		buffer.cancel = nil
		buffer.mu.Unlock()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	require.ErrorIs(t, DrainDeferredHeartbeatPersistence(ctx), context.DeadlineExceeded)
	require.Less(t, time.Since(start), 200*time.Millisecond)
	buffer.mu.Lock()
	require.True(t, buffer.stopping)
	buffer.mu.Unlock()
}

func TestHeartbeatWriteBackDropsPersistentFailuresAfterBoundedAttempts(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)
	var attempts atomic.Int32
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(t.Name(), func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "sessions" {
			attempts.Add(1)
			_ = tx.AddError(errors.New("persistent heartbeat write failure"))
		}
	}))

	session := &models.Session{SessionID: "session-heartbeat-write-back-drop", SessionToken: "token-heartbeat-write-back-drop"}
	before := kit.GetHeartbeatDiagnosticsSnapshot()
	require.True(t, deferHeartbeatPersistence(db, session, time.Now().UTC()))
	t.Cleanup(func() { discardDeferredHeartbeatPersistence(session.SessionToken) })

	require.Eventually(t, func() bool {
		return !deferredHeartbeatPersistenceQueued(session.SessionID)
	}, time.Second, 10*time.Millisecond)
	require.LessOrEqual(t, attempts.Load(), int32(5))
	after := kit.GetHeartbeatDiagnosticsSnapshot()
	require.EqualValues(t, 1, after.ByReason[kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushDropped]-before.ByReason[kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushDropped])
}

func TestHeartbeatWriteBackDoesNotMarkCancelledSessionAsPersisted(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)
	cache := &recordingCache{}
	core.Cache = cache

	session := &models.Session{
		SessionID:    "session-heartbeat-cancelled-write",
		SessionToken: "token-heartbeat-cancelled-write",
		Status:       models.SessionStatusOffline,
	}
	before := kit.GetHeartbeatDiagnosticsSnapshot()
	require.True(t, deferHeartbeatPersistence(db, session, time.Now().UTC()))
	require.Eventually(t, heartbeatWriteBackIdle, time.Second, 10*time.Millisecond)

	_, persistedErr := heartbeatPersistedAt(session)
	require.Error(t, persistedErr)
	after := kit.GetHeartbeatDiagnosticsSnapshot()
	require.Zero(t, after.ByReason[kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushOK]-before.ByReason[kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushOK])
}

func TestHeartbeatWriteBackDoesNotOverwriteNewerPersistedHeartbeat(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	core.Cache = &recordingCache{}

	earlier := time.Date(2026, 7, 17, 10, 0, 0, 0, time.UTC)
	later := earlier.Add(time.Minute)
	session := &models.Session{
		SessionID:       "session-heartbeat-write-back-stale",
		SessionToken:    "token-heartbeat-write-back-stale",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: earlier.Add(-time.Minute),
	}
	require.NoError(t, db.Create(session).Error)

	writeBack := &heartbeatWriteBack{
		pending: map[string]pendingHeartbeatWrite{
			session.SessionID: {
				db:        db,
				sessionID: session.SessionID,
				token:     session.SessionToken,
				ip:        "10.0.0.21",
				at:        earlier,
			},
		},
		running: true,
		runDone: make(chan struct{}),
		runCtx:  context.Background(),
	}

	newerSession := *session
	newerSession.IP = "10.0.0.22"
	require.NoError(t, NewSessionService(db).persistHeartbeatOrDefer(&models.App{}, &models.LicenseUser{}, &newerSession, later))

	writeBack.run()

	var stored models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&stored).Error)
	require.True(t, stored.LastHeartbeatAt.Equal(later))
	require.Equal(t, newerSession.IP, stored.IP)
	persistedAt, err := heartbeatPersistedAt(session)
	require.NoError(t, err)
	require.True(t, persistedAt.Equal(later))
}

func TestProcessHeartbeatQueuesDirectPersistenceFailure(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)
	service := NewSessionService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "app-heartbeat-direct-failure", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{UserID: "user-heartbeat-direct-failure", AppID: app.AppID, Username: "heartbeat_direct_failure", Status: models.UserStatusActive, BalancePoints: 10}
	session := &models.Session{SessionID: "session-heartbeat-direct-failure", AppID: app.AppID, UserID: user.UserID, SessionToken: "token-heartbeat-direct-failure", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	var updates atomic.Int32
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(t.Name(), func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "sessions" && updates.Add(1) == 1 {
			_ = tx.AddError(errors.New("direct heartbeat write failed"))
		}
	}))

	_, err := service.ProcessHeartbeat(app, session, user, "10.0.0.20", now)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		var stored models.Session
		if db.Where("session_id = ?", session.SessionID).First(&stored).Error != nil {
			return false
		}
		return stored.LastHeartbeatAt.Equal(now)
	}, time.Second, 10*time.Millisecond)
	require.GreaterOrEqual(t, updates.Load(), int32(2))
	require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)
}

func TestProcessHeartbeatRejectsFullDeferredPersistenceQueueWithoutRefreshingCache(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	t.Cleanup(func() { config.ConfigData = oldConfig })
	cache := &recordingCache{}
	core.Cache = cache
	service := NewSessionService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "app-heartbeat-queue-full", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{UserID: "user-heartbeat-queue-full", AppID: app.AppID, Username: "heartbeat_queue_full", Status: models.UserStatusActive, BalancePoints: 10}
	session := &models.Session{SessionID: "session-heartbeat-queue-full", AppID: app.AppID, UserID: user.UserID, SessionToken: "token-heartbeat-queue-full", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	buffer := &globalHeartbeatWriteBack
	buffer.mu.Lock()
	for index := 0; index < heartbeatWriteBackCapacity; index++ {
		buffer.pending[fmt.Sprintf("pending-heartbeat-%d", index)] = pendingHeartbeatWrite{}
	}
	buffer.mu.Unlock()
	t.Cleanup(func() {
		buffer.mu.Lock()
		buffer.pending = make(map[string]pendingHeartbeatWrite)
		buffer.mu.Unlock()
	})

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	_, err := service.ProcessHeartbeat(app, session, user, "10.0.0.21", now)
	require.ErrorIs(t, err, ErrHeartbeatPersistenceBackpressure)
	require.Empty(t, cache.set)
}

func TestLogoutDiscardsDeferredHeartbeatPersistence(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	core.Cache = &recordingCache{}
	service := NewSessionService(db)

	now := time.Now().UTC()
	app := &models.App{AppID: "app-heartbeat-logout", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{UserID: "user-heartbeat-logout", AppID: app.AppID, Username: "heartbeat_logout_user", Status: models.UserStatusActive, BalancePoints: 10}
	session := &models.Session{SessionID: "session-heartbeat-logout", AppID: app.AppID, UserID: user.UserID, SessionToken: "token-heartbeat-logout", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	var releaseOnce sync.Once
	releaseAdmission := func() { releaseOnce.Do(release) }
	defer releaseAdmission()
	_, err := service.ProcessHeartbeat(app, session, user, "10.0.0.16", now)
	require.NoError(t, err)
	require.NoError(t, service.LogoutSession(session))
	releaseAdmission()

	require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)
	var stored models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&stored).Error)
	require.Equal(t, models.SessionStatusOffline, stored.Status)
	require.True(t, stored.LastHeartbeatAt.Before(now))
}

func TestSessionServiceProcessHeartbeatPersistsAcrossRequestScopedServices(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	core.Cache = &recordingCache{}

	initialHeartbeat := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat-request-scope", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:        "user-heartbeat-request-scope",
		AppID:         app.AppID,
		Username:      "heartbeat_request_scope_user",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-request-scope",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-request-scope",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: initialHeartbeat,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	for _, heartbeatAt := range []time.Time{
		initialHeartbeat.Add(30 * time.Second),
		initialHeartbeat.Add(time.Minute),
		initialHeartbeat.Add(90 * time.Second),
	} {
		_, err := NewSessionService(db).ProcessHeartbeat(app, session, user, "10.0.1.1", heartbeatAt)
		require.NoError(t, err)
	}

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.True(t, storedSession.LastHeartbeatAt.Equal(initialHeartbeat.Add(90*time.Second)),
		"heartbeat persistence must survive request-scoped SessionService instances")

	_, err := NewSessionService(db).ProcessHeartbeat(app, session, user, "10.0.1.2", initialHeartbeat.Add(150*time.Second))
	require.NoError(t, err)
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.True(t, storedSession.LastHeartbeatAt.Equal(initialHeartbeat.Add(150*time.Second)))
}

func TestHeartbeatPersistIntervalPreservesProductionWriteBudget(t *testing.T) {
	require.Equal(t, time.Minute, heartbeatPersistInterval(&models.App{HeartbeatInterval: 60}))
	require.Equal(t, 10*time.Second, heartbeatPersistInterval(&models.App{HeartbeatInterval: 10}))
	require.Equal(t, 5*time.Minute, heartbeatPersistInterval(&models.App{HeartbeatInterval: 300}))
}

func TestSessionServiceProcessHeartbeatReturnsAdaptiveNextHeartbeat(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	monitor := core.GetLoadMonitor()
	monitor.SetOnlineSessions(5000)
	monitor.Calculate()
	t.Cleanup(func() {
		monitor.SetOnlineSessions(0)
		monitor.Calculate()
	})

	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:             "app-heartbeat-adaptive",
		BillingMode:       "points",
		HeartbeatInterval: 60,
		AdaptiveHeartbeat: true,
		MinHeartbeat:      30,
		MaxHeartbeat:      300,
	}
	user := &models.LicenseUser{
		UserID:        "user-heartbeat-adaptive",
		AppID:         app.AppID,
		Username:      "heartbeat_adaptive_user",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-adaptive",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-adaptive",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-1 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, 120, result.NextHeartbeat)
}

func TestRecommendedVerifyIntervalGuardrails(t *testing.T) {
	require.Equal(t, 300, recommendedVerifyInterval(0))
	require.Equal(t, 300, recommendedVerifyInterval(60))
	require.Equal(t, 600, recommendedVerifyInterval(120))
	require.Equal(t, 900, recommendedVerifyInterval(300))
}

func TestSessionServiceProcessHeartbeatDoesNotExpireUserWhenBalanceWouldDrain(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat-expire", BillingMode: "time", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:      "user-heartbeat-expire",
		AppID:       app.AppID,
		Username:    "expire_user",
		Status:      models.UserStatusActive,
		BalanceTime: 2,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-expire",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-expire",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-5 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, int64(1778061600), result.ServerTime)
	require.Equal(t, string(models.SessionStatusOnline), result.SessionStatus)
	require.Equal(t, 2, user.BalanceTime)
	require.Equal(t, models.UserStatusActive, user.Status)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 2, storedUser.BalanceTime)
	require.Equal(t, models.UserStatusActive, storedUser.Status)
}

func TestSessionServiceProcessHeartbeatDoesNotMutateInMemoryUserWhenBalanceWouldDrain(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat-sync-expired", BillingMode: "time", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:      "user-heartbeat-sync-expired",
		AppID:       app.AppID,
		Username:    "sync_expired_user",
		Status:      models.UserStatusActive,
		BalanceTime: 1,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-sync-expired",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-sync-expired",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, int64(1778061600), result.ServerTime)
	require.Equal(t, string(models.SessionStatusOnline), result.SessionStatus)
	require.Equal(t, 1, user.BalanceTime)
	require.Equal(t, models.UserStatusActive, user.Status)
}

func TestSessionServiceProcessHeartbeatSkipsDeductOnClockRollback(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat-clock", BillingMode: "time", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:      "user-heartbeat-clock",
		AppID:       app.AppID,
		Username:    "clock_user",
		Status:      models.UserStatusActive,
		BalanceTime: 10,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-clock",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-clock",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(5 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, int64(1778061600), result.ServerTime)
	require.Equal(t, string(models.SessionStatusOnline), result.SessionStatus)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 10, storedUser.BalanceTime)
}

func TestSessionServiceProcessHeartbeatDoesNotRequirePersistedUser(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-heartbeat-missing", BillingMode: "time", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:      "user-heartbeat-missing",
		AppID:       app.AppID,
		Username:    "missing_user",
		Status:      models.UserStatusActive,
		BalanceTime: 10,
	}
	session := &models.Session{
		SessionID:       "session-heartbeat-missing",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-heartbeat-missing",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(session).Error)

	result, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, int64(1778061600), result.ServerTime)
	require.Equal(t, string(models.SessionStatusOnline), result.SessionStatus)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, "127.0.0.1", storedSession.IP)
	require.True(t, storedSession.LastHeartbeatAt.Equal(now))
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

func TestSessionServiceDeductPointsRefreshesSessionAuthUserCache(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	cache := &recordingCache{}
	core.Cache = cache

	app := &models.App{AppID: "app-deduct-refresh-cache", UserID: "owner-deduct-refresh-cache"}
	user := &models.LicenseUser{
		UserID:        "user-deduct-refresh-cache",
		AppID:         app.AppID,
		Username:      "deduct_refresh_cache",
		Status:        models.UserStatusActive,
		BalancePoints: 4,
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)
	core.SetSessionAuthUserCache(user)

	result, err := service.DeductPoints(user, 4)
	require.NoError(t, err)
	require.Equal(t, 0, result.BalancePoints)

	cachedUser, err := core.GetSessionAuthUser(app.AppID, user.UserID)
	require.NoError(t, err)
	require.Equal(t, 0, cachedUser.BalancePoints)
	require.Equal(t, models.UserStatusExpired, cachedUser.Status)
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

func TestSessionServiceCountUserOnlineSessions(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	appID := "app-online-count"
	userID := "user-online-count"
	now := time.Now()
	require.NoError(t, db.Create(&models.App{AppID: appID, HeartbeatInterval: 60}).Error)
	sessions := []models.Session{
		{SessionID: "session-online-1", AppID: appID, UserID: userID, SessionToken: "token-online-1", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-30 * time.Second)},
		{SessionID: "session-online-2", AppID: appID, UserID: userID, SessionToken: "token-online-2", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-90 * time.Second)},
		{SessionID: "session-stale", AppID: appID, UserID: userID, SessionToken: "token-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-5 * time.Minute)},
		{SessionID: "session-offline", AppID: appID, UserID: userID, SessionToken: "token-offline", Status: models.SessionStatusOffline, LastHeartbeatAt: now},
		{SessionID: "session-other-user", AppID: appID, UserID: "other-user", SessionToken: "token-other-user", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-other-app", AppID: "other-app", UserID: userID, SessionToken: "token-other-app", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}
	require.NoError(t, db.Create(&sessions).Error)

	count, err := service.CountUserOnlineSessions(appID, userID)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestSessionServiceLogoutSessionMarksOffline(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	session := &models.Session{
		SessionID:    "session-logout",
		AppID:        "app-logout",
		UserID:       "user-logout",
		SessionToken: "token-logout",
		Status:       models.SessionStatusOnline,
	}
	require.NoError(t, db.Create(session).Error)

	require.NoError(t, service.LogoutSession(session))
	require.Equal(t, models.SessionStatusOffline, session.Status)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)
}

func TestSessionServiceLogoutSessionWithSettlementChargesThroughLogoutTime(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	app := models.App{AppID: "app-logout-settlement", BillingMode: "time"}
	user := &models.LicenseUser{
		UserID:      "user-logout-settlement",
		AppID:       app.AppID,
		Username:    "logout_settlement",
		Status:      models.UserStatusActive,
		BalanceTime: 10,
	}
	session := &models.Session{
		SessionID:       "session-logout-settlement",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-logout-settlement",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-4 * time.Minute),
		LastSettledAt:   now.Add(-4 * time.Minute),
	}
	require.NoError(t, db.Create(&app).Error)
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.LogoutSessionWithSettlement(&app, session, user, now)
	require.NoError(t, err)
	require.Equal(t, 4, result.DeductedTime)
	require.Equal(t, 6, result.BalanceTime)
	require.Equal(t, models.SessionStatusOffline, session.Status)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", user.UserID, app.AppID).First(&storedUser).Error)
	require.Equal(t, 6, storedUser.BalanceTime)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)
	require.True(t, storedSession.LastHeartbeatAt.Equal(now))
	require.True(t, storedSession.LastSettledAt.Equal(now))
}

func TestSessionServiceLogoutSessionDeletesSessionCache(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	cache := &recordingCache{}
	core.Cache = cache
	service := NewSessionService(db)
	session := &models.Session{
		SessionID:    "session-logout-cache",
		AppID:        "app-logout-cache",
		UserID:       "user-logout-cache",
		SessionToken: "token-logout-cache",
		Status:       models.SessionStatusOnline,
	}
	require.NoError(t, db.Create(session).Error)

	require.NoError(t, service.LogoutSession(session))

	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-logout-cache")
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

func TestSessionServiceSwitchUserDeviceBindsOnlyMatchingAppUser(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	appA := &models.App{AppID: "app-switch-scope-a", BindDevice: true}
	appB := &models.App{AppID: "app-switch-scope-b", BindDevice: true}
	userA := &models.LicenseUser{UserID: "user-switch-scope", AppID: appA.AppID, Username: "scope_user", Status: models.UserStatusActive}
	require.NoError(t, db.Create(appA).Error)
	require.NoError(t, db.Create(appB).Error)
	require.NoError(t, db.Create(userA).Error)

	_, err := service.SwitchUserDevice(appB, userA, "device-b", "", "127.0.0.1", time.Now())
	require.Error(t, err)

	var storedA models.LicenseUser
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", userA.UserID, appA.AppID).First(&storedA).Error)
	require.Empty(t, storedA.DeviceID)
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

func TestSessionServiceFindDeviceSwitchUser(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{AppID: "app-switch-user"}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := &models.LicenseUser{
		UserID:       "user-switch-user",
		AppID:        app.AppID,
		Username:     "switch_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(user).Error)
	usedBy := user.UserID
	card := &models.Card{
		AppID:     app.AppID,
		Code:      "LOGIN-CARD",
		Type:      "trial",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusBound,
		UsedBy:    &usedBy,
	}
	require.NoError(t, db.Create(card).Error)

	passwordUser, err := service.FindDeviceSwitchUser(app, user.Username, "secret")
	require.NoError(t, err)
	require.Equal(t, user.UserID, passwordUser.UserID)

	cardUser, err := service.FindDeviceSwitchUser(app, card.Code, "")
	require.NoError(t, err)
	require.Equal(t, user.UserID, cardUser.UserID)
}

func TestSessionServiceBuildDeviceSwitchState(t *testing.T) {
	service := NewSessionService(setupSessionServiceTestDB(t))
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "app-switch-state",
		BindDevice:      true,
		MaxUnbindsDaily: 3,
		UnbindCostTime:  60,
		UnbindCost:      30,
	}

	unbound, err := service.BuildDeviceSwitchState(app, &models.LicenseUser{DeviceID: ""}, "device-new", "", now)
	require.NoError(t, err)
	require.True(t, unbound.CanSwitch)
	require.Equal(t, "bind", unbound.Method)
	require.False(t, unbound.IncludeBalances)

	sameDevice, err := service.BuildDeviceSwitchState(app, &models.LicenseUser{DeviceID: "device-new"}, "device-new", "", now)
	require.NoError(t, err)
	require.True(t, sameDevice.CanSwitch)
	require.Equal(t, "none", sameDevice.Method)
	require.False(t, sameDevice.IncludeBalances)

	freeQuota, err := service.BuildDeviceSwitchState(app, &models.LicenseUser{DeviceID: "device-old", UnbindQuota: 1}, "device-new", "", now)
	require.NoError(t, err)
	require.True(t, freeQuota.CanSwitch)
	require.Equal(t, "free_quota", freeQuota.Method)
	require.False(t, freeQuota.NeedUnbindCard)

	balance, err := service.BuildDeviceSwitchState(app, &models.LicenseUser{DeviceID: "device-old", BalanceTime: 60, BalancePoints: 30}, "device-new", "", now)
	require.NoError(t, err)
	require.True(t, balance.CanSwitch)
	require.Equal(t, "balance", balance.Method)
	require.False(t, balance.NeedUnbindCard)

	needCard, err := service.BuildDeviceSwitchState(app, &models.LicenseUser{DeviceID: "device-old"}, "device-new", "", now)
	require.NoError(t, err)
	require.False(t, needCard.CanSwitch)
	require.Equal(t, "unbind_card", needCard.Method)
	require.True(t, needCard.NeedUnbindCard)
}

func TestSessionServiceSwitchUserDeviceBindsEmptyDevice(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{AppID: "app-switch-bind", BindDevice: true}
	user := &models.LicenseUser{
		UserID:   "user-switch-bind",
		AppID:    app.AppID,
		Username: "switch_bind_user",
		Status:   models.UserStatusActive,
	}
	require.NoError(t, db.Create(user).Error)

	result, err := service.SwitchUserDevice(app, user, "device-new", "", "127.0.0.1", time.Now())
	require.NoError(t, err)
	require.Equal(t, "none", result.Method)
	require.Equal(t, "device-new", result.DeviceID)
	require.False(t, result.IncludeBalances)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "device-new", storedUser.DeviceID)
}

func TestSessionServiceSwitchUserDeviceUsesFreeQuotaAndOfflinesSessions(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-switch-quota", UserID: "owner", BindDevice: true, MaxUnbindsDaily: 3}
	user := &models.LicenseUser{
		UserID:      "user-switch-quota",
		AppID:       app.AppID,
		Username:    "switch_quota_user",
		Status:      models.UserStatusActive,
		DeviceID:    "device-old",
		UnbindQuota: 1,
	}
	session := &models.Session{
		SessionID:       "session-switch-quota",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-switch-quota",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.SwitchUserDevice(app, user, "device-new", "", "127.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, "free_quota", result.Method)
	require.Equal(t, 0, result.FreeQuota)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "device-new", storedUser.DeviceID)
	require.Equal(t, 0, storedUser.UnbindQuota)
	require.Equal(t, 1, storedUser.UnbindCountToday)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)

	var log models.UnbindLog
	require.NoError(t, db.Where("license_user_id = ?", user.UserID).First(&log).Error)
	require.Equal(t, "device-old", log.OldDeviceID)
	require.Equal(t, "device-new", log.NewDeviceID)
	require.Equal(t, "free_quota", log.Method)
}

func TestSessionServiceSwitchUserDeviceUsesBalance(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "app-switch-balance",
		UserID:          "owner",
		BindDevice:      true,
		MaxUnbindsDaily: 3,
		UnbindCostTime:  60,
		UnbindCost:      30,
	}
	user := &models.LicenseUser{
		UserID:        "user-switch-balance",
		AppID:         app.AppID,
		Username:      "switch_balance_user",
		Status:        models.UserStatusActive,
		DeviceID:      "device-old",
		BalanceTime:   90,
		BalancePoints: 40,
	}
	require.NoError(t, db.Create(user).Error)

	result, err := service.SwitchUserDevice(app, user, "device-new", "", "127.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, "balance", result.Method)
	require.Equal(t, 30, result.BalanceTime)
	require.Equal(t, 10, result.BalancePoints)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 30, storedUser.BalanceTime)
	require.Equal(t, 10, storedUser.BalancePoints)
}

func TestSessionServiceSwitchUserDeviceUsesUnbindCard(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "app-switch-card",
		UserID:          "owner",
		BindDevice:      true,
		MaxUnbindsDaily: 3,
		UnbindCostTime:  60,
		UnbindCost:      30,
	}
	user := &models.LicenseUser{
		UserID:        "user-switch-card",
		AppID:         app.AppID,
		Username:      "switch_card_user",
		Status:        models.UserStatusActive,
		DeviceID:      "device-old",
		BalanceTime:   10,
		BalancePoints: 10,
	}
	card := &models.Card{
		AppID:     app.AppID,
		Code:      "UNBIND-CARD",
		Type:      "unbind",
		UsageType: models.CardUsageUnbind,
		Status:    models.CardStatusUnused,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(card).Error)

	result, err := service.SwitchUserDevice(app, user, "device-new", card.Code, "127.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, "unbind_card", result.Method)
	require.Nil(t, result.FreeQuota)
	require.Nil(t, result.BalanceTime)
	require.Nil(t, result.BalancePoints)

	var storedCard models.Card
	require.NoError(t, db.Where("code = ?", card.Code).First(&storedCard).Error)
	require.Equal(t, models.CardStatusRecharged, storedCard.Status)
	require.NotNil(t, storedCard.UsedBy)
	require.Equal(t, user.UserID, *storedCard.UsedBy)
}

func TestSessionServiceSwitchUserDeviceRequiresUnbindCardAtDailyLimit(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	lastUnbindAt := now.Add(-time.Hour)
	app := &models.App{
		AppID:           "app-switch-daily-limit",
		UserID:          "owner",
		BindDevice:      true,
		MaxUnbindsDaily: 1,
		UnbindCostTime:  60,
		UnbindCost:      30,
	}
	user := &models.LicenseUser{
		UserID:           "user-switch-daily-limit",
		AppID:            app.AppID,
		Username:         "switch_daily_limit_user",
		Status:           models.UserStatusActive,
		DeviceID:         "device-old",
		UnbindQuota:      1,
		UnbindCountToday: 1,
		LastUnbindAt:     &lastUnbindAt,
		BalanceTime:      90,
		BalancePoints:    40,
	}
	require.NoError(t, db.Create(user).Error)

	_, err := service.SwitchUserDevice(app, user, "device-new", "", "127.0.0.1", now)
	require.EqualError(t, err, "余额不足，请提供解绑卡")

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "device-old", storedUser.DeviceID)
	require.Equal(t, 1, storedUser.UnbindQuota)
	require.Equal(t, 90, storedUser.BalanceTime)
	require.Equal(t, 40, storedUser.BalancePoints)
}

// withSessionMaxLifetime 临时覆盖全局会话绝对寿命配置，并在测试结束后还原。
func withSessionMaxLifetime(t *testing.T, seconds int) {
	t.Helper()
	old := config.ConfigData
	config.ConfigData = &config.Config{Session: config.SessionConfig{MaxLifetime: seconds}}
	t.Cleanup(func() {
		require.Eventually(t, heartbeatWriteBackIdle, 2*time.Second, 10*time.Millisecond)
		config.ConfigData = old
	})
}

func TestSessionServiceBuildSessionAuthContextEnforcesMaxLifetime(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	cache := &recordingCache{set: map[string]string{heartbeatFreshCachePrefix + "token-session-maxlife": `"not-a-time"`}}
	core.Cache = cache
	// 寿命上限设为 2 秒，会话创建于 10 秒前 -> 超过绝对寿命
	withSessionMaxLifetime(t, 2)

	service := NewSessionService(db)
	app := models.App{AppID: "app-session-maxlife", Name: "Session MaxLife", HeartbeatInterval: 60}
	user := models.LicenseUser{
		UserID:   "user-session-maxlife",
		AppID:    app.AppID,
		Username: "session_maxlife",
		Status:   models.UserStatusActive,
	}
	session := models.Session{
		SessionID:       "session-maxlife",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-session-maxlife",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	// 将 created_at 改为 10 秒前，模拟会话已超过绝对寿命（心跳仍活跃）
	require.NoError(t, db.Exec("UPDATE sessions SET created_at = ? WHERE session_id = ?",
		time.Now().Add(-10*time.Second), session.SessionID).Error)
	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()
	require.True(t, deferHeartbeatPersistence(db, &session, time.Now().UTC()))
	t.Cleanup(func() {
		discardDeferredHeartbeatPersistence(session.SessionToken)
	})

	result, err := service.BuildSessionAuthContext(session.SessionToken)
	require.NoError(t, err)
	require.Equal(t, SessionAuthFailureMaxLifetime, result.Failure, "超过绝对寿命的会话必须强制下线")
	require.Equal(t, models.SessionStatusOffline, result.Session.Status)

	// DB 中会话状态应被标记为离线
	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)
	require.Contains(t, cache.deleted, heartbeatFreshCachePrefix+session.SessionToken)
	require.False(t, deferredHeartbeatPersistenceQueued(session.SessionID))
}

func TestSessionServiceBuildSessionAuthContextAllowsSessionWithinMaxLifetime(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	// 寿命上限 1 小时，会话刚创建 -> 在寿命内，应正常通过
	withSessionMaxLifetime(t, 3600)

	service := NewSessionService(db)
	app := models.App{AppID: "app-session-within", Name: "Session Within", HeartbeatInterval: 60}
	user := models.LicenseUser{
		UserID:   "user-session-within",
		AppID:    app.AppID,
		Username: "session_within",
		Status:   models.UserStatusActive,
	}
	session := models.Session{
		SessionID:       "session-within",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-session-within",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&session).Error)

	result, err := service.BuildSessionAuthContext(session.SessionToken)
	require.NoError(t, err)
	require.Empty(t, result.Failure, "寿命内的活跃会话不应被拒绝")
	require.Equal(t, session.SessionID, result.Session.SessionID)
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
