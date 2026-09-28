/******************************************************************************
 *  File: api/agent_portal_orders_coverage_test.go
 *  Description: Supplementary coverage tests for agent_portal_orders
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"fmt"
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func setupAgentPortalOrderHandlerData(t *testing.T) *agentPortalCardsTestEnv {
	t.Helper()
	env := setupAgentPortalCardsTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.Product{}, &models.SupplyOrder{}, &models.BalanceLog{}, &models.Order{}, &models.RedeemCode{}))
	return env
}

func TestAgentPortalProductHandlersCoverEmptyUnauthorizedAndSuccess(t *testing.T) {
	env := setupAgentPortalOrderHandlerData(t)

	response := invokeJSONHandler(t, GetAgentProducts, http.MethodGet, "/api/v1/agent/products", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, GetAgentProducts, http.MethodGet, "/api/v1/agent/products?app_id=other-app", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusForbidden, response.Code)

	products := []models.Product{
		{ProductID: "portal-product-match", AppID: env.app.AppID, Name: "Portal Match", Type: models.ProductTypeTime, Price: 10, TimeValue: 3600, Status: models.ProductStatusActive, SortOrder: 1},
		{ProductID: "portal-product-hidden", AppID: env.app.AppID, Name: "Portal Hidden", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusInactive, SortOrder: 2},
	}
	for _, product := range products {
		require.NoError(t, env.db.Create(&product).Error)
	}
	response = invokeJSONHandler(t, GetAgentProducts, http.MethodGet, "/api/v1/agent/products?app_id="+env.app.AppID+"&keyword=Match", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["total"])

	response = invokeJSONHandler(t, GetAgentProductStats, http.MethodGet, "/api/v1/agent/products/stats", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(0), decodeJSONBody(t, response)["total"])

	response = invokeJSONHandler(t, GetAgentProductStats, http.MethodGet, "/api/v1/agent/products/stats?app_id=other-app", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusForbidden, response.Code)

	response = invokeJSONHandler(t, GetAgentProductStats, http.MethodGet, "/api/v1/agent/products/stats?app_id="+env.app.AppID, nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(2), decodeJSONBody(t, response)["total"])
}

func TestAgentPortalSupplyOrderHandlersCoverListStatsAndCreate(t *testing.T) {
	env := setupAgentPortalOrderHandlerData(t)
	require.NoError(t, env.db.Create(&models.SupplyOrder{
		OrderNo: "PORTAL-SUPPLY-1", UserID: env.agent.UserID, AgentID: env.agent.AgentID, AppID: env.app.AppID,
		ProductID: "portal-order-product", ProductName: "Portal Order Product", Quantity: 2,
		TotalPrice: 20, Status: models.SupplyOrderStatusCompleted,
	}).Error)

	response := invokeJSONHandler(t, GetAgentSupplyOrders, http.MethodGet, "/api/v1/agent/supply/orders?status=completed&keyword=Portal", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["total"])

	response = invokeJSONHandler(t, GetAgentSupplyOrderStats, http.MethodGet, "/api/v1/agent/supply/orders", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["total"])

	response = invokeJSONHandler(t, GetAgentSupplyOrders, http.MethodGet, "/api/v1/agent/supply/orders?app_id=other-app", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusForbidden, response.Code)
	response = invokeJSONHandler(t, GetAgentSupplyOrderStats, http.MethodGet, "/api/v1/agent/supply/orders/stats?app_id=other-app", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusForbidden, response.Code)

	require.NoError(t, env.db.Model(&models.Agent{}).Where("agent_id = ?", env.agent.AgentID).Updates(map[string]any{"balance": 1000, "discount_rate": 80}).Error)
	env.agent.Balance = 1000
	env.agent.DiscountRate = 80
	require.NoError(t, env.db.Create(&models.Product{
		ProductID: "portal-create-product", AppID: env.app.AppID, Name: "Portal Create Product",
		Type: models.ProductTypeTime, Price: 10, TimeValue: 3600, CardUsageType: models.CardUsageLogin,
		Status: models.ProductStatusActive,
	}).Error)

	require.NoError(t, env.db.AutoMigrate(&models.OperationLog{}))
	response = invokeJSONHandler(t, CreateAgentSupplyOrder, http.MethodPost, "/api/v1/agent/supply/orders", map[string]any{"app_id": env.app.AppID, "product_id": "portal-create-product", "quantity": 2, "remark": "coverage"}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Set("user_id", env.agent.AgentID)
	})
	require.Equal(t, http.StatusOK, response.Code)
	created := decodeJSONBody(t, response)
	require.Equal(t, "portal-create-product", created["product_id"])

	// The agent's own order goes into the owner's operation log with the agent as operator.
	var logs []models.OperationLog
	require.NoError(t, env.db.Where("module = ? AND action = ?", "supply_order", "create").Find(&logs).Error)
	require.Len(t, logs, 1)
	require.Equal(t, env.agent.AgentID, logs[0].UserID)
	require.Equal(t, created["order_no"], logs[0].TargetID)
	require.Equal(t, fmt.Sprintf("创建供货订单: %s，2 张", created["order_no"]), logs[0].Detail)
}

func TestAgentPortalSupplyOrderCreateValidation(t *testing.T) {
	env := setupAgentPortalOrderHandlerData(t)
	tests := []struct {
		name string
		body any
		want int
	}{
		{name: "invalid json", body: "bad", want: http.StatusBadRequest},
		{name: "invalid quantity", body: map[string]any{"app_id": env.app.AppID, "product_id": "missing", "quantity": 0}, want: http.StatusBadRequest},
		{name: "unauthorized app", body: map[string]any{"app_id": "other-app", "product_id": "missing", "quantity": 1}, want: http.StatusForbidden},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeJSONHandler(t, CreateAgentSupplyOrder, http.MethodPost, "/api/v1/agent/supply/orders", testCase.body, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
			require.Equal(t, testCase.want, response.Code)
		})
	}
}

func TestAgentPortalSupplyOrderHandlersRejectMissingAgent(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		handler gin.HandlerFunc
		method  string
		path    string
	}{
		{name: "products", handler: GetAgentProducts, method: http.MethodGet, path: "/agent/products?app_id=app"},
		{name: "product stats", handler: GetAgentProductStats, method: http.MethodGet, path: "/agent/products/stats"},
		{name: "supply orders", handler: GetAgentSupplyOrders, method: http.MethodGet, path: "/agent/supply/orders"},
		{name: "supply stats", handler: GetAgentSupplyOrderStats, method: http.MethodGet, path: "/agent/supply/orders/stats"},
		{name: "create supply order", handler: CreateAgentSupplyOrder, method: http.MethodPost, path: "/agent/supply/orders"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeJSONHandler(t, testCase.handler, testCase.method, testCase.path, map[string]any{}, nil)
			require.Equal(t, http.StatusUnauthorized, response.Code)
		})
	}
}
