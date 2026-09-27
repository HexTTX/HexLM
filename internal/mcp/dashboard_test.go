/******************************************************************************
 *  File: internal/mcp/dashboard_test.go
 *  Description: Unit tests for dashboard module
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func useMCPDashboardTestService(t *testing.T, db *gorm.DB) {
	t.Helper()

	original := mcpDashboardService
	mcpDashboardService = func() *services.DashboardService {
		return services.NewDashboardService(db)
	}
	t.Cleanup(func() { mcpDashboardService = original })
}

func TestDashboardStatsHandlerScopesStatisticsToAdministrator(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPDashboardTestService(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-owned-active", UserID: "owner-a", Name: "Owned active", Status: "active"},
		{AppID: "app-owned-inactive", UserID: "owner-a", Name: "Owned inactive", Status: "inactive"},
		{AppID: "app-other", UserID: "owner-b", Name: "Other", Status: "active"},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, user := range []models.EndUser{
		{EndUserID: "user-owned-a", AppID: "app-owned-active", Mode: models.EndUserModeAccount, CreatedAt: time.Now()},
		{EndUserID: "user-owned-b", AppID: "app-owned-inactive", Mode: models.EndUserModeAccount, CreatedAt: time.Now()},
		{EndUserID: "user-other", AppID: "app-other", Mode: models.EndUserModeAccount, CreatedAt: time.Now()},
	} {
		require.NoError(t, db.Create(&user).Error)
	}

	result, err := dashboardStatsTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response mcpDashboardStats
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(2), response.TotalApps)
	require.Equal(t, int64(1), response.ActiveApps)
	require.Equal(t, int64(2), response.TotalUsers)
}

func TestDashboardStatsHandlerRejectsArgumentsAndAgentRoleBeforeQuerying(t *testing.T) {
	original := mcpDashboardService
	mcpDashboardService = func() *services.DashboardService {
		t.Fatal("dashboard_stats must reject unauthorized invocations before querying")
		return nil
	}
	t.Cleanup(func() { mcpDashboardService = original })
	discardMCPToolCallAudit(t)

	definition := dashboardStatsTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])

	admin := Principal{OwnerType: models.MCPTokenOwnerTypeAdmin, UserID: "owner-a", Role: models.UserRoleAdmin, PermissionLevel: models.MCPTokenPermissionReadOnly}
	result, err := definition.call(context.Background(), admin, toolCallRequest(`{"unexpected":true}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUnexpectedArguments.Error(), toolErrorText(t, result))

	result, err = definition.call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolNotAuthorized.Error(), toolErrorText(t, result))
}
