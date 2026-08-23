/******************************************************************************
 *  File: internal/mcp/sales_test.go
 *  Description: Unit tests for sales module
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

func useMCPSalesTestServices(t *testing.T, db *gorm.DB) {
	t.Helper()

	originalFinance := mcpAgentPortalFinanceService
	mcpAgentPortalFinanceService = func() *services.AgentPortalFinanceService {
		return services.NewAgentPortalFinanceService(db)
	}
	t.Cleanup(func() { mcpAgentPortalFinanceService = originalFinance })

	originalLogs := mcpLogManagementService
	mcpLogManagementService = func() *services.LogManagementService {
		return services.NewLogManagementService(db)
	}
	t.Cleanup(func() { mcpLogManagementService = originalLogs })
}

func TestSalesStatsHandlerScopesAgentStatistics(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SupplyOrder{}))
	useMCPAgentAppsTestService(t, db)
	useMCPSupplyOrderTestServices(t, db)
	useMCPSalesTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-AUTH-COMPLETE", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized", Status: models.SupplyOrderStatusCompleted, TotalPrice: 100},
		{OrderNo: "SUP-AUTH-PENDING", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized", Status: models.SupplyOrderStatusPending, TotalPrice: 30},
		{OrderNo: "SUP-UNASSIGNED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned", Status: models.SupplyOrderStatusCompleted, TotalPrice: 999},
		{OrderNo: "SUP-OTHER-AGENT", UserID: "owner-a", AgentID: "agent-b", AppID: "app-authorized", Status: models.SupplyOrderStatusCompleted, TotalPrice: 999},
	} {
		require.NoError(t, db.Create(&order).Error)
	}

	result, err := salesStatsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response mcpAgentSalesStats
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, 100.0, response.TotalSales)
	require.Equal(t, int64(2), response.TotalOrders)
	require.Equal(t, int64(1), response.CompletedOrders)
	require.Equal(t, int64(1), response.PendingOrders)

	result, err = salesStatsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest(`{"app_id":"app-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestSalesStatsHandlerScopesAdministratorStatistics(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SupplyOrder{}, &models.SalesRecord{}))
	useMCPSupplyOrderTestServices(t, db)
	useMCPSalesTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-owned", UserID: "owner-a", Name: "Owned", Status: "active"},
		{AppID: "app-other", UserID: "owner-b", Name: "Other", Status: "active"},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, record := range []models.SalesRecord{
		{RecordID: "sales-owned", UserID: "owner-a", AppID: "app-owned", Amount: 100, Profit: 30, Commission: 5},
		{RecordID: "sales-other", UserID: "owner-b", AppID: "app-other", Amount: 999, Profit: 999, Commission: 999},
	} {
		require.NoError(t, db.Create(&record).Error)
	}

	principal := Principal{OwnerType: models.MCPTokenOwnerTypeAdmin, UserID: "owner-a", Role: models.UserRoleAdmin, PermissionLevel: models.MCPTokenPermissionReadOnly}
	result, err := salesStatsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response mcpAdminSalesStats
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(1), response.TotalCount)
	require.Equal(t, 100.0, response.TotalAmount)
	require.Equal(t, 30.0, response.TotalProfit)
	require.Equal(t, 5.0, response.TotalCommission)

	result, err = salesStatsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-other"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestSalesStatsHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("sales_stats must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	definition := salesStatsTool()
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
		`{"app_id":42}`,
		`{"app_id":null}`,
		`{"app_id":""}`,
		`{"app_id":"   "}`,
	} {
		result, err := definition.call(context.Background(), principal, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolSalesStatsInvalidArguments.Error(), toolErrorText(t, result))
	}
}
