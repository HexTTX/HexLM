/******************************************************************************
 *  File: internal/services/license_user_management_service_test.go
 *  Description: Unit tests for license_user_management_service module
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
	"errors"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupLicenseUserManagementServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}, &models.UserStorage{}, &models.BalanceLog{}))
	return db
}

func seedLicenseUserManagementApp(t *testing.T, db *gorm.DB, appID, ownerID, billingMode string) {
	t.Helper()
	require.NoError(t, db.Create(&models.App{
		AppID:       appID,
		UserID:      ownerID,
		Name:        appID,
		BillingMode: billingMode,
		Status:      "active",
	}).Error)
}

func TestLicenseUserManagementServiceGrantTrialIsAtomicAndLedgered(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	user := models.LicenseUser{UserID: "trial-user", AppID: "app-trial", Username: "trial", Status: models.UserStatusExpired, BalanceTime: 5, BalancePoints: 2}
	require.NoError(t, db.Create(&user).Error)

	updated, err := service.GrantTrial(&user, 30, 8, "admin-1", "welcome trial")
	require.NoError(t, err)
	require.Equal(t, 35, updated.BalanceTime)
	require.Equal(t, 10, updated.BalancePoints)
	require.Equal(t, models.UserStatusActive, updated.Status)
	require.True(t, updated.TrialUsed)

	var log models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ?", user.UserID).First(&log).Error)
	require.Equal(t, models.BalanceLogTypeAdmin, log.Type)
	require.Equal(t, 5, log.BeforeTime)
	require.Equal(t, 35, log.AfterTime)
	require.Equal(t, 2, log.BeforePoints)
	require.Equal(t, 10, log.AfterPoints)
	require.Equal(t, "trial", log.RelatedType)
	require.Equal(t, "admin-1", log.UserID)
	require.Equal(t, "welcome trial", log.Remark)
}

func TestLicenseUserManagementServiceGrantTrialRejectsEmptyValues(t *testing.T) {
	service := NewLicenseUserManagementService(setupLicenseUserManagementServiceTestDB(t))
	_, err := service.GrantTrial(&models.LicenseUser{UserID: "trial-user"}, 0, 0, "admin-1", "")
	require.ErrorIs(t, err, ErrLicenseUserManagementTrialValues)
	_, err = service.GrantTrial(&models.LicenseUser{UserID: "trial-user"}, -1, 2, "admin-1", "")
	require.ErrorIs(t, err, ErrLicenseUserManagementTrialValues)
}

func TestLicenseUserManagementServiceRejectsNegativeBatchEntitlements(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	user := models.LicenseUser{UserID: "batch-negative", AppID: "app-batch-negative", Username: "negative", BalanceTime: 10, BalancePoints: 10}
	require.NoError(t, db.Create(&user).Error)
	for _, action := range []string{"add_time", "add_points", "deduct_time", "deduct_points"} {
		err := service.BatchUpdateLicenseUsers([]string{user.UserID}, action, -1)
		require.ErrorIs(t, err, ErrLicenseUserManagementBatchValue, action)
	}
	var stored models.LicenseUser
	require.NoError(t, db.First(&stored, "user_id = ?", user.UserID).Error)
	require.Equal(t, 10, stored.BalanceTime)
	require.Equal(t, 10, stored.BalancePoints)
}

func TestLicenseUserManagementServiceAppIDsSyncAndEffectiveStatuses(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	seedLicenseUserManagementApp(t, db, "app-time", "owner-1", "time")
	seedLicenseUserManagementApp(t, db, "app-points", "owner-1", "points")
	seedLicenseUserManagementApp(t, db, "app-other", "owner-2", "time")

	appIDs, err := service.ListOwnerAppIDs("owner-1")
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"app-time", "app-points"}, appIDs)

	users := []models.LicenseUser{
		{UserID: "time-empty", AppID: "app-time", Username: "time-empty", Status: models.UserStatusActive, BalanceTime: 0},
		{UserID: "time-ok", AppID: "app-time", Username: "time-ok", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "points-empty", AppID: "app-points", Username: "points-empty", Status: models.UserStatusActive, BalancePoints: 0},
		{UserID: "points-ok", AppID: "app-points", Username: "points-ok", Status: models.UserStatusActive, BalancePoints: 5},
		{UserID: "other-empty", AppID: "app-other", Username: "other-empty", Status: models.UserStatusActive, BalanceTime: 0},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}

	require.NoError(t, service.SyncExhaustedLicenseUsers([]string{"app-time", "app-points"}))

	var timeEmpty, pointsEmpty, timeOK, otherEmpty models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "time-empty").First(&timeEmpty).Error)
	require.NoError(t, db.Where("user_id = ?", "points-empty").First(&pointsEmpty).Error)
	require.NoError(t, db.Where("user_id = ?", "time-ok").First(&timeOK).Error)
	require.NoError(t, db.Where("user_id = ?", "other-empty").First(&otherEmpty).Error)
	require.Equal(t, models.UserStatusExpired, timeEmpty.Status)
	require.Equal(t, models.UserStatusExpired, pointsEmpty.Status)
	require.Equal(t, models.UserStatusActive, timeOK.Status)
	require.Equal(t, models.UserStatusActive, otherEmpty.Status)

	effectiveUsers := []models.LicenseUser{
		{UserID: "effective-time", AppID: "app-time", Status: models.UserStatusActive, BalanceTime: 0},
		{UserID: "effective-points", AppID: "app-points", Status: models.UserStatusActive, BalancePoints: 0},
		{UserID: "effective-banned", AppID: "app-time", Status: models.UserStatusBanned, BalanceTime: 0},
	}
	require.NoError(t, service.ApplyEffectiveStatuses(effectiveUsers))
	require.Equal(t, models.UserStatusExpired, effectiveUsers[0].Status)
	require.Equal(t, models.UserStatusExpired, effectiveUsers[1].Status)
	require.Equal(t, models.UserStatusBanned, effectiveUsers[2].Status)

	status, err := service.EffectiveStatusForApp(models.LicenseUser{AppID: "app-points", Status: models.UserStatusActive, BalancePoints: 0})
	require.NoError(t, err)
	require.Equal(t, models.UserStatusExpired, status)
}

func TestLicenseUserManagementServiceFreezeDeletesSessionCaches(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })

	service := NewLicenseUserManagementService(db)
	user := &models.LicenseUser{
		UserID:   "user-freeze-cache",
		AppID:    "app-freeze-cache",
		Username: "freeze-cache",
		Status:   models.UserStatusActive,
	}
	require.NoError(t, db.Create(user).Error)
	now := time.Now()
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "session-freeze-cache-1", AppID: user.AppID, UserID: user.UserID, SessionToken: "token-freeze-cache-1", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-freeze-cache-2", AppID: user.AppID, UserID: user.UserID, SessionToken: "token-freeze-cache-2", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}).Error)

	require.NoError(t, service.FreezeLicenseUser(user))

	require.ElementsMatch(t, []string{
		core.SessionCachePrefix + "token-freeze-cache-1",
		core.SessionCachePrefix + "token-freeze-cache-2",
		heartbeatFreshCachePrefix + "token-freeze-cache-1",
		heartbeatFreshCachePrefix + "token-freeze-cache-2",
		core.SessionAuthUserCachePrefix + user.AppID + ":" + user.UserID,
	}, cache.deleted)
}

func TestLicenseUserManagementServiceListUsersFiltersAndPaginates(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	seedLicenseUserManagementApp(t, db, "app-time", "owner-1", "time")
	seedLicenseUserManagementApp(t, db, "app-points", "owner-1", "points")

	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	users := []models.LicenseUser{
		{UserID: "user-old", AppID: "app-time", Username: "alpha-old", Email: "old@example.com", Status: models.UserStatusActive, BalanceTime: 10, CreatedAt: now.Add(-time.Hour)},
		{UserID: "user-new", AppID: "app-time", Username: "alpha-new", Email: "new@example.com", Status: models.UserStatusActive, BalanceTime: 10, CreatedAt: now},
		{UserID: "user-expired", AppID: "app-time", Username: "alpha-expired", Status: models.UserStatusActive, BalanceTime: 0, CreatedAt: now.Add(time.Hour)},
		{UserID: "user-points-expired", AppID: "app-points", Username: "beta-expired", Email: "alpha@example.com", Status: models.UserStatusActive, BalancePoints: 0},
		{UserID: "user-hidden", AppID: "app-time", Username: "alpha-hidden", Status: models.UserStatusHidden, BalanceTime: 10},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}

	result, err := service.ListLicenseUsers([]string{"app-time", "app-points"}, LicenseUserFilters{Status: models.UserStatusActive, Keyword: "alpha"}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "user-new", result.Items[0].UserID)

	expired, err := service.ListLicenseUsers([]string{"app-time", "app-points"}, LicenseUserFilters{Status: models.UserStatusExpired}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), expired.Total)

	defaultResult, err := service.ListLicenseUsers([]string{"app-time"}, LicenseUserFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(3), defaultResult.Total)
	for _, user := range defaultResult.Items {
		require.NotEqual(t, models.UserStatusHidden, user.Status)
	}

	for _, pagination := range [][2]int{{0, 0}, {-1, -1}, {1, maxServicePageSize + 1}} {
		result, err := service.ListLicenseUsers([]string{"app-time"}, LicenseUserFilters{}, pagination[0], pagination[1])
		require.NoError(t, err)
		require.Len(t, result.Items, 3)
	}
}

func TestLicenseUserManagementServiceLatestSessionNetworksMatchesSessionMonitorOrdering(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	seedLicenseUserManagementApp(t, db, "app-network", "owner-network", "time")
	seedLicenseUserManagementApp(t, db, "app-other-network", "owner-network", "time")

	users := []models.LicenseUser{
		{UserID: "network-user", AppID: "app-network", Username: "network-user", Status: models.UserStatusActive},
		{UserID: "network-user-other-app", AppID: "app-other-network", Username: "network-user-other-app", Status: models.UserStatusActive},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}
	base := time.Date(2026, 8, 31, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "network-old", AppID: "app-network", UserID: "network-user", SessionToken: "token-network-old", IP: "198.51.100.10", LastHeartbeatAt: base, Status: models.SessionStatusOffline},
		{SessionID: "network-new", AppID: "app-network", UserID: "network-user", SessionToken: "token-network-new", IP: "203.0.113.7", LastHeartbeatAt: base.Add(time.Minute), Status: models.SessionStatusOnline},
		{SessionID: "network-other-app", AppID: "app-other-network", UserID: "network-user-other-app", SessionToken: "token-network-other-app", IP: "203.0.113.8", LastHeartbeatAt: base.Add(2 * time.Minute), Status: models.SessionStatusOnline},
		{SessionID: "network-unrequested", AppID: "app-other-network", UserID: "network-user", SessionToken: "token-network-unrequested", IP: "203.0.113.9", LastHeartbeatAt: base.Add(3 * time.Minute), Status: models.SessionStatusOnline},
	}).Error)

	networks, err := service.LatestSessionNetworks(users)
	require.NoError(t, err)
	require.Equal(t, "203.0.113.7", networks["network-user"].IP)
	require.Equal(t, "203.0.113.8", networks["network-user-other-app"].IP)
}

func TestLicenseUserManagementServiceStats(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	seedLicenseUserManagementApp(t, db, "app-time", "owner-1", "time")
	seedLicenseUserManagementApp(t, db, "app-points", "owner-1", "points")
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	users := []models.LicenseUser{
		{UserID: "active-time", AppID: "app-time", Username: "active-time", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "active-points-expired", AppID: "app-points", Username: "active-points-expired", Status: models.UserStatusActive, BalancePoints: 0},
		{UserID: "expired", AppID: "app-time", Username: "expired", Status: models.UserStatusExpired, BalanceTime: 10},
		{UserID: "banned", AppID: "app-time", Username: "banned", Status: models.UserStatusBanned, BalanceTime: 10},
		{UserID: "hidden", AppID: "app-time", Username: "hidden", Status: models.UserStatusHidden, BalanceTime: 10},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}
	require.NoError(t, db.Create(&models.Session{SessionID: "online", AppID: "app-time", UserID: "active-time", SessionToken: "online-token", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-30 * time.Second)}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "stale", AppID: "app-time", UserID: "active-time", SessionToken: "stale-token", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "offline", AppID: "app-time", UserID: "active-time", SessionToken: "offline-token", Status: models.SessionStatusOffline, LastHeartbeatAt: now}).Error)

	stats, err := service.GetLicenseUserStats([]string{"app-time", "app-points"}, now)
	require.NoError(t, err)
	require.Equal(t, int64(4), stats.Total)
	require.Equal(t, int64(1), stats.Active)
	require.Equal(t, int64(2), stats.Expired)
	require.Equal(t, int64(1), stats.Banned)
	require.Equal(t, int64(1), stats.Hidden)
	require.Equal(t, int64(1), stats.Online)
}

func TestLicenseUserManagementServiceCRUD(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	oldCache := core.Cache
	oldGlobalCache := kit.GlobalCache
	cache := &recordingCache{}
	core.Cache = cache
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() {
		core.Cache = oldCache
		if kit.GlobalCache != nil {
			_ = kit.GlobalCache.Close()
		}
		kit.GlobalCache = oldGlobalCache
	})

	service := NewLicenseUserManagementService(db)
	seedLicenseUserManagementApp(t, db, "app-1", "owner-1", "time")
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "existing", AppID: "app-1", Username: "taken"}).Error)

	exists, err := service.UsernameExists("app-1", "taken")
	require.NoError(t, err)
	require.True(t, exists)

	user := &models.LicenseUser{AppID: "app-1", Username: "new-user", Status: models.UserStatusActive}
	require.NoError(t, service.CreateLicenseUser(user))
	require.NotEmpty(t, user.UserID)

	updated, err := service.UpdateLicenseUser(user, map[string]interface{}{"email": "new@example.com", "balance_time": 42})
	require.NoError(t, err)
	require.Equal(t, "new@example.com", updated.Email)
	require.Equal(t, 42, updated.BalanceTime)
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+user.AppID+":"+user.UserID)

	cache.deleted = nil
	require.NoError(t, kit.GlobalCache.Set(context.Background(), "account:app-1:new-user", *updated, time.Minute))
	require.NoError(t, db.Create(&models.Session{SessionID: "session-status", AppID: "app-1", UserID: user.UserID, SessionToken: "token-status", Status: models.SessionStatusOnline}).Error)
	updated, err = service.UpdateLicenseUser(updated, map[string]interface{}{"status": models.UserStatusBanned})
	require.NoError(t, err)
	require.Equal(t, models.UserStatusBanned, updated.Status)
	var statusSession models.Session
	require.NoError(t, db.Where("session_id = ?", "session-status").First(&statusSession).Error)
	require.Equal(t, models.SessionStatusOffline, statusSession.Status)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-status")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+user.AppID+":"+user.UserID)
	exists, err = kit.GlobalCache.Exists(context.Background(), "account:app-1:new-user")
	require.NoError(t, err)
	require.False(t, exists)

	cache.deleted = nil
	require.NoError(t, kit.GlobalCache.Set(context.Background(), "account:app-1:new-user", *updated, time.Minute))
	require.NoError(t, db.Create(&models.Session{SessionID: "session-delete", AppID: "app-1", UserID: user.UserID, SessionToken: "token-delete"}).Error)
	require.NoError(t, db.Create(&models.UserStorage{ID: "storage-delete", AppID: "app-1", LicenseUserID: user.UserID, Key: "settings", Value: "{}"}).Error)
	require.NoError(t, service.DeleteLicenseUser(updated))

	var userCount, sessionCount, storageCount int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).Count(&userCount).Error)
	require.NoError(t, db.Model(&models.Session{}).Where("user_id = ?", user.UserID).Count(&sessionCount).Error)
	require.NoError(t, db.Model(&models.UserStorage{}).Where("license_user_id = ?", user.UserID).Count(&storageCount).Error)
	require.Equal(t, int64(0), userCount)
	require.Equal(t, int64(0), sessionCount)
	require.Equal(t, int64(0), storageCount)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-delete")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+user.AppID+":"+user.UserID)
	exists, err = kit.GlobalCache.Exists(context.Background(), "account:app-1:new-user")
	require.NoError(t, err)
	require.False(t, exists)
}

func TestLicenseUserManagementServiceRejectsDuplicateUsernameInSameApp(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	seedLicenseUserManagementApp(t, db, "app-unique", "owner-1", "time")
	seedLicenseUserManagementApp(t, db, "app-other", "owner-1", "time")

	require.NoError(t, service.CreateLicenseUser(&models.LicenseUser{
		AppID:    "app-unique",
		Username: "same-name",
		Status:   models.UserStatusActive,
	}))
	require.ErrorIs(t, service.CreateLicenseUser(&models.LicenseUser{
		AppID:    "app-unique",
		Username: "same-name",
		Status:   models.UserStatusActive,
	}), ErrLicenseUserManagementUsernameExists)
	require.NoError(t, service.CreateLicenseUser(&models.LicenseUser{
		AppID:    "app-other",
		Username: "same-name",
		Status:   models.UserStatusActive,
	}))
}

func TestLicenseUserManagementServiceBatchOperations(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })

	service := NewLicenseUserManagementService(db)
	users := []models.LicenseUser{
		{UserID: "user-1", AppID: "app-1", Username: "u1", Status: models.UserStatusActive, BalanceTime: 10, BalancePoints: 5},
		{UserID: "user-2", AppID: "app-1", Username: "u2", Status: models.UserStatusActive, BalanceTime: 3, BalancePoints: 1},
		{UserID: "user-3", AppID: "app-2", Username: "u3", Status: models.UserStatusActive},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "session-batch-1", AppID: "app-1", UserID: "user-1", SessionToken: "token-batch-1", Status: models.SessionStatusOnline},
		{SessionID: "session-batch-2", AppID: "app-1", UserID: "user-2", SessionToken: "token-batch-2", Status: models.SessionStatusOnline},
	}).Error)

	count, err := service.CountOwnedLicenseUsers([]string{"user-1", "user-2", "user-3"}, []string{"app-1"})
	require.NoError(t, err)
	require.Equal(t, int64(2), count)

	require.NoError(t, service.BatchUpdateLicenseUsers([]string{"user-1", "user-2"}, "freeze", 0))
	var frozenCount int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("status = ?", models.UserStatusFrozen).Count(&frozenCount).Error)
	require.Equal(t, int64(2), frozenCount)
	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-batch-1").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-batch-1")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-1:user-1")

	cache.deleted = nil
	require.NoError(t, service.BatchUpdateLicenseUsers([]string{"user-1", "user-2"}, "deduct_time", 8))
	var user1, user2 models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user1).Error)
	require.NoError(t, db.Where("user_id = ?", "user-2").First(&user2).Error)
	require.Equal(t, 2, user1.BalanceTime)
	require.Equal(t, 0, user2.BalanceTime)
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-1:user-1")
	require.NotContains(t, cache.deleted, core.SessionCachePrefix+"token-batch-1")

	require.NoError(t, service.BatchUpdateLicenseUsers([]string{"user-1", "user-2"}, "deduct_points", 3))
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user1).Error)
	require.NoError(t, db.Where("user_id = ?", "user-2").First(&user2).Error)
	require.Equal(t, 2, user1.BalancePoints)
	require.Equal(t, 0, user2.BalancePoints)

	require.NoError(t, service.BatchUpdateLicenseUsers([]string{"user-1"}, "add_points", 7))
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user1).Error)
	require.Equal(t, 9, user1.BalancePoints)

	cache.deleted = nil
	require.NoError(t, db.Create(&models.Session{SessionID: "batch-session", AppID: "app-1", UserID: "user-1", SessionToken: "batch-token"}).Error)
	require.NoError(t, db.Create(&models.UserStorage{ID: "batch-storage", AppID: "app-1", LicenseUserID: "user-1", Key: "settings", Value: "{}"}).Error)
	require.NoError(t, service.BatchUpdateLicenseUsers([]string{"user-1", "user-2"}, "delete", 0))
	var remaining, sessionCount, storageCount int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id IN ?", []string{"user-1", "user-2"}).Count(&remaining).Error)
	require.NoError(t, db.Model(&models.Session{}).Where("user_id = ?", "user-1").Count(&sessionCount).Error)
	require.NoError(t, db.Model(&models.UserStorage{}).Where("license_user_id = ?", "user-1").Count(&storageCount).Error)
	require.Equal(t, int64(0), remaining)
	require.Equal(t, int64(0), sessionCount)
	require.Equal(t, int64(0), storageCount)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"batch-token")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-1:user-1")

	err = service.BatchUpdateLicenseUsers([]string{"user-3"}, "unknown", 0)
	require.ErrorIs(t, err, ErrLicenseUserManagementUnknownAction)
}

func TestLicenseUserManagementServiceBatchEntitlementReportsEffectiveCount(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	oldCache := core.Cache
	core.Cache = &recordingCache{}
	t.Cleanup(func() { core.Cache = oldCache })

	service := NewLicenseUserManagementService(db)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "batch-entitlement-unlimited", AppID: "app-1", Username: "unlimited", Status: models.UserStatusActive,
		IsUnlimitedPoints: true, BalanceTime: 10,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "batch-entitlement-time", AppID: "app-1", Username: "time", Status: models.UserStatusActive,
		BalanceTime: 10,
	}).Error)

	updatedCount, err := service.BatchUpdateLicenseUsersWithCount(
		[]string{"batch-entitlement-unlimited", "batch-entitlement-time"}, "add_time", 30,
	)
	require.NoError(t, err)
	require.Equal(t, 1, updatedCount)

	var unlimited, timeUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "batch-entitlement-unlimited").First(&unlimited).Error)
	require.NoError(t, db.Where("user_id = ?", "batch-entitlement-time").First(&timeUser).Error)
	require.Equal(t, 10, unlimited.BalanceTime)
	require.Equal(t, 40, timeUser.BalanceTime)

	updatedCount, err = service.BatchUpdateLicenseUsersWithCount(
		[]string{"batch-entitlement-unlimited"}, "add_time", 30,
	)
	require.ErrorIs(t, err, ErrLicenseUserManagementNoEligibleUsers)
	require.Zero(t, updatedCount)
	require.NoError(t, db.Where("user_id = ?", unlimited.UserID).First(&unlimited).Error)
	require.Equal(t, 10, unlimited.BalanceTime)
}

func TestLicenseUserManagementServiceBatchStatusAndSessionRevocationRollsBackTogether(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	user := &models.LicenseUser{UserID: "batch-atomic-user", AppID: "app-batch-atomic", Username: "batch-atomic", Status: models.UserStatusActive}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "batch-atomic-session", AppID: user.AppID, UserID: user.UserID, SessionToken: "batch-atomic-token", Status: models.SessionStatusOnline}).Error)
	const callbackName = "test:batch-status-session-failure"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == (models.Session{}).TableName() {
			_ = tx.AddError(errors.New("forced session revocation failure"))
		}
	}))
	t.Cleanup(func() { _ = db.Callback().Update().Remove(callbackName) })

	err := service.BatchUpdateLicenseUsers([]string{user.UserID}, "ban", 0)
	require.EqualError(t, err, "forced session revocation failure")

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, models.UserStatusActive, storedUser.Status)
	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", "batch-atomic-session").First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOnline, storedSession.Status)
}

func TestLicenseUserManagementServiceStopsBatchWriteWhenCacheTargetLookupFails(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "user-admin-cache-target-failure", AppID: "app-1", Username: "cache-target", Status: models.UserStatusActive,
	}).Error)
	const callbackName = "fail_admin_cache_target_lookup"
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table == "license_users" {
			_ = tx.AddError(errors.New("cache target lookup failed"))
		}
	}))

	err := service.BatchUpdateLicenseUsers([]string{"user-admin-cache-target-failure"}, "ban", 0)
	require.EqualError(t, err, "cache target lookup failed")
	require.NoError(t, db.Callback().Query().Remove(callbackName))

	var stored models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-admin-cache-target-failure").First(&stored).Error)
	require.Equal(t, models.UserStatusActive, stored.Status)
}

func TestLicenseUserManagementServiceAdminActions(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	seedLicenseUserManagementApp(t, db, "app-1", "owner-1", "time")
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() {
		core.Cache = oldCache
	})
	service := NewLicenseUserManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	expiresAt := now.Add(24 * time.Hour)
	lockedUntil := now.Add(time.Hour)
	pendingExpires := now.Add(time.Hour)
	user := models.LicenseUser{
		UserID:               "user-1",
		AppID:                "app-1",
		Username:             "u1",
		Status:               models.UserStatusActive,
		DeviceID:             "device-1",
		AdminUnbindCount:     1,
		UnbindQuota:          2,
		BalanceTime:          0,
		BalancePoints:        0,
		PendingVerifyCode:    "old",
		PendingVerifyExpires: &pendingExpires,
		ResetFailCount:       3,
		ResetLockedUntil:     &lockedUntil,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-1", AppID: "app-1", UserID: "user-1", SessionToken: "token-1", Status: models.SessionStatusOnline}).Error)

	loaded, err := service.GetLicenseUser("user-1")
	require.NoError(t, err)
	require.NoError(t, service.AdminUnbindDevice(loaded, now))
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user).Error)
	require.Empty(t, user.DeviceID)
	require.Equal(t, 2, user.AdminUnbindCount)
	require.NotNil(t, user.LastUnbindAt)
	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-1").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-1")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-1:user-1")

	require.NoError(t, db.Model(&session).Update("status", models.SessionStatusOnline).Error)
	cache.deleted = nil
	require.NoError(t, service.AdminResetPassword(&user, "hash-value"))
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user).Error)
	require.Equal(t, "hash-value", user.PasswordHash)
	require.Empty(t, user.PendingVerifyCode)
	require.Nil(t, user.PendingVerifyExpires)
	require.Equal(t, 0, user.ResetFailCount)
	require.Nil(t, user.ResetLockedUntil)
	session = models.Session{}
	require.NoError(t, db.Where("session_id = ?", "session-1").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-1")

	require.NoError(t, service.SaveManualResetCode(&user, "abcd1234", expiresAt))
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user).Error)
	require.NotContains(t, user.PendingVerifyCode, "abcd1234")
	require.NotNil(t, user.PendingVerifyExpires)
	require.Equal(t, expiresAt, *user.PendingVerifyExpires)

	require.NoError(t, db.Model(&session).Update("status", models.SessionStatusOnline).Error)
	require.NoError(t, service.FreezeLicenseUser(&user))
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user).Error)
	require.Equal(t, models.UserStatusFrozen, user.Status)
	require.NoError(t, db.Where("session_id = ?", "session-1").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)

	newStatus, err := service.UnfreezeLicenseUser(&user)
	require.NoError(t, err)
	require.Equal(t, models.UserStatusExpired, newStatus)
	require.NoError(t, db.Model(&user).Updates(map[string]interface{}{"status": models.UserStatusFrozen, "balance_time": 10}).Error)
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user).Error)
	newStatus, err = service.UnfreezeLicenseUser(&user)
	require.NoError(t, err)
	require.Equal(t, models.UserStatusActive, newStatus)

	require.NoError(t, db.Model(&user).Update("status", models.UserStatusActive).Error)
	require.NoError(t, service.SuspendLicenseUser(&user))
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&user).Error)
	require.Equal(t, models.UserStatusFrozen, user.Status)
	_, err = service.UnfreezeLicenseUser(&user)
	require.NoError(t, err)
	require.NoError(t, db.Model(&user).Update("status", models.UserStatusBanned).Error)
	require.ErrorIs(t, service.SuspendLicenseUser(&user), ErrLicenseUserManagementNotSuspendable)

	newQuota, err := service.AddUnbindQuota(&user, 3)
	require.NoError(t, err)
	require.Equal(t, 5, newQuota)
}

func TestLicenseUserManagementServiceAdminUnbindRejectsUnboundDevice(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	user := &models.LicenseUser{UserID: "user-admin-unbind-empty", AppID: "app-admin-unbind-empty", Username: "empty-device"}
	require.NoError(t, db.Create(user).Error)
	now := time.Date(2026, 8, 31, 3, 10, 0, 0, time.UTC)

	err := service.AdminUnbindDevice(user, now)
	require.ErrorIs(t, err, ErrLicenseUserManagementDeviceNotBound)

	var stored models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&stored).Error)
	require.Zero(t, stored.AdminUnbindCount)
	require.Nil(t, stored.LastUnbindAt)
}
