package mcp

import (
	"testing"

	"hexlm/database/models"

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
