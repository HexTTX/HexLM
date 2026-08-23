/******************************************************************************
 *  File: internal/mcp/system_status.go
 *  Description: MCP tools for system, providing mcpSystemStatusReader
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

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var ErrToolSystemStatusUnavailable = errors.New("MCP system_status is temporarily unavailable")

type mcpSystemStatusReader interface {
	GetAdminSystemHealth(context.Context) (services.AdminSystemHealthStatus, error)
	GetAgentPortalSystemHealth() services.AgentPortalSystemHealthStatus
}

var mcpSystemStatusService = func() mcpSystemStatusReader {
	return services.DefaultProvider().SystemHealth()
}

func systemStatusTool() ToolDefinition {
	return ToolDefinition{
		Name:        "system_status",
		Description: "获取系统状态",
		InputSchema: strictEmptyObjectSchema(),
		Handler:     systemStatusHandler,
		Role:        ToolRoleBoth,
		Scope:       ToolScopeRoleScoped,
		Severity:    ToolSeverityRead,
	}
}

// systemStatusHandler keeps the agent response intentionally narrower than
// the administrator response. Agent portal availability is useful to an
// agent, while infrastructure dependency health is not part of its scope.
func systemStatusHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	if err := requireEmptyToolArguments(request); err != nil {
		return toolErrorResult(err), nil
	}

	service := mcpSystemStatusService()
	var payload []byte
	var err error
	if invocation.Principal.Role == models.UserRoleAgent {
		payload, err = json.Marshal(service.GetAgentPortalSystemHealth())
	} else {
		var status services.AdminSystemHealthStatus
		status, err = service.GetAdminSystemHealth(ctx)
		if err == nil {
			payload, err = json.Marshal(status)
		}
	}
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("MCP 获取系统状态失败", zap.String("user_id", invocation.Principal.UserID), zap.String("role", invocation.Principal.Role), zap.Error(err))
		}
		return toolErrorResult(ErrToolSystemStatusUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}
