/******************************************************************************
 *  File: internal/mcp/supply_orders_test.go
 *  Description: Unit tests for supply_orders module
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

func useMCPSupplyOrderTestServices(t *testing.T, db *gorm.DB) {
	t.Helper()

	originalAdmin := mcpAdminSupplyOrderService
	mcpAdminSupplyOrderService = func() *services.AdminSupplyOrderService {
		return services.NewAdminSupplyOrderService(db)
	}
	t.Cleanup(func() { mcpAdminSupplyOrderService = originalAdmin })

	originalAgent := mcpAgentPortalOrderService
	mcpAgentPortalOrderService = func() *services.AgentPortalOrderService {
		return services.NewAgentPortalOrderService(db)
	}
	t.Cleanup(func() { mcpAgentPortalOrderService = originalAgent })
}

func TestListSupplyOrdersHandlerScopesAgentOrdersAndRedactsFulfillmentData(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SupplyOrder{}))
	useMCPAgentAppsTestService(t, db)
	useMCPSupplyOrderTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	now := time.Now().UTC().Truncate(time.Second)
	for _, order := range []models.SupplyOrder{
		{
			OrderNo: "SUP-AUTHORIZED", UserID: "owner-a", AgentID: "agent-a", AgentName: "MCP-MUST-NOT-LEAK-AGENT",
			AppID: "app-authorized", ProductID: "product-authorized", ProductName: "Authorized product", ProductType: "month",
			Quantity: 2, UnitPrice: 12.5, TotalPrice: 25, Status: models.SupplyOrderStatusCompleted,
			SnapshotStatus: models.SupplyOrderSnapshotReady, Cards: models.StringArray{"MCP-MUST-NOT-LEAK-CARD"},
			Remark: "MCP-MUST-NOT-LEAK-REMARK", AdminRemark: "MCP-MUST-NOT-LEAK-ADMIN", CreatedAt: now,
		},
		{OrderNo: "SUP-UNASSIGNED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned", ProductName: "Unassigned", Status: models.SupplyOrderStatusPending},
		{OrderNo: "SUP-OTHER-AGENT", UserID: "owner-a", AgentID: "agent-b", AppID: "app-authorized", ProductName: "Other", Status: models.SupplyOrderStatusPending},
	} {
		require.NoError(t, db.Create(&order).Error)
	}

	result, err := listSupplyOrdersTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK")

	var response listSupplyOrdersResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "SUP-AUTHORIZED", response.Items[0].OrderNo)
	require.Equal(t, "app-authorized", response.Items[0].AppID)
	require.Equal(t, "Authorized product", response.Items[0].ProductName)
	require.Equal(t, 25.0, response.Items[0].TotalPrice)

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(payload), &raw))
	var items []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw["items"], &items))
	for _, key := range []string{"cards", "remark", "admin_remark", "user_id", "agent_id", "agent_name", "time_value", "points_value", "card_usage_type", "unbind_quota"} {
		require.NotContains(t, items[0], key)
	}
}

func TestListSupplyOrdersHandlerScopesAdministratorToOwnedApplications(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SupplyOrder{}))
	useMCPSupplyOrderTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-owned", UserID: "owner-a", Name: "Owned", Status: "active"},
		{AppID: "app-other", UserID: "owner-b", Name: "Other", Status: "active"},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-OWNED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-owned", ProductName: "Owned", Status: models.SupplyOrderStatusPending},
		{OrderNo: "SUP-OTHER-AGENT", UserID: "owner-a", AgentID: "agent-b", AppID: "app-owned", ProductName: "Other agent", Status: models.SupplyOrderStatusPending},
		{OrderNo: "SUP-OTHER-OWNER", UserID: "owner-b", AgentID: "agent-c", AppID: "app-other", ProductName: "Other owner", Status: models.SupplyOrderStatusPending},
	} {
		require.NoError(t, db.Create(&order).Error)
	}

	principal := Principal{OwnerType: models.MCPTokenOwnerTypeAdmin, UserID: "owner-a", Role: models.UserRoleAdmin, PermissionLevel: models.MCPTokenPermissionReadOnly}
	result, err := listSupplyOrdersTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","agent_id":"agent-a"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response listSupplyOrdersResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "SUP-OWNED", response.Items[0].OrderNo)

	result, err = listSupplyOrdersTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-other"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestListSupplyOrdersHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("list_supply_orders must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	definition := listSupplyOrdersTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])
	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}
	for _, arguments := range []string{
		`{"unexpected":true}`,
		`{"status":"invalid"}`,
		`{"page":0}`,
		`{"keyword":42}`,
	} {
		result, err := definition.call(context.Background(), principal, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolListSupplyOrdersInvalidArguments.Error(), toolErrorText(t, result))
	}

	result, err := definition.call(context.Background(), principal, toolCallRequest(`{"agent_id":"agent-b"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAgentSupplyOrderFilterForbidden.Error(), toolErrorText(t, result))
}
