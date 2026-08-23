/******************************************************************************
 *  File: internal/mcp/delete_user_test.go
 *  Description: Unit tests for delete_user module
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
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDeleteUserHandlerDeletesScopedUserAfterConfirmation(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.UserStorage{}))
	useMCPAgentAppsTestService(t, db)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-agent", UserID: "owner-a", Name: "Agent", AgentEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "user-agent", AppID: "app-agent", AgentID: "agent-a", Username: "agent-user", Status: models.UserStatusActive,
	}).Error)

	result, err := deleteUserTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-agent"},
	}, toolCallRequest(`{"user_id":"user-agent","confirm":true,"reason":"account cleanup"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Contains(t, toolErrorText(t, result), `"deleted":true`)
	var user models.LicenseUser
	require.ErrorIs(t, db.Where("user_id = ?", "user-agent").First(&user).Error, gorm.ErrRecordNotFound)
}

func TestDeleteUserToolRequiresConfirmationAndReason(t *testing.T) {
	_, err := deleteUserTool().authorizeInvocation(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"user_id":"user-agent"}`))
	require.ErrorIs(t, err, ErrToolConfirmationRequired)
}
