/******************************************************************************
 *  File: api/agent_portal_finance_coverage_test.go
 *  Description: Coverage tests for agent portal finance handlers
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

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func createAgentPortalFinanceOrder(t *testing.T, env *agentPortalCardsTestEnv, orderNo, appID, productName, status string, totalPrice float64) {
	t.Helper()
	require.NoError(t, env.db.Create(&models.SupplyOrder{
		OrderNo:     orderNo,
		UserID:      env.agent.UserID,
		AgentID:     env.agent.AgentID,
		AppID:       appID,
		ProductName: productName,
		Status:      status,
		TotalPrice:  totalPrice,
	}).Error)
}

func TestAgentPortalFinanceHandlersScopeFinancialDataToAuthorizedApps(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	createAgentPortalFinanceOrder(t, env, "finance-scoped-completed", env.app.AppID, "Scoped completed product", models.SupplyOrderStatusCompleted, 125)
	createAgentPortalFinanceOrder(t, env, "finance-scoped-pending", env.app.AppID, "Scoped pending product", models.SupplyOrderStatusPending, 40)
	createAgentPortalFinanceOrder(t, env, "finance-outside-completed", "app-outside-scope", "Outside product", models.SupplyOrderStatusCompleted, 999)

	response := invokeAgentPortalGet(t, env, GetAgentSalesStats, "/api/v1/agent/sales/stats?app_id="+env.app.AppID)
	require.Equal(t, http.StatusOK, response.Code)
	stats := decodeJSONBody(t, response)
	require.Equal(t, float64(125), stats["total_sales"])
	require.Equal(t, float64(2), stats["total_orders"])
	require.Equal(t, float64(1), stats["completed_orders"])
	require.Equal(t, float64(1), stats["pending_orders"])

	response = invokeAgentPortalGet(t, env, GetAgentSalesRecords, "/api/v1/agent/sales?app_id="+env.app.AppID+"&keyword=Scoped&page=0&page_size=101&status=completed")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["total"])

	response = invokeAgentPortalGet(t, env, GetAgentBalanceStats, "/api/v1/agent/balance/stats")
	require.Equal(t, http.StatusOK, response.Code)
	balanceStats := decodeJSONBody(t, response)
	require.Equal(t, float64(125), balanceStats["total_income"])
	require.Equal(t, float64(125), balanceStats["total_expense"])

	response = invokeAgentPortalGet(t, env, GetAgentBalanceRecords, "/api/v1/agent/balance/records?keyword=Scoped&page=0&page_size=101&type=expense")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["total"])

	response = invokeAgentPortalGet(t, env, GetAgentBalanceRecords, "/api/v1/agent/balance/records?type=income")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(0), decodeJSONBody(t, response)["total"])

	response = invokeAgentPortalGet(t, env, GetAgentSalesStats, "/api/v1/agent/sales/stats?app_id=app-outside-scope")
	require.Equal(t, http.StatusForbidden, response.Code)
}

func TestAgentPortalFinanceHandlersRejectMissingAgent(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		handler gin.HandlerFunc
		path    string
	}{
		{name: "sales stats", handler: GetAgentSalesStats, path: "/api/v1/agent/sales/stats"},
		{name: "sales records", handler: GetAgentSalesRecords, path: "/api/v1/agent/sales"},
		{name: "balance stats", handler: GetAgentBalanceStats, path: "/api/v1/agent/balance/stats"},
		{name: "balance records", handler: GetAgentBalanceRecords, path: "/api/v1/agent/balance/records"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeJSONHandler(t, testCase.handler, http.MethodGet, testCase.path, nil, nil)
			require.Equal(t, http.StatusUnauthorized, response.Code)
		})
	}
}
