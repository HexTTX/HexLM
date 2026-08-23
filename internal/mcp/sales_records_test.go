/******************************************************************************
 *  File: internal/mcp/sales_records_test.go
 *  Description: Unit tests for sales_records module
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

func TestSalesRecordsHandlerScopesAndRedactsAgentRecords(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SupplyOrder{}))
	useMCPAgentAppsTestService(t, db)
	useMCPSalesTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	createdAt := time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC)
	for _, order := range []models.SupplyOrder{
		{
			OrderNo: "SUP-AUTHORIZED-ALPHA", UserID: "owner-a", AgentID: "agent-a", AgentName: "MCP-MUST-NOT-LEAK-AGENT",
			AppID: "app-authorized", ProductID: "product-authorized", ProductName: "Alpha product", ProductType: "month",
			Quantity: 2, UnitPrice: 12.5, TotalPrice: 25, Status: models.SupplyOrderStatusCompleted,
			SnapshotStatus: models.SupplyOrderSnapshotReady, Cards: models.StringArray{"MCP-MUST-NOT-LEAK-CARD"},
			Remark: "MCP-MUST-NOT-LEAK-REMARK", AdminRemark: "MCP-MUST-NOT-LEAK-ADMIN", CreatedAt: createdAt,
		},
		{OrderNo: "SUP-UNASSIGNED-ALPHA", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned", ProductName: "Alpha unassigned", Status: models.SupplyOrderStatusCompleted, CreatedAt: createdAt},
		{OrderNo: "SUP-OTHER-AGENT-ALPHA", UserID: "owner-a", AgentID: "agent-b", AppID: "app-authorized", ProductName: "Alpha other", Status: models.SupplyOrderStatusCompleted, CreatedAt: createdAt},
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
	definition := salesRecordsTool()
	result, err := definition.call(context.Background(), principal, toolCallRequest(`{"app_id":"app-authorized","status":"completed","keyword":"Alpha","start_date":"2026-08-20","end_date":"2026-08-20","page":1,"page_size":1}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK")
	var response salesRecordsResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "SUP-AUTHORIZED-ALPHA", response.Items[0].OrderNo)
	require.Equal(t, "app-authorized", response.Items[0].AppID)
	require.Equal(t, 25.0, response.Items[0].TotalPrice)

	result, err = definition.call(context.Background(), principal, toolCallRequest(`{"app_id":"app-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestSalesRecordsHandlerRejectsInvalidArgumentsAndAdminRoleBeforeQuerying(t *testing.T) {
	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("sales_records must reject invalid or unauthorized calls before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	definition := salesRecordsTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])
	agent := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}
	for _, arguments := range []string{
		`{"unexpected":true}`,
		`{"status":"invalid"}`,
		`{"start_date":"2026-08-40"}`,
		`{"start_date":"2026-08-22","end_date":"2026-08-21"}`,
		`{"page":0}`,
		`{"keyword":42}`,
	} {
		result, err := definition.call(context.Background(), agent, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolSalesRecordsInvalidArguments.Error(), toolErrorText(t, result))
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
