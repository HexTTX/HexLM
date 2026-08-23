/******************************************************************************
 *  File: internal/mcp/create_supply_order_test.go
 *  Description: Unit tests for create_supply_order module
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

func TestCreateSupplyOrderHandlerCreatesScopedOrderAndConsumesBalance(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.Product{}, &models.SupplyOrder{}, &models.BalanceLog{}))
	useMCPAgentAppsTestService(t, db)
	useMCPSupplyOrderTestServices(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", AgentEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID: "agent-a", UserID: "owner-a", Name: "MCP Agent", Status: models.AgentStatusActive,
		DiscountRate: 80, Balance: 500, AuthorizedApps: models.StringArray{"app-authorized"},
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-month", AppID: "app-authorized", Name: "Month", Type: models.ProductTypeTime,
		Price: 100, TimeValue: 43200, Status: models.ProductStatusActive,
	}).Error)

	result, err := createSupplyOrderTool().call(
		WithClientIP(context.Background(), "127.0.0.1"),
		createSupplyOrderTestPrincipal([]string{"app-authorized"}),
		toolCallRequest(`{"app_id":"app-authorized","product_id":"product-month","quantity":2,"remark":"monthly inventory"}`),
	)
	require.NoError(t, err)
	require.False(t, result.IsError)
	var response mcpSupplyOrderSummary
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, "app-authorized", response.AppID)
	require.Equal(t, "product-month", response.ProductID)
	require.Equal(t, "Month", response.ProductName)
	require.Equal(t, 2, response.Quantity)
	require.Equal(t, 80.0, response.UnitPrice)
	require.Equal(t, 160.0, response.TotalPrice)
	require.Equal(t, models.SupplyOrderStatusPending, response.Status)

	var storedAgent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-a").First(&storedAgent).Error)
	require.Equal(t, 340.0, storedAgent.Balance)
	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Where("agent_id = ?", "agent-a").Count(&orderCount).Error)
	require.Equal(t, int64(1), orderCount)
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("license_user_id = ?", "agent-a").Count(&balanceLogCount).Error)
	require.Equal(t, int64(1), balanceLogCount)
}

func TestCreateSupplyOrderHandlerRejectsUnauthorizedAppAndInsufficientFunds(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.Product{}, &models.SupplyOrder{}, &models.BalanceLog{}))
	useMCPAgentAppsTestService(t, db)
	useMCPSupplyOrderTestServices(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", AgentEnabled: true},
		{AppID: "app-out-of-scope", UserID: "owner-a", Name: "Out of scope", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	require.NoError(t, db.Create(&models.Agent{
		AgentID: "agent-a", UserID: "owner-a", Name: "MCP Agent", Status: models.AgentStatusActive,
		DiscountRate: 100, Balance: 5, AuthorizedApps: models.StringArray{"app-authorized"},
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-month", AppID: "app-authorized", Name: "Month", Type: models.ProductTypeTime,
		Price: 10, TimeValue: 43200, Status: models.ProductStatusActive,
	}).Error)

	principal := createSupplyOrderTestPrincipal([]string{"app-authorized"})
	result, err := createSupplyOrderTool().call(
		WithClientIP(context.Background(), "127.0.0.1"), principal,
		toolCallRequest(`{"app_id":"app-out-of-scope","product_id":"product-month","quantity":1}`),
	)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))

	result, err = createSupplyOrderTool().call(
		WithClientIP(context.Background(), "127.0.0.1"), principal,
		toolCallRequest(`{"app_id":"app-authorized","product_id":"product-month","quantity":1}`),
	)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCreateSupplyOrderInsufficientFunds.Error(), toolErrorText(t, result))
}

func TestCreateSupplyOrderHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	original := mcpAgentPortalOrderService
	mcpAgentPortalOrderService = func() *services.AgentPortalOrderService {
		t.Fatal("create_supply_order must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalOrderService = original })
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)

	for _, arguments := range []string{
		`{"app_id":"app-authorized","product_id":"product-month","quantity":0}`,
		`{"app_id":"app-authorized","product_id":"product-month","quantity":1,"unexpected":true}`,
		`{"app_id":"app-authorized","product_id":"product-month","quantity":1,"remark":null}`,
	} {
		result, err := createSupplyOrderTool().call(
			WithClientIP(context.Background(), "127.0.0.1"),
			createSupplyOrderTestPrincipal([]string{"app-authorized"}),
			toolCallRequest(arguments),
		)
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolCreateSupplyOrderInvalidArguments.Error(), toolErrorText(t, result))
	}
}

func createSupplyOrderTestPrincipal(authorizedAppIDs []string) Principal {
	return Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: authorizedAppIDs,
	}
}
