/******************************************************************************
 *  File: internal/mcp/grant_trial_test.go
 *  Description: Unit tests for grant_trial module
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
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGrantTrialHandlerScopesAdminUserAndReturnsUpdatedSummary(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.BalanceLog{}))
	useMCPUserTestServices(t, db)
	discardMCPToolCallAudit(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-trial", UserID: "owner-a", Name: "Trial", BillingMode: "time", Status: "active",
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "user-trial", AppID: "app-trial", Username: "trial-user", Status: models.UserStatusExpired,
		BalanceTime: 5, BalancePoints: 2,
	}).Error)

	result, err := grantTrialTool().call(context.Background(), Principal{
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"user_id":"user-trial","time_value":30,"points_value":8,"reason":"welcome"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	var summary mcpUserSummary
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &summary))
	require.Equal(t, 35, summary.BalanceTime)
	require.Equal(t, 10, summary.BalancePoints)
	require.Equal(t, models.UserStatusActive, summary.Status)
}

func TestGrantTrialHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	original := mcpLicenseUserManagementService
	mcpLicenseUserManagementService = func() *services.LicenseUserManagementService {
		t.Fatal("grant_trial must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpLicenseUserManagementService = original })
	discardMCPToolCallAudit(t)

	result, err := grantTrialTool().call(context.Background(), Principal{
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"user_id":"user-trial","time_value":0,"points_value":0}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolGrantTrialInvalidArguments.Error(), toolErrorText(t, result))
}
