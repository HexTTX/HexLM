/******************************************************************************
 *  File: internal/mcp/cards_test.go
 *  Description: Unit tests for cards module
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

func useMCPCardTestService(t *testing.T, db *gorm.DB) {
	t.Helper()

	original := mcpAdminCardService
	mcpAdminCardService = func() *services.AdminCardService {
		return services.NewAdminCardService(db)
	}
	t.Cleanup(func() { mcpAdminCardService = original })
}

func useMCPAgentCardTestService(t *testing.T, db *gorm.DB) {
	t.Helper()

	original := mcpAgentPortalCardService
	mcpAgentPortalCardService = func() *services.AgentPortalCardService {
		return services.NewAgentPortalCardService(db)
	}
	t.Cleanup(func() { mcpAgentPortalCardService = original })
}

func TestListCardsHandlerScopesAgentCardsAndRedactsSensitiveFields(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}, &models.AgentAuditRecord{}))
	useMCPAgentAppsTestService(t, db)
	useMCPCardTestService(t, db)
	useMCPAgentCardTestService(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	usedBy := "MCP-MUST-NOT-LEAK-USER"
	for _, card := range []models.Card{
		{CardID: "card-authorized", AppID: "app-authorized", AgentID: "agent-a", Code: "MCP-MUST-NOT-LEAK-CODE", Type: "month", Status: models.CardStatusUnused, Remark: "MCP-MUST-NOT-LEAK-REMARK", UsedBy: &usedBy},
		{CardID: "card-unassigned", AppID: "app-unassigned", AgentID: "agent-a", Code: "MCP-UNASSIGNED", Type: "month", Status: models.CardStatusUnused},
		{CardID: "card-other-agent", AppID: "app-authorized", AgentID: "agent-b", Code: "MCP-OTHER-AGENT", Type: "month", Status: models.CardStatusUnused},
	} {
		require.NoError(t, db.Create(&card).Error)
	}
	for _, record := range []models.AgentAuditRecord{
		{RecordID: "record-authorized", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized", CardID: "card-authorized", CardCode: "MCP-MUST-NOT-LEAK-CODE"},
		{RecordID: "record-unassigned", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned", CardID: "card-unassigned", CardCode: "MCP-UNASSIGNED"},
		{RecordID: "record-other-agent", UserID: "owner-a", AgentID: "agent-b", AppID: "app-authorized", CardID: "card-other-agent", CardCode: "MCP-OTHER-AGENT"},
	} {
		require.NoError(t, db.Create(&record).Error)
	}

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}
	result, err := listCardsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-authorized"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK")

	var response listCardsResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "card-authorized", response.Items[0].CardID)

	result, err = queryCardTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-authorized","card_id":"card-authorized"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.NotContains(t, toolErrorText(t, result), "MCP-MUST-NOT-LEAK")

	result, err = queryCardTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-authorized","card_id":"card-authorized","reveal":true}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolSensitiveRevealDenied.Error(), toolErrorText(t, result))

	result, err = queryCardTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-authorized","card_id":"card-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCardNotFound.Error(), toolErrorText(t, result))

	result, err = listCardsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestListCardsHandlerScopesAdministratorToOwnedApplication(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}))
	useMCPCardTestService(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-owned", UserID: "owner-a", Name: "Owned", Status: "active"},
		{AppID: "app-other", UserID: "owner-b", Name: "Other", Status: "active"},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, card := range []models.Card{
		{CardID: "card-owned", AppID: "app-owned", Code: "OWNED", Type: "month", Status: models.CardStatusUnused},
		{CardID: "card-other", AppID: "app-other", Code: "OTHER", Type: "month", Status: models.CardStatusUnused},
	} {
		require.NoError(t, db.Create(&card).Error)
	}

	principal := Principal{OwnerType: models.MCPTokenOwnerTypeAdmin, UserID: "owner-a", Role: models.UserRoleAdmin, PermissionLevel: models.MCPTokenPermissionReadOnly}
	result, err := listCardsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var response listCardsResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "card-owned", response.Items[0].CardID)

	result, err = queryCardTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","card_id":"card-other"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCardNotFound.Error(), toolErrorText(t, result))

	result, err = listCardsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-other"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))

	result, err = queryCardTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","card_id":"card-owned","reveal":true}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolSensitiveRevealDenied.Error(), toolErrorText(t, result))

	result, err = queryCardTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"app_id":"app-owned","card_id":"card-owned","reveal":true}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	var revealed mcpCardQueryResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &revealed))
	require.Equal(t, "OWNED", revealed.Code)
}

func TestCardStatsHandlerScopesAuthorizedApplications(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}, &models.AgentAuditRecord{}))
	useMCPAgentAppsTestService(t, db)
	useMCPCardTestService(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, card := range []models.Card{
		{CardID: "card-authorized", AppID: "app-authorized", Code: "AUTHORIZED", Type: "month", Status: models.CardStatusUnused},
		{CardID: "card-unassigned", AppID: "app-unassigned", Code: "UNASSIGNED", Type: "month", Status: models.CardStatusDisabled},
	} {
		require.NoError(t, db.Create(&card).Error)
	}
	for _, record := range []models.AgentAuditRecord{
		{RecordID: "record-authorized", UserID: "owner-a", AgentID: "agent-a", AppID: "app-authorized", CardID: "card-authorized", CardCode: "AUTHORIZED"},
		{RecordID: "record-unassigned", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned", CardID: "card-unassigned", CardCode: "UNASSIGNED"},
	} {
		require.NoError(t, db.Create(&record).Error)
	}

	result, err := cardStatsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var agentStats mcpCardStatsResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &agentStats))
	require.Equal(t, int64(1), agentStats.Total)
	require.Equal(t, int64(1), agentStats.Unused)
	require.Len(t, agentStats.ByApp, 1)
	require.Equal(t, "app-authorized", agentStats.ByApp[0].AppID)

	result, err = cardStatsTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{"app_id":"app-authorized"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	var adminStats mcpCardStatsResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &adminStats))
	require.Equal(t, int64(1), adminStats.Total)
	require.Equal(t, int64(1), adminStats.Unused)
}

func TestListCardsHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	original := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("list_cards must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = original })
	discardMCPToolCallAudit(t)

	result, err := listCardsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"app_id":"app-a","code":"unexpected"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolListCardsInvalidArguments.Error(), toolErrorText(t, result))

	result, err = queryCardTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"app_id":"app-a"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolQueryCardInvalidArguments.Error(), toolErrorText(t, result))

	result, err = cardStatsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"unexpected":true}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCardStatsInvalidArguments.Error(), toolErrorText(t, result))
}

func TestCardStatsHandlerRejectsExplicitEmptyAppID(t *testing.T) {
	discardMCPToolCallAudit(t)
	for _, arguments := range []string{
		`{"app_id":""}`,
		`{"app_id":"   "}`,
	} {
		result, err := cardStatsTool().call(context.Background(), Principal{
			OwnerType:        models.MCPTokenOwnerTypeAgent,
			Role:             models.UserRoleAgent,
			PermissionLevel:  models.MCPTokenPermissionReadOnly,
			AgentID:          "agent-a",
			AgentOwnerUserID: "owner-a",
		}, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolCardStatsInvalidArguments.Error(), toolErrorText(t, result))
	}
}
