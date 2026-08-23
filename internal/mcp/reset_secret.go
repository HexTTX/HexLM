/******************************************************************************
 *  File: internal/mcp/reset_secret.go
 *  Description: MCP tools for reset, providing resetSecretArguments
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

	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
)

var (
	ErrToolResetSecretInvalidArguments = errors.New("MCP reset_secret requires app_id, a supported type, confirm:true, and a reason")
	ErrToolResetSecretNotFound         = errors.New("MCP reset_secret application is not available")
	ErrToolResetSecretUnavailable      = errors.New("MCP reset_secret is temporarily unavailable")
)

type resetSecretArguments struct {
	AppID  string
	Type   string
	Reason string
}

var mcpResetAppSecret = func(ctx context.Context, request services.ResetAppSecretRequest) (*services.ResetAppSecretResult, error) {
	return services.DefaultProvider().AdminApp().WithContext(ctx).ResetAppSecret(request)
}

func resetSecretTool() ToolDefinition {
	return ToolDefinition{
		Name:        "reset_secret",
		Description: "重置指定应用的加密密钥",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id", "type", "confirm", "reason"},
			"properties": map[string]any{
				"app_id":  map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"type":    map[string]any{"type": "string", "enum": []string{"lightweight", "static", "dynamic", "x25519"}},
				"confirm": map[string]any{"type": "boolean"},
				"reason":  map[string]any{"type": "string", "minLength": 1, "maxLength": 500},
			},
		},
		Handler:      resetSecretHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeRoleScoped,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "security.app_secret.reset",
	}
}

func resetSecretHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseResetSecretArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolResetSecretUnavailable), nil
	}
	result, err := mcpResetAppSecret(ctx, services.ResetAppSecretRequest{
		AppID:  arguments.AppID,
		UserID: invocation.Principal.UserID,
		Type:   arguments.Type,
		Reason: arguments.Reason,
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return toolErrorResult(ErrToolResetSecretNotFound), nil
		}
		if errors.Is(err, services.ErrInvalidAppSecretType) {
			return toolErrorResult(ErrToolResetSecretInvalidArguments), nil
		}
		return toolErrorResult(ErrToolResetSecretUnavailable), nil
	}
	if result == nil {
		return toolErrorResult(ErrToolResetSecretUnavailable), nil
	}
	payloadData := map[string]any{
		"app_id":            result.AppID,
		"type":              result.Type,
		"rotated":           true,
		"x25519_public_key": result.X25519PublicKey,
	}
	if result.Type == "lightweight" {
		// The lightweight credential is returned once so the administrator can
		// provision the rotated secret; ResetAppSecretResult keeps it excluded
		// from generic JSON serialization used by other callers.
		payloadData["secret_key"] = result.SecretKey
	}
	payload, err := json.Marshal(payloadData)
	if err != nil {
		return toolErrorResult(ErrToolResetSecretUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseResetSecretArguments(request *mcpgo.CallToolRequest) (resetSecretArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return resetSecretArguments{}, ErrToolResetSecretInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return resetSecretArguments{}, ErrToolResetSecretInvalidArguments
	}
	for key := range raw {
		switch key {
		case "app_id", "type", "confirm", "reason":
		default:
			return resetSecretArguments{}, ErrToolResetSecretInvalidArguments
		}
	}
	var arguments resetSecretArguments
	if !decodeRequiredMCPString(raw, "app_id", &arguments.AppID) || !decodeRequiredMCPString(raw, "type", &arguments.Type) || !decodeRequiredMCPString(raw, "reason", &arguments.Reason) {
		return resetSecretArguments{}, ErrToolResetSecretInvalidArguments
	}
	var confirm bool
	confirmRaw, ok := raw["confirm"]
	if !ok || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &confirm) != nil || !confirm {
		return resetSecretArguments{}, ErrToolResetSecretInvalidArguments
	}
	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Type = strings.TrimSpace(arguments.Type)
	arguments.Reason = strings.TrimSpace(arguments.Reason)
	if arguments.AppID == "" || len(arguments.AppID) > 36 || arguments.Reason == "" || len(arguments.Reason) > 500 {
		return resetSecretArguments{}, ErrToolResetSecretInvalidArguments
	}
	switch arguments.Type {
	case "lightweight", "static", "dynamic", "x25519":
	default:
		return resetSecretArguments{}, ErrToolResetSecretInvalidArguments
	}
	return arguments, nil
}
