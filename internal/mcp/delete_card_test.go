/******************************************************************************
 *  File: internal/mcp/delete_card_test.go
 *  Description: Unit tests for delete_card module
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

func TestDeleteCardHandlerDeletesScopedCardAndAuditRecordAfterConfirmation(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}, &models.AgentAuditRecord{}, &models.OperationLog{}))
	useMCPAgentAppsTestService(t, db)
	useMCPAgentCardTestService(t, db)
	discardMCPToolCallAudit(t)
	allowMCPAgentUserCreationForTest(t)

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", AgentEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.Card{
		CardID: "card-delete", AppID: "app-authorized", AgentID: "agent-a", Code: "MCP-MUST-NOT-LEAK-CODE", Type: "month", Status: models.CardStatusUnused,
	}).Error)
	require.NoError(t, db.Create(&models.AgentAuditRecord{
		RecordID: "audit-delete", AgentID: "agent-a", UserID: "owner-a", AppID: "app-authorized", CardID: "card-delete", CardCode: "MCP-MUST-NOT-LEAK-CODE",
	}).Error)

	ctx := WithClientUserAgent(WithClientIP(context.Background(), "127.0.0.1"), "mcp-delete-card-test")
	result, err := deleteCardTool().call(
		ctx,
		deleteCardTestPrincipal([]string{"app-authorized"}),
		toolCallRequest(`{"card_id":"card-delete","confirm":true,"reason":"retire unused inventory"}`),
	)
	require.NoError(t, err)
	require.False(t, result.IsError)
	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK-CODE")

	var response deleteCardResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.True(t, response.Deleted)
	require.Equal(t, "card-delete", response.CardID)

	var cardCount, auditCount int64
	require.NoError(t, db.Model(&models.Card{}).Where("card_id = ?", "card-delete").Count(&cardCount).Error)
	require.Zero(t, cardCount)
	require.NoError(t, db.Model(&models.AgentAuditRecord{}).Where("card_id = ?", "card-delete").Count(&auditCount).Error)
	require.Zero(t, auditCount)

	var operationLog models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ?", "card", "delete", "card-delete").First(&operationLog).Error)
	require.Equal(t, "owner-a", operationLog.UserID)
	require.Equal(t, "app-authorized", operationLog.AppID)
	require.Equal(t, "127.0.0.1", operationLog.IP)
	require.Equal(t, "mcp-delete-card-test", operationLog.UserAgent)
	require.Contains(t, operationLog.Detail, "retire unused inventory")
}

func TestDeleteCardHandlerRejectsUnauthorizedAppAndUsedCard(t *testing.T) {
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
		{CardID: "card-recharged", AppID: "app-authorized", AgentID: "agent-a", Code: "RECHARGED", Type: "month", Status: models.CardStatusRecharged},
	} {
		require.NoError(t, db.Create(&card).Error)
	}

	principal := deleteCardTestPrincipal([]string{"app-authorized"})
	result, err := deleteCardTool().call(
		WithClientIP(context.Background(), "127.0.0.1"),
		principal,
		toolCallRequest(`{"card_id":"card-out-of-scope","confirm":true,"reason":"cleanup"}`),
	)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCardNotFound.Error(), toolErrorText(t, result))

	result, err = deleteCardTool().call(
		WithClientIP(context.Background(), "127.0.0.1"),
		principal,
		toolCallRequest(`{"card_id":"card-recharged","confirm":true,"reason":"cleanup"}`),
	)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolDeleteCardImmutable.Error(), toolErrorText(t, result))
}

func TestDeleteCardToolRequiresConfirmationAndRejectsInvalidArguments(t *testing.T) {
	principal := deleteCardTestPrincipal([]string{"app-authorized"})
	result, err := deleteCardTool().call(
		WithClientIP(context.Background(), "127.0.0.1"),
		principal,
		toolCallRequest(`{"card_id":"card-delete"}`),
	)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))

	original := mcpAgentPortalCardService
	mcpAgentPortalCardService = func() *services.AgentPortalCardService {
		t.Fatal("delete_card must reject invalid arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalCardService = original })
	allowMCPAgentUserCreationForTest(t)
	discardMCPToolCallAudit(t)
	result, err = deleteCardTool().call(
		WithClientIP(context.Background(), "127.0.0.1"),
		principal,
		toolCallRequest(`{"card_id":"card-delete","confirm":true,"reason":"cleanup","code":"unexpected"}`),
	)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolDeleteCardInvalidArguments.Error(), toolErrorText(t, result))
}

func deleteCardTestPrincipal(authorizedAppIDs []string) Principal {
	return Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: authorizedAppIDs,
	}
}
