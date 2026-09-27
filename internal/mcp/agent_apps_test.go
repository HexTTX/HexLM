/******************************************************************************
 *  File: internal/mcp/agent_apps_test.go
 *  Description: Unit tests for agent_apps module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupMCPAgentAppsTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Agent{}, &models.LicenseUser{}, &models.EndUser{}, &models.Session{}, &models.Order{}, &models.RedeemCode{}))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func useMCPAgentAppsTestService(t *testing.T, db *gorm.DB) {
	t.Helper()

	original := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		return services.NewAgentPortalService(db)
	}
	t.Cleanup(func() { mcpAgentPortalService = original })
}

func discardMCPToolCallAudit(t *testing.T) {
	t.Helper()

	original := persistMCPToolCallAudit
	persistMCPToolCallAudit = func(*models.OperationLog) error { return nil }
	t.Cleanup(func() { persistMCPToolCallAudit = original })
}

func TestListAppsHandlerReturnsOnlyAuthorizedAppsAndAgentStatistics(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	discardMCPToolCallAudit(t)
	now := time.Now()

	apps := []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
		{AppID: "app-disabled", UserID: "owner-a", Name: "Disabled", Status: "active", AgentEnabled: false},
		{AppID: "app-other-owner", UserID: "owner-b", Name: "Other owner", Status: "active", AgentEnabled: true},
	}
	for _, app := range apps {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	require.NoError(t, db.Model(&models.App{}).
		Where("app_id = ?", "app-disabled").
		Update("agent_enabled", false).Error)

	// A customer of an agent is whoever redeemed a card sold under that agent's order.
	for _, customer := range []struct{ userID, appID, agentID string }{
		{"user-authorized", "app-authorized", "agent-a"},
		{"user-other-agent", "app-authorized", "agent-b"},
		{"user-unassigned", "app-unassigned", "agent-a"},
	} {
		agentID, userID := customer.agentID, customer.userID
		orderID := "order-" + customer.userID
		require.NoError(t, db.Create(&models.Order{OrderID: orderID, OrderNo: "ORD-" + customer.userID, AppID: customer.appID, AgentID: &agentID, Source: models.OrderSourceWholesale, Status: models.OrderStatusDelivered}).Error)
		require.NoError(t, db.Create(&models.RedeemCode{
			RedeemCodeID: "card-" + customer.userID, PurchaseID: orderID, AppID: customer.appID, CodeHash: "hash-" + customer.userID,
			Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(time.Hour), RedeemedByEndUserID: &userID, RedeemedAt: &now,
		}).Error)
	}
	sessions := []models.Session{
		{SessionID: "session-authorized", AppID: "app-authorized", UserID: "user-authorized", SessionToken: "authorized", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-time.Minute)},
		{SessionID: "session-other-agent", AppID: "app-authorized", UserID: "user-other-agent", SessionToken: "other-agent", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-time.Minute)},
	}
	for _, session := range sessions {
		require.NoError(t, db.Create(&session).Error)
	}

	result, err := listAppsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized", "app-disabled", "app-other-owner"},
	}, toolCallRequest("{}"))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var summaries []services.AgentAppSummary
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &summaries))
	require.Equal(t, []services.AgentAppSummary{{
		AppID:       "app-authorized",
		Name:        "Authorized",
		Status:      "active",
		UserCount:   1,
		OnlineCount: 1,
	}}, summaries)
}

func TestListAppsHandlerRejectsUnexpectedArgumentsBeforeQuerying(t *testing.T) {
	original := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("list_apps must reject unexpected arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = original })
	discardMCPToolCallAudit(t)

	result, err := listAppsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"app_id":"app-outside-scope"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUnexpectedArguments.Error(), toolErrorText(t, result))
}

func TestListAppsHandlerReturnsUnavailableWhenServiceProviderIsMissing(t *testing.T) {
	original := mcpAgentPortalService
	mcpAgentPortalService = nil
	t.Cleanup(func() { mcpAgentPortalService = original })
	discardMCPToolCallAudit(t)

	result, err := listAppsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest("{}"))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolListAppsUnavailable.Error(), toolErrorText(t, result))
}

func TestListAppsHandlerReturnsUnavailableWhenServiceIsNil(t *testing.T) {
	original := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService { return nil }
	t.Cleanup(func() { mcpAgentPortalService = original })
	discardMCPToolCallAudit(t)

	result, err := listAppsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest("{}"))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolListAppsUnavailable.Error(), toolErrorText(t, result))
}

func TestListAppsHandlerPropagatesCancelledContextToQueries(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	discardMCPToolCallAudit(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := listAppsHandler(ctx, ToolInvocation{AgentScope: &AgentScope{
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}}, toolCallRequest("{}"))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolListAppsUnavailable.Error(), toolErrorText(t, result))
}
