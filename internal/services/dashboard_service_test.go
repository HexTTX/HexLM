/******************************************************************************
 *  File: internal/services/dashboard_service_test.go
 *  Description: Unit tests for dashboard_service module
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
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupDashboardServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.EndUser{},
		&models.Session{},
		&models.LoginLog{},
	))
	return db
}

func TestDashboardServiceGetDashboardStatsNoApps(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)

	stats, err := service.GetDashboardStats("owner-empty", time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC))

	require.NoError(t, err)
	require.Equal(t, DashboardStats{}, stats)
}

func TestDashboardServiceGetDashboardStats(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	yesterday := now.AddDate(0, 0, -1)

	apps := []models.App{
		{AppID: "app-dashboard-a", UserID: "owner-dashboard", Name: "App A", Status: "active"},
		{AppID: "app-dashboard-b", UserID: "owner-dashboard", Name: "App B", Status: "inactive"},
		{AppID: "app-dashboard-other", UserID: "other-owner", Name: "Other App", Status: "active"},
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&apps).Error)

	users := []models.EndUser{
		{EndUserID: "user-dashboard-today-a", AppID: "app-dashboard-a", Mode: models.EndUserModeAccount, CreatedAt: now, LastSeenAt: dashboardTimePtr(now)},
		{EndUserID: "user-dashboard-today-b", AppID: "app-dashboard-b", Mode: models.EndUserModeAccount, CreatedAt: now},
		{EndUserID: "user-dashboard-yesterday", AppID: "app-dashboard-a", Mode: models.EndUserModeAccount, CreatedAt: yesterday, LastSeenAt: dashboardTimePtr(now.Add(-time.Hour))},
		{EndUserID: "user-dashboard-old", AppID: "app-dashboard-b", Mode: models.EndUserModeAccount, CreatedAt: now.AddDate(0, 0, -3)},
		{EndUserID: "user-dashboard-other", AppID: "app-dashboard-other", Mode: models.EndUserModeAccount, CreatedAt: now, LastSeenAt: dashboardTimePtr(now)},
	}
	require.NoError(t, db.Create(&users).Error)

	sessions := []models.Session{
		{SessionID: "session-dashboard-online-a", AppID: "app-dashboard-a", UserID: "user-dashboard-today-a", SessionToken: "token-dashboard-online-a", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-30 * time.Second)},
		{SessionID: "session-dashboard-online-a-duplicate", AppID: "app-dashboard-a", UserID: "user-dashboard-today-a", SessionToken: "token-dashboard-online-a-duplicate", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-20 * time.Second)},
		{SessionID: "session-dashboard-online-b", AppID: "app-dashboard-a", UserID: "user-dashboard-yesterday", SessionToken: "token-dashboard-online-b", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-90 * time.Second)},
		{SessionID: "session-dashboard-stale", AppID: "app-dashboard-b", UserID: "user-dashboard-old", SessionToken: "token-dashboard-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-5 * time.Minute)},
		{SessionID: "session-dashboard-other", AppID: "app-dashboard-other", UserID: "user-dashboard-other", SessionToken: "token-dashboard-other", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}
	seedTerminalSessions(t, useSessionStore(t), sessions...)

	stats, err := service.GetDashboardStats("owner-dashboard", now)

	require.NoError(t, err)
	require.Equal(t, int64(2), stats.TotalApps)
	require.Equal(t, int64(1), stats.ActiveApps)
	require.Equal(t, int64(4), stats.TotalUsers)
	require.Equal(t, int64(2), stats.OnlineUsers)
	// Who was online a day ago is not kept, so there is nothing to compare with.
	require.Zero(t, stats.OnlineChange)
	require.Equal(t, int64(2), stats.TodayNewUsers)
	require.Equal(t, int64(2), stats.TodayActiveUsers)
	require.Equal(t, int64(1), stats.YesterdayNewUsers)
	require.Equal(t, 100.0, stats.UserGrowth)
}

func TestDashboardServiceGetDashboardStatsUsesBusinessTimezone(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)
	appID, ownerID := "app-dashboard-biztime", "owner-dashboard-biztime"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: appID, UserID: ownerID, Name: "Business time", Status: "active"}).Error)
	createdAt := time.Date(2026, 5, 15, 23, 30, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.EndUser{EndUserID: "user-dashboard-biztime", AppID: appID, Mode: models.EndUserModeAccount, CreatedAt: createdAt}).Error)

	stats, err := service.GetDashboardStats(ownerID, time.Date(2026, 5, 16, 0, 30, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.TodayNewUsers)
	require.Equal(t, biztime.ToBizDateStr(createdAt), "2026-05-16")
}

func TestDashboardServiceGetDashboardStatsAvoidsConnectionWaitWithSingleSQLiteConnection(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	require.NoError(t, db.Create(&models.App{
		AppID: "app-dashboard-single-connection", UserID: "owner-dashboard-single-connection", Name: "Single connection", Status: "active",
	}).Error)

	_, err = NewDashboardService(db).GetDashboardStats("owner-dashboard-single-connection", time.Now())
	require.NoError(t, err)
	require.Zero(t, sqlDB.Stats().WaitCount)
}

func TestDashboardRegionName(t *testing.T) {
	tests := []struct {
		name     string
		result   IPRegionResult
		scope    string
		province string
		want     string
	}{
		{name: "international country", result: IPRegionResult{Country: "美国"}, scope: "international", want: "美国"},
		{name: "international unknown", result: IPRegionResult{}, scope: "international", want: "未知"},
		{name: "domestic province", result: IPRegionResult{Country: "中国", Province: "广东省"}, scope: "domestic", want: "广东省"},
		{name: "domestic unknown province", result: IPRegionResult{Country: "中国"}, scope: "domestic", want: "未知"},
		{name: "domestic overseas", result: IPRegionResult{Country: "美国"}, scope: "domestic", want: "海外"},
		{name: "domestic unknown country", result: IPRegionResult{}, scope: "domestic", want: "未知"},
		{name: "domestic city within province", result: IPRegionResult{Country: "中国", Province: "广西壮族自治区", City: "来宾市"}, scope: "domestic", province: "广西省", want: "来宾市"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, dashboardRegionName(tt.result, tt.scope, tt.province))
		})
	}
}

func TestDashboardProvinceMatches(t *testing.T) {
	require.True(t, dashboardProvinceMatches("广西壮族自治区", "广西省"))
	require.True(t, dashboardProvinceMatches("广西", "广西"))
	require.False(t, dashboardProvinceMatches("广东省", "广西"))
}

func TestDashboardRegionItemsWithLimitIncludesAllCities(t *testing.T) {
	items := dashboardRegionItemsWithLimit(map[string]int64{"来宾市": 3, "南宁市": 1}, 4, 0)

	require.Len(t, items, 2)
	require.Equal(t, "来宾市", items[0].Name)
	require.Equal(t, int64(3), items[0].Count)
}

func TestDashboardRegionItemsSortAndRoundPercent(t *testing.T) {
	items := dashboardRegionItems(map[string]int64{"广东省": 3, "海外": 1}, 4)

	require.Equal(t, []RegionItem{
		{Name: "广东省", Count: 3, Percent: 75},
		{Name: "海外", Count: 1, Percent: 25},
	}, items)
}

func TestDashboardServiceGetRealtimeStats(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	apps := []models.App{
		{AppID: "app-dashboard-realtime-a", UserID: "owner-dashboard-realtime", Name: "App A", Status: "active"},
		{AppID: "app-dashboard-realtime-b", UserID: "owner-dashboard-realtime", Name: "App B", Status: "active"},
		{AppID: "app-dashboard-realtime-inactive", UserID: "owner-dashboard-realtime", Name: "Inactive App", Status: "inactive"},
		{AppID: "app-dashboard-realtime-other", UserID: "other-owner", Name: "Other App", Status: "active"},
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&apps).Error)
	require.NoError(t, db.Create([]models.EndUser{
		{EndUserID: "user-realtime-a", AppID: "app-dashboard-realtime-a", Mode: models.EndUserModeAccount},
		{EndUserID: "user-realtime-b", AppID: "app-dashboard-realtime-a", Mode: models.EndUserModeAccount},
		{EndUserID: "user-realtime-c", AppID: "app-dashboard-realtime-b", Mode: models.EndUserModeAccount},
		{EndUserID: "user-realtime-d", AppID: "app-dashboard-realtime-inactive", Mode: models.EndUserModeAccount},
		{EndUserID: "user-realtime-other", AppID: "app-dashboard-realtime-other", Mode: models.EndUserModeAccount},
	}).Error)

	// With the default 120-second heartbeat a session stays online for four minutes after its last beat.
	sessions := []models.Session{
		{SessionID: "session-dashboard-realtime-a-online", AppID: "app-dashboard-realtime-a", UserID: "user-realtime-a", SessionToken: "token-dashboard-realtime-a-online", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-50 * time.Second)},
		{SessionID: "session-dashboard-realtime-a-stale", AppID: "app-dashboard-realtime-a", UserID: "user-realtime-b", SessionToken: "token-dashboard-realtime-a-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-250 * time.Second)},
		{SessionID: "session-dashboard-realtime-b-online", AppID: "app-dashboard-realtime-b", UserID: "user-realtime-c", SessionToken: "token-dashboard-realtime-b-online", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-100 * time.Second)},
		{SessionID: "session-dashboard-realtime-inactive", AppID: "app-dashboard-realtime-inactive", UserID: "user-realtime-d", SessionToken: "token-dashboard-realtime-inactive", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-dashboard-realtime-other", AppID: "app-dashboard-realtime-other", UserID: "user-realtime-other", SessionToken: "token-dashboard-realtime-other", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}
	seedTerminalSessions(t, useSessionStore(t), sessions...)

	stats, err := service.GetRealtimeStats("owner-dashboard-realtime", now)

	require.NoError(t, err)
	require.Equal(t, int64(2), stats.OnlineUsers)
	require.Len(t, stats.AppStats, 2)
	require.Equal(t, AppOnlineStats{AppID: "app-dashboard-realtime-a", AppName: "App A", OnlineCount: 1}, stats.AppStats[0])
	require.Equal(t, AppOnlineStats{AppID: "app-dashboard-realtime-b", AppName: "App B", OnlineCount: 1}, stats.AppStats[1])
}

func TestDashboardAggregatesAvoidConnectionWaitWithSingleSQLiteConnection(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	now := time.Now()
	appID := "app-dashboard-aggregate-single-connection"
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: "owner-dashboard-aggregate-single-connection", Name: "Aggregate", Status: "active"}).Error)
	service := NewDashboardService(db)

	_, err = service.GetUserStats([]string{appID}, "24h", now)
	require.NoError(t, err)
	_, err = service.GetTrends([]string{appID}, "24h", now)
	require.NoError(t, err)
	require.Zero(t, sqlDB.Stats().WaitCount)
}

func TestDashboardServiceGetTrendsSupportsSQLite(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	appID := "app-dashboard-trends"

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: "owner-dashboard-trends", Name: "Trends", Status: "active",
	}).Error)
	require.NoError(t, db.Create(&models.LoginLog{
		AppID: appID, UserID: "user-dashboard-trends", Username: "trend-user", IP: "192.0.2.10", CreatedAt: now.Add(-10 * time.Minute),
	}).Error)

	trends, err := service.GetTrends([]string{appID}, "1h", now)
	require.NoError(t, err)
	var requests, users, ips int64
	for _, point := range trends.Points {
		requests += point.Requests
		users += point.Users
		ips += point.IPs
	}
	require.Equal(t, int64(1), requests)
	require.Equal(t, int64(1), users)
	require.Equal(t, int64(1), ips)
}

func dashboardTimePtr(t time.Time) *time.Time {
	return &t
}

func TestDashboardServiceGetUserStatsCountsIdentities(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.EndUser{
		{EndUserID: "stats-new-active", AppID: "app-stats", Mode: models.EndUserModeAccount, CreatedAt: now.Add(-time.Hour), LastSeenAt: dashboardTimePtr(now.Add(-time.Minute))},
		{EndUserID: "stats-old-active", AppID: "app-stats", Mode: models.EndUserModeOneCard, CreatedAt: now.AddDate(0, 0, -10), LastSeenAt: dashboardTimePtr(now.Add(-2 * time.Hour))},
		{EndUserID: "stats-old-idle", AppID: "app-stats", Mode: models.EndUserModeOneCard, CreatedAt: now.AddDate(0, 0, -10), LastSeenAt: dashboardTimePtr(now.AddDate(0, 0, -3))},
		{EndUserID: "stats-other-line", AppID: "app-other", Mode: models.EndUserModeOneCard, CreatedAt: now, LastSeenAt: dashboardTimePtr(now)},
	}).Error)
	seedTerminalSessions(t, useSessionStore(t), models.Session{SessionID: "stats-online", AppID: "app-stats", UserID: "stats-old-active", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-time.Minute)})

	stats, err := service.GetUserStats([]string{"app-stats"}, "24h", now)
	require.NoError(t, err)
	require.Equal(t, UserStatsResponse{TotalUsers: 3, ActiveUsers: 2, NewUsers: 1, OnlineUsers: 1}, stats)
}

func TestDashboardQueriesHandleMixedTimezoneOffsetsOnSQLite(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)
	bizLoc := biztime.GetBizLocation()
	appID, ownerID := "app-dashboard-mixed-tz", "owner-dashboard-mixed-tz"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Mixed TZ", Status: "active",
	}).Error)

	// now = 2026-05-15 18:00+08:00 == 2026-05-15 10:00:00Z.
	// Store timestamps with BOTH +08:00 (Beijing local) and +00:00 (UTC) offsets.
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	todayLateBiz := time.Date(2026, 5, 15, 17, 30, 0, 0, bizLoc) // 09:30Z: inside 1h and today
	todayEarlyUTC := time.Date(2026, 5, 15, 9, 45, 0, 0, time.UTC)
	yesterdayLateBiz := time.Date(2026, 5, 14, 22, 0, 0, 0, bizLoc) // 14:00Z on May 14

	require.NoError(t, db.Create(&[]models.EndUser{
		{EndUserID: "u-biz-today", AppID: appID, Mode: models.EndUserModeAccount, CreatedAt: todayLateBiz, LastSeenAt: dashboardTimePtr(todayLateBiz)},
		{EndUserID: "u-utc-today", AppID: appID, Mode: models.EndUserModeAccount, CreatedAt: todayEarlyUTC, LastSeenAt: dashboardTimePtr(todayEarlyUTC)},
		{EndUserID: "u-biz-yesterday", AppID: appID, Mode: models.EndUserModeAccount, CreatedAt: yesterdayLateBiz},
	}).Error)
	require.NoError(t, db.Create(&[]models.LoginLog{
		{AppID: appID, UserID: "u-biz-today", Username: "a", IP: "192.0.2.1", CreatedAt: todayLateBiz},
		{AppID: appID, UserID: "u-utc-today", Username: "b", IP: "192.0.2.2", CreatedAt: todayEarlyUTC},
		{AppID: appID, UserID: "u-biz-yesterday", Username: "c", IP: "192.0.2.3", CreatedAt: yesterdayLateBiz},
	}).Error)
	useSessionStore(t)

	original := ipRegionServices
	ipRegionServices = newIPRegionRegistry(func() (*IPRegionService, error) {
		return newIPRegionService(&fakeIPRegionLookup{regions: map[string]string{
			"192.0.2.1": "中国|广东省|广州市|电信|CN",
			"192.0.2.2": "中国|浙江省|杭州市|电信|CN",
			"192.0.2.3": "中国|北京市|北京市|电信|CN",
		}}), nil
	})
	require.NoError(t, ipRegionServices.Init())
	t.Cleanup(func() { ipRegionServices = original })

	dashStats, err := service.GetDashboardStats(ownerID, now)
	require.NoError(t, err)
	require.EqualValues(t, 2, dashStats.TodayNewUsers)
	require.EqualValues(t, 2, dashStats.TodayActiveUsers)
	require.EqualValues(t, 1, dashStats.YesterdayNewUsers)

	trends1h, err := service.GetTrends([]string{appID}, "1h", now)
	require.NoError(t, err)
	require.Equal(t, [3]int64{2, 2, 2}, trendTotals(t, trends1h, nil))

	regions1h, err := service.GetRegionDistribution([]string{appID}, "1h", "domestic", now)
	require.NoError(t, err)
	require.EqualValues(t, 2, regions1h.Total)

	userStats1h, err := service.GetUserStats([]string{appID}, "1h", now)
	require.NoError(t, err)
	require.EqualValues(t, 3, userStats1h.TotalUsers)
	require.EqualValues(t, 2, userStats1h.NewUsers)
	require.EqualValues(t, 2, userStats1h.ActiveUsers)
}
