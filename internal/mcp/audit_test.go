/******************************************************************************
 *  File: internal/mcp/audit_test.go
 *  Description: Unit tests for audit module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-21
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
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

func TestMCPToolAuditPersistsMetadataWithoutToolArguments(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.OperationLog{}))

	originalDB := core.DB
	core.DB = db
	t.Cleanup(func() { core.DB = originalDB })

	principal := Principal{
		TokenID:          "mcp-token-audit",
		TokenPrefix:      "mcp_live_audit",
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		UserID:           "owner-a",
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}
	ctx := WithClientUserAgent(WithClientIP(context.Background(), "198.51.100.42"), "HexLM MCP audit test")

	successfulTool := ToolDefinition{
		Name:        "audit_persist_success",
		Description: "test",
		InputSchema: emptyObjectSchema(),
		Role:        ToolRoleAgent,
		Scope:       ToolScopeAgentApp,
		Severity:    ToolSeverityRead,
		Handler: func(context.Context, ToolInvocation, *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
			return &mcpgo.CallToolResult{}, nil
		},
	}
	result, err := successfulTool.call(ctx, principal, toolCallRequest(`{"password":"never-persist-this","app_id":"app-authorized","reveal":true}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	rejectedTool := destructiveTool("audit_persist_rejected", "test", ToolRoleAgent, ToolScopeAgentApp, "agent.card.delete")
	result, err = rejectedTool.call(ctx, principal, toolCallRequest(`{"confirm":false,"reason":"never-persist-this"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))

	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", mcpAuditModule, mcpAuditAction).Order("target_id ASC").Find(&logs).Error)
	require.Len(t, logs, 2)

	require.Equal(t, "audit_persist_rejected", logs[0].TargetID)
	require.Equal(t, "owner-a", logs[0].UserID)
	require.Equal(t, "198.51.100.42", logs[0].IP)
	require.Equal(t, "HexLM MCP audit test", logs[0].UserAgent)
	require.False(t, logs[0].Success)
	require.Equal(t, "confirmation_required", logs[0].Error)
	require.JSONEq(t, `{"operator_type":"MCP","operator_role":"agent","operator_scope":"agent:agent-a","mcp_token_id":"mcp-token-audit","mcp_token_prefix":"mcp_live_audit","mcp_tool":"audit_persist_rejected","mcp_confirm":false,"mcp_reveal":false}`, logs[0].Detail)

	require.Equal(t, "audit_persist_success", logs[1].TargetID)
	require.True(t, logs[1].Success)
	require.Empty(t, logs[1].Error)
	require.JSONEq(t, `{"operator_type":"MCP","operator_role":"agent","operator_scope":"agent:agent-a","mcp_token_id":"mcp-token-audit","mcp_token_prefix":"mcp_live_audit","mcp_tool":"audit_persist_success","mcp_confirm":false,"mcp_reveal":true}`, logs[1].Detail)

	for _, log := range logs {
		require.Equal(t, mcpAuditModule, log.Module)
		require.Equal(t, mcpAuditAction, log.Action)
		require.NotEmpty(t, log.LogID)
		require.False(t, log.CreatedAt.IsZero())
		require.NotContains(t, log.Detail, "never-persist-this")
		require.NotContains(t, log.Detail, "app-authorized")
	}
}
