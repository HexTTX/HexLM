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
			includes: []string{"create_card", "batch_create_cards", "create_supply_order", "update_user"},
			excludes: []string{"create_card_batch", "grant_trial", "reconcile_payment"},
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
		AuthorizedAppIDs: []string{"app-a"},
	}, nil)
	require.NoError(t, err)
	require.False(t, result.IsError)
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
		OwnerType:       models.MCPTokenOwnerTypeAgent,
		Role:            models.UserRoleAgent,
		PermissionLevel: models.MCPTokenPermissionOperations,
		AgentID:         "agent-a",
	}, nil)
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Contains(t, toolErrorText(t, result), ErrToolRateLimited.Error())
	require.Equal(t, kit.AgentWriteRateLimit{Interval: 2 * time.Second, Burst: 10}, received)
}

func TestAgentWriteToolsFailClosedWhenRateLimiterFails(t *testing.T) {
	originalAllow := allowMCPAgentWrite
	t.Cleanup(func() { allowMCPAgentWrite = originalAllow })
	allowMCPAgentWrite = func(context.Context, string, kit.AgentWriteRateLimit) (bool, error) {
		return false, errors.New("rate limiter unavailable")
	}
	definition := writeTool("delete_card", "test", ToolRoleAgent, ToolScopeAgentApp, "agent.card.delete")
	result, err := definition.call(WithClientIP(context.Background(), "127.0.0.1"), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAgent,
		Role:            models.UserRoleAgent,
		PermissionLevel: models.MCPTokenPermissionOperations,
		AgentID:         "agent-a",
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
