package mcp

import (
	"sort"
	"testing"

	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func userIDs(items []services.EndUserListItem) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	sort.Strings(ids)
	return ids
}

func sortedIDs(ids ...string) []string {
	sort.Strings(ids)
	return ids
}

func TestListUsersScopesTheOwnerToHisLinesAndTheAgentToHisCustomers(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	f := seedMCPScope(t, db)

	var owner listUsersResult
	decodeMCPResult(t, callMCPTool(t, listUsersTool(), mcpOwnerPrincipal("owner-a"), `{}`), &owner)
	require.EqualValues(t, 6, owner.Total)
	require.Equal(t, sortedIDs(f.mine, f.theirs, f.store, f.cardUser, f.nobody, f.second), userIDs(owner.Items))

	var ownerLine listUsersResult
	decodeMCPResult(t, callMCPTool(t, listUsersTool(), mcpOwnerPrincipal("owner-a"), `{"app_id":"line-2"}`), &ownerLine)
	require.Equal(t, []string{f.second}, userIDs(ownerLine.Items))

	// agent-a brought in mine on line-1 and second on line-2, but only line-1 is authorized to him.
	var agent listUsersResult
	decodeMCPResult(t, callMCPTool(t, listUsersTool(), mcpAgentPrincipal("agent-a", "line-1"), `{}`), &agent)
	require.EqualValues(t, 1, agent.Total)
	require.Equal(t, []string{f.mine}, userIDs(agent.Items))

	var other listUsersResult
	decodeMCPResult(t, callMCPTool(t, listUsersTool(), mcpAgentPrincipal("agent-b", "line-1"), `{"mode":"account"}`), &other)
	require.Equal(t, []string{f.theirs}, userIDs(other.Items))

	requireMCPError(t, callMCPTool(t, listUsersTool(), mcpAgentPrincipal("agent-a", "line-1"), `{"app_id":"line-2"}`), ErrToolAppNotAuthorized)
	requireMCPError(t, callMCPTool(t, listUsersTool(), mcpOwnerPrincipal("owner-a"), `{"app_id":"other-line"}`), ErrToolAppNotAuthorized)
	requireMCPError(t, callMCPTool(t, listUsersTool(), mcpOwnerPrincipal("owner-a"), `{"status":"banned"}`), ErrToolListUsersInvalidArguments)
}

func TestSearchUserMatchesOnlyInTheCallersScope(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	f := seedMCPScope(t, db)

	var byName listUsersResult
	decodeMCPResult(t, callMCPTool(t, searchUsersTool(), mcpOwnerPrincipal("owner-a"), `{"keyword":"stor"}`), &byName)
	require.Equal(t, []string{f.store}, userIDs(byName.Items))

	// The owner's card search finds the identity that signs in with the card.
	var ownerCard listUsersResult
	decodeMCPResult(t, callMCPTool(t, searchUsersTool(), mcpOwnerPrincipal("owner-a"), `{"field":"card","keyword":"`+f.loginCard+`"}`), &ownerCard)
	require.Equal(t, []string{f.cardUser}, userIDs(ownerCard.Items))

	// The agent's card search finds whoever redeemed one of his own cards, and nobody for any other card.
	var agentCard listUsersResult
	decodeMCPResult(t, callMCPTool(t, searchUsersTool(), mcpAgentPrincipal("agent-a", "line-1"), `{"field":"card","keyword":"`+f.mineCard+`"}`), &agentCard)
	require.Equal(t, []string{f.mine}, userIDs(agentCard.Items))
	var foreignCard listUsersResult
	decodeMCPResult(t, callMCPTool(t, searchUsersTool(), mcpAgentPrincipal("agent-a", "line-1"), `{"field":"card","keyword":"`+f.loginCard+`"}`), &foreignCard)
	require.Empty(t, foreignCard.Items)

	var agentName listUsersResult
	decodeMCPResult(t, callMCPTool(t, searchUsersTool(), mcpAgentPrincipal("agent-a", "line-1"), `{"keyword":"theirs"}`), &agentName)
	require.Empty(t, agentName.Items)

	requireMCPError(t, callMCPTool(t, searchUsersTool(), mcpOwnerPrincipal("owner-a"), `{"field":"card"}`), ErrToolSearchUsersInvalidArgs)
}

func TestGetUserTreatsAnotherAgentsCustomerAsNotFound(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	f := seedMCPScope(t, db)
	agent := mcpAgentPrincipal("agent-a", "line-1")

	var profile services.EndUserProfile
	decodeMCPResult(t, callMCPTool(t, getUserTool(), agent, `{"user_id":"`+f.mine+`"}`), &profile)
	require.Equal(t, f.mine, profile.ID)
	require.Equal(t, "line-1", profile.AppID)

	for _, id := range []string{f.theirs, f.store, f.nobody, f.second, f.stranger, "missing"} {
		requireMCPError(t, callMCPTool(t, getUserTool(), agent, `{"user_id":"`+id+`"}`), ErrToolUserNotFound)
	}

	decodeMCPResult(t, callMCPTool(t, getUserTool(), mcpOwnerPrincipal("owner-a"), `{"user_id":"`+f.theirs+`"}`), &profile)
	require.Equal(t, f.theirs, profile.ID)
	requireMCPError(t, callMCPTool(t, getUserTool(), mcpOwnerPrincipal("owner-a"), `{"user_id":"`+f.stranger+`"}`), ErrToolUserNotFound)
}
