/******************************************************************************
 *  File: internal/mcp/unbind_device_test.go
 *  Description: Unit tests for unbind_device module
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
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUnbindDeviceHandlerUnbindsScopedAgentUserAndSessions(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)
	originalAuth := mcpClientAuthService
	mcpClientAuthService = func() *services.ClientAuthService { return services.NewClientAuthService(db) }
	t.Cleanup(func() { mcpClientAuthService = originalAuth })
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-agent", UserID: "owner-a", Name: "Agent", AgentEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "user-agent", AppID: "app-agent", AgentID: "agent-a", Username: "agent-user", DeviceID: "device-old", UnbindQuota: 1,
	}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-agent", AppID: "app-agent", UserID: "user-agent", SessionToken: "token-agent", Status: models.SessionStatusOnline}).Error)

	result, err := unbindDeviceTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-agent"},
	}, toolCallRequest(`{"user_id":"user-agent"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-agent").First(&user).Error)
	require.Empty(t, user.DeviceID)
	require.Equal(t, 1, user.UnbindQuota)
	require.Equal(t, 1, user.AdminUnbindCount)
	require.Zero(t, user.UnbindCountToday)
	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-agent").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
}

func TestUnbindDeviceHandlerRejectsUnknownArguments(t *testing.T) {
	allowMCPAgentUserCreationForTest(t)
	result, err := unbindDeviceTool().call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"user_id":"user-agent","extra":true}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUnbindDeviceInvalidArguments.Error(), toolErrorText(t, result))
}
