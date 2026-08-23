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
	"sync/atomic"
	"testing"

	"hexlm/database/models"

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

func invokeAgentPortalGet(t *testing.T, env *agentPortalCardsTestEnv, handler gin.HandlerFunc, path string) *httptest.ResponseRecorder {
	t.Helper()

	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodGet, path, nil)
	c.Set("agent", &env.agent)
	handler(c)
	return response
}

func failAgentAppQuery(t *testing.T, db *gorm.DB, failAt int32) {
	t.Helper()

	var appQueries atomic.Int32
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("agent-app-query-failure", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "apps" && appQueries.Add(1) == failAt {
			_ = tx.AddError(errors.New("agent app lookup unavailable"))
		}
	}))
}

func TestAgentAuditPropagatesAuthorizationLookupFailures(t *testing.T) {
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		path    string
	}{
		{name: "records", handler: GetAgentAuditRecordsPortal, path: "/api/v1/agent/audit/records?app_id=app-agent-card-test"},
		{name: "statistics", handler: GetAgentAuditStatsPortal, path: "/api/v1/agent/audit/records/stats?app_id=app-agent-card-test"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := setupAgentPortalCardsTestEnv(t)
			failAgentAppQuery(t, env.db, 2)

			response := invokeAgentPortalGet(t, env, testCase.handler, testCase.path)
			require.Equal(t, http.StatusInternalServerError, response.Code)
		})
	}
}

func TestAgentAuditRecordsBoundsExtremePageWithoutOverflow(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	require.NoError(t, env.db.Create(&models.AgentAuditRecord{
		RecordID: "audit-extreme-page", UserID: env.agent.UserID, AgentID: env.agent.AgentID,
		AppID: env.app.AppID, CardID: "card-extreme-page", CardCode: "CARD-EXTREME",
		Status: models.AuditRecordStatusUnused,
	}).Error)

	response := invokeAgentPortalGet(t, env, GetAgentAuditRecordsPortal,
		"/api/v1/agent/audit/records?app_id="+env.app.AppID+"&page=9223372036854775807&page_size=100")
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, float64(1), body["total"])
	require.Empty(t, body["items"])
}

func TestBatchUpdateAgentLicenseUsersReportsEffectiveUniqueCount(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	require.NoError(t, env.db.Create(&models.LicenseUser{
		UserID: "batch-count-user", AppID: env.app.AppID, AgentID: env.agent.AgentID,
		Username: "batch-count", Status: models.UserStatusActive,
	}).Error)

	response := invokeJSONHandler(t, BatchUpdateAgentLicenseUsers, http.MethodPost, "/api/v1/agent/license/users/batch", map[string]any{
		"action":   "add_points",
		"user_ids": []string{"batch-count-user", "batch-count-user"},
		"value":    3,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
	})
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, float64(1), body["count"])

	var user models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", "batch-count-user").First(&user).Error)
	require.Equal(t, 3, user.BalancePoints)
}

func TestAgentDashboardPropagatesAuthorizedAppLookupFailures(t *testing.T) {
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		path    string
	}{
		{name: "region distribution", handler: GetAgentRegionDistribution, path: "/api/v1/agent/dashboard/region-distribution"},
		{name: "user statistics", handler: GetAgentUserStats, path: "/api/v1/agent/dashboard/user-stats"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := setupAgentPortalCardsTestEnv(t)
			failAgentAppQuery(t, env.db, 1)

			response := invokeAgentPortalGet(t, env, testCase.handler, testCase.path)
			require.Equal(t, http.StatusInternalServerError, response.Code)
		})
	}
}
