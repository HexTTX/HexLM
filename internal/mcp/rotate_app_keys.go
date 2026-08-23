/******************************************************************************
 *  File: internal/mcp/rotate_app_keys.go
 *  Description: MCP tools for application, providing rotateAppKeysArguments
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
	"encoding/json"
	"errors"
	"strings"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolRotateAppKeysInvalidArguments = errors.New("MCP rotate_app_keys requires a valid dry_run flag")
	ErrToolRotateAppKeysUnavailable      = errors.New("MCP rotate_app_keys is temporarily unavailable")
)

type rotateAppKeysArguments struct {
	DryRun bool
	Reason string
}

var mcpRotateAppKeys = func(ctx context.Context, input services.AppKeyReencryptionRequest) (*services.AppKeyReencryptionResult, error) {
	return services.DefaultProvider().SecurityCenter().WithContext(ctx).ReencryptAppKeys(input)
}

func rotateAppKeysTool() ToolDefinition {
	return ToolDefinition{
		Name:        "rotate_app_keys",
		Description: "重新封装应用密钥密文",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"confirm", "reason"},
			"properties": map[string]any{
				"dry_run": map[string]any{"type": "boolean", "default": false},
				"confirm": map[string]any{"type": "boolean"},
				"reason":  map[string]any{"type": "string", "minLength": 1, "maxLength": 500},
			},
		},
		Handler:      rotateAppKeysHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeGlobal,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "security.app_keys.rotate",
	}
}

func rotateAppKeysHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseRotateAppKeysArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolRotateAppKeysUnavailable), nil
	}

	clientIP, _ := ClientIPFromContext(ctx)
	userAgent, _ := ClientUserAgentFromContext(ctx)
	result, err := mcpRotateAppKeys(ctx, services.AppKeyReencryptionRequest{
		DryRun:    arguments.DryRun,
		Confirm:   true,
		UserID:    invocation.Principal.UserID,
		Reason:    arguments.Reason,
		IP:        clientIP,
		UserAgent: userAgent,
	})
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("MCP 应用密钥轮换失败", zap.Bool("dry_run", arguments.DryRun), zap.Error(err))
		}
		return toolErrorResult(ErrToolRotateAppKeysUnavailable), nil
	}
	if result == nil {
		return toolErrorResult(ErrToolRotateAppKeysUnavailable), nil
	}

	payload, err := json.Marshal(result)
	if err != nil {
		return toolErrorResult(ErrToolRotateAppKeysUnavailable), nil
	}
	response := &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}
	if result.FailedFields > 0 {
		response.IsError = true
		if kit.Logger != nil {
			kit.Logger.Error("MCP 应用密钥轮换存在失败字段", zap.Int("failed_fields", result.FailedFields), zap.Bool("dry_run", arguments.DryRun))
		}
	}
	return response, nil
}

// parseRotateAppKeysDryRun 解析可选的 dry_run 布尔字段；未提供时视为 false。
func parseRotateAppKeysDryRun(raw map[string]json.RawMessage, arguments *rotateAppKeysArguments) bool {
	dryRunRaw, ok := raw["dry_run"]
	if !ok {
		return true
	}
	if isJSONNull(dryRunRaw) || json.Unmarshal(dryRunRaw, &arguments.DryRun) != nil {
		return false
	}
	return true
}

// parseRotateAppKeysConfirm 解析必填的 confirm 字段（必须显式为 true）。
func parseRotateAppKeysConfirm(raw map[string]json.RawMessage) bool {
	var confirm bool
	confirmRaw, ok := raw["confirm"]
	if !ok || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &confirm) != nil || !confirm {
		return false
	}
	return true
}

func parseRotateAppKeysArguments(request *mcpgo.CallToolRequest) (rotateAppKeysArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return rotateAppKeysArguments{}, ErrToolRotateAppKeysInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return rotateAppKeysArguments{}, ErrToolRotateAppKeysInvalidArguments
	}
	for key := range raw {
		switch key {
		case "dry_run", "confirm", "reason":
		default:
			return rotateAppKeysArguments{}, ErrToolRotateAppKeysInvalidArguments
		}
	}
	arguments := rotateAppKeysArguments{}
	if !parseRotateAppKeysDryRun(raw, &arguments) {
		return rotateAppKeysArguments{}, ErrToolRotateAppKeysInvalidArguments
	}
	if !parseRotateAppKeysConfirm(raw) {
		return rotateAppKeysArguments{}, ErrToolRotateAppKeysInvalidArguments
	}
	if !decodeRequiredMCPString(raw, "reason", &arguments.Reason) {
		return rotateAppKeysArguments{}, ErrToolRotateAppKeysInvalidArguments
	}
	arguments.Reason = strings.TrimSpace(arguments.Reason)
	if arguments.Reason == "" || len([]rune(arguments.Reason)) > 500 {
		return rotateAppKeysArguments{}, ErrToolRotateAppKeysInvalidArguments
	}
	return arguments, nil
}
