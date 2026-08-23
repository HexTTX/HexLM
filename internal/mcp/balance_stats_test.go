/******************************************************************************
 *  File: internal/mcp/balance_stats_test.go
 *  Description: Unit tests for balance_stats module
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
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestBalanceStatsHandlerScopesHistoricalAmountsToAuthorizedApplications(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.SupplyOrder{}))
	useMCPAgentAppsTestService(t, db)
	useMCPSalesTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-a", UserID: "owner-a", Name: "Agent A", Balance: 75.5, AuthorizedApps: models.StringArray{"app-authorized"}}).Error)
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-BALANCE-AUTHORIZED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized", Status: models.SupplyOrderStatusCompleted, TotalPrice: 25},
		{OrderNo: "SUP-BALANCE-PENDING", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized", Status: models.SupplyOrderStatusPending, TotalPrice: 10},
		{OrderNo: "SUP-BALANCE-UNASSIGNED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned", Status: models.SupplyOrderStatusCompleted, TotalPrice: 999},
		{OrderNo: "SUP-BALANCE-OTHER-AGENT", UserID: "owner-a", AgentID: "agent-b", AppID: "app-authorized", Status: models.SupplyOrderStatusCompleted, TotalPrice: 888},
	} {
		require.NoError(t, db.Create(&order).Error)
	}

	result, err := balanceStatsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response balanceStatsResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, 75.5, response.Balance)
	require.Equal(t, 25.0, response.TotalIncome)
	require.Equal(t, 25.0, response.TotalExpense)
}

func TestBalanceStatsHandlerRejectsUnexpectedArgumentsAndAdminRoleBeforeQuerying(t *testing.T) {
	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("balance_stats must reject invalid or unauthorized calls before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	definition := balanceStatsTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])
	agent := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}
	result, err := definition.call(context.Background(), agent, toolCallRequest(`{"unexpected":true}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUnexpectedArguments.Error(), toolErrorText(t, result))

	result, err = definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolNotAuthorized.Error(), toolErrorText(t, result))
}
