/******************************************************************************
 *  File: internal/mcp/create_card.go
 *  Description: MCP tools for card, providing createCardArguments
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
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolCreateCardInvalidArguments = errors.New("MCP create_card requires valid app_id, code, type, and entitlements")
	ErrToolCreateCardConflict         = errors.New("MCP card code already exists")
	ErrToolCreateCardUnavailable      = errors.New("MCP create_card is temporarily unavailable")
)

type createCardArguments struct {
	AppID             string
	Code              string
	Type              string
	UsageType         string
	TimeValue         int
	PointsValue       int
	IsPermanent       bool
	IsUnlimitedPoints bool
	UnbindQuota       int
	ExpiresAt         string
}

func createCardTool() ToolDefinition {
	return ToolDefinition{
		Name:        "create_card",
		Description: "创建单张卡密",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id", "code", "type"},
			"properties": map[string]any{
				"app_id":              map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"code":                map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
				"type":                map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
				"usage_type":          map[string]any{"type": "string", "enum": []string{models.CardUsageLogin, models.CardUsageRecharge, models.CardUsageUnbind}},
				"time_value":          map[string]any{"type": "integer", "minimum": 0},
				"points_value":        map[string]any{"type": "integer", "minimum": 0},
				"is_permanent":        map[string]any{"type": "boolean"},
				"is_unlimited_points": map[string]any{"type": "boolean"},
				"unbind_quota":        map[string]any{"type": "integer", "minimum": 0},
				"expires_at":          map[string]any{"type": "string", "maxLength": 10, "description": "YYYY-MM-DD"},
			},
		},
		Handler:      createCardHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeGlobal,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "card.create",
	}
}

func createCardHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseCreateCardArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolCreateCardUnavailable), nil
	}

	service := mcpAdminCardService().WithContext(ctx)
	card, err := service.CreateAdminCardForOwner(ctx, invocation.Principal.UserID, services.AdminCardCreateInput{
		AppID:             arguments.AppID,
		Code:              arguments.Code,
		Type:              arguments.Type,
		UsageType:         arguments.UsageType,
		TimeValue:         arguments.TimeValue,
		PointsValue:       arguments.PointsValue,
		IsPermanent:       arguments.IsPermanent,
		IsUnlimitedPoints: arguments.IsUnlimitedPoints,
		UnbindQuota:       arguments.UnbindQuota,
		ExpiresAt:         arguments.ExpiresAt,
	})
	if err != nil {
		switch {
		case errors.Is(err, services.ErrAdminCardCreateForbidden):
			return toolErrorResult(ErrToolAppNotAuthorized), nil
		case errors.Is(err, services.ErrAdminCardCreateCodeExists):
			return toolErrorResult(ErrToolCreateCardConflict), nil
		case services.IsAdminCardCreateValidationError(err):
			return toolErrorResult(err), nil
		default:
			kit.Logger.Error("MCP 创建单张卡密失败", zap.String("app_id", arguments.AppID), zap.String("card_type", arguments.Type), zap.Error(err))
			return toolErrorResult(ErrToolCreateCardUnavailable), nil
		}
	}

	payload, err := json.Marshal(mcpCardSummaryFor(*card))
	if err != nil {
		kit.Logger.Error("MCP 序列化单张卡密响应失败", zap.String("app_id", arguments.AppID), zap.String("card_id", card.CardID), zap.Error(err))
		return toolErrorResult(ErrToolCreateCardUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseCreateCardArguments(request *mcpgo.CallToolRequest) (createCardArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return createCardArguments{}, ErrToolCreateCardInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return createCardArguments{}, ErrToolCreateCardInvalidArguments
	}
	for key := range raw {
		switch key {
		case "app_id", "code", "type", "usage_type", "time_value", "points_value", "is_permanent", "is_unlimited_points", "unbind_quota", "expires_at":
		default:
			return createCardArguments{}, ErrToolCreateCardInvalidArguments
		}
	}

	var arguments createCardArguments
	if !decodeRequiredMCPString(raw, "app_id", &arguments.AppID) ||
		!decodeRequiredMCPString(raw, "code", &arguments.Code) ||
		!decodeRequiredMCPString(raw, "type", &arguments.Type) ||
		!decodeOptionalMCPString(raw, "usage_type", &arguments.UsageType) ||
		!decodeOptionalMCPInteger(raw, "time_value", &arguments.TimeValue) ||
		!decodeOptionalMCPInteger(raw, "points_value", &arguments.PointsValue) ||
		!decodeOptionalMCPBool(raw, "is_permanent", &arguments.IsPermanent) ||
		!decodeOptionalMCPBool(raw, "is_unlimited_points", &arguments.IsUnlimitedPoints) ||
		!decodeOptionalMCPInteger(raw, "unbind_quota", &arguments.UnbindQuota) ||
		!decodeOptionalMCPString(raw, "expires_at", &arguments.ExpiresAt) {
		return createCardArguments{}, ErrToolCreateCardInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Code = strings.TrimSpace(arguments.Code)
	arguments.Type = strings.TrimSpace(arguments.Type)
	arguments.UsageType = strings.TrimSpace(arguments.UsageType)
	arguments.ExpiresAt = strings.TrimSpace(arguments.ExpiresAt)
	if arguments.AppID == "" || arguments.Code == "" || arguments.Type == "" ||
		utf8.RuneCountInString(arguments.AppID) > 36 || utf8.RuneCountInString(arguments.Code) > 32 ||
		utf8.RuneCountInString(arguments.Type) > 32 || utf8.RuneCountInString(arguments.UsageType) > 20 ||
		utf8.RuneCountInString(arguments.ExpiresAt) > 10 || arguments.TimeValue < 0 ||
		arguments.PointsValue < 0 || arguments.UnbindQuota < 0 || !isMCPCardUsage(arguments.UsageType) {
		return createCardArguments{}, ErrToolCreateCardInvalidArguments
	}
	if arguments.ExpiresAt != "" {
		if _, err := time.Parse("2006-01-02", arguments.ExpiresAt); err != nil {
			return createCardArguments{}, ErrToolCreateCardInvalidArguments
		}
	}
	return arguments, nil
}

func isMCPCardUsage(usageType string) bool {
	switch usageType {
	case "", models.CardUsageLogin, models.CardUsageRecharge, models.CardUsageUnbind:
		return true
	default:
		return false
	}
}
