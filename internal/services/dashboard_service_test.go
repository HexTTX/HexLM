package services

import (
	"errors"
	"testing"
	"time"

	"hexlm/database/models"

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
		&models.LicenseUser{},
		&models.Session{},
		&models.Order{},
		&models.Card{},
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

	users := []models.LicenseUser{
		{UserID: "user-dashboard-today-a", AppID: "app-dashboard-a", Username: "today_a", CreatedAt: now, LastLoginAt: dashboardTimePtr(now)},
		{UserID: "user-dashboard-today-b", AppID: "app-dashboard-b", Username: "today_b", CreatedAt: now},
		{UserID: "user-dashboard-yesterday", AppID: "app-dashboard-a", Username: "yesterday", CreatedAt: yesterday, LastLoginAt: dashboardTimePtr(now.Add(-time.Hour))},
		{UserID: "user-dashboard-old", AppID: "app-dashboard-b", Username: "old", CreatedAt: now.AddDate(0, 0, -3)},
		{UserID: "user-dashboard-other", AppID: "app-dashboard-other", Username: "other", CreatedAt: now, LastLoginAt: dashboardTimePtr(now)},
	}
	require.NoError(t, db.Create(&users).Error)

	sessions := []models.Session{
		{SessionID: "session-dashboard-online-a", AppID: "app-dashboard-a", UserID: "user-dashboard-today-a", SessionToken: "token-dashboard-online-a", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-30 * time.Second)},
		{SessionID: "session-dashboard-online-a-duplicate", AppID: "app-dashboard-a", UserID: "user-dashboard-today-a", SessionToken: "token-dashboard-online-a-duplicate", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-20 * time.Second)},
		{SessionID: "session-dashboard-online-b", AppID: "app-dashboard-a", UserID: "user-dashboard-yesterday", SessionToken: "token-dashboard-online-b", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-90 * time.Second)},
		{SessionID: "session-dashboard-stale", AppID: "app-dashboard-b", UserID: "user-dashboard-old", SessionToken: "token-dashboard-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)},
		{SessionID: "session-dashboard-other", AppID: "app-dashboard-other", UserID: "user-dashboard-other", SessionToken: "token-dashboard-other", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}
	require.NoError(t, db.Create(&sessions).Error)

	stats, err := service.GetDashboardStats("owner-dashboard", now)

	require.NoError(t, err)
	require.Equal(t, int64(2), stats.TotalApps)
	require.Equal(t, int64(1), stats.ActiveApps)
	require.Equal(t, int64(4), stats.TotalUsers)
	require.Equal(t, int64(2), stats.OnlineUsers)
	require.Equal(t, int64(2), stats.TodayNewUsers)
	require.Equal(t, int64(2), stats.TodayActiveUsers)
	require.Equal(t, int64(1), stats.YesterdayNewUsers)
	require.Equal(t, 100.0, stats.UserGrowth)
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

func TestDashboardServiceGetDashboardStatsV2(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	yesterday := now.AddDate(0, 0, -1)

	apps := []models.App{
		{AppID: "app-dashboard-v2-a", UserID: "owner-dashboard-v2", Name: "App A", Status: "active"},
		{AppID: "app-dashboard-v2-b", UserID: "owner-dashboard-v2", Name: "App B", Status: "inactive"},
		{AppID: "app-dashboard-v2-other", UserID: "other-owner", Name: "Other App", Status: "active"},
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&apps).Error)

	users := []models.LicenseUser{
		{UserID: "user-dashboard-v2-a", AppID: "app-dashboard-v2-a", Username: "v2_a", CreatedAt: now, LastLoginAt: dashboardTimePtr(now)},
		{UserID: "user-dashboard-v2-b", AppID: "app-dashboard-v2-a", Username: "v2_b", CreatedAt: yesterday, LastLoginAt: dashboardTimePtr(yesterday)},
		{UserID: "user-dashboard-v2-c", AppID: "app-dashboard-v2-b", Username: "v2_c", CreatedAt: now},
		{UserID: "user-dashboard-v2-other", AppID: "app-dashboard-v2-other", Username: "v2_other", CreatedAt: now, LastLoginAt: dashboardTimePtr(now)},
	}
	require.NoError(t, db.Create(&users).Error)

	sessions := []models.Session{
		{SessionID: "session-dashboard-v2-online", AppID: "app-dashboard-v2-a", UserID: "user-dashboard-v2-a", SessionToken: "token-dashboard-v2-online", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-30 * time.Second)},
		{SessionID: "session-dashboard-v2-stale", AppID: "app-dashboard-v2-a", UserID: "user-dashboard-v2-b", SessionToken: "token-dashboard-v2-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)},
		{SessionID: "session-dashboard-v2-offline", AppID: "app-dashboard-v2-b", UserID: "user-dashboard-v2-c", SessionToken: "token-dashboard-v2-offline", Status: models.SessionStatusOffline, LastHeartbeatAt: now},
		{SessionID: "session-dashboard-v2-other", AppID: "app-dashboard-v2-other", UserID: "user-dashboard-v2-other", SessionToken: "token-dashboard-v2-other", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}
	require.NoError(t, db.Create(&sessions).Error)

	orders := []models.Order{
		{OrderID: "order-dashboard-v2-paid-alipay", AppID: "app-dashboard-v2-a", OrderNo: "ORD-DASHBOARD-V2-1", Status: models.OrderStatusPaid, PaymentMethod: models.PaymentMethodAlipay, TotalAmount: 100, CreatedAt: now, PaidAt: dashboardTimePtr(now)},
		{OrderID: "order-dashboard-v2-completed-alipay", AppID: "app-dashboard-v2-a", OrderNo: "ORD-DASHBOARD-V2-2", Status: models.OrderStatusCompleted, PaymentMethod: models.PaymentMethodAlipay, TotalAmount: 50, CreatedAt: now, PaidAt: dashboardTimePtr(now)},
		{OrderID: "order-dashboard-v2-delivered-wechat", AppID: "app-dashboard-v2-b", OrderNo: "ORD-DASHBOARD-V2-3", Status: models.OrderStatusDelivered, PaymentMethod: models.PaymentMethodWechat, TotalAmount: 30, CreatedAt: yesterday, PaidAt: dashboardTimePtr(yesterday)},
		{OrderID: "order-dashboard-v2-pending", AppID: "app-dashboard-v2-a", OrderNo: "ORD-DASHBOARD-V2-4", Status: models.OrderStatusPending, PaymentMethod: models.PaymentMethodWechat, TotalAmount: 20, CreatedAt: now},
		{OrderID: "order-dashboard-v2-other", AppID: "app-dashboard-v2-other", OrderNo: "ORD-DASHBOARD-V2-5", Status: models.OrderStatusCompleted, PaymentMethod: models.PaymentMethodAlipay, TotalAmount: 999, CreatedAt: now, PaidAt: dashboardTimePtr(now)},
	}
	require.NoError(t, db.Create(&orders).Error)

	cards := []models.Card{
		{CardID: "card-dashboard-v2-unused", AppID: "app-dashboard-v2-a", Code: "CARD-DASHBOARD-V2-1", Type: "month", Status: models.CardStatusUnused},
		{CardID: "card-dashboard-v2-bound-today", AppID: "app-dashboard-v2-a", Code: "CARD-DASHBOARD-V2-2", Type: "month", Status: models.CardStatusBound, UpdatedAt: now},
		{CardID: "card-dashboard-v2-recharged-yesterday", AppID: "app-dashboard-v2-b", Code: "CARD-DASHBOARD-V2-3", Type: "month", Status: models.CardStatusRecharged, UpdatedAt: yesterday},
		{CardID: "card-dashboard-v2-other", AppID: "app-dashboard-v2-other", Code: "CARD-DASHBOARD-V2-4", Type: "month", Status: models.CardStatusUnused},
	}
	require.NoError(t, db.Create(&cards).Error)

	logs := []models.LoginLog{
		{AppID: "app-dashboard-v2-a", UserID: "user-dashboard-v2-a", Username: "v2_a", CreatedAt: now},
		{AppID: "app-dashboard-v2-b", UserID: "user-dashboard-v2-b", Username: "v2_b", CreatedAt: yesterday},
		{AppID: "app-dashboard-v2-other", UserID: "user-dashboard-v2-other", Username: "v2_other", CreatedAt: now},
	}
	require.NoError(t, db.Create(&logs).Error)

	stats, err := service.GetDashboardStatsV2("owner-dashboard-v2", now)
	require.NoError(t, err)

	require.Equal(t, int64(2), stats.TotalApps)
	require.Equal(t, int64(1), stats.ActiveApps)
	require.Equal(t, int64(3), stats.TotalUsers)
	require.Equal(t, int64(1), stats.OnlineUsers)
	require.Equal(t, int64(2), stats.TodayNewUsers)
	require.Equal(t, int64(1), stats.TodayActiveUsers)
	require.Equal(t, int64(4), stats.TotalOrders)
	require.Equal(t, int64(3), stats.TodayOrders)
	require.Equal(t, int64(1), stats.PendingOrders)
	require.Equal(t, 180.0, stats.TotalRevenue)
	require.Equal(t, 50.0, stats.TodayRevenue)
	require.Equal(t, int64(3), stats.TotalCards)
	require.Equal(t, int64(1), stats.UnusedCards)
	require.Equal(t, int64(2), stats.UsedCards)
	require.Equal(t, int64(1), stats.TodayUsedCards)
	require.Equal(t, int64(2), stats.ActiveSessions)
	require.Equal(t, int64(1), stats.TodayLogins)

	channelStats := map[string]ChannelStat{}
	for _, item := range stats.ChannelStats {
		channelStats[item.ChannelCode] = item
	}
	require.Len(t, channelStats, 2)
	require.Equal(t, ChannelStat{ChannelCode: models.PaymentMethodAlipay, TotalAmount: 150, TodayAmount: 150, TotalCount: 2, TodayCount: 2}, channelStats[models.PaymentMethodAlipay])
	require.Equal(t, ChannelStat{ChannelCode: models.PaymentMethodWechat, TotalAmount: 30, TodayAmount: 0, TotalCount: 1, TodayCount: 0}, channelStats[models.PaymentMethodWechat])
}

func TestDashboardServiceGetDashboardStatsV2ReturnsErrorWhenAggregateQueryFails(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  "app-dashboard-v2-query-error",
		UserID: "owner-dashboard-v2-query-error",
		Name:   "Query Error App",
		Status: "active",
	}).Error)

	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("dashboard-v2-license-user-query-failure", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "license_users" {
			_ = tx.AddError(errors.New("license user aggregate unavailable"))
		}
	}))

	_, err := service.GetDashboardStatsV2("owner-dashboard-v2-query-error", time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC))
	require.Error(t, err)
}

func TestDashboardRegionName(t *testing.T) {
	tests := []struct {
		name   string
		result IPRegionResult
		scope  string
		want   string
	}{
		{name: "international country", result: IPRegionResult{Country: "美国"}, scope: "international", want: "美国"},
		{name: "international unknown", result: IPRegionResult{}, scope: "international", want: "未知"},
		{name: "domestic province", result: IPRegionResult{Country: "中国", Province: "广东省"}, scope: "domestic", want: "广东省"},
		{name: "domestic unknown province", result: IPRegionResult{Country: "中国"}, scope: "domestic", want: "未知"},
		{name: "domestic overseas", result: IPRegionResult{Country: "美国"}, scope: "domestic", want: "海外"},
		{name: "domestic unknown country", result: IPRegionResult{}, scope: "domestic", want: "未知"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, dashboardRegionName(tt.result, tt.scope))
		})
	}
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
		{AppID: "app-dashboard-realtime-a", UserID: "owner-dashboard-realtime", Name: "App A", Status: "active", HeartbeatInterval: 30},
		{AppID: "app-dashboard-realtime-b", UserID: "owner-dashboard-realtime", Name: "App B", Status: "active", HeartbeatInterval: 90},
		{AppID: "app-dashboard-realtime-inactive", UserID: "owner-dashboard-realtime", Name: "Inactive App", Status: "inactive", HeartbeatInterval: 30},
		{AppID: "app-dashboard-realtime-other", UserID: "other-owner", Name: "Other App", Status: "active", HeartbeatInterval: 30},
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&apps).Error)

	sessions := []models.Session{
		{SessionID: "session-dashboard-realtime-a-online", AppID: "app-dashboard-realtime-a", UserID: "user-realtime-a", SessionToken: "token-dashboard-realtime-a-online", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-50 * time.Second)},
		{SessionID: "session-dashboard-realtime-a-stale", AppID: "app-dashboard-realtime-a", UserID: "user-realtime-b", SessionToken: "token-dashboard-realtime-a-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-70 * time.Second)},
		{SessionID: "session-dashboard-realtime-b-online", AppID: "app-dashboard-realtime-b", UserID: "user-realtime-c", SessionToken: "token-dashboard-realtime-b-online", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-100 * time.Second)},
		{SessionID: "session-dashboard-realtime-inactive", AppID: "app-dashboard-realtime-inactive", UserID: "user-realtime-d", SessionToken: "token-dashboard-realtime-inactive", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-dashboard-realtime-other", AppID: "app-dashboard-realtime-other", UserID: "user-realtime-other", SessionToken: "token-dashboard-realtime-other", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}
	require.NoError(t, db.Create(&sessions).Error)

	stats, err := service.GetRealtimeStats("owner-dashboard-realtime", now)

	require.NoError(t, err)
	require.Equal(t, int64(2), stats.OnlineUsers)
	require.Len(t, stats.AppStats, 2)
	require.Equal(t, AppOnlineStats{AppID: "app-dashboard-realtime-a", AppName: "App A", OnlineCount: 1}, stats.AppStats[0])
	require.Equal(t, AppOnlineStats{AppID: "app-dashboard-realtime-b", AppName: "App B", OnlineCount: 1}, stats.AppStats[1])
}

func TestDashboardServiceGetFinanceStatsReturnsErrorWhenAggregateQueryFails(t *testing.T) {
	db := setupDashboardServiceTestDB(t)
	service := NewDashboardService(db)

	require.NoError(t, db.Callback().Row().Before("gorm:row").Register("dashboard-finance-order-query-failure", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "orders" {
			_ = tx.AddError(errors.New("order aggregate unavailable"))
		}
	}))

	_, err := service.GetFinanceStats([]string{"app-dashboard-finance-query-error"}, "24h", time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC))
	require.Error(t, err)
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

	_, err = service.GetDashboardStatsV2("owner-dashboard-aggregate-single-connection", now)
	require.NoError(t, err)
	_, err = service.GetUserStats([]string{appID}, "24h", now)
	require.NoError(t, err)
	_, err = service.GetFinanceStats([]string{appID}, "24h", now)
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
	require.NoError(t, db.Create(&models.Order{
		OrderID: "order-dashboard-trends", AppID: appID, OrderNo: "ORD-DASHBOARD-TRENDS", Status: models.OrderStatusCompleted,
		TotalAmount: 42, PaidAt: dashboardTimePtr(now.Add(-10 * time.Minute)), CreatedAt: now.Add(-10 * time.Minute),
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

	finance, err := service.GetFinanceTrends([]string{appID}, "1h", now)
	require.NoError(t, err)
	var revenue float64
	var orders int64
	for _, point := range finance.Points {
		revenue += point.Revenue
		orders += point.Orders
	}
	require.Equal(t, 42.0, revenue)
	require.Equal(t, int64(1), orders)
}

func dashboardTimePtr(t time.Time) *time.Time {
	return &t
}
