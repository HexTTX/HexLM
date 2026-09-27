/******************************************************************************
 *  File: api/dashboard_owner_data_coverage_test.go
 *  Description: Supplementary coverage tests for dashboard_owner_data
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDashboardHandlersReturnScopedStatisticsForOwner(t *testing.T) {
	db := setupDashboardHandlerCoverageEnv(t)
	require.NoError(t, db.AutoMigrate(
		&models.EndUser{},
		&models.Session{},
		&models.LoginLog{},
		&models.Order{},
	))

	const (
		ownerID = "dashboard-data-owner"
		ownedID = "dashboard-data-owned"
		otherID = "dashboard-data-other"
	)
	now := time.Now().UTC().Truncate(time.Second)

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create([]models.App{
		{AppID: ownedID, UserID: ownerID, Name: "Owned dashboard app", Status: "active", HeartbeatInterval: 60},
		{AppID: otherID, UserID: "another-dashboard-owner", Name: "Other dashboard app", Status: "active", HeartbeatInterval: 60},
	}).Error)
	require.NoError(t, db.Create([]models.EndUser{
		{EndUserID: "dashboard-data-user", AppID: ownedID, Mode: models.EndUserModeAccount, CreatedAt: now, LastSeenAt: dashboardOwnerTimePtr(now.Add(-30 * time.Second))},
		{EndUserID: "dashboard-data-other-user", AppID: otherID, Mode: models.EndUserModeAccount, CreatedAt: now, LastSeenAt: dashboardOwnerTimePtr(now.Add(-30 * time.Second))},
	}).Error)
	require.NoError(t, db.Create([]models.Session{
		{SessionID: "dashboard-data-session", AppID: ownedID, UserID: "dashboard-data-user", SessionToken: "dashboard-data-token", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-30 * time.Second)},
		{SessionID: "dashboard-data-other-session", AppID: otherID, UserID: "dashboard-data-other-user", SessionToken: "dashboard-data-other-token", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-30 * time.Second)},
	}).Error)
	require.NoError(t, db.Create([]models.LoginLog{
		{AppID: ownedID, UserID: "dashboard-data-user", Username: "owned-user", IP: "192.0.2.10", CreatedAt: now.Add(-5 * time.Minute)},
		{AppID: otherID, UserID: "dashboard-data-other-user", Username: "other-user", IP: "192.0.2.11", CreatedAt: now.Add(-5 * time.Minute)},
	}).Error)
	paidAt := now.Add(-5 * time.Minute)
	require.NoError(t, db.Create([]models.Order{
		{OrderID: "dashboard-data-paid", OrderNo: "DASHBOARD-DATA-PAID", AppID: ownedID, Status: models.OrderStatusCompleted, TotalAmount: 42, CreatedAt: paidAt, PaidAt: &paidAt},
		{OrderID: "dashboard-data-pending", OrderNo: "DASHBOARD-DATA-PENDING", AppID: ownedID, Status: models.OrderStatusPending, TotalAmount: 7, CreatedAt: now.Add(-4 * time.Minute)},
		{OrderID: "dashboard-data-other-paid", OrderNo: "DASHBOARD-DATA-OTHER", AppID: otherID, Status: models.OrderStatusCompleted, TotalAmount: 99, CreatedAt: paidAt, PaidAt: &paidAt},
	}).Error)

	stats := dashboardOwnerResponse(t, GetDashboardStats, "/dashboard/stats", ownerID)
	require.Equal(t, float64(1), stats["total_apps"])
	require.Equal(t, float64(1), stats["active_apps"])
	require.Equal(t, float64(1), stats["total_users"])
	require.Equal(t, float64(1), stats["online_users"])
	require.Equal(t, float64(1), stats["today_new_users"])
	require.Equal(t, float64(1), stats["today_active_users"])

	realtime := dashboardOwnerResponse(t, GetRealtimeStats, "/dashboard/realtime", ownerID)
	require.Equal(t, float64(1), realtime["online_users"])
	appStats := realtime["app_stats"].([]any)
	require.Len(t, appStats, 1)
	require.Equal(t, ownedID, appStats[0].(map[string]any)["app_id"])
	require.Equal(t, float64(1), appStats[0].(map[string]any)["online_count"])

	trends := dashboardOwnerResponse(t, GetStatsTrends, "/dashboard/trends?app_ids="+otherID+","+ownedID+"&period=1h", ownerID)
	var requests float64
	for _, point := range trends["points"].([]any) {
		requests += point.(map[string]any)["requests"].(float64)
	}
	require.Equal(t, float64(1), requests)

	users := dashboardOwnerResponse(t, GetUserStats, "/dashboard/users?app_ids="+otherID+","+ownedID+"&period=24h", ownerID)
	require.Equal(t, float64(1), users["total_users"])
	require.Equal(t, float64(1), users["active_users"])
	require.Equal(t, float64(1), users["new_users"])
	require.Equal(t, float64(1), users["online_users"])

	finance := dashboardOwnerResponse(t, GetFinanceStats, "/dashboard/finance?app_ids="+otherID+","+ownedID+"&period=24h", ownerID)
	require.Equal(t, float64(42), finance["revenue"])
	require.Equal(t, float64(2), finance["order_count"])
	require.Equal(t, float64(1), finance["paid_count"])
	require.Equal(t, float64(1), finance["pending_count"])

	financeTrends := dashboardOwnerResponse(t, GetFinanceTrends, "/dashboard/finance/trends?app_ids="+otherID+","+ownedID+"&period=1h", ownerID)
	var revenue, orders float64
	for _, point := range financeTrends["points"].([]any) {
		item := point.(map[string]any)
		revenue += item["revenue"].(float64)
		orders += item["orders"].(float64)
	}
	require.Equal(t, float64(42), revenue)
	require.Equal(t, float64(1), orders)
}

func dashboardOwnerResponse(t *testing.T, handler func(*gin.Context), path, ownerID string) map[string]any {
	t.Helper()

	response := invokeDashboardHandler(handler, http.MethodGet, path, ownerID)
	require.Equal(t, http.StatusOK, response.Code)
	return decodeJSONBody(t, response)
}

func dashboardOwnerTimePtr(value time.Time) *time.Time {
	return &value
}
