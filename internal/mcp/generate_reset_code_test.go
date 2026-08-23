/******************************************************************************
 *  File: internal/mcp/generate_reset_code_test.go
 *  Description: Unit tests for generate_reset_code module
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

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGenerateResetCodeHandlerStoresVerifierAndReturnsExpiry(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPUserTestServices(t, db)
	useMCPAgentAppsTestService(t, db)
	discardMCPToolCallAudit(t)
	original := allowMCPAgentWrite
	allowMCPAgentWrite = func(context.Context, string, kit.AgentWriteRateLimit) (bool, error) { return true, nil }
	t.Cleanup(func() { allowMCPAgentWrite = original })
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-agent", UserID: "owner-a", Name: "Agent", AgentEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "user-agent", AppID: "app-agent", AgentID: "agent-a", Username: "agent-user",
	}).Error)

	result, err := generateResetCodeTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-agent"},
	}, toolCallRequest(`{"user_id":"user-agent","reveal":true}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	var response struct {
		ResetCode string    `json:"reset_code"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Len(t, response.ResetCode, 8)
	require.True(t, response.ExpiresAt.After(time.Now().Add(23*time.Hour)))
	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-agent").First(&user).Error)
	require.NotEqual(t, response.ResetCode, user.PendingVerifyCode)
	require.NotNil(t, user.PendingVerifyExpires)
}

func TestGenerateResetCodeHandlerRequiresExplicitReveal(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPUserTestServices(t, db)
	useMCPAgentAppsTestService(t, db)
	discardMCPToolCallAudit(t)
	original := allowMCPAgentWrite
	allowMCPAgentWrite = func(context.Context, string, kit.AgentWriteRateLimit) (bool, error) { return true, nil }
	t.Cleanup(func() { allowMCPAgentWrite = original })
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-agent", UserID: "owner-a", Name: "Agent", AgentEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "user-agent", AppID: "app-agent", AgentID: "agent-a", Username: "agent-user",
	}).Error)

	result, err := generateResetCodeTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-agent"},
	}, toolCallRequest(`{"user_id":"user-agent"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolSensitiveRevealRequired.Error(), toolErrorText(t, result))

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-agent").First(&user).Error)
	require.Empty(t, user.PendingVerifyCode)
	require.Nil(t, user.PendingVerifyExpires)
}

func TestGenerateResetCodeHandlerRejectsUnknownArguments(t *testing.T) {
	original := allowMCPAgentWrite
	allowMCPAgentWrite = func(context.Context, string, kit.AgentWriteRateLimit) (bool, error) { return true, nil }
	t.Cleanup(func() { allowMCPAgentWrite = original })
	result, err := generateResetCodeTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"user_id":"user-agent","reveal":true,"unexpected":true}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolGenerateResetCodeInvalidArguments.Error(), toolErrorText(t, result))
}
