package mcp

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestAuditRecordsListsTheOwnersCardFetchesWithoutNumbers(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	seedMCPScope(t, db)
	now := time.Now().UTC()
	for i, record := range []models.CardFetchRecord{
		{FetchID: "fetch-1", UserID: "owner-a", AppID: "line-1", AgentID: "agent-a", AgentName: "Agent A", SupplyOrderNo: "SUP-A-1", PurchaseID: "wholesale-a", ProductName: "月卡", CardCount: 8},
		{FetchID: "fetch-2", UserID: "owner-a", AppID: "line-2", AgentID: "agent-b", AgentName: "Agent B", SupplyOrderNo: "SUP-B-1", PurchaseID: "wholesale-b", ProductName: "年卡", CardCount: 3},
		{FetchID: "fetch-other", UserID: "owner-b", AppID: "other-line", AgentID: "agent-c", AgentName: "Agent C", SupplyOrderNo: "SUP-C-1", PurchaseID: "wholesale-c", ProductName: "月卡", CardCount: 5},
	} {
		record.CreatedAt, record.IP = now.Add(time.Duration(i)*time.Minute), "198.51.100.7"
		require.NoError(t, db.Create(&record).Error)
	}
	owner := mcpOwnerPrincipal("owner-a")

	var all auditRecordsResult
	result := callMCPTool(t, auditRecordsTool(), owner, `{}`)
	decodeMCPResult(t, result, &all)
	require.EqualValues(t, 2, all.Total)
	require.Equal(t, "fetch-2", all.Items[0].FetchID)
	require.Equal(t, "fetch-1", all.Items[1].FetchID)
	require.NotContains(t, toolErrorText(t, result), "198.51.100.7")

	var byOrder auditRecordsResult
	decodeMCPResult(t, callMCPTool(t, auditRecordsTool(), owner, `{"keyword":"SUP-A"}`), &byOrder)
	require.Len(t, byOrder.Items, 1)
	require.Equal(t, 8, byOrder.Items[0].CardCount)

	var byLine auditRecordsResult
	decodeMCPResult(t, callMCPTool(t, auditRecordsTool(), owner, `{"app_id":"line-2"}`), &byLine)
	require.Len(t, byLine.Items, 1)
	require.Equal(t, "Agent B", byLine.Items[0].AgentName)

	requireMCPError(t, callMCPTool(t, auditRecordsTool(), owner, `{"app_id":"other-line"}`), ErrToolAppNotAuthorized)
	requireMCPError(t, callMCPTool(t, auditRecordsTool(), owner, `{"status":"unused"}`), ErrToolAuditRecordsInvalidArguments)
	// Agents do not read the audit of card fetches.
	requireMCPError(t, callMCPTool(t, auditRecordsTool(), mcpAgentPrincipal("agent-a", "line-1"), `{}`), ErrToolNotAuthorized)
}
