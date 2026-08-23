/******************************************************************************
 *  File: internal/mcp/create_card_test.go
 *  Description: Unit tests for create_card module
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

func TestCreateCardHandlerCreatesOwnedCardWithoutRevealingCode(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}))
	useMCPCardTestService(t, db)
	discardMCPToolCallAudit(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-owned", UserID: "owner-a", Name: "Owned",
	}).Error)

	principal := Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}
	result, err := createCardTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","code":"MCP-CARD-SECRET","type":"month","expires_at":"2026-08-20"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "MCP-CARD-SECRET")
	require.NotContains(t, payload, `"code"`)

	var response mcpCardSummary
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, "app-owned", response.AppID)
	require.Equal(t, "month", response.Type)
	require.Equal(t, models.CardStatusUnused, response.Status)
	require.NotEmpty(t, response.CardID)
	require.NotEmpty(t, response.BatchNo)

	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", response.CardID).First(&stored).Error)
	require.Equal(t, "MCP-CARD-SECRET", stored.Code)
	require.Equal(t, 43200, stored.TimeValue)
	require.NotNil(t, stored.ExpiresAt)

	result, err = createCardTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","code":"MCP-CARD-SECRET","type":"month"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCreateCardConflict.Error(), toolErrorText(t, result))
}

func TestCreateCardHandlerRejectsUnauthorizedApplication(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}))
	useMCPCardTestService(t, db)
	discardMCPToolCallAudit(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-other", UserID: "owner-b", Name: "Other",
	}).Error)

	result, err := createCardTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"app_id":"app-other","code":"MCP-OUTSIDE","type":"month"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))

	var count int64
	require.NoError(t, db.Model(&models.Card{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestCreateCardHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	original := mcpAdminCardService
	mcpAdminCardService = func() *services.AdminCardService {
		t.Fatal("create_card must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAdminCardService = original })
	discardMCPToolCallAudit(t)

	definition := createCardTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])
	require.Equal(t, []string{"app_id", "code", "type"}, definition.InputSchema["required"])
	require.Equal(t, ToolRoleAdmin, definition.Role)
	require.Equal(t, ToolScopeGlobal, definition.Scope)

	requests := []string{
		`{"app_id":"app-owned","code":"MCP","type":"month","unknown":true}`,
		`{"app_id":"app-owned","code":"MCP","type":"month","expires_at":"2026-02-30"}`,
		`{"app_id":"app-owned","code":"MCP","type":"month","usage_type":"invalid"}`,
		`{"app_id":"app-owned","code":"MCP","type":"month","time_value":-1}`,
		`{"app_id":"app-owned","code":"123456789012345678901234567890123","type":"month"}`,
	}
	for _, arguments := range requests {
		result, err := definition.call(context.Background(), Principal{
			OwnerType:       models.MCPTokenOwnerTypeAdmin,
			UserID:          "owner-a",
			Role:            models.UserRoleAdmin,
			PermissionLevel: models.MCPTokenPermissionOperations,
		}, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolCreateCardInvalidArguments.Error(), toolErrorText(t, result))
	}
}
