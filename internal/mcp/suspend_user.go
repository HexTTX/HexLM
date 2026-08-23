/******************************************************************************
 *  File: internal/mcp/suspend_user.go
 *  Description: MCP tools for user, providing suspendUserArguments and related types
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
	"fmt"
	"strings"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	ErrToolSuspendUserInvalidArguments = errors.New("MCP suspend_user requires a valid user_id and reason")
	ErrToolSuspendUserConflict         = errors.New("MCP suspend_user cannot suspend the user from the current state")
	ErrToolSuspendUserUnavailable      = errors.New("MCP suspend_user is temporarily unavailable")
)

type suspendUserArguments struct {
	UserID string
	Reason string
}

type suspendUserResult struct {
	Suspended bool   `json:"suspended"`
	UserID    string `json:"user_id"`
	Status    string `json:"status"`
}

var mcpSuspendUserLookup = func(ctx context.Context, userID string) (*models.LicenseUser, error) {
	return services.DefaultProvider().LicenseUserManagement().WithContext(ctx).GetLicenseUser(userID)
}

var mcpSuspendUser = func(ctx context.Context, user *models.LicenseUser) error {
	return services.DefaultProvider().LicenseUserManagement().WithContext(ctx).SuspendLicenseUser(user)
}

var mcpSuspendUserAudit = func(ctx context.Context, log *models.OperationLog) error {
	return services.DefaultProvider().LogManagement().WithContext(ctx).CreateOperationLog(log)
}

func suspendUserTool() ToolDefinition {
	return ToolDefinition{
		Name:        "suspend_user",
		Description: "全局封停授权用户并下线其会话",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id", "confirm", "reason"},
			"properties": map[string]any{
				"user_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"confirm": map[string]any{"type": "boolean"},
				"reason":  map[string]any{"type": "string", "minLength": 1, "maxLength": 500},
			},
		},
		Handler:      suspendUserHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeGlobal,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "user.suspend",
	}
}

func suspendUserHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseSuspendUserArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolSuspendUserUnavailable), nil
	}
	user, err := mcpSuspendUserLookup(ctx, arguments.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return toolErrorResult(ErrToolUserNotFound), nil
		}
		return toolErrorResult(ErrToolSuspendUserUnavailable), nil
	}
	if err := mcpSuspendUser(ctx, user); err != nil {
		if errors.Is(err, services.ErrLicenseUserManagementNotSuspendable) {
			return toolErrorResult(ErrToolSuspendUserConflict), nil
		}
		if kit.Logger != nil {
			kit.Logger.Error("MCP 全局封停授权用户失败", zap.String("user_id", user.UserID), zap.Error(err))
		}
		return toolErrorResult(ErrToolSuspendUserUnavailable), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolSuspendUserUnavailable), nil
	}
	if err := mcpSuspendUserAudit(ctx, &models.OperationLog{
		AppID:    user.AppID,
		UserID:   invocation.Principal.UserID,
		Module:   "license_user",
		Action:   "suspend",
		TargetID: user.UserID,
		Detail:   fmt.Sprintf("全局封停授权用户: %s; reason: %s", user.Username, arguments.Reason),
		Success:  true,
	}); err != nil && kit.Logger != nil {
		kit.Logger.Warn("MCP 全局封停领域审计记录失败", zap.String("user_id", user.UserID), zap.Error(err))
	}
	payload, err := json.Marshal(suspendUserResult{Suspended: true, UserID: user.UserID, Status: models.UserStatusFrozen})
	if err != nil {
		return toolErrorResult(ErrToolSuspendUserUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseSuspendUserArguments(request *mcpgo.CallToolRequest) (suspendUserArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return suspendUserArguments{}, ErrToolSuspendUserInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return suspendUserArguments{}, ErrToolSuspendUserInvalidArguments
	}
	for key := range raw {
		switch key {
		case "user_id", "confirm", "reason":
		default:
			return suspendUserArguments{}, ErrToolSuspendUserInvalidArguments
		}
	}
	var arguments suspendUserArguments
	if !decodeRequiredMCPString(raw, "user_id", &arguments.UserID) || !decodeRequiredMCPString(raw, "reason", &arguments.Reason) {
		return suspendUserArguments{}, ErrToolSuspendUserInvalidArguments
	}
	var confirm bool
	confirmRaw, ok := raw["confirm"]
	if !ok || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &confirm) != nil || !confirm {
		return suspendUserArguments{}, ErrToolSuspendUserInvalidArguments
	}
	arguments.UserID = strings.TrimSpace(arguments.UserID)
	arguments.Reason = strings.TrimSpace(arguments.Reason)
	if arguments.UserID == "" || len(arguments.UserID) > 36 || arguments.Reason == "" || len(arguments.Reason) > 500 {
		return suspendUserArguments{}, ErrToolSuspendUserInvalidArguments
	}
	return arguments, nil
}
