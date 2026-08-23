/******************************************************************************
 *  File: internal/mcp/product_stats.go
 *  Description: MCP tools for statistics, providing productStatsResult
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

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolProductStatsInvalidArguments = errors.New("MCP product_stats requires a valid app_id")
	ErrToolProductStatsUnavailable      = errors.New("MCP product_stats is temporarily unavailable")
)

type productStatsResult struct {
	Total        int64   `json:"total"`
	Active       int64   `json:"active"`
	Inactive     int64   `json:"inactive"`
	Soldout      int64   `json:"soldout"`
	TotalSold    int64   `json:"total_sold"`
	TotalRevenue float64 `json:"total_revenue"`
}

func productStatsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	appID, err := parseProductStatsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(err), nil
	}
	portal := mcpAgentPortalService().WithContext(ctx)
	if _, ok, err := portal.GetAuthorizedAppWithError(agent, appID); err != nil {
		kit.Logger.Error("MCP 校验代理应用授权失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", appID), zap.Error(err))
		return toolErrorResult(ErrToolProductStatsUnavailable), nil
	} else if !ok {
		return toolErrorResult(ErrToolAppNotAuthorized), nil
	}

	stats, err := mcpAgentPortalOrderService().WithContext(ctx).GetProductStats(appID)
	if err != nil {
		kit.Logger.Error("MCP 获取代理商品统计失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", appID), zap.Error(err))
		return toolErrorResult(ErrToolProductStatsUnavailable), nil
	}
	payload, err := json.Marshal(productStatsResult{
		Total:        stats.Total,
		Active:       stats.Active,
		Inactive:     stats.Inactive,
		Soldout:      stats.Soldout,
		TotalSold:    stats.TotalSold,
		TotalRevenue: stats.TotalRevenue,
	})
	if err != nil {
		kit.Logger.Error("MCP 序列化代理商品统计失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", appID), zap.Error(err))
		return toolErrorResult(ErrToolProductStatsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func parseProductStatsArguments(request *mcpgo.CallToolRequest) (string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", ErrToolProductStatsInvalidArguments
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil || len(raw) != 1 {
		return "", ErrToolProductStatsInvalidArguments
	}
	appIDRaw, ok := raw["app_id"]
	if !ok || isJSONNull(appIDRaw) {
		return "", ErrToolProductStatsInvalidArguments
	}
	var appID string
	if err := json.Unmarshal(appIDRaw, &appID); err != nil {
		return "", ErrToolProductStatsInvalidArguments
	}
	appID = strings.TrimSpace(appID)
	if appID == "" || utf8.RuneCountInString(appID) > 36 {
		return "", ErrToolProductStatsInvalidArguments
	}
	return appID, nil
}
