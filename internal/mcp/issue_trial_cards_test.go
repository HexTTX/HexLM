package mcp

import (
	"testing"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func TestIssueTrialCardsCreditsTheAgentAndSharesTheLineCap(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	seedMCPScope(t, db)
	allowMCPAgentWritesForTest(t)
	// line-1 already has one live trial card, agent-a's unused spare.
	config.ConfigData.CardIssue.TrialCap = 4
	agent := mcpAgentPrincipal("agent-a", "line-1")
	var toolCalls []models.OperationLog
	persistMCPToolCallAudit = func(log *models.OperationLog) error {
		toolCalls = append(toolCalls, *log)
		return nil
	}

	var issued issueTrialCardsResult
	decodeMCPResult(t, callMCPTool(t, issueTrialCardsTool(), agent, `{"app_id":"line-1","item_code":"Days","count":2,"remark":"拉新"}`), &issued)
	require.Len(t, issued.Codes, 2)
	require.NotNil(t, issued.Batch)
	require.Equal(t, services.CardBatchSourceTrial, issued.Batch.Source)
	require.Equal(t, services.CardBatchHandlerAgent, issued.Batch.HandlerKind)
	require.EqualValues(t, 2, issued.Batch.Counts.Unused)
	var purchase models.Purchase
	require.NoError(t, db.Where("purchase_id = ?", issued.Batch.ID).Take(&purchase).Error)
	require.Equal(t, models.PurchaseChannelIssue, purchase.Channel)
	require.NotNil(t, purchase.SoldByAgentID)
	require.Equal(t, "agent-a", *purchase.SoldByAgentID)
	for _, code := range issued.Codes {
		hash, err := kit.HashCardCode(code)
		require.NoError(t, err)
		var card models.RedeemCode
		require.NoError(t, db.Where("code_hash = ?", hash).Take(&card).Error)
		require.Equal(t, issued.Batch.ID, card.PurchaseID)
		require.Equal(t, models.RedeemCodeKindTrial, card.Kind)
	}

	// The owner's issue counts against the same cap: with 1 + 2 live, one more fits and then none.
	var ownerIssue issueTrialCardsResult
	decodeMCPResult(t, callMCPTool(t, issueTrialCardsTool(), mcpOwnerPrincipal("owner-a"), `{"app_id":"line-1","item_code":"Time-Cstm:90","count":1,"remark":"补偿"}`), &ownerIssue)
	require.Len(t, ownerIssue.Codes, 1)
	require.Equal(t, services.CardBatchHandlerOperator, ownerIssue.Batch.HandlerKind)
	requireMCPError(t, callMCPTool(t, issueTrialCardsTool(), agent, `{"app_id":"line-1","item_code":"Days","count":1,"remark":"再发"}`), ErrToolIssueTrialCardsCapReached)
	requireMCPError(t, callMCPTool(t, issueTrialCardsTool(), mcpOwnerPrincipal("owner-a"), `{"app_id":"line-1","item_code":"Days","count":1,"remark":"再发"}`), ErrToolIssueTrialCardsCapReached)

	// Free cards never grant permanent time, and an agent issues only on his authorized lines.
	requireMCPError(t, callMCPTool(t, issueTrialCardsTool(), mcpOwnerPrincipal("owner-a"), `{"app_id":"line-2","item_code":"Life","count":1,"remark":"永久"}`), ErrToolIssueTrialCardsInvalidGrant)
	requireMCPError(t, callMCPTool(t, issueTrialCardsTool(), agent, `{"app_id":"line-2","item_code":"Days","count":1,"remark":"越权"}`), ErrToolAppNotAuthorized)
	requireMCPError(t, callMCPTool(t, issueTrialCardsTool(), mcpOwnerPrincipal("owner-a"), `{"app_id":"other-line","item_code":"Days","count":1,"remark":"越权"}`), ErrToolAppNotAuthorized)
	requireMCPError(t, callMCPTool(t, issueTrialCardsTool(), agent, `{"app_id":"line-1","item_code":"Days","count":1}`), ErrToolIssueTrialCardsInvalidArguments)

	logs := operationLogs(t, db, "card", "issue_trial")
	require.Len(t, logs, 2)
	require.Equal(t, "agent-a", logs[0].UserID)
	require.Equal(t, "line-1", logs[0].AppID)
	require.Equal(t, issued.Batch.ID, logs[0].TargetID)
	require.Equal(t, "发放试用卡 2 张（Days）：拉新（MCP）", logs[0].Detail)
	require.Equal(t, "owner-a", logs[1].UserID)

	// Every call is also audited as an MCP tool call under its caller, refused ones included.
	require.NotEmpty(t, toolCalls)
	require.Equal(t, "agent-a", toolCalls[0].UserID)
	require.Equal(t, "issue_trial_cards", toolCalls[0].TargetID)
	require.True(t, toolCalls[0].Success)
	require.False(t, toolCalls[2].Success)
}
