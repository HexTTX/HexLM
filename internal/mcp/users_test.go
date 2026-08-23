/******************************************************************************
 *  File: internal/mcp/users_test.go
 *  Description: Unit tests for users module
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
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func useMCPUserTestServices(t *testing.T, db *gorm.DB) {
	t.Helper()

	originalAgentPortalUsers := mcpAgentPortalUserService
	mcpAgentPortalUserService = func() *services.AgentPortalUserService {
		return services.NewAgentPortalUserService(db)
	}
	t.Cleanup(func() { mcpAgentPortalUserService = originalAgentPortalUsers })

	originalManagement := mcpLicenseUserManagementService
	mcpLicenseUserManagementService = func() *services.LicenseUserManagementService {
		return services.NewLicenseUserManagementService(db)
	}
	t.Cleanup(func() { mcpLicenseUserManagementService = originalManagement })
}

func TestListUsersHandlerScopesAgentUsersAndRedactsSensitiveFields(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)

	apps := []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	}
	for _, app := range apps {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	now := time.Now()
	users := []models.LicenseUser{
		{
			UserID: "user-authorized", AppID: "app-authorized", AgentID: "agent-a", Username: "authorized",
			Email: "MCP-MUST-NOT-LEAK@example.test", Phone: "MCP-MUST-NOT-LEAK", DeviceID: "MCP-MUST-NOT-LEAK",
			LastLoginIP: "MCP-MUST-NOT-LEAK", BalanceTime: 10, Status: models.UserStatusActive, CreatedAt: now,
		},
		{UserID: "user-unassigned", AppID: "app-unassigned", AgentID: "agent-a", Username: "unassigned", BalanceTime: 99, Status: models.UserStatusActive, CreatedAt: now},
		{UserID: "user-other-agent", AppID: "app-authorized", AgentID: "agent-b", Username: "other-agent", BalanceTime: 99, Status: models.UserStatusActive, CreatedAt: now},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}

	result, err := listUsersTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest(`{"page":1,"page_size":20}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	payload := toolErrorText(t, result)
	var response listUsersResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "user-authorized", response.Items[0].UserID)
	require.Equal(t, "app-authorized", response.Items[0].AppID)
	require.Equal(t, "authorized", response.Items[0].Username)
	require.Equal(t, models.UserStatusActive, response.Items[0].Status)
	require.Equal(t, 10, response.Items[0].BalanceTime)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK")

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(payload), &raw))
	var items []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw["items"], &items))
	for _, key := range []string{"email", "phone", "device_id", "last_login_ip", "password_hash", "pending_verify_code"} {
		require.NotContains(t, items[0], key)
	}

	result, err = listUsersTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest(`{"app_id":"app-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestListUsersHandlerSanitizesBackendFailures(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	db := setupMCPAgentAppsTestDB(t)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	result, err := listUsersTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolListUsersUnavailable.Error(), toolErrorText(t, result))
	require.NotContains(t, toolErrorText(t, result), "database is closed")
}

func TestListUsersHandlerScopesAdministratorToOwnedApplications(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)

	apps := []models.App{
		{AppID: "app-owned", UserID: "owner-a", Name: "Owned", Status: "active"},
		{AppID: "app-other", UserID: "owner-b", Name: "Other", Status: "active"},
	}
	for _, app := range apps {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, user := range []models.LicenseUser{
		{UserID: "user-owned", AppID: "app-owned", Username: "owned", BalanceTime: 1, Status: models.UserStatusActive},
		{UserID: "user-other", AppID: "app-other", Username: "other", BalanceTime: 1, Status: models.UserStatusActive},
	} {
		require.NoError(t, db.Create(&user).Error)
	}

	result, err := listUsersTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{"app_id":"app-owned"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response listUsersResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "user-owned", response.Items[0].UserID)

	result, err = getUserTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{"user_id":"user-other"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUserNotFound.Error(), toolErrorText(t, result))
}

func TestGetUserHandlerScopesUsersAndRedactsSensitiveFields(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, user := range []models.LicenseUser{
		{UserID: "user-authorized", AppID: "app-authorized", AgentID: "agent-a", Username: "authorized", Email: "MCP-MUST-NOT-LEAK@example.test", Status: models.UserStatusActive},
		{UserID: "user-unassigned", AppID: "app-unassigned", AgentID: "agent-a", Username: "unassigned", Status: models.UserStatusActive},
	} {
		require.NoError(t, db.Create(&user).Error)
	}

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}
	result, err := getUserTool().call(context.Background(), principal, toolCallRequest(`{"user_id":"user-authorized"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	payload := toolErrorText(t, result)
	require.Contains(t, payload, `"id":"user-authorized"`)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK")

	result, err = getUserTool().call(context.Background(), principal, toolCallRequest(`{"user_id":"user-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUserNotFound.Error(), toolErrorText(t, result))
}

func TestSearchUsersHandlerScopesAgentUsers(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, user := range []models.LicenseUser{
		{UserID: "user-authorized", AppID: "app-authorized", AgentID: "agent-a", Username: "shared-keyword", Status: models.UserStatusActive},
		{UserID: "user-unassigned", AppID: "app-unassigned", AgentID: "agent-a", Username: "shared-keyword", Status: models.UserStatusActive},
	} {
		require.NoError(t, db.Create(&user).Error)
	}

	result, err := searchUsersTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest(`{"keyword":"shared-keyword"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response listUsersResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "user-authorized", response.Items[0].UserID)
}

func TestListUsersHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	definition := listUsersTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])

	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("list_users must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	result, err := definition.call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"unexpected":true}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolListUsersInvalidArguments.Error(), toolErrorText(t, result))
}

func TestUserReadToolsRejectInvalidArgumentsBeforeQuerying(t *testing.T) {
	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("user read tools must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}
	for _, testCase := range []struct {
		definition ToolDefinition
		arguments  string
		expected   error
	}{
		{definition: getUserTool(), arguments: `{}`, expected: ErrToolGetUserInvalidArguments},
		{definition: searchUsersTool(), arguments: `{}`, expected: ErrToolSearchUsersInvalidArgs},
	} {
		result, err := testCase.definition.call(context.Background(), principal, toolCallRequest(testCase.arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, testCase.expected.Error(), toolErrorText(t, result))
	}
}
