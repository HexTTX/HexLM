package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termsession"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

const maxMCPReasonRunes = 500

var (
	ErrToolHoldUserInvalidArguments    = errors.New("MCP hold_user requires a valid user_id, confirm:true and a reason")
	ErrToolHoldUserUnavailable         = errors.New("MCP hold_user is temporarily unavailable")
	ErrToolReleaseUserInvalidArguments = errors.New("MCP release_user requires a valid user_id")
	ErrToolReleaseUserNotHeld          = errors.New("MCP user is not under a manual hold")
	ErrToolReleaseUserUnavailable      = errors.New("MCP release_user is temporarily unavailable")
)

type holdUserResult struct {
	Held   bool                      `json:"held"`
	UserID string                    `json:"user_id"`
	Hold   *models.EnforcementRecord `json:"hold"`
}

type releaseUserResult struct {
	Released bool   `json:"released"`
	UserID   string `json:"user_id"`
}

func holdUserTool() ToolDefinition {
	return ToolDefinition{
		Name:        "hold_user",
		Description: "人工冻结用户并下线其会话（记处置记录）",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id", "confirm", "reason"},
			"properties": map[string]any{
				"user_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"confirm": map[string]any{"type": "boolean"},
				"reason":  map[string]any{"type": "string", "minLength": 1, "maxLength": maxMCPReasonRunes},
			},
		},
		Handler:      holdUserHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeGlobal,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "end_user.hold",
	}
}

func releaseUserTool() ToolDefinition {
	return ToolDefinition{
		Name:        "release_user",
		Description: "解除用户的人工冻结",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id"},
			"properties": map[string]any{
				"user_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
			},
		},
		Handler:      releaseUserHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeGlobal,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "end_user.release",
	}
}

// holdUserHandler puts an identity of the owner's lines under a manual hold and ends its sessions,
// the same as the console's 冻结: an enforcement record, not a change to what the identity holds.
func holdUserHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	endUserID, reason, err := parseHoldUserArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if ctx.Err() != nil {
		return toolErrorResult(ErrToolHoldUserUnavailable), nil
	}
	appID, err := ownerEndUserLine(ctx, invocation, endUserID)
	if err != nil {
		logUnexpectedScopeError("MCP 人工冻结失败", invocation, err, zap.String("user_id", endUserID))
		return toolErrorResult(scopeError(err, ErrToolHoldUserUnavailable)), nil
	}
	record, err := mcpProvider().Enforcement().WithContext(ctx).Hold(appID, endUserID, time.Now())
	if errors.Is(err, services.ErrEndUserNotFound) {
		return toolErrorResult(ErrToolUserNotFound), nil
	}
	if err != nil {
		logMCPFailure("MCP 人工冻结失败", invocation, err, zap.String("user_id", endUserID))
		return toolErrorResult(ErrToolHoldUserUnavailable), nil
	}
	if _, err := mcpProvider().Session().EndIdentitySessions(endUserID, appID, termsession.EndHeld); err != nil {
		logMCPFailure("MCP 下线被冻结用户的会话失败", invocation, err, zap.String("user_id", endUserID))
	}
	recordMCPOperation(ctx, invocation, appID, "end_user", "hold", endUserID, "人工冻结："+reason)
	return jsonToolResult(holdUserResult{Held: true, UserID: endUserID, Hold: record}, ErrToolHoldUserUnavailable), nil
}

// releaseUserHandler ends the manual hold of an identity of the owner's lines.
func releaseUserHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	endUserID, err := parseUserIDArgument(request, ErrToolReleaseUserInvalidArguments)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if ctx.Err() != nil {
		return toolErrorResult(ErrToolReleaseUserUnavailable), nil
	}
	appID, err := ownerEndUserLine(ctx, invocation, endUserID)
	if err != nil {
		logUnexpectedScopeError("MCP 解除人工冻结失败", invocation, err, zap.String("user_id", endUserID))
		return toolErrorResult(scopeError(err, ErrToolReleaseUserUnavailable)), nil
	}
	err = mcpProvider().Enforcement().WithContext(ctx).Release(appID, endUserID, time.Now())
	if errors.Is(err, services.ErrNoActiveHold) {
		return toolErrorResult(ErrToolReleaseUserNotHeld), nil
	}
	if err != nil {
		logMCPFailure("MCP 解除人工冻结失败", invocation, err, zap.String("user_id", endUserID))
		return toolErrorResult(ErrToolReleaseUserUnavailable), nil
	}
	recordMCPOperation(ctx, invocation, appID, "end_user", "release", endUserID, "解除人工冻结")
	return jsonToolResult(releaseUserResult{Released: true, UserID: endUserID}, ErrToolReleaseUserUnavailable), nil
}

// ownerEndUserLine resolves an identity on one of the caller's lines.
func ownerEndUserLine(ctx context.Context, invocation ToolInvocation, endUserID string) (string, error) {
	scope, err := resolveMCPScope(ctx, invocation, "")
	if err != nil {
		return "", err
	}
	return scope.endUserLine(ctx, endUserID)
}

func parseHoldUserArguments(request *mcpgo.CallToolRequest) (string, string, error) {
	endUserID, err := parseUserIDArgument(request, ErrToolHoldUserInvalidArguments, "confirm", "reason")
	if err != nil {
		return "", "", err
	}
	raw, _ := parseMCPRawArguments(request)
	var confirm bool
	var reason string
	confirmRaw, ok := raw["confirm"]
	if !ok || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &confirm) != nil || !confirm ||
		!decodeRequiredMCPString(raw, "reason", &reason) {
		return "", "", ErrToolHoldUserInvalidArguments
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxMCPReasonRunes {
		return "", "", ErrToolHoldUserInvalidArguments
	}
	return endUserID, reason, nil
}
