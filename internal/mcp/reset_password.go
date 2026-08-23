/******************************************************************************
 *  File: internal/mcp/reset_password.go
 *  Description: MCP tools for reset / password, with helper functions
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
	"unicode/utf8"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrToolResetPasswordInvalidArguments = errors.New("MCP reset_password requires a valid user_id and new_password")
	ErrToolResetPasswordUnavailable      = errors.New("MCP reset_password is temporarily unavailable")
)

func resetPasswordTool() ToolDefinition {
	return ToolDefinition{
		Name:        "reset_password",
		Description: "重置代理商授权用户密码",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id", "new_password"},
			"properties": map[string]any{
				"user_id":      map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"new_password": map[string]any{"type": "string", "minLength": 8, "maxLength": 16},
			},
		},
		Handler:      resetPasswordHandler,
		Role:         ToolRoleAgent,
		Scope:        ToolScopeAgentApp,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.user.reset_password",
	}
}

func resetPasswordHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	userID, password, err := parseResetPasswordArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolResetPasswordUnavailable), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(ErrToolAgentScopeRequired), nil
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return toolErrorResult(ErrToolResetPasswordUnavailable), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolResetPasswordUnavailable), nil
	}
	if err := mcpAgentPortalUserService().WithContext(ctx).UpdatePasswordHash(agent.AgentID, userID, string(passwordHash)); err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			return toolErrorResult(ErrToolUserNotFound), nil
		}
		kit.Logger.Error("MCP 重置代理授权用户密码失败", zap.String("agent_id", agent.AgentID), zap.String("user_id", userID), zap.Error(err))
		return toolErrorResult(ErrToolResetPasswordUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: `{"reset":true}`}}}, nil
}

func parseResetPasswordArguments(request *mcpgo.CallToolRequest) (string, string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", "", ErrToolResetPasswordInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return "", "", ErrToolResetPasswordInvalidArguments
	}
	for key := range raw {
		switch key {
		case "user_id", "new_password":
		default:
			return "", "", ErrToolResetPasswordInvalidArguments
		}
	}
	var userID, password string
	if !decodeRequiredMCPString(raw, "user_id", &userID) || !decodeRequiredMCPString(raw, "new_password", &password) {
		return "", "", ErrToolResetPasswordInvalidArguments
	}
	userID = strings.TrimSpace(userID)
	if userID == "" || utf8.RuneCountInString(userID) > 36 {
		return "", "", ErrToolResetPasswordInvalidArguments
	}
	if err := kit.ValidateAccountPassword(password); err != nil {
		return "", "", ErrToolResetPasswordInvalidArguments
	}
	return userID, password, nil
}
