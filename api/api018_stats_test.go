/******************************************************************************
 *  File: api/api018_stats_test.go
 *  Description: Unit tests for api018_stats module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-27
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
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAPI018StatsRejectDatabaseFailures(t *testing.T) {
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		setup   func(*gin.Context, *agentPortalCardsTestEnv)
	}{
		{"admin audit", GetAgentAuditStats, func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("user_id", env.agent.UserID) }},
		{"portal audit", GetAgentAuditStatsPortal, func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
		{"portal sales", GetAgentSalesStats, func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
		{"portal balance", GetAgentBalanceStats, func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
		{"portal product", GetAgentProductStats, func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
		{"portal supply orders", GetAgentSupplyOrderStats, func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := setupAgentPortalCardsTestEnv(t)
			// Stats service queries use gorm Scan aggregation, which does not run
			// through the query callback chain, so callback-based error injection
			// never fires. Close the underlying connection instead to force a real
			// database failure and assert the handler surfaces it as 500.
			sqlDB, err := env.db.DB()
			require.NoError(t, err)
			require.NoError(t, sqlDB.Close())

			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodGet, "/api/stats?app_id="+env.app.AppID, nil)
			test.setup(context, env)
			test.handler(context)

			require.Equal(t, http.StatusInternalServerError, response.Code)
		})
	}
}
