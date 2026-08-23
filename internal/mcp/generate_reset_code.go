/******************************************************************************
 *  File: internal/mcp/generate_reset_code.go
 *  Description: MCP tools for reset / code, providing generateResetCodeArguments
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
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolGenerateResetCodeInvalidArguments = errors.New("MCP generate_reset_code requires a valid user_id")
	ErrToolGenerateResetCodeUnavailable      = errors.New("MCP generate_reset_code is temporarily unavailable")
)

func generateResetCodeTool() ToolDefinition {
	return ToolDefinition{
		Name:        "generate_reset_code",
		Description: "生成代理商授权用户重置代码",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id"},
			"properties": map[string]any{
				"user_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"reveal":  map[string]any{"type": "boolean", "description": "显式确认返回一次性重置代码原文"},
			},
		},
		Handler:      generateResetCodeHandler,
		Role:         ToolRoleAgent,
		Scope:        ToolScopeAgentApp,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.user.generate_reset_code",
	}
}

func generateResetCodeHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseGenerateResetCodeArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if !arguments.Reveal {
		return toolErrorResult(ErrToolSensitiveRevealRequired), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(ErrToolAgentScopeRequired), nil
	}
	codeBytes := make([]byte, 4)
	if _, err := rand.Read(codeBytes); err != nil {
		return toolErrorResult(ErrToolGenerateResetCodeUnavailable), nil
	}
	code := hex.EncodeToString(codeBytes)
	expiresAt := time.Now().Add(24 * time.Hour)
	payload, err := json.Marshal(map[string]any{"reset_code": code, "expires_at": expiresAt})
	if err != nil {
		return toolErrorResult(ErrToolGenerateResetCodeUnavailable), nil
	}
	if err := mcpAgentPortalUserService().SetManualResetCode(agent.AgentID, arguments.UserID, code, expiresAt); err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			return toolErrorResult(ErrToolUserNotFound), nil
		}
		kit.Logger.Error("MCP 生成代理授权用户重置码失败", zap.String("agent_id", agent.AgentID), zap.String("user_id", arguments.UserID), zap.Error(err))
		return toolErrorResult(ErrToolGenerateResetCodeUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

type generateResetCodeArguments struct {
	UserID string
	Reveal bool
}

func parseGenerateResetCodeArguments(request *mcpgo.CallToolRequest) (generateResetCodeArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return generateResetCodeArguments{}, ErrToolGenerateResetCodeInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return generateResetCodeArguments{}, ErrToolGenerateResetCodeInvalidArguments
	}
	for key := range raw {
		switch key {
		case "user_id", "reveal":
		default:
			return generateResetCodeArguments{}, ErrToolGenerateResetCodeInvalidArguments
		}
	}
	var arguments generateResetCodeArguments
	if !decodeRequiredMCPString(raw, "user_id", &arguments.UserID) {
		return generateResetCodeArguments{}, ErrToolGenerateResetCodeInvalidArguments
	}
	if revealRaw, ok := raw["reveal"]; ok && (isJSONNull(revealRaw) || json.Unmarshal(revealRaw, &arguments.Reveal) != nil) {
		return generateResetCodeArguments{}, ErrToolGenerateResetCodeInvalidArguments
	}
	arguments.UserID = strings.TrimSpace(arguments.UserID)
	if arguments.UserID == "" || len(arguments.UserID) > 36 {
		return generateResetCodeArguments{}, ErrToolGenerateResetCodeInvalidArguments
	}
	return arguments, nil
}
