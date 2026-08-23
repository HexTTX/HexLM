/******************************************************************************
 *  File: internal/mcp/create_user_test.go
 *  Description: Unit tests for create_user module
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

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func allowMCPAgentUserCreationForTest(t *testing.T) {
	t.Helper()
	original := allowMCPAgentWrite
	allowMCPAgentWrite = func(context.Context, string, kit.AgentWriteRateLimit) (bool, error) {
		return true, nil
	}
	t.Cleanup(func() { allowMCPAgentWrite = original })
}

func TestCreateUserHandlerCreatesAgentUserOnlyInAuthorizedApp(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true, DefaultUnbindQuota: 7},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}
	result, err := createUserTool().call(WithClientIP(context.Background(), "127.0.0.1"), principal, toolCallRequest(`{"app_id":"app-authorized","username":"agent-user","password":"Secret123","email":"private@example.test","vip_level":2,"balance_time":60,"balance_points":30}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "private@example.test")
	require.NotContains(t, payload, "Secret123")

	var response mcpUserSummary
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, "app-authorized", response.AppID)
	require.Equal(t, "agent-user", response.Username)
	require.Equal(t, 7, response.UnbindQuota)

	var created models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", response.UserID).First(&created).Error)
	require.Equal(t, "agent-a", created.AgentID)
	require.Equal(t, 7, created.UnbindQuota)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(created.PasswordHash), []byte("Secret123")))

	result, err = createUserTool().call(WithClientIP(context.Background(), "127.0.0.1"), principal, toolCallRequest(`{"app_id":"app-unassigned","username":"outside-scope"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("username = ?", "outside-scope").Count(&count).Error)
	require.Zero(t, count)
}

func TestCreateUserHandlerScopesAdministratorAndRejectsConflicts(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-owned", UserID: "owner-a", Name: "Owned", Status: "active"},
		{AppID: "app-other", UserID: "owner-b", Name: "Other", Status: "active"},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	principal := Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}

	result, err := createUserTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","username":"admin-user"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	result, err = createUserTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","username":"admin-user"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCreateUserConflict.Error(), toolErrorText(t, result))

	result, err = createUserTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-other","username":"outside-owner"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestCreateUserHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	originalManagement := mcpLicenseUserManagementService
	mcpLicenseUserManagementService = func() *services.LicenseUserManagementService {
		t.Fatal("create_user must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpLicenseUserManagementService = originalManagement })
	discardMCPToolCallAudit(t)

	result, err := createUserTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"app_id":"app-owned","username":"admin-user","password":"weak"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCreateUserInvalidArguments.Error(), toolErrorText(t, result))
}

func TestParseCreateUserRawRejectsNegativeBalances(t *testing.T) {
	for _, raw := range []string{
		`{"app_id":"app","username":"user","vip_level":-1}`,
		`{"app_id":"app","username":"user","balance_time":-1}`,
		`{"app_id":"app","username":"user","balance_points":-1}`,
	} {
		var arguments map[string]json.RawMessage
		require.NoError(t, json.Unmarshal([]byte(raw), &arguments))
		_, err := parseCreateUserRaw(arguments)
		require.ErrorIs(t, err, ErrToolCreateUserInvalidArguments)
	}
}
