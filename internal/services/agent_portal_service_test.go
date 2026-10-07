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
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Agent{}, &models.Session{}, &models.Purchase{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}))
	return db
}

// seedAgentCard issues a card under a wholesale purchase agentID bought; a non-empty redeemer
// marks it redeemed by that identity, which makes the identity one of the agent's customers.
func seedAgentCard(t *testing.T, db *gorm.DB, appID, agentID, cardID, redeemer string) {
	t.Helper()
	seedCardUnder(t, db, models.Purchase{AppID: appID, Channel: models.PurchaseChannelWholesale, AmountMinor: 1000, Quantity: 1, BuyerAgentID: &agentID}, cardID, redeemer)
}

// seedCardUnder writes the purchase and one card under it, redeemed by redeemer if set.
func seedCardUnder(t *testing.T, db *gorm.DB, purchase models.Purchase, cardID, redeemer string) {
	t.Helper()
	now := time.Now()
	purchase = createTestPurchase(t, db, purchase)
	kind := models.RedeemCodeKindPaid
	if purchase.Channel == models.PurchaseChannelIssue {
		kind = models.RedeemCodeKindTrial
	}
	card := models.RedeemCode{RedeemCodeID: cardID, PurchaseID: purchase.PurchaseID, AppID: purchase.AppID, CodeHash: "hash-" + cardID, Kind: kind, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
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
		AppID:        "app-ok",
		UserID:       "owner-1",
		Name:         "OK",
		Status:       "active",
		AgentEnabled: true,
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
	seedTerminalSessions(t, useSessionStore(t), sessions...)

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
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", AuthorizedApps: models.StringArray{"app-1", "app-2"}}
	agentID := agent.AgentID

	seedAgentCard(t, db, "app-1", "agent-1", "card-1", "user-1")
	seedAgentCard(t, db, "app-1", "agent-1", "card-1b", "user-1")
	seedAgentCard(t, db, "app-1", "agent-1", "card-unredeemed", "")
	seedAgentCard(t, db, "app-2", "agent-1", "card-2", "user-2")
	// Trial cards the agent issued are credited to the agent as the seller.
	seedCardUnder(t, db, models.Purchase{AppID: "app-2", Channel: models.PurchaseChannelIssue, SoldByAgentID: &agentID, CreatedBy: "agent-user-1"}, "card-trial", "user-5")
	seedAgentCard(t, db, "app-3", "agent-1", "card-other-line", "user-3")
	seedAgentCard(t, db, "app-1", "agent-2", "card-3", "user-9")
	// The owner's own issue on the agent's line is not the agent's.
	seedCardUnder(t, db, models.Purchase{AppID: "app-1", Channel: models.PurchaseChannelIssue, CreatedBy: "owner-1"}, "card-owner", "user-8")

	stats, err := service.GetDashboardStats(agent, []string{"app-1", "app-2", "app-3"})
	require.NoError(t, err)
	require.Equal(t, 2, stats.AppCount, "only the lines the agent is authorized for")
	require.Equal(t, int64(3), stats.UserCount, "one customer per identity, on the agent's lines only")
	require.Equal(t, int64(5), stats.CardCount, "every card under the agent's purchases, redeemed or not")
}

func TestAgentPortalServiceGetDashboardStatsReturnsEmptyForNoAuthorizedApps(t *testing.T) {
	db := setupAgentPortalServiceTestDB(t)
	service := NewAgentPortalService(db)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1"}

	seedAgentCard(t, db, "app-unassigned", agent.AgentID, "card-no-access", "user-1")

	stats, err := service.GetDashboardStats(agent, nil)
	require.NoError(t, err)
	require.Equal(t, AgentPortalDashboardStats{}, stats)
	stats, err = service.GetDashboardStats(agent, []string{"app-unassigned"})
	require.NoError(t, err)
	require.Equal(t, AgentPortalDashboardStats{}, stats)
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
