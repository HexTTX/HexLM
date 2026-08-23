/******************************************************************************
 *  File: internal/mcp/dashboard.go
 *  Description: MCP tools for dashboard, providing mcpDashboardStats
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
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var ErrToolDashboardStatsUnavailable = errors.New("MCP dashboard_stats is temporarily unavailable")

// mcpDashboardStats restricts the response to established aggregate metrics.
type mcpDashboardStats struct {
	TotalApps         int64   `json:"total_apps"`
	ActiveApps        int64   `json:"active_apps"`
	TotalUsers        int64   `json:"total_users"`
	OnlineUsers       int64   `json:"online_users"`
	TodayNewUsers     int64   `json:"today_new_users"`
	TodayActiveUsers  int64   `json:"today_active_users"`
	YesterdayNewUsers int64   `json:"yesterday_new_users"`
	UserGrowth        float64 `json:"user_growth"`
	OnlineChange      float64 `json:"online_change"`
}

var mcpDashboardService = func() *services.DashboardService {
	return services.DefaultProvider().Dashboard()
}

func dashboardStatsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	if err := requireEmptyToolArguments(request); err != nil {
		return toolErrorResult(err), nil
	}

	stats, err := mcpDashboardService().WithContext(ctx).GetDashboardStats(invocation.Principal.UserID, time.Now())
	if err != nil {
		kit.Logger.Error("MCP 获取运营仪表盘统计失败", zap.String("user_id", invocation.Principal.UserID), zap.Error(err))
		return toolErrorResult(ErrToolDashboardStatsUnavailable), nil
	}

	payload, err := json.Marshal(mcpDashboardStats{
		TotalApps:         stats.TotalApps,
		ActiveApps:        stats.ActiveApps,
		TotalUsers:        stats.TotalUsers,
		OnlineUsers:       stats.OnlineUsers,
		TodayNewUsers:     stats.TodayNewUsers,
		TodayActiveUsers:  stats.TodayActiveUsers,
		YesterdayNewUsers: stats.YesterdayNewUsers,
		UserGrowth:        stats.UserGrowth,
		OnlineChange:      stats.OnlineChange,
	})
	if err != nil {
		kit.Logger.Error("MCP 序列化运营仪表盘统计失败", zap.String("user_id", invocation.Principal.UserID), zap.Error(err))
		return toolErrorResult(ErrToolDashboardStatsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}
