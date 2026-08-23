/******************************************************************************
 *  File: api/agent_portal_test.go
 *  Description: Unit tests for agent_portal module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetAgentAppsRejectsAggregateQueryFailure(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)

	require.NoError(t, env.db.Callback().Row().Before("gorm:row").Register("agent-apps-license-user-query-failure", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "license_users" {
			_ = tx.AddError(errors.New("license user aggregate unavailable"))
		}
	}))

	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/agent/apps", nil)
	c.Set("agent", &env.agent)

	GetAgentApps(c)

	require.Equal(t, http.StatusInternalServerError, response.Code)
}

func TestGetAgentDashboardStatsRejectsAggregateQueryFailure(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)

	require.NoError(t, env.db.Callback().Query().Before("gorm:query").Register("agent-dashboard-order-query-failure", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "supply_orders" {
			_ = tx.AddError(errors.New("supply order aggregate unavailable"))
		}
	}))

	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/agent/dashboard", nil)
	c.Set("agent", &env.agent)

	GetAgentDashboardStats(c)

	require.Equal(t, http.StatusInternalServerError, response.Code)
}
