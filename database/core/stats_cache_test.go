/******************************************************************************
 *  File: database/core/stats_cache_test.go
 *  Description: Unit tests for stats_cache module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupStatsCacheTest(t *testing.T) *testCache {
	t.Helper()
	oldDB := DB
	oldCache := Cache

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}))
	DB = db
	cache := &testCache{values: map[string]string{}}
	Cache = cache

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		DB = oldDB
		Cache = oldCache
	})

	return cache
}

func TestGetDashboardStatsCalculatesAndCachesCounts(t *testing.T) {
	cache := setupStatsCacheTest(t)
	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	ownerID := "owner-stats"
	require.NoError(t, DB.Create(&models.App{AppID: ownerID, UserID: ownerID, Name: "Stats App", Status: "active"}).Error)
	require.NoError(t, DB.Create(&models.App{AppID: "inactive-stats", UserID: ownerID, Name: "Inactive", Status: "inactive"}).Error)
	require.NoError(t, DB.Create(&models.LicenseUser{UserID: "user-today", AppID: ownerID, Username: "today", Status: models.UserStatusActive}).Error)
	require.NoError(t, DB.Create(&models.LicenseUser{UserID: "user-yesterday", AppID: ownerID, Username: "yesterday", Status: models.UserStatusActive}).Error)
	require.NoError(t, DB.Exec("UPDATE license_users SET created_at = ?, last_login_at = ? WHERE user_id = ?",
		now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"), "user-today").Error)
	require.NoError(t, DB.Exec("UPDATE license_users SET created_at = ? WHERE user_id = ?",
		yesterday.Format("2006-01-02 15:04:05"), "user-yesterday").Error)
	require.NoError(t, DB.Create(&models.Session{SessionID: "session-online", AppID: ownerID, UserID: "user-today", Status: models.SessionStatusOnline, LastHeartbeatAt: now}).Error)

	stats, err := GetDashboardStats(ownerID)
	require.NoError(t, err)

	require.Equal(t, int64(2), stats.TotalApps)
	require.Equal(t, int64(1), stats.ActiveApps)
	require.Equal(t, int64(2), stats.TotalUsers)
	require.Equal(t, int64(1), stats.OnlineUsers)
	require.Equal(t, int64(1), stats.TodayNewUsers)
	require.Equal(t, int64(1), stats.TodayActiveUsers)
	require.Equal(t, int64(1), stats.YesterdayNewUsers)
	require.Equal(t, float64(0), stats.UserGrowth)
	require.NotZero(t, stats.UpdatedAt)
	require.NotEmpty(t, cache.values[StatsCachePrefix+ownerID])

	require.NoError(t, DB.Create(&models.LicenseUser{UserID: "user-after-cache", AppID: ownerID, Username: "after", Status: models.UserStatusActive}).Error)
	cached, err := GetDashboardStats(ownerID)
	require.NoError(t, err)
	require.Equal(t, int64(2), cached.TotalUsers)
}

func TestRefreshDashboardStatsReplacesCachedValue(t *testing.T) {
	cache := setupStatsCacheTest(t)
	ownerID := "owner-refresh-stats"
	require.NoError(t, DB.Create(&models.App{AppID: ownerID, UserID: ownerID, Name: "Refresh", Status: "active"}).Error)
	require.NoError(t, DB.Create(&models.LicenseUser{UserID: "refresh-user", AppID: ownerID, Username: "refresh", Status: models.UserStatusActive}).Error)

	RefreshDashboardStats(ownerID)

	require.NotEmpty(t, cache.values[StatsCachePrefix+ownerID])
}
