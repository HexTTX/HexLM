/******************************************************************************
 *  File: internal/mcp/registry_test.go
 *  Description: Unit tests for registry module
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
	"errors"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

func toolNames(principal Principal) map[string]ToolDefinition {
	tools := AvailableTools(principal)
	result := make(map[string]ToolDefinition, len(tools))
	for _, tool := range tools {
		result[tool.Name] = tool
	}
	return result
}

func TestAvailableToolsAreScopedByRoleAndPermission(t *testing.T) {
	testCases := []struct {
		name      string
		principal Principal
		includes  []string
		excludes  []string
	}{
		{
			name: "admin read only",
			principal: Principal{
				Role:            models.UserRoleAdmin,
				PermissionLevel: models.MCPTokenPermissionReadOnly,
			},
			includes: []string{"dashboard_stats", "list_users", "audit_records"},
			excludes: []string{"create_card", "grant_trial", "agent_dashboard_stats"},
		},
		{
			name: "admin operations",
			principal: Principal{
				Role:            models.UserRoleSuperAdmin,
				PermissionLevel: models.MCPTokenPermissionOperations,
			},
			includes: []string{"dashboard_stats", "create_card", "grant_trial", "reconcile_payment"},
			excludes: []string{"agent_dashboard_stats", "create_supply_order"},
		},
		{
			name: "agent read only",
			principal: Principal{
				Role:            models.UserRoleAgent,
				PermissionLevel: models.MCPTokenPermissionReadOnly,
				AgentID:         "agent-a",
			},
			includes: []string{"agent_dashboard_stats", "list_apps", "list_users", "list_products"},
			excludes: []string{"create_card", "create_supply_order", "grant_trial", "reconcile_payment"},
		},
		{
			name: "agent operations",
			principal: Principal{
				Role:            models.UserRoleAgent,
				PermissionLevel: models.MCPTokenPermissionOperations,
				AgentID:         "agent-a",
			},
			includes: []string{"create_supply_order", "update_user"},
			excludes: []string{"create_card", "create_card_batch", "batch_create_cards", "grant_trial", "reconcile_payment"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			tools := toolNames(testCase.principal)
			for _, name := range testCase.includes {
				require.Contains(t, tools, name)
			}
			for _, name := range testCase.excludes {
				require.NotContains(t, tools, name)
			}
		})
	}
}

func TestAvailableToolsDeepCopiesSchemas(t *testing.T) {
	principal := Principal{Role: models.UserRoleAgent, PermissionLevel: models.MCPTokenPermissionReadOnly, AgentID: "agent-a"}
	first := toolNames(principal)["list_products"]
	properties := first.InputSchema["properties"].(map[string]any)
	properties["app_id"].(map[string]any)["maxLength"] = 1
	properties["injected"] = map[string]any{"type": "string"}
	first.InputSchema["additionalProperties"] = true

	second := toolNames(principal)["list_products"]
	secondProperties := second.InputSchema["properties"].(map[string]any)
	require.Equal(t, 36, secondProperties["app_id"].(map[string]any)["maxLength"])
	require.NotContains(t, secondProperties, "injected")
	require.Equal(t, false, second.InputSchema["additionalProperties"])
}

func TestToolRegistryDefinitionsHaveRequiredSecurityMetadata(t *testing.T) {
	for _, definition := range toolRegistry {
		require.NotEmpty(t, definition.Name)
		require.NotEmpty(t, definition.Description)
		require.NotNil(t, definition.InputSchema)
		require.Contains(t, []ToolRole{ToolRoleAdmin, ToolRoleAgent, ToolRoleBoth}, definition.Role)
		require.NotEmpty(t, definition.Scope)
		require.Contains(t, []ToolSeverity{ToolSeverityRead, ToolSeverityLowRisk, ToolSeverityDestructive}, definition.Severity)
		if definition.Severity == ToolSeverityRead {
			require.Empty(t, definition.RateLimitKey)
		} else {
			require.NotEmpty(t, definition.RateLimitKey)
		}
	}
}

func TestEveryAgentWriteToolHasAnAgentPortalRateLimit(t *testing.T) {
	tools := AvailableTools(Principal{
		Role:            models.UserRoleAgent,
		PermissionLevel: models.MCPTokenPermissionOperations,
		AgentID:         "agent-a",
	})
	for _, definition := range tools {
		if definition.Severity == ToolSeverityRead {
			continue
		}
		_, ok := kit.AgentWriteRateLimitFor(definition.RateLimitKey)
		require.True(t, ok, definition.Name)
	}
}

func TestToolInvocationInjectsAuthenticatedAgentScope(t *testing.T) {
	definition := ToolDefinition{
		Name:        "scoped_read",
		Description: "test",
		InputSchema: emptyObjectSchema(),
		Role:        ToolRoleAgent,
		Scope:       ToolScopeAgentApp,
		Severity:    ToolSeverityRead,
		Handler: func(_ context.Context, invocation ToolInvocation, _ *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
			require.Equal(t, "agent-a", invocation.AgentScope.AgentID)
			require.True(t, invocation.AgentScope.AllowsApp("app-a"))
			require.False(t, invocation.AgentScope.AllowsApp("app-b"))
			return &mcpgo.CallToolResult{}, nil
		},
	}

	result, err := definition.call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "admin-a",
		AuthorizedAppIDs: []string{"app-a"},
	}, nil)
	require.NoError(t, err)
	require.False(t, result.IsError)
}

func TestToolInvocationNormalizesAuthenticatedAgentScope(t *testing.T) {
	definition := ToolDefinition{
		Name:        "scoped_read_normalized",
		Description: "test",
		InputSchema: emptyObjectSchema(),
		Role:        ToolRoleAgent,
		Scope:       ToolScopeAgentApp,
		Severity:    ToolSeverityRead,
		Handler: func(_ context.Context, invocation ToolInvocation, _ *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
			require.Equal(t, "agent-a", invocation.AgentScope.AgentID)
			require.Equal(t, "owner-a", invocation.AgentScope.AgentOwnerUserID)
			require.True(t, invocation.AgentScope.AllowsApp("app-a"))
			require.False(t, invocation.AgentScope.AllowsApp("app-b"))
			return &mcpgo.CallToolResult{}, nil
		},
	}

	result, err := definition.call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "  agent-a ",
		AgentOwnerUserID: " owner-a ",
		AuthorizedAppIDs: []string{" app-a ", "  "},
	}, nil)
	require.NoError(t, err)
	require.False(t, result.IsError)
}

func TestToolInvocationAuditsSuccessfulAndRejectedCallsWithoutArguments(t *testing.T) {
	originalPersist := persistMCPToolCallAudit
	t.Cleanup(func() { persistMCPToolCallAudit = originalPersist })

	var logs []models.OperationLog
	persistMCPToolCallAudit = func(log *models.OperationLog) error {
		logs = append(logs, *log)
		return nil
	}
	principal := Principal{
		TokenID:         "token-audit",
		TokenPrefix:     "mcp_live_abcd",
		UserID:          "admin-audit",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}
	ctx := WithClientUserAgent(WithClientIP(context.Background(), "127.0.0.1"), "HexLM MCP test client")

	successfulTool := ToolDefinition{
		Name:        "audit_success",
		Description: "test",
		InputSchema: emptyObjectSchema(),
		Role:        ToolRoleAdmin,
		Scope:       ToolScopeGlobal,
		Severity:    ToolSeverityRead,
		Handler: func(context.Context, ToolInvocation, *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
			return &mcpgo.CallToolResult{}, nil
		},
	}
	result, err := successfulTool.call(ctx, principal, toolCallRequest(`{"secret":"mcp_live_plaintext_must_not_be_logged"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	rejectedTool := destructiveTool("audit_confirmation", "test", ToolRoleAdmin, ToolScopeGlobal, "payment.reconcile")
	result, err = rejectedTool.call(ctx, principal, toolCallRequest(`{"confirm":false,"reason":"mcp_live_plaintext_must_not_be_logged"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)

	require.Len(t, logs, 2)
	require.Equal(t, mcpAuditModule, logs[0].Module)
	require.Equal(t, mcpAuditAction, logs[0].Action)
	require.Equal(t, "audit_success", logs[0].TargetID)
	require.Equal(t, "admin-audit", logs[0].UserID)
	require.Equal(t, "127.0.0.1", logs[0].IP)
	require.Equal(t, "HexLM MCP test client", logs[0].UserAgent)
	require.True(t, logs[0].Success)
	require.Empty(t, logs[0].Error)
	require.JSONEq(t, `{"operator_type":"MCP","operator_role":"admin","operator_scope":"global","mcp_token_id":"token-audit","mcp_token_prefix":"mcp_live_abcd","mcp_tool":"audit_success","mcp_confirm":false,"mcp_reveal":false}`, logs[0].Detail)
	require.NotContains(t, logs[0].Detail, "mcp_live_plaintext_must_not_be_logged")

	require.False(t, logs[1].Success)
	require.Equal(t, "confirmation_required", logs[1].Error)
	require.JSONEq(t, `{"operator_type":"MCP","operator_role":"admin","operator_scope":"global","mcp_token_id":"token-audit","mcp_token_prefix":"mcp_live_abcd","mcp_tool":"audit_confirmation","mcp_confirm":false,"mcp_reveal":false}`, logs[1].Detail)
	require.NotContains(t, logs[1].Detail, "mcp_live_plaintext_must_not_be_logged")
}

func TestToolInvocationAuditDoesNotChangeToolResponseWhenPersistenceFails(t *testing.T) {
	originalPersist := persistMCPToolCallAudit
	t.Cleanup(func() { persistMCPToolCallAudit = originalPersist })
	persistMCPToolCallAudit = func(*models.OperationLog) error {
		return errors.New("audit database unavailable")
	}

	definition := ToolDefinition{
		Name:        "audit_persistence_failure",
		Description: "test",
		InputSchema: emptyObjectSchema(),
		Role:        ToolRoleAdmin,
		Scope:       ToolScopeGlobal,
		Severity:    ToolSeverityRead,
		Handler: func(context.Context, ToolInvocation, *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
			return &mcpgo.CallToolResult{}, nil
		},
	}
	result, err := definition.call(context.Background(), Principal{
		UserID:          "admin-audit",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, nil)
	require.NoError(t, err)
	require.False(t, result.IsError)
}

func TestToolInvocationAuditRecordsAgentIDWithoutAuthorizedApps(t *testing.T) {
	originalPersist := persistMCPToolCallAudit
	t.Cleanup(func() { persistMCPToolCallAudit = originalPersist })

	var log models.OperationLog
	persistMCPToolCallAudit = func(record *models.OperationLog) error {
		log = *record
		return nil
	}
	definition := ToolDefinition{
		Name:        "agent_audit_scope",
		Description: "test",
		InputSchema: emptyObjectSchema(),
		Role:        ToolRoleAgent,
		Scope:       ToolScopeAgentApp,
		Severity:    ToolSeverityRead,
		Handler: func(context.Context, ToolInvocation, *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
			return &mcpgo.CallToolResult{}, nil
		},
	}
	result, err := definition.call(context.Background(), Principal{
		TokenID:          "token-agent-audit",
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		UserID:           "admin-owner",
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-audit",
		AgentOwnerUserID: "admin-owner",
		AuthorizedAppIDs: []string{"app-one", "app-two"},
	}, nil)
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.JSONEq(t, `{"operator_type":"MCP","operator_role":"agent","operator_scope":"agent:agent-audit","mcp_token_id":"token-agent-audit","mcp_tool":"agent_audit_scope","mcp_confirm":false,"mcp_reveal":false}`, log.Detail)
	require.NotContains(t, log.Detail, "app-one")
	require.NotContains(t, log.Detail, "app-two")
}

func TestDestructiveToolRequiresExplicitConfirmationAndReason(t *testing.T) {
	definition := destructiveTool("reconcile_payment", "test", ToolRoleAdmin, ToolScopeGlobal, "payment.reconcile")
	principal := Principal{
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}

	for _, testCase := range []struct {
		name string
		args string
		want error
	}{
		{name: "missing arguments", want: ErrToolConfirmationRequired},
		{name: "confirmation omitted", args: `{}`, want: ErrToolConfirmationRequired},
		{name: "confirmation false", args: `{"confirm":false,"reason":"approved"}`, want: ErrToolConfirmationRequired},
		{name: "reason omitted", args: `{"confirm":true}`, want: ErrToolConfirmationReason},
		{name: "blank reason", args: `{"confirm":true,"reason":"  "}`, want: ErrToolConfirmationReason},
		{name: "invalid arguments", args: `{`, want: ErrToolConfirmationRequired},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := definition.authorizeInvocation(context.Background(), principal, toolCallRequest(testCase.args))
			require.ErrorIs(t, err, testCase.want)
		})
	}

	invocation, err := definition.authorizeInvocation(context.Background(), principal, toolCallRequest(`{"confirm":true,"reason":"monthly reconciliation"}`))
	require.NoError(t, err)
	require.Equal(t, principal, invocation.Principal)
}

func TestToolInvocationRejectsMissingAgentScope(t *testing.T) {
	definition := readTool("scoped_read", "test", ToolRoleAgent, ToolScopeAgentApp)
	result, err := definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAgent,
		Role:            models.UserRoleAgent,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, nil)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Contains(t, toolErrorText(t, result), ErrToolAgentScopeRequired.Error())
}

func TestToolInvocationRejectsAgentScopeWithoutOwnerUserID(t *testing.T) {
	definition := readTool("scoped_read", "test", ToolRoleAgent, ToolScopeAgentApp)
	result, err := definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAgent,
		Role:            models.UserRoleAgent,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		AgentID:         "agent-a",
	}, nil)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Contains(t, toolErrorText(t, result), ErrToolAgentScopeRequired.Error())
}

func TestAgentWriteToolsReuseAgentPortalRateLimits(t *testing.T) {
	originalAllow := allowMCPAgentWrite
	t.Cleanup(func() { allowMCPAgentWrite = originalAllow })

	var received kit.AgentWriteRateLimit
	allowMCPAgentWrite = func(_ context.Context, clientIP string, limit kit.AgentWriteRateLimit) (bool, error) {
		require.Equal(t, "127.0.0.1", clientIP)
		received = limit
		return false, nil
	}
	definition := writeTool("update_user", "test", ToolRoleAgent, ToolScopeAgentApp, "agent.user.update")
	ctx := WithClientIP(context.Background(), "127.0.0.1")
	result, err := definition.call(ctx, Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "admin-a",
	}, nil)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Contains(t, toolErrorText(t, result), ErrToolRateLimited.Error())
	require.Equal(t, kit.AgentWriteRateLimit{Interval: 2 * time.Second, Burst: 10}, received)
}

func TestAgentBulkWritesShareTheRESTRateLimitBucket(t *testing.T) {
	originalLimiter := kit.CurrentRateLimiter()
	kit.SetGlobalRateLimiter(kit.NewRateLimitManager(kit.RateLimitConfig{
		Enabled:    true,
		Algorithm:  "token_bucket",
		Capacity:   100,
		Rate:       100,
		WindowSize: time.Minute,
	}))
	t.Cleanup(func() { kit.SetGlobalRateLimiter(originalLimiter) })
	discardMCPToolCallAudit(t)

	definition := batchCreateUsersTool()
	definition.Handler = func(context.Context, ToolInvocation, *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
		return &mcpgo.CallToolResult{}, nil
	}
	restLimit, ok := kit.AgentWriteRateLimitFor("agent.user.batch_update")
	require.True(t, ok)
	require.Equal(t, "agent.user.batch_update", definition.RateLimitKey)

	clientIP := "198.51.100.241"
	for range restLimit.Burst - 1 {
		allowed, err := kit.CurrentRateLimiter().AllowWithLimit(context.Background(), clientIP, restLimit.Interval, restLimit.Burst)
		require.NoError(t, err)
		require.True(t, allowed)
	}

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "admin-a",
	}
	ctx := WithClientIP(context.Background(), clientIP)
	result, err := definition.call(ctx, principal, toolCallRequest(`{"users":[{"app_id":"app-a","username":"batch-user"}]}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	result, err = definition.call(ctx, principal, toolCallRequest(`{"users":[{"app_id":"app-a","username":"batch-user"}]}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolRateLimited.Error(), toolErrorText(t, result))
}

func TestAgentWriteToolsFailClosedWhenRateLimiterFails(t *testing.T) {
	originalAllow := allowMCPAgentWrite
	t.Cleanup(func() { allowMCPAgentWrite = originalAllow })
	allowMCPAgentWrite = func(context.Context, string, kit.AgentWriteRateLimit) (bool, error) {
		return false, errors.New("rate limiter unavailable")
	}
	definition := writeTool("delete_card", "test", ToolRoleAgent, ToolScopeAgentApp, "agent.card.delete")
	result, err := definition.call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionOperations,
		AgentID:          "agent-a",
		AgentOwnerUserID: "admin-a",
	}, nil)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Contains(t, toolErrorText(t, result), ErrToolRateLimitUnavailable.Error())
}

func toolErrorText(t *testing.T, result *mcpgo.CallToolResult) string {
	t.Helper()
	require.Len(t, result.Content, 1)
	text, ok := result.Content[0].(*mcpgo.TextContent)
	require.True(t, ok)
	return text.Text
}

func toolCallRequest(arguments string) *mcpgo.CallToolRequest {
	if arguments == "" {
		return &mcpgo.CallToolRequest{Params: &mcpgo.CallToolParamsRaw{}}
	}
	return &mcpgo.CallToolRequest{Params: &mcpgo.CallToolParamsRaw{Arguments: json.RawMessage(arguments)}}
}
