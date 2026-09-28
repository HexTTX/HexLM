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
		{name: "user profile", handler: GetAgentEndUsers, path: "/api/v1/agent/license/users?app_id=app-agent-card-test", wantError: endUserLoadError},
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
		name      string
		handler   gin.HandlerFunc
		path      string
		body      map[string]any
		wantError string
	}{
		{
			name:      "supply order",
			handler:   CreateAgentSupplyOrder,
			path:      "/api/v1/agent/supply/orders",
			body:      map[string]any{"app_id": "app-agent-card-test", "product_id": "product-coverage", "quantity": 1},
			wantError: agentPortalVerifyAppErrorMessage,
		},
		{
			name:      "trial cards",
			handler:   IssueAgentTrialCards,
			path:      "/api/v1/agent/license/cards/trial",
			body:      map[string]any{"app_id": "app-agent-card-test", "item_code": "Days", "count": 1, "remark": "coverage"},
			wantError: cardBatchLoadError,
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
			require.Equal(t, testCase.wantError, decodeJSONBody(t, response)["error"])
		})
	}
}
