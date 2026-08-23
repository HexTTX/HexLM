/******************************************************************************
 *  File: internal/mcp/update_card_status_test.go
 *  Description: Unit tests for update_card_status module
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

func TestUpdateCardStatusHandlerUpdatesScopedCardWithoutRevealingCode(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}, &models.AgentAuditRecord{}))
	useMCPAgentAppsTestService(t, db)
	useMCPAgentCardTestService(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", AgentEnabled: true,
	}).Error)
	for _, card := range []models.Card{
		{CardID: "card-authorized", AppID: "app-authorized", AgentID: "agent-a", Code: "MCP-MUST-NOT-LEAK-CODE", Type: "month", Status: models.CardStatusUnused},
		{CardID: "card-other-agent", AppID: "app-authorized", AgentID: "agent-b", Code: "OTHER-AGENT-CODE", Type: "month", Status: models.CardStatusUnused},
	} {
		require.NoError(t, db.Create(&card).Error)
	}

	principal := updateCardStatusTestPrincipal([]string{"app-authorized"})
	result, err := updateCardStatusTool().call(
		WithClientIP(context.Background(), "127.0.0.1"),
		principal,
		toolCallRequest(`{"card_id":"card-authorized","status":"disabled"}`),
	)
	require.NoError(t, err)
	require.False(t, result.IsError)
	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK-CODE")

	var response mcpCardSummary
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, "card-authorized", response.CardID)
	require.Equal(t, models.CardStatusDisabled, response.Status)

	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", "card-authorized").First(&stored).Error)
	require.Equal(t, models.CardStatusDisabled, stored.Status)

	result, err = updateCardStatusTool().call(
		WithClientIP(context.Background(), "127.0.0.1"),
		principal,
		toolCallRequest(`{"card_id":"card-other-agent","status":"expired"}`),
	)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCardNotFound.Error(), toolErrorText(t, result))
}

func TestUpdateCardStatusHandlerRejectsUnauthorizedAppAndUsedCard(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}, &models.AgentAuditRecord{}))
	useMCPAgentAppsTestService(t, db)
	useMCPAgentCardTestService(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", AgentEnabled: true},
		{AppID: "app-out-of-scope", UserID: "owner-a", Name: "Out of scope", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, card := range []models.Card{
		{CardID: "card-out-of-scope", AppID: "app-out-of-scope", AgentID: "agent-a", Code: "OUT-OF-SCOPE", Type: "month", Status: models.CardStatusUnused},
		{CardID: "card-bound", AppID: "app-authorized", AgentID: "agent-a", Code: "BOUND", Type: "month", Status: models.CardStatusBound},
	} {
		require.NoError(t, db.Create(&card).Error)
	}

	principal := updateCardStatusTestPrincipal([]string{"app-authorized"})
	result, err := updateCardStatusTool().call(
		WithClientIP(context.Background(), "127.0.0.1"),
		principal,
		toolCallRequest(`{"card_id":"card-out-of-scope","status":"disabled"}`),
	)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCardNotFound.Error(), toolErrorText(t, result))

	result, err = updateCardStatusTool().call(
		WithClientIP(context.Background(), "127.0.0.1"),
		principal,
		toolCallRequest(`{"card_id":"card-bound","status":"disabled"}`),
	)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUpdateCardStatusImmutable.Error(), toolErrorText(t, result))
}

func TestUpdateCardStatusHandlerRejectsInvalidArgumentsBeforeQuerying(t *testing.T) {
	original := mcpAgentPortalCardService
	mcpAgentPortalCardService = func() *services.AgentPortalCardService {
		t.Fatal("update_card_status must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalCardService = original })
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)

	for _, arguments := range []string{
		`{"card_id":"card-a","status":"bound"}`,
		`{"card_id":"card-a","status":"disabled","code":"unexpected"}`,
	} {
		result, err := updateCardStatusTool().call(
			WithClientIP(context.Background(), "127.0.0.1"),
			updateCardStatusTestPrincipal([]string{"app-authorized"}),
			toolCallRequest(arguments),
		)
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolUpdateCardStatusInvalidArguments.Error(), toolErrorText(t, result))
	}
}

func updateCardStatusTestPrincipal(authorizedAppIDs []string) Principal {
	return Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: authorizedAppIDs,
	}
}
