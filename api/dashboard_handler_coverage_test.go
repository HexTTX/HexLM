/******************************************************************************
 *  File: api/dashboard_handler_coverage_test.go
 *  Description: Supplementary coverage tests for dashboard_handler
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupDashboardHandlerCoverageEnv(t *testing.T) *gorm.DB {
	t.Helper()

	oldDB := core.DB
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		core.DB = oldDB
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	core.DB = db
	gin.SetMode(gin.TestMode)
	return db
}

func invokeDashboardHandler(handler gin.HandlerFunc, method, path string, userID string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(method, path, nil)
	if userID != "" {
		c.Set("user_id", userID)
	}
	handler(c)
	return response
}

func TestDashboardHandlersReturnEmptyResultsForOwnerWithoutApps(t *testing.T) {
	setupDashboardHandlerCoverageEnv(t)
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		path    string
	}{
		{name: "stats", handler: GetDashboardStats, path: "/dashboard/stats"},
		{name: "realtime", handler: GetRealtimeStats, path: "/dashboard/realtime"},
		{name: "trends", handler: GetStatsTrends, path: "/dashboard/trends?app_ids=unknown,,&period=1h"},
		{name: "regions", handler: GetRegionDistribution, path: "/dashboard/regions?app_ids=unknown&scope=international"},
		{name: "users", handler: GetUserStats, path: "/dashboard/users?period=7d"},
		{name: "finance", handler: GetFinanceStats, path: "/dashboard/finance?app_ids=unknown"},
		{name: "finance trends", handler: GetFinanceTrends, path: "/dashboard/finance/trends?period=30d"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeDashboardHandler(testCase.handler, http.MethodGet, testCase.path, "owner-without-apps")
			require.Equal(t, http.StatusOK, response.Code)
		})
	}
}

func TestDashboardHandlersRejectMissingAuthentication(t *testing.T) {
	setupDashboardHandlerCoverageEnv(t)
	tests := []struct {
		name    string
		handler gin.HandlerFunc
	}{
		{name: "stats", handler: GetDashboardStats},
		{name: "realtime", handler: GetRealtimeStats},
		{name: "server load", handler: GetServerLoad},
		{name: "trends", handler: GetStatsTrends},
		{name: "regions", handler: GetRegionDistribution},
		{name: "users", handler: GetUserStats},
		{name: "finance", handler: GetFinanceStats},
		{name: "finance trends", handler: GetFinanceTrends},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeDashboardHandler(testCase.handler, http.MethodGet, "/dashboard", "")
			require.Equal(t, http.StatusUnauthorized, response.Code)
		})
	}
}

func TestGetServerLoadReturnsHeartbeatConfiguration(t *testing.T) {
	setupDashboardHandlerCoverageEnv(t)

	response := invokeDashboardHandler(GetServerLoad, http.MethodGet, "/dashboard/load", "owner-load")
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, "low", body["level"])
	require.Equal(t, float64(30), body["heartbeat_config"].(map[string]any)["min_interval"])
	require.Equal(t, float64(300), body["heartbeat_config"].(map[string]any)["max_interval"])
}

func TestDashboardHelpersNormalizeAndFilterAppIDs(t *testing.T) {
	db := setupDashboardHandlerCoverageEnv(t)
	require.NoError(t, db.Create([]models.App{
		{AppID: "owned-a", UserID: "owner-helper", Name: "A"},
		{AppID: "owned-b", UserID: "owner-helper", Name: "B"},
		{AppID: "other", UserID: "other-owner", Name: "Other"},
	}).Error)

	require.Equal(t, []string{"owned-a", "owned-b", "other"}, splitAppIDs(" owned-a, ,owned-b,other "))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	filtered, err := filterOwnedAppIDs(c, "owner-helper", []string{"other", "owned-b", "owned-b"})
	require.NoError(t, err)
	require.Equal(t, []string{"owned-b", "owned-b"}, filtered)
}

func TestAgentDashboardHandlersReturnEmptyResultsWithoutAuthorizedApps(t *testing.T) {
	setupDashboardHandlerCoverageEnv(t)
	agent := &models.Agent{AgentID: "agent-dashboard-empty", UserID: "agent-owner", Name: "Agent"}
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		path    string
	}{
		{name: "trends", handler: GetAgentStatsTrends, path: "/agent/dashboard/trends"},
		{name: "regions", handler: GetAgentRegionDistribution, path: "/agent/dashboard/regions"},
		{name: "users", handler: GetAgentUserStats, path: "/agent/dashboard/users"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodGet, testCase.path, nil)
			c.Set("agent", agent)
			testCase.handler(c)
			require.Equal(t, http.StatusOK, response.Code)
		})
	}
}

func TestAgentDashboardHandlersRejectMissingAgent(t *testing.T) {
	setupDashboardHandlerCoverageEnv(t)
	for _, testCase := range []struct {
		name    string
		handler gin.HandlerFunc
	}{
		{name: "trends", handler: GetAgentStatsTrends},
		{name: "regions", handler: GetAgentRegionDistribution},
		{name: "users", handler: GetAgentUserStats},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodGet, "/agent/dashboard", nil)
			testCase.handler(c)
			require.Equal(t, http.StatusUnauthorized, response.Code)
		})
	}
}
