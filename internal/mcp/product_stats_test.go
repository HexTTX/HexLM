/******************************************************************************
 *  File: internal/mcp/product_stats_test.go
 *  Description: Unit tests for product_stats module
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

func TestProductStatsHandlerScopesStatisticsToAuthorizedApplication(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Product{}, &models.SupplyOrder{}))
	useMCPAgentAppsTestService(t, db)
	useMCPAgentProductsTestService(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, product := range []models.Product{
		{ProductID: "product-active", AppID: "app-authorized", Name: "Active", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
		{ProductID: "product-inactive", AppID: "app-authorized", Name: "Inactive", Type: models.ProductTypeTime, Price: 20, Status: models.ProductStatusInactive},
		{ProductID: "product-soldout", AppID: "app-authorized", Name: "Sold out", Type: models.ProductTypeTime, Price: 30, Status: models.ProductStatusSoldout},
		{ProductID: "product-unassigned", AppID: "app-unassigned", Name: "Unassigned", Type: models.ProductTypeTime, Price: 40, Status: models.ProductStatusActive},
	} {
		require.NoError(t, db.Create(&product).Error)
	}
	require.NoError(t, db.Create(&models.SupplyOrder{
		OrderNo:    "SUP-PRODUCT-STATS",
		UserID:     "owner-a",
		AgentID:    "agent-a",
		AppID:      "app-authorized",
		ProductID:  "product-active",
		Quantity:   2,
		TotalPrice: 18,
		Status:     models.SupplyOrderStatusCompleted,
	}).Error)
	// Another agent's volume on the same line stays out of agent-a's figures.
	require.NoError(t, db.Create(&models.SupplyOrder{
		OrderNo:    "SUP-PRODUCT-STATS-OTHER-AGENT",
		UserID:     "owner-a",
		AgentID:    "agent-b",
		AppID:      "app-authorized",
		ProductID:  "product-active",
		Quantity:   40,
		TotalPrice: 360,
		Status:     models.SupplyOrderStatusCompleted,
	}).Error)

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}
	result, err := productStatsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-authorized"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response productStatsResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(3), response.Total)
	require.Equal(t, int64(1), response.Active)
	require.Equal(t, int64(1), response.Inactive)
	require.Equal(t, int64(1), response.Soldout)
	require.Equal(t, int64(2), response.TotalSold)
	require.Equal(t, 18.0, response.TotalRevenue)

	result, err = productStatsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestProductStatsHandlerRejectsInvalidArgumentsAndAdminRoleBeforeQuerying(t *testing.T) {
	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("product_stats must reject invalid or unauthorized calls before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	definition := productStatsTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])
	agent := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}
	for _, arguments := range []string{`{}`, `{"app_id":null}`, `{"app_id":42}`, `{"app_id":"app-a","unexpected":true}`} {
		result, err := definition.call(context.Background(), agent, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolProductStatsInvalidArguments.Error(), toolErrorText(t, result))
	}

	result, err := definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{"app_id":"app-authorized"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolNotAuthorized.Error(), toolErrorText(t, result))
}
