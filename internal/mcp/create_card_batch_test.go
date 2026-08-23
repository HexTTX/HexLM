/******************************************************************************
 *  File: internal/mcp/create_card_batch_test.go
 *  Description: Unit tests for create_card_batch module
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

func TestCreateCardBatchHandlerCreatesOwnedCardsWithoutRevealingCodes(t *testing.T) {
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
	result, err := createCardBatchTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","type":"month","count":2,"prefix":"MCP"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "code")

	var response createCardBatchResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Len(t, response.Cards, 2)
	require.Equal(t, 2, response.Count)
	require.NotEmpty(t, response.BatchNo)
	for _, card := range response.Cards {
		require.Equal(t, "app-owned", card.AppID)
		require.Equal(t, models.CardStatusUnused, card.Status)
		require.NotEmpty(t, card.BatchNo)
	}

	var stored []models.Card
	require.NoError(t, db.Where("app_id = ?", "app-owned").Find(&stored).Error)
	require.Len(t, stored, 2)
	require.Equal(t, models.CardUsageLogin, stored[0].UsageType)
	require.NotEmpty(t, stored[0].Code)
}

func TestCreateCardBatchHandlerRejectsUnauthorizedApplication(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}))
	useMCPCardTestService(t, db)
	discardMCPToolCallAudit(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-other", UserID: "owner-b", Name: "Other",
	}).Error)

	result, err := createCardBatchTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"app_id":"app-other","type":"month","count":1}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestCreateCardBatchHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	definition := createCardBatchTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])
	require.Equal(t, []string{"app_id", "type", "count"}, definition.InputSchema["required"])

	result, err := definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"app_id":"app-owned","type":"month","count":0}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCreateCardBatchInvalidArguments.Error(), toolErrorText(t, result))
}
