/******************************************************************************
 *  File: internal/mcp/unbind_device.go
 *  Description: MCP tools for unbind device, with helper functions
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

var (
	ErrToolUnbindDeviceInvalidArguments = errors.New("MCP unbind_device requires a valid user_id")
	ErrToolUnbindDeviceUnavailable      = errors.New("MCP unbind_device is temporarily unavailable")
)

var mcpClientAuthService = func() *services.ClientAuthService {
	return services.DefaultProvider().ClientAuth()
}

func unbindDeviceTool() ToolDefinition {
	return ToolDefinition{
		Name:        "unbind_device",
		Description: "解绑代理商授权用户设备",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id"},
			"properties": map[string]any{
				"user_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
			},
		},
		Handler:      unbindDeviceHandler,
		Role:         ToolRoleAgent,
		Scope:        ToolScopeAgentApp,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.user.unbind",
	}
}

func unbindDeviceHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	userID, err := parseUnbindDeviceArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolUnbindDeviceUnavailable), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(ErrToolAgentScopeRequired), nil
	}
	user, err := mcpAgentPortalUserService().WithContext(ctx).GetUser(agent.AgentID, userID)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			return toolErrorResult(ErrToolUserNotFound), nil
		}
		return toolErrorResult(ErrToolUnbindDeviceUnavailable), nil
	}
	if err := mcpClientAuthService().WithContext(ctx).UnbindDeviceInternal(services.DeviceUnbindInput{User: user, UnbindType: "admin"}); err != nil {
		kit.Logger.Error("MCP 解绑代理授权用户设备失败", zap.String("agent_id", agent.AgentID), zap.String("user_id", userID), zap.Error(err))
		return toolErrorResult(ErrToolUnbindDeviceUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: `{"unbound":true}`}}}, nil
}

func parseUnbindDeviceArguments(request *mcpgo.CallToolRequest) (string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", ErrToolUnbindDeviceInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return "", ErrToolUnbindDeviceInvalidArguments
	}
	if len(raw) != 1 {
		return "", ErrToolUnbindDeviceInvalidArguments
	}
	var userID string
	if !decodeRequiredMCPString(raw, "user_id", &userID) {
		return "", ErrToolUnbindDeviceInvalidArguments
	}
	userID = strings.TrimSpace(userID)
	if userID == "" || len(userID) > 36 {
		return "", ErrToolUnbindDeviceInvalidArguments
	}
	return userID, nil
}
