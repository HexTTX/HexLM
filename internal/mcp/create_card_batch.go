/******************************************************************************
 *  File: internal/mcp/create_card_batch.go
 *  Description: MCP tools for card, providing createCardBatchArguments and related types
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
	ErrToolCreateCardBatchInvalidArguments = errors.New("MCP create_card_batch requires valid app_id, type, and count")
	ErrToolCreateCardBatchUnavailable      = errors.New("MCP create_card_batch is temporarily unavailable")
)

type createCardBatchArguments struct {
	AppID             string
	Type              string
	UsageType         string
	Count             int
	TimeValue         int
	PointsValue       int
	IsPermanent       bool
	IsUnlimitedPoints bool
	UnbindQuota       int
	ExpiresAt         string
	Prefix            string
	Remark            string
}

type createCardBatchResult struct {
	BatchNo string           `json:"batch_no"`
	Count   int              `json:"count"`
	Cards   []mcpCardSummary `json:"cards"`
}

func createCardBatchTool() ToolDefinition {
	return ToolDefinition{
		Name:        "create_card_batch",
		Description: "批量创建卡密",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id", "type", "count"},
			"properties": map[string]any{
				"app_id":              map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"type":                map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
				"usage_type":          map[string]any{"type": "string", "enum": []string{models.CardUsageLogin, models.CardUsageRecharge, models.CardUsageUnbind}},
				"count":               map[string]any{"type": "integer", "minimum": 1, "maximum": services.MaxAdminCardBatchCount},
				"time_value":          map[string]any{"type": "integer", "minimum": 0},
				"points_value":        map[string]any{"type": "integer", "minimum": 0},
				"is_permanent":        map[string]any{"type": "boolean"},
				"is_unlimited_points": map[string]any{"type": "boolean"},
				"unbind_quota":        map[string]any{"type": "integer", "minimum": 0},
				"expires_at":          map[string]any{"type": "string", "maxLength": 10, "description": "YYYY-MM-DD"},
				"prefix":              map[string]any{"type": "string", "maxLength": 16},
				"remark":              map[string]any{"type": "string", "maxLength": 255},
			},
		},
		Handler:      createCardBatchHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeGlobal,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "card.batch_create",
	}
}

func createCardBatchHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseCreateCardBatchArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	service := mcpAdminCardService()
	appIDs, err := service.ListOwnerAppIDs(invocation.Principal.UserID)
	if err != nil {
		kit.Logger.Error("MCP 查询卡密应用归属失败", zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolCreateCardBatchUnavailable), nil
	}
	if !containsAppID(appIDs, arguments.AppID) {
		return toolErrorResult(ErrToolAppNotAuthorized), nil
	}

	result, err := service.GenerateCardBatch(services.AdminCardBatchInput{
		ActorUserID:       invocation.Principal.UserID,
		AppID:             arguments.AppID,
		Type:              arguments.Type,
		UsageType:         arguments.UsageType,
		Count:             arguments.Count,
		TimeValue:         arguments.TimeValue,
		PointsValue:       arguments.PointsValue,
		IsPermanent:       arguments.IsPermanent,
		IsUnlimitedPoints: arguments.IsUnlimitedPoints,
		UnbindQuota:       arguments.UnbindQuota,
		ExpiresAt:         arguments.ExpiresAt,
		Prefix:            arguments.Prefix,
		Remark:            arguments.Remark,
	})
	if err != nil {
		if services.IsAdminCardBatchAuthorizationError(err) {
			return toolErrorResult(ErrToolAppNotAuthorized), nil
		}
		if services.IsAdminCardBatchValidationError(err) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 批量生成卡密失败", zap.String("app_id", arguments.AppID), zap.Int("count", arguments.Count), zap.Error(err))
		return toolErrorResult(ErrToolCreateCardBatchUnavailable), nil
	}

	payload, err := json.Marshal(createCardBatchResult{BatchNo: result.BatchNo, Count: len(result.Cards), Cards: mcpCardSummaries(result.Cards)})
	if err != nil {
		kit.Logger.Error("MCP 序列化批量制卡响应失败", zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolCreateCardBatchUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseCreateCardBatchArguments(request *mcpgo.CallToolRequest) (createCardBatchArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return createCardBatchArguments{}, ErrToolCreateCardBatchInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return createCardBatchArguments{}, ErrToolCreateCardBatchInvalidArguments
	}
	for key := range raw {
		switch key {
		case "app_id", "type", "usage_type", "count", "time_value", "points_value", "is_permanent", "is_unlimited_points", "unbind_quota", "expires_at", "prefix", "remark":
		default:
			return createCardBatchArguments{}, ErrToolCreateCardBatchInvalidArguments
		}
	}

	var arguments createCardBatchArguments
	if !decodeRequiredMCPString(raw, "app_id", &arguments.AppID) ||
		!decodeRequiredMCPString(raw, "type", &arguments.Type) ||
		!decodeRequiredMCPInteger(raw, "count", &arguments.Count) ||
		!decodeOptionalMCPString(raw, "usage_type", &arguments.UsageType) ||
		!decodeOptionalMCPInteger(raw, "time_value", &arguments.TimeValue) ||
		!decodeOptionalMCPInteger(raw, "points_value", &arguments.PointsValue) ||
		!decodeOptionalMCPBool(raw, "is_permanent", &arguments.IsPermanent) ||
		!decodeOptionalMCPBool(raw, "is_unlimited_points", &arguments.IsUnlimitedPoints) ||
		!decodeOptionalMCPInteger(raw, "unbind_quota", &arguments.UnbindQuota) ||
		!decodeOptionalMCPString(raw, "expires_at", &arguments.ExpiresAt) ||
		!decodeOptionalMCPString(raw, "prefix", &arguments.Prefix) ||
		!decodeOptionalMCPString(raw, "remark", &arguments.Remark) {
		return createCardBatchArguments{}, ErrToolCreateCardBatchInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Type = strings.TrimSpace(arguments.Type)
	arguments.UsageType = strings.TrimSpace(arguments.UsageType)
	arguments.ExpiresAt = strings.TrimSpace(arguments.ExpiresAt)
	arguments.Prefix = strings.TrimSpace(arguments.Prefix)
	arguments.Remark = strings.TrimSpace(arguments.Remark)
	if arguments.AppID == "" || arguments.Type == "" ||
		utf8.RuneCountInString(arguments.AppID) > 36 || utf8.RuneCountInString(arguments.Type) > 32 ||
		utf8.RuneCountInString(arguments.UsageType) > 20 || utf8.RuneCountInString(arguments.ExpiresAt) > 10 ||
		utf8.RuneCountInString(arguments.Prefix) > 16 || utf8.RuneCountInString(arguments.Remark) > 255 ||
		arguments.Count < 1 || arguments.Count > services.MaxAdminCardBatchCount || arguments.TimeValue < 0 || arguments.PointsValue < 0 || arguments.UnbindQuota < 0 {
		return createCardBatchArguments{}, ErrToolCreateCardBatchInvalidArguments
	}
	if arguments.ExpiresAt != "" {
		if _, err := time.Parse("2006-01-02", arguments.ExpiresAt); err != nil {
			return createCardBatchArguments{}, ErrToolCreateCardBatchInvalidArguments
		}
	}
	return arguments, nil
}

func decodeOptionalMCPBool(raw map[string]json.RawMessage, key string, target *bool) bool {
	value, ok := raw[key]
	return !ok || (!isJSONNull(value) && json.Unmarshal(value, target) == nil)
}

func decodeRequiredMCPInteger(raw map[string]json.RawMessage, key string, target *int) bool {
	value, ok := raw[key]
	return ok && !isJSONNull(value) && json.Unmarshal(value, target) == nil
}
