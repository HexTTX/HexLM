/******************************************************************************
 *  File: internal/mcp/reset_password_test.go
 *  Description: Unit tests for reset_password module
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
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func TestParseResetPasswordArgumentsPreservesPasswordRunes(t *testing.T) {
	userID, password, err := parseResetPasswordArguments(toolCallRequest(`{"user_id":" user-a ","new_password":" 密码Aa123456 "}`))

	require.NoError(t, err)
	require.Equal(t, "user-a", userID)
	require.Equal(t, " 密码Aa123456 ", password)
}

func TestResetPasswordHandlerHashesPasswordAndRevokesSessions(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-agent", UserID: "owner-a", Name: "Agent", AgentEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "user-agent", AppID: "app-agent", AgentID: "agent-a", Username: "agent-user", PasswordHash: "old-hash",
	}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-agent", AppID: "app-agent", UserID: "user-agent", SessionToken: "token-agent", Status: models.SessionStatusOnline}).Error)

	result, err := resetPasswordTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-agent"},
	}, toolCallRequest(`{"user_id":"user-agent","new_password":"Secret123"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-agent").First(&user).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("Secret123")))
	require.NotEqual(t, "Secret123", user.PasswordHash)
	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-agent").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
}

func TestResetPasswordHandlerRejectsWeakPasswordBeforeScopeLookup(t *testing.T) {
	original := allowMCPAgentWrite
	allowMCPAgentWrite = func(context.Context, string, kit.AgentWriteRateLimit) (bool, error) { return true, nil }
	t.Cleanup(func() { allowMCPAgentWrite = original })
	result, err := resetPasswordTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"user_id":"user-agent","new_password":"weak"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolResetPasswordInvalidArguments.Error(), toolErrorText(t, result))
}
