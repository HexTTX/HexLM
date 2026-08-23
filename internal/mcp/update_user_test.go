/******************************************************************************
 *  File: internal/mcp/update_user_test.go
 *  Description: Unit tests for update_user module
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

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUpdateUserHandlerUpdatesOnlyScopedAgentUser(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-agent", UserID: "owner-a", Name: "Agent", AgentEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-a", UserID: "owner-a", Name: "Agent A", AuthorizedApps: models.StringArray{"app-agent"}}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "user-agent", AppID: "app-agent", AgentID: "agent-a", Username: "agent-user", Status: models.UserStatusActive,
	}).Error)

	result, err := updateUserTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-agent"},
	}, toolCallRequest(`{"user_id":"user-agent","email":"new@example.com","balance_time":42}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	var summary mcpUserSummary
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &summary))
	require.Equal(t, 42, summary.BalanceTime)
	var stored models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-agent").First(&stored).Error)
	require.Equal(t, "new@example.com", stored.Email)
}

func TestUpdateUserHandlerRejectsInvalidArgumentsBeforeScopeLookup(t *testing.T) {
	allowMCPAgentUserCreationForTest(t)
	result, err := updateUserTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"user_id":"user-agent","status":"hidden"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUpdateUserInvalidArguments.Error(), toolErrorText(t, result))
}
