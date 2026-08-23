/******************************************************************************
 *  File: internal/mcp/supply_order_stats.go
 *  Description: MCP tools for order / statistics, providing supplyOrderStatsResult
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
	ErrToolSupplyOrderStatsInvalidArguments = errors.New("MCP supply_order_stats accepts only an optional valid app_id")
	ErrToolSupplyOrderStatsUnavailable      = errors.New("MCP supply_order_stats is temporarily unavailable")
)

type supplyOrderStatsResult struct {
	Total       int64   `json:"total"`
	Pending     int64   `json:"pending"`
	Processing  int64   `json:"processing"`
	Completed   int64   `json:"completed"`
	Failed      int64   `json:"failed"`
	TotalAmount float64 `json:"total_amount"`
}

func supplyOrderStatsHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	appID, err := parseSupplyOrderStatsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(err), nil
	}

	apps, err := mcpAgentPortalService().ListAuthorizedApps(agent)
	if err != nil {
		kit.Logger.Error("MCP 获取代理授权应用失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return toolErrorResult(ErrToolSupplyOrderStatsUnavailable), nil
	}
	appIDs := agentDashboardAppIDs(apps)
	if appID != "" {
		if !containsAppID(appIDs, appID) {
			return toolErrorResult(ErrToolAppNotAuthorized), nil
		}
		appIDs = []string{appID}
	}

	stats, err := mcpAgentPortalOrderService().GetSupplyOrderStats(agent.UserID, agent.AgentID, appIDs)
	if err != nil {
		kit.Logger.Error("MCP 获取代理供货订单统计失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", appID), zap.Error(err))
		return toolErrorResult(ErrToolSupplyOrderStatsUnavailable), nil
	}
	payload, err := json.Marshal(supplyOrderStatsResult{
		Total:       stats.Total,
		Pending:     stats.Pending,
		Processing:  stats.Processing,
		Completed:   stats.Completed,
		Failed:      stats.Failed,
		TotalAmount: stats.TotalAmount,
	})
	if err != nil {
		kit.Logger.Error("MCP 序列化代理供货订单统计失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", appID), zap.Error(err))
		return toolErrorResult(ErrToolSupplyOrderStatsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func parseSupplyOrderStatsArguments(request *mcpgo.CallToolRequest) (string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", nil
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil || len(raw) > 1 {
		return "", ErrToolSupplyOrderStatsInvalidArguments
	}
	if len(raw) == 0 {
		return "", nil
	}
	appIDRaw, ok := raw["app_id"]
	if !ok || isJSONNull(appIDRaw) {
		return "", ErrToolSupplyOrderStatsInvalidArguments
	}
	var appID string
	if err := json.Unmarshal(appIDRaw, &appID); err != nil {
		return "", ErrToolSupplyOrderStatsInvalidArguments
	}
	appID = strings.TrimSpace(appID)
	if appID == "" || utf8.RuneCountInString(appID) > 36 {
		return "", ErrToolSupplyOrderStatsInvalidArguments
	}
	return appID, nil
}
