/******************************************************************************
 *  File: api/agent_portal_authorization_coverage_test.go
 *  Description: Supplementary coverage tests for agent_portal_authorization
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
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAgentPortalOrderHandlersRejectAuthorizationLookupFailures(t *testing.T) {
	tests := []struct {
		name      string
		handler   gin.HandlerFunc
		path      string
		failAt    int32
		wantError string
	}{
		{name: "products", handler: GetAgentProducts, path: "/api/v1/agent/products?app_id=app-agent-card-test", failAt: 1, wantError: "加载商品列表失败，请稍后再试"},
		{name: "supply orders", handler: GetAgentSupplyOrders, path: "/api/v1/agent/supply/orders?app_id=app-agent-card-test", failAt: 2, wantError: agentPortalSupplyOrdersLoadError},
		{name: "supply order stats", handler: GetAgentSupplyOrderStats, path: "/api/v1/agent/supply/orders/stats?app_id=app-agent-card-test", failAt: 2, wantError: "加载供货统计失败，请稍后再试"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := setupAgentPortalCardsTestEnv(t)
			failAgentAppQuery(t, env.db, testCase.failAt)

			response := invokeAgentPortalGet(t, env, testCase.handler, testCase.path)
			require.Equal(t, http.StatusInternalServerError, response.Code)
			require.Equal(t, testCase.wantError, decodeJSONBody(t, response)["error"])
		})
	}
}

func TestAgentPortalSalesAndUsersRejectAuthorizationLookupFailures(t *testing.T) {
	tests := []struct {
		name      string
		handler   gin.HandlerFunc
		path      string
		wantError string
	}{
		{name: "sales stats", handler: GetAgentSalesStats, path: "/api/v1/agent/sales/stats?app_id=app-agent-card-test", wantError: "加载销售统计失败"},
		{name: "sales records", handler: GetAgentSalesRecords, path: "/api/v1/agent/sales?app_id=app-agent-card-test", wantError: agentPortalSalesLoadError},
		{name: "license users", handler: GetAgentLicenseUsers, path: "/api/v1/agent/users?app_id=app-agent-card-test", wantError: agentPortalUsersLoadError},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := setupAgentPortalCardsTestEnv(t)
			failAgentAppQuery(t, env.db, 2)

			response := invokeAgentPortalGet(t, env, testCase.handler, testCase.path)
			require.Equal(t, http.StatusInternalServerError, response.Code)
			require.Equal(t, testCase.wantError, decodeJSONBody(t, response)["error"])
		})
	}
}

func TestAgentPortalWriteHandlersRejectAuthorizationLookupFailures(t *testing.T) {
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		path    string
		body    map[string]any
	}{
		{
			name:    "supply order",
			handler: CreateAgentSupplyOrder,
			path:    "/api/v1/agent/supply/orders",
			body:    map[string]any{"app_id": "app-agent-card-test", "product_id": "product-coverage", "quantity": 1},
		},
		{
			name:    "license user",
			handler: CreateAgentLicenseUser,
			path:    "/api/v1/agent/users",
			body:    map[string]any{"app_id": "app-agent-card-test", "username": "authorization-coverage-user"},
		},
		{
			name:    "single card",
			handler: CreateAgentCard,
			path:    "/api/v1/agent/cards",
			body:    map[string]any{"app_id": "app-agent-card-test", "type": "month"},
		},
		{
			name:    "batch cards",
			handler: BatchCreateAgentCards,
			path:    "/api/v1/agent/cards/batch",
			body:    map[string]any{"app_id": "app-agent-card-test", "type": "month", "generate_count": 1},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := setupAgentPortalCardsTestEnv(t)
			failAgentAppQuery(t, env.db, 1)

			response := invokeJSONHandler(t, testCase.handler, http.MethodPost, testCase.path, testCase.body, func(c *gin.Context, _ *http.Request) {
				c.Set("agent", &env.agent)
			})
			require.Equal(t, http.StatusInternalServerError, response.Code)
			require.Equal(t, "验证应用权限失败", decodeJSONBody(t, response)["error"])
		})
	}
}
