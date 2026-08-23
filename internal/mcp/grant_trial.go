/******************************************************************************
 *  File: internal/mcp/grant_trial.go
 *  Description: MCP tools for grant trial, providing grantTrialArguments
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

const maxMCPGrantTrialValue = 1_000_000

var (
	ErrToolGrantTrialInvalidArguments = errors.New("MCP grant_trial requires a user_id and a positive time or points value")
	ErrToolGrantTrialUnavailable      = errors.New("MCP grant_trial is temporarily unavailable")
)

type grantTrialArguments struct {
	UserID      string
	TimeValue   int
	PointsValue int
	Reason      string
}

func grantTrialTool() ToolDefinition {
	return ToolDefinition{
		Name:        "grant_trial",
		Description: "向授权用户发放试用权益",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id"},
			"properties": map[string]any{
				"user_id":      map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"time_value":   map[string]any{"type": "integer", "minimum": 0, "maximum": maxMCPGrantTrialValue},
				"points_value": map[string]any{"type": "integer", "minimum": 0, "maximum": maxMCPGrantTrialValue},
				"reason":       map[string]any{"type": "string", "maxLength": 255},
			},
		},
		Handler:      grantTrialHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeGlobal,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "user.grant_trial",
	}
}

func grantTrialHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseGrantTrialArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolGrantTrialUnavailable), nil
	}
	user, err := getAdminUserWithContext(ctx, invocation, arguments.UserID)
	if err != nil {
		if errors.Is(err, ErrToolUserNotFound) {
			return toolErrorResult(ErrToolUserNotFound), nil
		}
		kit.Logger.Error("MCP 获取试用授权用户失败", zap.String("user_id", arguments.UserID), zap.Error(err))
		return toolErrorResult(ErrToolGrantTrialUnavailable), nil
	}
	updated, err := mcpLicenseUserManagementService().WithContext(ctx).GrantTrial(user, arguments.TimeValue, arguments.PointsValue, invocation.Principal.UserID, arguments.Reason)
	if err != nil {
		if errors.Is(err, services.ErrLicenseUserManagementTrialValues) {
			return toolErrorResult(ErrToolGrantTrialInvalidArguments), nil
		}
		kit.Logger.Error("MCP 发放试用授权失败", zap.String("user_id", arguments.UserID), zap.Error(err))
		return toolErrorResult(ErrToolGrantTrialUnavailable), nil
	}
	payload, err := json.Marshal(mcpUserSummaryFor(*updated))
	if err != nil {
		return toolErrorResult(ErrToolGrantTrialUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseGrantTrialArguments(request *mcpgo.CallToolRequest) (grantTrialArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return grantTrialArguments{}, ErrToolGrantTrialInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return grantTrialArguments{}, ErrToolGrantTrialInvalidArguments
	}
	for key := range raw {
		switch key {
		case "user_id", "time_value", "points_value", "reason":
		default:
			return grantTrialArguments{}, ErrToolGrantTrialInvalidArguments
		}
	}
	arguments := grantTrialArguments{}
	if !decodeRequiredMCPString(raw, "user_id", &arguments.UserID) ||
		!decodeOptionalMCPInteger(raw, "time_value", &arguments.TimeValue) ||
		!decodeOptionalMCPInteger(raw, "points_value", &arguments.PointsValue) ||
		!decodeOptionalMCPString(raw, "reason", &arguments.Reason) {
		return grantTrialArguments{}, ErrToolGrantTrialInvalidArguments
	}
	arguments.UserID = strings.TrimSpace(arguments.UserID)
	arguments.Reason = strings.TrimSpace(arguments.Reason)
	if arguments.UserID == "" || len(arguments.UserID) > 36 ||
		arguments.TimeValue < 0 || arguments.PointsValue < 0 ||
		arguments.TimeValue > maxMCPGrantTrialValue || arguments.PointsValue > maxMCPGrantTrialValue ||
		arguments.TimeValue == 0 && arguments.PointsValue == 0 || len(arguments.Reason) > 255 {
		return grantTrialArguments{}, ErrToolGrantTrialInvalidArguments
	}
	return arguments, nil
}
