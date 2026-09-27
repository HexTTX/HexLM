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
	"os"
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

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
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.EndUser{}, &models.Credential{}, &models.Session{}, &models.Card{}, &models.UnbindLog{}, &models.BalanceLog{}, &models.BillingOperation{}))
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

	seedSessionIdentity(t, db, "user-admin-list-a", "app-admin-list-a", "alpha_user")
	seedSessionIdentity(t, db, "user-admin-list-b", "app-admin-list-a", "bravo_user")
	seedSessionIdentity(t, db, "user-admin-list-c", "app-admin-list-b", "charlie_user")
	seedSessionIdentity(t, db, "user-admin-list-other", "app-admin-list-other", "alpha_other")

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

	seedSessionIdentity(t, db, "user-admin-stats-a", "app-admin-stats-a", "stats_a")
	seedSessionIdentity(t, db, "user-admin-stats-b", "app-admin-stats-a", "stats_b")
	seedSessionIdentity(t, db, "user-admin-stats-c", "app-admin-stats-a", "stats_c")
	seedSessionIdentity(t, db, "user-admin-stats-other", "app-admin-stats-other", "stats_other")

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

func TestSessionServiceFindEndUser(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	seedSessionIdentity(t, db, "end-user-find", "app-find", "")

	found, err := service.FindEndUser("end-user-find")
	require.NoError(t, err)
	require.Equal(t, "app-find", found.AppID)
	_, err = service.FindEndUser("missing")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

// seedSessionIdentity creates an identity whose sessions the admin monitor lists; only accounts
// carry a user name.
func seedSessionIdentity(t *testing.T, db *gorm.DB, endUserID, appID, userName string) {
	t.Helper()
	now := time.Now()
	require.NoError(t, db.Create(&models.EndUser{EndUserID: endUserID, AppID: appID, Mode: models.EndUserModeAccount, CreatedAt: now}).Error)
	credential := models.Credential{CredentialID: "credential-" + endUserID, AppID: appID, EndUserID: endUserID, CreatedAt: now, UpdatedAt: now}
	if userName != "" {
		credential.UserName = &userName
	}
	require.NoError(t, db.Create(&credential).Error)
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
