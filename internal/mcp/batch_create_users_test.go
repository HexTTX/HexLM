/******************************************************************************
 *  File: internal/mcp/batch_create_users_test.go
 *  Description: Unit tests for batch_create_users module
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

func TestBatchCreateUsersHandlerCreatesAgentUsersInAuthorizedApps(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)
	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true, DefaultUnbindQuota: 7},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true, DefaultUnbindQuota: 9},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-a", UserID: "owner-a", Name: "Agent A", AuthorizedApps: models.StringArray{"app-authorized"}}).Error)

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}
	result, err := batchCreateUsersTool().call(WithClientIP(context.Background(), "127.0.0.1"), principal, toolCallRequest(`{"users":[{"app_id":"app-authorized","username":"agent-a","password":"Secret123","email":"private@example.test"},{"app_id":"app-authorized","username":"agent-b","balance_time":60}]}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "private@example.test")
	require.NotContains(t, payload, "Secret123")

	var response batchCreateUsersResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, 2, response.Count)
	require.Len(t, response.Items, 2)
	var created models.LicenseUser
	require.NoError(t, db.Where("username = ?", "agent-a").First(&created).Error)
	require.Equal(t, "agent-a", created.AgentID)
	require.Equal(t, 7, created.UnbindQuota)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(created.PasswordHash), []byte("Secret123")))

	result, err = batchCreateUsersTool().call(WithClientIP(context.Background(), "127.0.0.1"), principal, toolCallRequest(`{"users":[{"app_id":"app-authorized","username":"must-roll-back"},{"app_id":"app-unassigned","username":"outside-scope"}]}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("username = ?", "must-roll-back").Count(&count).Error)
	require.Zero(t, count)
}

func TestBatchCreateUsersHandlerScopesAdministratorAndRollsBackConflicts(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)
	for _, app := range []models.App{
		{AppID: "app-owned", UserID: "owner-a", Name: "Owned", Status: "active"},
		{AppID: "app-other", UserID: "owner-b", Name: "Other", Status: "active"},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	require.NoError(t, db.Create(&models.LicenseUser{AppID: "app-owned", Username: "already-exists"}).Error)

	principal := Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}
	result, err := batchCreateUsersTool().call(context.Background(), principal, toolCallRequest(`{"users":[{"app_id":"app-owned","username":"created-before-conflict"},{"app_id":"app-owned","username":"already-exists"}]}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCreateUserConflict.Error(), toolErrorText(t, result))
	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("username = ?", "created-before-conflict").Count(&count).Error)
	require.Zero(t, count)

	result, err = batchCreateUsersTool().call(context.Background(), principal, toolCallRequest(`{"users":[{"app_id":"app-other","username":"outside-owner"}]}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestBatchCreateUsersHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	originalManagement := mcpLicenseUserManagementService
	mcpLicenseUserManagementService = func() *services.LicenseUserManagementService {
		t.Fatal("batch_create_users must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpLicenseUserManagementService = originalManagement })
	discardMCPToolCallAudit(t)

	result, err := batchCreateUsersTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"users":[{"app_id":"app-owned","username":"user","unknown":true}]}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolBatchCreateUsersInvalidArguments.Error(), toolErrorText(t, result))

	result, err = batchCreateUsersTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"users":[{"app_id":"app-owned","username":"user","password":"weak"}]}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolBatchCreateUsersInvalidArguments.Error(), toolErrorText(t, result))

	tooMany := make([]map[string]any, services.MaxLicenseUserBatchCreateCount+1)
	for i := range tooMany {
		tooMany[i] = map[string]any{"app_id": "app-owned", "username": "user" + string(rune('a'+i%26))}
	}
	encoded, err := json.Marshal(map[string]any{"users": tooMany})
	require.NoError(t, err)
	result, err = batchCreateUsersTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(string(encoded)))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolBatchCreateUsersInvalidArguments.Error(), toolErrorText(t, result))
}

func TestBatchCreateUsersToolUsesDedicatedRateLimit(t *testing.T) {
	definition := batchCreateUsersTool()
	require.NotNil(t, definition.Handler)
	require.Equal(t, ToolRoleBoth, definition.Role)
	require.Equal(t, ToolScopeRoleScoped, definition.Scope)
	require.Equal(t, "agent.user.batch_update", definition.RateLimitKey)
	_, ok := kit.AgentWriteRateLimitFor(definition.RateLimitKey)
	require.True(t, ok)
}
