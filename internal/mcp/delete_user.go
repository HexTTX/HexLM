/******************************************************************************
 *  File: internal/mcp/delete_user.go
 *  Description: MCP tools for user, with helper functions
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
	"strings"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var ErrToolDeleteUserInvalidArguments = errors.New("MCP delete_user requires user_id, confirm:true, and a reason")

func deleteUserTool() ToolDefinition {
	return ToolDefinition{
		Name:        "delete_user",
		Description: "删除代理商授权用户及其关联数据",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id", "confirm", "reason"},
			"properties": map[string]any{
				"user_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"confirm": map[string]any{"type": "boolean"},
				"reason":  map[string]any{"type": "string", "minLength": 1, "maxLength": 255},
			},
		},
		Handler:      deleteUserHandler,
		Role:         ToolRoleAgent,
		Scope:        ToolScopeAgentApp,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "agent.user.delete",
	}
}

func deleteUserHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	userID, err := parseDeleteUserArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(errors.New("MCP delete_user is temporarily unavailable")), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(ErrToolAgentScopeRequired), nil
	}
	if err := mcpAgentPortalUserService().WithContext(ctx).DeleteUser(agent.AgentID, userID); err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			return toolErrorResult(ErrToolUserNotFound), nil
		}
		kit.Logger.Error("MCP 删除代理授权用户失败", zap.String("agent_id", agent.AgentID), zap.String("user_id", userID), zap.Error(err))
		return toolErrorResult(errors.New("MCP delete_user is temporarily unavailable")), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: `{"deleted":true}`}}}, nil
}

func parseDeleteUserArguments(request *mcpgo.CallToolRequest) (string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", ErrToolDeleteUserInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return "", ErrToolDeleteUserInvalidArguments
	}
	for key := range raw {
		switch key {
		case "user_id", "confirm", "reason":
		default:
			return "", ErrToolDeleteUserInvalidArguments
		}
	}
	var userID string
	var confirm bool
	var reason string
	confirmRaw, confirmOK := raw["confirm"]
	if !decodeRequiredMCPString(raw, "user_id", &userID) ||
		!decodeRequiredMCPString(raw, "reason", &reason) || !confirmOK || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &confirm) != nil {
		return "", ErrToolDeleteUserInvalidArguments
	}
	userID = strings.TrimSpace(userID)
	reason = strings.TrimSpace(reason)
	if userID == "" || len(userID) > 36 || !confirm || reason == "" || len(reason) > 255 {
		return "", ErrToolDeleteUserInvalidArguments
	}
	return userID, nil
}
