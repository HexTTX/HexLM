/******************************************************************************
 *  File: internal/mcp/agent_products_test.go
 *  Description: Unit tests for agent_products module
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

func useMCPAgentProductsTestService(t *testing.T, db *gorm.DB) {
	t.Helper()

	original := mcpAgentPortalOrderService
	mcpAgentPortalOrderService = func() *services.AgentPortalOrderService {
		return services.NewAgentPortalOrderService(db)
	}
	t.Cleanup(func() { mcpAgentPortalOrderService = original })
}

func TestListProductsHandlerReturnsOnlyActiveProductsFromAuthorizedApp(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Product{}, &models.SupplyOrder{}))
	useMCPAgentAppsTestService(t, db)
	useMCPAgentProductsTestService(t, db)
	discardMCPToolCallAudit(t)

	apps := []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	}
	for _, app := range apps {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	products := []models.Product{
		{ProductID: "product-match", AppID: "app-authorized", Name: "Monthly Match", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, Sold: 500},
		{ProductID: "product-other", AppID: "app-authorized", Name: "Points Pack", Type: models.ProductTypePoints, Price: 20, Status: models.ProductStatusActive},
		{ProductID: "product-inactive", AppID: "app-authorized", Name: "Inactive Match", Type: models.ProductTypeTime, Price: 30, Status: models.ProductStatusInactive},
		{ProductID: "product-unassigned", AppID: "app-unassigned", Name: "Unassigned Match", Type: models.ProductTypeTime, Price: 40, Status: models.ProductStatusActive},
	}
	for _, product := range products {
		require.NoError(t, db.Create(&product).Error)
	}
	// The sold count is the agent's own completed supply, never the line's or another agent's.
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-MCP-MINE", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized", ProductID: "product-match", Quantity: 3, Status: models.SupplyOrderStatusCompleted},
		{OrderNo: "SUP-MCP-OTHER", UserID: "owner-a", AgentID: "agent-b", AppID: "app-authorized", ProductID: "product-match", Quantity: 40, Status: models.SupplyOrderStatusCompleted},
	} {
		require.NoError(t, db.Create(&order).Error)
	}

	result, err := listProductsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest(`{"app_id":"app-authorized","keyword":"Match"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response listProductsResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "product-match", response.Items[0].ProductID)
	require.Equal(t, "app-authorized", response.Items[0].AppID)
	require.Equal(t, 3, response.Items[0].Sold)
}

func TestListProductsHandlerRejectsUnknownOrUnauthorizedAppBeforeProductQuery(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Product{}))
	useMCPAgentAppsTestService(t, db)
	discardMCPToolCallAudit(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true,
	}).Error)

	original := mcpAgentPortalOrderService
	mcpAgentPortalOrderService = func() *services.AgentPortalOrderService {
		t.Fatal("list_products must reject before querying products")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalOrderService = original })
	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}

	unknownResult, err := listProductsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-authorized","unexpected":true}`))
	require.NoError(t, err)
	require.True(t, unknownResult.IsError)
	require.Equal(t, ErrToolListProductsInvalidArguments.Error(), toolErrorText(t, unknownResult))

	unauthorizedResult, err := listProductsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-unassigned"}`))
	require.NoError(t, err)
	require.True(t, unauthorizedResult.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, unauthorizedResult))
}
