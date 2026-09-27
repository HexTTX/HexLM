/******************************************************************************
 *  File: internal/services/agent_portal_service_test.go
 *  Description: Unit tests for agent_portal_service module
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentPortalServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Agent{}, &models.LicenseUser{}, &models.Session{}, &models.Card{}, &models.SupplyOrder{}, &models.Order{}, &models.RedeemCode{}))
	return db
}

// seedAgentCard issues a card under an order credited to agentID; a non-empty redeemer marks it
// redeemed by that identity, which makes the identity one of the agent's customers.
func seedAgentCard(t *testing.T, db *gorm.DB, appID, agentID, cardID, redeemer string) {
	t.Helper()
	now := time.Now()
	order := models.Order{OrderID: "order-" + cardID, OrderNo: "ORD-" + cardID, AppID: appID, AgentID: &agentID, Source: models.OrderSourceWholesale, Status: models.OrderStatusDelivered}
	require.NoError(t, db.Create(&order).Error)
	card := models.RedeemCode{RedeemCodeID: cardID, PurchaseID: order.OrderID, AppID: appID, CodeHash: "hash-" + cardID, Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	if redeemer != "" {
		card.RedeemedByEndUserID, card.RedeemedAt = &redeemer, &now
	}
	require.NoError(t, db.Create(&card).Error)
}

func TestAgentPortalServiceListAuthorizedAppsFiltersAuthorizedAndEnabled(t *testing.T) {
	db := setupAgentPortalServiceTestDB(t)
	service := NewAgentPortalService(db)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", AuthorizedApps: models.StringArray{"app-enabled", "app-disabled", "app-other-owner"}}

	apps := []models.App{
		{AppID: "app-enabled", UserID: "owner-1", Name: "Enabled", Status: "active", AgentEnabled: true},
		{AppID: "app-disabled", UserID: "owner-1", Name: "Disabled", Status: "active", AgentEnabled: false},
		{AppID: "app-other-owner", UserID: "owner-2", Name: "Other Owner", Status: "active", AgentEnabled: true},
		{AppID: "app-not-authorized", UserID: "owner-1", Name: "Not Authorized", Status: "active", AgentEnabled: true},
	}
	for _, app := range apps {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	require.NoError(t, db.Model(&models.App{}).
		Where("app_id = ?", "app-disabled").
		Update("agent_enabled", false).Error)

	result, err := service.ListAuthorizedApps(agent)
	require.NoError(t, err)
	require.Len(t, result, 1)
	require.Equal(t, "app-enabled", result[0].AppID)
}

func TestAgentPortalServiceGetAuthorizedApp(t *testing.T) {
	db := setupAgentPortalServiceTestDB(t)
	service := NewAgentPortalService(db)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", AuthorizedApps: models.StringArray{"app-ok", "app-disabled"}}

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:              "app-ok",
		UserID:             "owner-1",
		Name:               "OK",
		Status:             "active",
		AgentEnabled:       true,
		DefaultUnbindQuota: 3,
	}).Error)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:        "app-disabled",
		UserID:       "owner-1",
		Name:         "Disabled",
		Status:       "active",
		AgentEnabled: false,
	}).Error)
	require.NoError(t, db.Model(&models.App{}).
		Where("app_id = ?", "app-disabled").
		Update("agent_enabled", false).Error)

	app, ok := service.GetAuthorizedApp(agent, "app-ok")
	require.True(t, ok)
	require.Equal(t, "app-ok", app.AppID)
	require.Equal(t, 3, app.DefaultUnbindQuota)

	_, ok = service.GetAuthorizedApp(agent, "app-disabled")
	require.False(t, ok)
	_, ok = service.GetAuthorizedApp(agent, "app-missing")
	require.False(t, ok)
}

func TestAgentPortalServiceBuildAppSummariesAggregatesUserCounts(t *testing.T) {
	db := setupAgentPortalServiceTestDB(t)
	service := NewAgentPortalService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", AuthorizedApps: models.StringArray{"app-1", "app-2"}}
	apps := []models.App{
		{AppID: "app-1", Name: "App 1", Status: "active", UserID: "owner-1", AgentEnabled: true},
		{AppID: "app-2", Name: "App 2", Status: "active", UserID: "owner-1", AgentEnabled: true},
	}
	for _, app := range apps {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}

	seedAgentCard(t, db, "app-1", "agent-1", "card-1", "user-1")
	seedAgentCard(t, db, "app-1", "agent-1", "card-2", "user-2")
	seedAgentCard(t, db, "app-1", "agent-1", "card-unredeemed", "")
	seedAgentCard(t, db, "app-2", "agent-1", "card-3", "user-3")
	seedAgentCard(t, db, "app-1", "agent-2", "card-4", "user-4")

	sessions := []models.Session{
		{SessionID: "session-1", AppID: "app-1", UserID: "user-1", SessionToken: "token-1", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-time.Minute)},
		{SessionID: "session-2", AppID: "app-1", UserID: "user-2", SessionToken: "token-2", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-10 * time.Minute)},
		{SessionID: "session-3", AppID: "app-2", UserID: "user-3", SessionToken: "token-3", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-2 * time.Minute)},
		{SessionID: "session-4", AppID: "app-1", UserID: "user-4", SessionToken: "token-4", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-time.Minute)},
	}
	for _, session := range sessions {
		require.NoError(t, db.Create(&session).Error)
	}

	summaries, err := service.BuildAppSummaries(agent, apps, now)
	require.NoError(t, err)
	require.Len(t, summaries, 2)
	require.Equal(t, int64(2), summaries[0].UserCount)
	require.Equal(t, int64(1), summaries[0].OnlineCount)
	require.Equal(t, int64(1), summaries[1].UserCount)
	require.Equal(t, int64(1), summaries[1].OnlineCount)
}

func TestAgentPortalServiceBuildAppSummariesReturnsErrorWhenAggregateQueryFails(t *testing.T) {
	db := setupAgentPortalServiceTestDB(t)
	service := NewAgentPortalService(db)
	agent := &models.Agent{AgentID: "agent-query-error", UserID: "owner-query-error", AuthorizedApps: models.StringArray{"app-query-error"}}
	apps := []models.App{{AppID: "app-query-error", Name: "Query Error App", Status: "active"}}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-query-error", UserID: agent.UserID, Name: "Query Error App", Status: "active", AgentEnabled: true,
	}).Error)

	require.NoError(t, db.Callback().Row().Before("gorm:row").Register("agent-summary-license-user-query-failure", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "redeem_codes" {
			_ = tx.AddError(errors.New("customer aggregate unavailable"))
		}
	}))

	_, err := service.BuildAppSummaries(agent, apps, time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC))
	require.Error(t, err)
}

func TestAgentPortalServiceGetDashboardStats(t *testing.T) {
	db := setupAgentPortalServiceTestDB(t)
	service := NewAgentPortalService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	lastMonth := now.AddDate(0, -1, 0)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", AuthorizedApps: models.StringArray{"app-1", "app-2"}}

	orders := []models.SupplyOrder{
		{OrderNo: "SUP-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "A", Status: models.SupplyOrderStatusCompleted, TotalPrice: 100, CreatedAt: now.Add(-time.Hour)},
		{OrderNo: "SUP-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "B", Status: models.SupplyOrderStatusPending, TotalPrice: 50, CreatedAt: now.Add(-2 * time.Hour)},
		{OrderNo: "SUP-3", UserID: "owner-1", AgentID: "agent-1", AppID: "app-2", ProductName: "C", Status: models.SupplyOrderStatusCompleted, TotalPrice: 20, CreatedAt: now.Add(-3 * time.Hour)},
		{OrderNo: "SUP-4", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "D", Status: models.SupplyOrderStatusCompleted, TotalPrice: 999, CreatedAt: lastMonth},
		{OrderNo: "SUP-5", UserID: "owner-1", AgentID: "agent-2", AppID: "app-1", ProductName: "E", Status: models.SupplyOrderStatusCompleted, TotalPrice: 500, CreatedAt: now},
		{OrderNo: "SUP-6", UserID: "owner-1", AgentID: "agent-1", AppID: "app-3", ProductName: "F", Status: models.SupplyOrderStatusCompleted, TotalPrice: 777, CreatedAt: now},
	}
	for _, order := range orders {
		require.NoError(t, db.Create(&order).Error)
	}

	seedAgentCard(t, db, "app-1", "agent-1", "card-1", "user-1")
	seedAgentCard(t, db, "app-1", "agent-1", "card-1b", "user-1")
	seedAgentCard(t, db, "app-1", "agent-1", "card-unredeemed", "")
	seedAgentCard(t, db, "app-2", "agent-1", "card-2", "user-2")
	seedAgentCard(t, db, "app-3", "agent-1", "card-other-line", "user-3")
	seedAgentCard(t, db, "app-1", "agent-2", "card-3", "user-9")

	stats, err := service.GetDashboardStats(agent, []string{"app-1", "app-2"}, now)
	require.NoError(t, err)
	require.Equal(t, 2, stats.AppCount)
	require.Equal(t, int64(4), stats.TotalOrders)
	require.Equal(t, int64(1), stats.PendingOrders)
	require.Equal(t, int64(3), stats.CompletedOrders)
	require.Equal(t, 120.0, stats.MonthSales)
	require.Equal(t, int64(2), stats.UserCount, "one customer per identity, on the agent's lines only")
	require.Equal(t, int64(4), stats.CardCount, "every card under the agent's orders, redeemed or not")
	require.Len(t, stats.RecentOrders, 4)
	require.Equal(t, "SUP-1", stats.RecentOrders[0].OrderNo)
}

func TestAgentPortalServiceGetDashboardStatsReturnsEmptyForNoAuthorizedApps(t *testing.T) {
	db := setupAgentPortalServiceTestDB(t)
	service := NewAgentPortalService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1"}

	require.NoError(t, db.Create(&models.SupplyOrder{
		OrderNo: "SUP-NO-ACCESS", UserID: agent.UserID, AgentID: agent.AgentID, AppID: "app-unassigned",
		ProductName: "Unassigned", Status: models.SupplyOrderStatusCompleted, TotalPrice: 100, CreatedAt: now,
	}).Error)

	stats, err := service.GetDashboardStats(agent, nil, now)
	require.NoError(t, err)
	require.Equal(t, 0, stats.AppCount)
	require.Zero(t, stats.TotalOrders)
	require.Zero(t, stats.PendingOrders)
	require.Zero(t, stats.CompletedOrders)
	require.Zero(t, stats.MonthSales)
	require.Zero(t, stats.UserCount)
	require.Zero(t, stats.CardCount)
	require.Empty(t, stats.RecentOrders)
}

func TestAgentPortalServiceBuildAppSummariesReloadsAuthorizedAppMetadata(t *testing.T) {
	db := setupAgentPortalServiceTestDB(t)
	service := NewAgentPortalService(db)
	agent := &models.Agent{AgentID: "agent-scope", UserID: "owner-scope", AuthorizedApps: models.StringArray{"app-owned"}}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-owned", UserID: "owner-scope", Name: "Authoritative name", Status: "active", AgentEnabled: true,
	}).Error)

	summaries, err := service.BuildAppSummaries(agent, []models.App{
		{AppID: "app-owned", UserID: "attacker", Name: "forged", Status: "disabled", AgentEnabled: false},
		{AppID: "app-other", UserID: "owner-scope", Name: "other", Status: "active", AgentEnabled: true},
	}, time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	require.Equal(t, "Authoritative name", summaries[0].Name)
	require.Equal(t, "active", summaries[0].Status)
}

func TestAgentPortalServiceDashboardMonthSalesExcludesFutureOrders(t *testing.T) {
	db := setupAgentPortalServiceTestDB(t)
	service := NewAgentPortalService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	agent := &models.Agent{AgentID: "agent-future", UserID: "owner-future", AuthorizedApps: models.StringArray{"app-future"}}
	require.NoError(t, db.Create(&models.SupplyOrder{
		OrderNo: "SUP-FUTURE", UserID: agent.UserID, AgentID: agent.AgentID, AppID: "app-future",
		Status: models.SupplyOrderStatusCompleted, TotalPrice: 99, CreatedAt: now.AddDate(0, 1, 0),
	}).Error)

	stats, err := service.GetDashboardStats(agent, []string{"app-future"}, now)
	require.NoError(t, err)
	require.Zero(t, stats.MonthSales)
}
