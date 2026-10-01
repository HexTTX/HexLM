/******************************************************************************
 *  File: internal/mcp/agent_dashboard_test.go
 *  Description: Unit tests for agent_dashboard module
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
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAgentDashboardStatsHandlerScopesCountsAndRedactsSensitiveFields(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPAgentAppsTestService(t, db)
	discardMCPToolCallAudit(t)

	apps := []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	}
	for _, app := range apps {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	now := time.Now()
	authorized := seedMCPAgentPurchase(t, db, "app-authorized", "agent-a", now)
	require.NoError(t, db.Model(&models.Purchase{}).Where("purchase_id = ?", authorized.PurchaseID).
		Update("note", "MCP-MUST-NOT-LEAK").Error)
	unassigned := seedMCPAgentPurchase(t, db, "app-unassigned", "agent-a", now)
	otherAgent := seedMCPAgentPurchase(t, db, "app-authorized", "agent-b", now)

	// On the authorized line agent-a has one redeemed card and one still unsold; the cards of the
	// unassigned line and of another agent stay out of every count.
	customer, stranger, outsider := "user-authorized", "user-unassigned", "user-other-agent"
	cards := []models.RedeemCode{
		{RedeemCodeID: "card-redeemed", PurchaseID: authorized.PurchaseID, AppID: "app-authorized", RedeemedByEndUserID: &customer, RedeemedAt: &now},
		{RedeemCodeID: "card-unsold", PurchaseID: authorized.PurchaseID, AppID: "app-authorized"},
		{RedeemCodeID: "card-unassigned", PurchaseID: unassigned.PurchaseID, AppID: "app-unassigned", RedeemedByEndUserID: &stranger, RedeemedAt: &now},
		{RedeemCodeID: "card-other-agent", PurchaseID: otherAgent.PurchaseID, AppID: "app-authorized", RedeemedByEndUserID: &outsider, RedeemedAt: &now},
	}
	for _, card := range cards {
		card.CodeHash, card.Kind, card.CreatedAt, card.ExpiresAt = "hash-"+card.RedeemCodeID, models.RedeemCodeKindPaid, now, now.Add(time.Hour)
		require.NoError(t, db.Create(&card).Error)
	}

	result, err := agentDashboardStatsTool().call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}, toolCallRequest("{}"))
	require.NoError(t, err)
	require.False(t, result.IsError)

	payload := toolErrorText(t, result)
	var response agentDashboardStatsResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, agentDashboardStatsResult{UserCount: 1, CardCount: 2, AppCount: 1}, response)

	// Only the three counts go out: no purchase, card or customer detail rides along.
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(payload), &raw))
	require.Len(t, raw, 3)
	require.Contains(t, raw, "user_count")
	require.Contains(t, raw, "card_count")
	require.Contains(t, raw, "app_count")
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK")
	require.NotContains(t, payload, authorized.PurchaseID)
	require.NotContains(t, payload, customer)
}

func TestAgentDashboardStatsHandlerRejectsUnexpectedArgumentsBeforeQuerying(t *testing.T) {
	definition := agentDashboardStatsTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])

	original := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("agent_dashboard_stats must reject unexpected arguments before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = original })
	discardMCPToolCallAudit(t)

	result, err := definition.call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}, toolCallRequest(`{"app_id":"app-outside-scope"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUnexpectedArguments.Error(), toolErrorText(t, result))
}
