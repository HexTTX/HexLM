/******************************************************************************
 *  File: internal/mcp/agent_dashboard_test.go
 *  Description: Unit tests for agent_dashboard module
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAgentDashboardStatsHandlerScopesOrdersAndRedactsSensitiveFields(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SupplyOrder{}, &models.Card{}))
	useMCPAgentAppsTestService(t, db)
	discardMCPToolCallAudit(t)

	apps := []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	}
	for _, app := range apps {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	now := time.Now()
	orders := []models.SupplyOrder{
		{
			OrderNo: "SUP-AUTHORIZED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized",
			ProductID: "product-authorized", ProductName: "Authorized", ProductType: models.ProductTypeTime,
			Quantity: 1, UnitPrice: 10, TotalPrice: 10, Status: models.SupplyOrderStatusCompleted,
			Cards: models.StringArray{"MCP-MUST-NOT-LEAK"}, AdminRemark: "MCP-MUST-NOT-LEAK", CreatedAt: now.Add(-time.Minute),
		},
		{
			OrderNo: "SUP-UNASSIGNED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned",
			ProductID: "product-unassigned", ProductName: "Unassigned", ProductType: models.ProductTypeTime,
			Quantity: 1, UnitPrice: 99, TotalPrice: 99, Status: models.SupplyOrderStatusCompleted, CreatedAt: now,
		},
	}
	for _, order := range orders {
		require.NoError(t, db.Create(&order).Error)
	}

	result, err := agentDashboardStatsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest("{}"))
	require.NoError(t, err)
	require.False(t, result.IsError)

	payload := toolErrorText(t, result)
	var response agentDashboardStatsResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, int64(1), response.TotalOrders)
	require.Equal(t, int64(1), response.CompletedOrders)
	require.Equal(t, 10.0, response.MonthSales)
	require.Len(t, response.RecentOrders, 1)
	require.Equal(t, "SUP-AUTHORIZED", response.RecentOrders[0].OrderNo)

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(payload), &raw))
	var recentOrders []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw["recent_orders"], &recentOrders))
	require.NotContains(t, recentOrders[0], "cards")
	require.NotContains(t, recentOrders[0], "admin_remark")
	require.NotContains(t, recentOrders[0], "user_id")
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK")
}

func TestAgentDashboardStatsHandlerRejectsUnexpectedArgumentsBeforeQuerying(t *testing.T) {
	definition := agentDashboardStatsTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])

	original := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("agent_dashboard_stats must reject unexpected arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = original })
	discardMCPToolCallAudit(t)

	result, err := definition.call(context.Background(), Principal{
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
