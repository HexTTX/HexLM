/******************************************************************************
 *  File: internal/mcp/restore_user_activation.go
 *  Description: MCP tools for user, providing restoreUserActivationArguments and related types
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

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	ErrToolRestoreUserActivationInvalidArguments = errors.New("MCP restore_user_activation requires a valid user_id and reason")
	ErrToolRestoreUserActivationConflict         = errors.New("MCP restore_user_activation requires a frozen user")
	ErrToolRestoreUserActivationUnavailable      = errors.New("MCP restore_user_activation is temporarily unavailable")
)

type restoreUserActivationArguments struct {
	UserID string
	Reason string
}

type restoreUserActivationResult struct {
	Restored bool   `json:"restored"`
	UserID   string `json:"user_id"`
	Status   string `json:"status"`
}

var mcpRestoreUserActivationLookup = func(userID string) (*models.LicenseUser, error) {
	return services.DefaultProvider().LicenseUserManagement().GetLicenseUser(userID)
}

var mcpRestoreUserActivationOwnsApp = func(userID, appID string) bool {
	return services.DefaultProvider().AppOwnership().OwnsApp(userID, appID)
}

var mcpRestoreUserActivation = func(user *models.LicenseUser) (string, error) {
	return services.DefaultProvider().LicenseUserManagement().UnfreezeLicenseUser(user)
}

var mcpRestoreUserActivationAudit = func(log *models.OperationLog) error {
	return services.DefaultProvider().LogManagement().CreateOperationLog(log)
}

func restoreUserActivationTool() ToolDefinition {
	return ToolDefinition{
		Name:        "restore_user_activation",
		Description: "恢复被冻结授权用户的登录资格",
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
		Handler:      restoreUserActivationHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeRoleScoped,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "user.activation.restore",
	}
}

func restoreUserActivationHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseRestoreUserActivationArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	user, err := mcpRestoreUserActivationLookup(arguments.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return toolErrorResult(ErrToolUserNotFound), nil
		}
		return toolErrorResult(ErrToolRestoreUserActivationUnavailable), nil
	}
	if !mcpRestoreUserActivationOwnsApp(invocation.Principal.UserID, user.AppID) {
		return toolErrorResult(ErrToolAppNotAuthorized), nil
	}
	if user.Status != models.UserStatusFrozen {
		return toolErrorResult(ErrToolRestoreUserActivationConflict), nil
	}
	status, err := mcpRestoreUserActivation(user)
	if err != nil {
		if errors.Is(err, services.ErrLicenseUserManagementNotFrozen) {
			return toolErrorResult(ErrToolRestoreUserActivationConflict), nil
		}
		if kit.Logger != nil {
			kit.Logger.Error("MCP 恢复授权用户登录资格失败", zap.String("user_id", user.UserID), zap.Error(err))
		}
		return toolErrorResult(ErrToolRestoreUserActivationUnavailable), nil
	}
	if err := mcpRestoreUserActivationAudit(&models.OperationLog{
		AppID:    user.AppID,
		UserID:   invocation.Principal.UserID,
		Module:   "license_user",
		Action:   "unfreeze",
		TargetID: user.UserID,
		Detail:   "解冻授权用户: " + user.Username + "，原因：" + arguments.Reason,
		Success:  true,
	}); err != nil && kit.Logger != nil {
		kit.Logger.Warn("MCP 恢复授权用户领域审计记录失败", zap.String("user_id", user.UserID), zap.Error(err))
	}
	payload, err := json.Marshal(restoreUserActivationResult{Restored: true, UserID: user.UserID, Status: status})
	if err != nil {
		return toolErrorResult(ErrToolRestoreUserActivationUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseRestoreUserActivationArguments(request *mcpgo.CallToolRequest) (restoreUserActivationArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return restoreUserActivationArguments{}, ErrToolRestoreUserActivationInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return restoreUserActivationArguments{}, ErrToolRestoreUserActivationInvalidArguments
	}
	for key := range raw {
		switch key {
		case "user_id", "confirm", "reason":
		default:
			return restoreUserActivationArguments{}, ErrToolRestoreUserActivationInvalidArguments
		}
	}
	var arguments restoreUserActivationArguments
	if !decodeRequiredMCPString(raw, "user_id", &arguments.UserID) {
		return restoreUserActivationArguments{}, ErrToolRestoreUserActivationInvalidArguments
	}
	var confirm bool
	confirmRaw, ok := raw["confirm"]
	if !ok || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &confirm) != nil || !confirm {
		return restoreUserActivationArguments{}, ErrToolRestoreUserActivationInvalidArguments
	}
	if !decodeRequiredMCPString(raw, "reason", &arguments.Reason) {
		return restoreUserActivationArguments{}, ErrToolRestoreUserActivationInvalidArguments
	}
	arguments.UserID = strings.TrimSpace(arguments.UserID)
	arguments.Reason = strings.TrimSpace(arguments.Reason)
	if arguments.UserID == "" || len(arguments.UserID) > 36 || arguments.Reason == "" || len(arguments.Reason) > 500 {
		return restoreUserActivationArguments{}, ErrToolRestoreUserActivationInvalidArguments
	}
	return arguments, nil
}
