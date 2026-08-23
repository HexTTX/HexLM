/******************************************************************************
 *  File: internal/mcp/sales.go
 *  Description: MCP tools for sales, providing mcpAdminSalesStats and related types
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
	ErrToolSalesStatsInvalidArguments = errors.New("MCP sales_stats accepts only an optional valid app_id")
	ErrToolSalesStatsUnavailable      = errors.New("MCP sales_stats is temporarily unavailable")
)

// mcpAdminSalesStats mirrors the management sales statistics response.
type mcpAdminSalesStats struct {
	TotalCount      int64   `json:"total_count"`
	TotalAmount     float64 `json:"total_amount"`
	TotalProfit     float64 `json:"total_profit"`
	TotalCommission float64 `json:"total_commission"`
	TodayCount      int64   `json:"today_count"`
	TodayAmount     float64 `json:"today_amount"`
}

// mcpAgentSalesStats mirrors the agent portal's scoped supply-sales metrics.
type mcpAgentSalesStats struct {
	TotalSales      float64 `json:"total_sales"`
	TotalOrders     int64   `json:"total_orders"`
	CompletedOrders int64   `json:"completed_orders"`
	PendingOrders   int64   `json:"pending_orders"`
}

var mcpLogManagementService = func() *services.LogManagementService {
	return services.DefaultProvider().LogManagement()
}

var mcpAgentPortalFinanceService = func() *services.AgentPortalFinanceService {
	return services.DefaultProvider().AgentPortalFinance()
}

func salesStatsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	appID, err := parseSalesStatsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	var result any
	if invocation.Principal.Role == models.UserRoleAgent {
		result, err = agentSalesStats(ctx, invocation, appID)
	} else {
		result, err = adminSalesStats(ctx, invocation, appID)
	}
	if err != nil {
		if errors.Is(err, ErrToolAppNotAuthorized) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 获取销售统计失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", appID), zap.Error(err))
		return toolErrorResult(ErrToolSalesStatsUnavailable), nil
	}

	payload, err := json.Marshal(result)
	if err != nil {
		kit.Logger.Error("MCP 序列化销售统计失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", appID), zap.Error(err))
		return toolErrorResult(ErrToolSalesStatsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func agentSalesStats(ctx context.Context, invocation ToolInvocation, appID string) (mcpAgentSalesStats, error) {
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return mcpAgentSalesStats{}, err
	}
	apps, err := mcpAgentPortalService().WithContext(ctx).ListAuthorizedApps(agent)
	if err != nil {
		return mcpAgentSalesStats{}, err
	}
	appIDs := agentDashboardAppIDs(apps)
	if appID != "" {
		if !containsAppID(appIDs, appID) {
			return mcpAgentSalesStats{}, ErrToolAppNotAuthorized
		}
		appIDs = []string{appID}
	}

	stats, err := mcpAgentPortalFinanceService().WithContext(ctx).GetSalesStats(agent.UserID, agent.AgentID, appIDs)
	if err != nil {
		return mcpAgentSalesStats{}, err
	}
	return mcpAgentSalesStats{
		TotalSales:      stats.TotalSales,
		TotalOrders:     stats.TotalOrders,
		CompletedOrders: stats.CompletedOrders,
		PendingOrders:   stats.PendingOrders,
	}, nil
}

func adminSalesStats(ctx context.Context, invocation ToolInvocation, appID string) (mcpAdminSalesStats, error) {
	if appID != "" {
		appIDs, err := mcpAdminSupplyOrderService().WithContext(ctx).ListOwnerAppIDs(invocation.Principal.UserID)
		if err != nil {
			return mcpAdminSalesStats{}, err
		}
		if !containsAppID(appIDs, appID) {
			return mcpAdminSalesStats{}, ErrToolAppNotAuthorized
		}
	}

	stats, err := mcpLogManagementService().WithContext(ctx).GetSalesStats(invocation.Principal.UserID, appID, time.Now())
	if err != nil {
		return mcpAdminSalesStats{}, err
	}
	return mcpAdminSalesStats{
		TotalCount:      stats.TotalCount,
		TotalAmount:     stats.TotalAmount,
		TotalProfit:     stats.TotalProfit,
		TotalCommission: stats.TotalCommission,
		TodayCount:      stats.TodayCount,
		TodayAmount:     stats.TodayAmount,
	}, nil
}

func parseSalesStatsArguments(request *mcpgo.CallToolRequest) (string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", nil
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil || len(raw) > 1 {
		return "", ErrToolSalesStatsInvalidArguments
	}
	if len(raw) == 0 {
		return "", nil
	}
	appIDRaw, ok := raw["app_id"]
	if !ok || isJSONNull(appIDRaw) {
		return "", ErrToolSalesStatsInvalidArguments
	}
	var appID string
	if err := json.Unmarshal(appIDRaw, &appID); err != nil {
		return "", ErrToolSalesStatsInvalidArguments
	}
	appID = strings.TrimSpace(appID)
	if appID == "" || utf8.RuneCountInString(appID) > 36 {
		return "", ErrToolSalesStatsInvalidArguments
	}
	return appID, nil
}
