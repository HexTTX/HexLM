/******************************************************************************
 *  File: internal/mcp/balance_records_test.go
 *  Description: Unit tests for balance_records module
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

func TestBalanceRecordsHandlerScopesAgentOrdersAndBalance(t *testing.T) {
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
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-a", UserID: "owner-a", Name: "Agent A", Balance: 75.5}).Error)
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-AUTHORIZED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized", ProductName: "前台套餐", Status: models.SupplyOrderStatusCompleted, TotalPrice: 25},
		{OrderNo: "SUP-UNASSIGNED", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned", ProductName: "Unassigned package", Status: models.SupplyOrderStatusCompleted, TotalPrice: 999},
		{OrderNo: "SUP-OTHER-AGENT", UserID: "owner-a", AgentID: "agent-b", AppID: "app-authorized", ProductName: "Other agent package", Status: models.SupplyOrderStatusCompleted, TotalPrice: 999},
	} {
		require.NoError(t, db.Create(&order).Error)
	}

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}
	result, err := balanceRecordsTool().call(context.Background(), principal, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response struct {
		Total int64                   `json:"total"`
		Items []mcpAgentBalanceRecord `json:"items"`
	}
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "SUP-AUTHORIZED", response.Items[0].ID)
	require.Equal(t, 25.0, response.Items[0].Amount)
	require.Equal(t, 75.5, response.Items[0].BalanceAfter)

	result, err = balanceRecordsTool().call(context.Background(), principal, toolCallRequest(`{"keyword":" 前%台_套餐 "}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	var filtered struct {
		Total int64                   `json:"total"`
		Items []mcpAgentBalanceRecord `json:"items"`
	}
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &filtered))
	require.Equal(t, int64(1), filtered.Total)
	require.Equal(t, "SUP-AUTHORIZED", filtered.Items[0].ID)

	result, err = balanceRecordsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestBalanceRecordsHandlerScopesAdministratorAndRedactsRemarks(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.BalanceLog{}, &models.SupplyOrder{}))
	useMCPSupplyOrderTestServices(t, db)
	useMCPSalesTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-owned", UserID: "owner-a", Name: "Owned", Status: "active"},
		{AppID: "app-other", UserID: "owner-b", Name: "Other", Status: "active"},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	now := time.Date(2026, 8, 20, 9, 0, 0, 0, time.UTC)
	for _, record := range []models.BalanceLog{
		{LogID: "balance-owned", UserID: "owner-a", AppID: "app-owned", LicenseUserID: "license-owned", Username: "Owner User", Type: models.BalanceLogTypeRecharge, MoneyChange: 10, BeforeMoney: 5, AfterMoney: 15, RelatedType: "order", RelatedID: "ORDER-OWNED", Remark: "MCP-MUST-NOT-LEAK-REMARK", CreatedAt: now},
		{LogID: "balance-other-owner", UserID: "owner-b", AppID: "app-other", LicenseUserID: "license-other", Username: "Other User", Type: models.BalanceLogTypeRecharge, MoneyChange: 999, CreatedAt: now},
	} {
		require.NoError(t, db.Create(&record).Error)
	}

	principal := Principal{OwnerType: models.MCPTokenOwnerTypeAdmin, UserID: "owner-a", Role: models.UserRoleAdmin, PermissionLevel: models.MCPTokenPermissionReadOnly}
	result, err := balanceRecordsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","license_user_id":"license-owned","type":"recharge"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK-REMARK")
	var response struct {
		Total int64                 `json:"total"`
		Items []mcpBalanceLogRecord `json:"items"`
	}
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "balance-owned", response.Items[0].ID)
	require.Equal(t, 10.0, response.Items[0].MoneyChange)

	result, err = balanceRecordsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-other"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestBalanceRecordsHandlerRejectsInvalidAndAgentOnlyFiltersBeforeQuerying(t *testing.T) {
	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("balance_records must reject invalid or forbidden filters before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	definition := balanceRecordsTool()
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
		`{"type":"invalid"}`,
		`{"start_date":"2026-08-40"}`,
		`{"page":0}`,
		`{"keyword":42}`,
	} {
		result, err := definition.call(context.Background(), principal, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolBalanceRecordsInvalidArguments.Error(), toolErrorText(t, result))
	}

	result, err := definition.call(context.Background(), principal, toolCallRequest(`{"license_user_id":"license-other"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAgentBalanceRecordFilterDenied.Error(), toolErrorText(t, result))
}
