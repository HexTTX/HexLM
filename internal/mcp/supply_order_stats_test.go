/******************************************************************************
 *  File: internal/mcp/supply_order_stats_test.go
 *  Description: Unit tests for supply_order_stats module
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

func TestSupplyOrderStatsHandlerScopesStatisticsToAuthorizedApplications(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SupplyOrder{}))
	useMCPAgentAppsTestService(t, db)
	useMCPSupplyOrderTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized-a", UserID: "owner-a", Name: "Authorized A", Status: "active", AgentEnabled: true},
		{AppID: "app-authorized-b", UserID: "owner-a", Name: "Authorized B", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-AUTHORIZED-PENDING", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized-a", Status: models.SupplyOrderStatusPending, TotalPrice: 10},
		{OrderNo: "SUP-AUTHORIZED-COMPLETED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized-b", Status: models.SupplyOrderStatusCompleted, TotalPrice: 20},
		{OrderNo: "SUP-UNASSIGNED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned", Status: models.SupplyOrderStatusFailed, TotalPrice: 30},
		{OrderNo: "SUP-OTHER-AGENT", UserID: "owner-a", AgentID: "agent-b", AppID: "app-authorized-a", Status: models.SupplyOrderStatusProcessing, TotalPrice: 40},
	} {
		require.NoError(t, db.Create(&order).Error)
	}

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized-a", "app-authorized-b"},
	}
	definition := supplyOrderStatsTool()
	result, err := definition.call(context.Background(), principal, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response supplyOrderStatsResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(2), response.Total)
	require.Equal(t, int64(1), response.Pending)
	require.Equal(t, int64(0), response.Processing)
	require.Equal(t, int64(1), response.Completed)
	require.Equal(t, int64(0), response.Failed)
	require.Equal(t, 20.0, response.TotalAmount)

	result, err = definition.call(context.Background(), principal, toolCallRequest(`{"app_id":"app-authorized-b"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(1), response.Total)
	require.Equal(t, int64(1), response.Completed)
	require.Equal(t, 20.0, response.TotalAmount)

	result, err = definition.call(context.Background(), principal, toolCallRequest(`{"app_id":"app-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestSupplyOrderStatsHandlerRejectsInvalidArgumentsAndAdminRoleBeforeQuerying(t *testing.T) {
	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("supply_order_stats must reject invalid or unauthorized calls before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	definition := supplyOrderStatsTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])
	agent := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}
	for _, arguments := range []string{`{"app_id":null}`, `{"app_id":42}`, `{"app_id":"app-a","unexpected":true}`} {
		result, err := definition.call(context.Background(), agent, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolSupplyOrderStatsInvalidArguments.Error(), toolErrorText(t, result))
	}

	result, err := definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolNotAuthorized.Error(), toolErrorText(t, result))
}
