package mcp

import (
	"sort"
	"testing"

	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func batchIDs(items []services.CardBatch) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	sort.Strings(ids)
	return ids
}

func TestListCardBatchesShowsTheAgentOnlyHisOwnBatches(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	seedMCPScope(t, db)

	var owner listCardBatchesResult
	decodeMCPResult(t, callMCPTool(t, listCardBatchesTool(), mcpOwnerPrincipal("owner-a"), `{}`), &owner)
	require.Equal(t, []string{"store", "trial-a", "trial-a-2", "trial-b"}, batchIDs(owner.Items))

	var trials listCardBatchesResult
	decodeMCPResult(t, callMCPTool(t, listCardBatchesTool(), mcpOwnerPrincipal("owner-a"), `{"app_id":"line-1","source":"trial_issue"}`), &trials)
	require.Equal(t, []string{"trial-a", "trial-b"}, batchIDs(trials.Items))

	var agent listCardBatchesResult
	decodeMCPResult(t, callMCPTool(t, listCardBatchesTool(), mcpAgentPrincipal("agent-a", "line-1"), `{}`), &agent)
	require.Equal(t, []string{"trial-a"}, batchIDs(agent.Items))
	require.Equal(t, services.CardBatchCounts{Total: 3, Unused: 1, Redeemed: 1, Revoked: 1}, agent.Items[0].Counts)

	requireMCPError(t, callMCPTool(t, listCardBatchesTool(), mcpAgentPrincipal("agent-a", "line-1"), `{"app_id":"line-2"}`), ErrToolAppNotAuthorized)
	requireMCPError(t, callMCPTool(t, listCardBatchesTool(), mcpOwnerPrincipal("owner-a"), `{"status":"unused"}`), ErrToolListCardBatchesInvalidArguments)
}

func TestQueryCardReturnsStateAndBatchWithoutTheNumber(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	f := seedMCPScope(t, db)
	agent := mcpAgentPrincipal("agent-a", "line-1")

	result := callMCPTool(t, queryCardTool(), agent, `{"code":"`+f.mineCard+`"}`)
	var lookup services.CardLookup
	decodeMCPResult(t, result, &lookup)
	require.Equal(t, "card-mine", lookup.Card.ID)
	require.Equal(t, services.RedeemCodeStateRedeemed, lookup.Card.State)
	require.Equal(t, "trial-a", lookup.Batch.ID)
	require.NotContains(t, toolErrorText(t, result), f.mineCard)

	// Another agent's card and the owner's shop card read as not found for the agent.
	for _, code := range []string{f.theirsCard, f.storeCard, "not-a-card"} {
		requireMCPError(t, callMCPTool(t, queryCardTool(), agent, `{"code":"`+code+`"}`), ErrToolCardNotFound)
	}

	decodeMCPResult(t, callMCPTool(t, queryCardTool(), mcpOwnerPrincipal("owner-a"), `{"code":"`+f.storeCard+`"}`), &lookup)
	require.Equal(t, "store", lookup.Batch.ID)
	requireMCPError(t, callMCPTool(t, queryCardTool(), mcpOwnerPrincipal("owner-b"), `{"code":"`+f.storeCard+`"}`), ErrToolCardNotFound)
	requireMCPError(t, callMCPTool(t, queryCardTool(), agent, `{"card_id":"card-mine"}`), ErrToolQueryCardInvalidArguments)
}

func TestCardStatsCountsByStateInTheCallersScope(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	seedMCPScope(t, db)

	var owner services.CardBatchCounts
	decodeMCPResult(t, callMCPTool(t, cardStatsTool(), mcpOwnerPrincipal("owner-a"), `{"app_id":"line-1"}`), &owner)
	require.Equal(t, services.CardBatchCounts{Total: 6, Unused: 1, Redeemed: 4, Revoked: 1}, owner)

	var agent services.CardBatchCounts
	decodeMCPResult(t, callMCPTool(t, cardStatsTool(), mcpAgentPrincipal("agent-a", "line-1"), `{}`), &agent)
	require.Equal(t, services.CardBatchCounts{Total: 3, Unused: 1, Redeemed: 1, Revoked: 1}, agent)

	var other services.CardBatchCounts
	decodeMCPResult(t, callMCPTool(t, cardStatsTool(), mcpAgentPrincipal("agent-b", "line-1"), `{}`), &other)
	require.Equal(t, services.CardBatchCounts{Total: 1, Redeemed: 1}, other)
}
