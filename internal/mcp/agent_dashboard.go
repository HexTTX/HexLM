/******************************************************************************
 *  File: internal/mcp/agent_dashboard.go
 *  Description: MCP tools for agent / dashboard, providing agentDashboardStatsResult and related types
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

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var ErrToolAgentDashboardStatsUnavailable = errors.New("MCP agent_dashboard_stats is temporarily unavailable")

type agentDashboardStatsResult struct {
	TotalOrders     int64                       `json:"total_orders"`
	PendingOrders   int64                       `json:"pending_orders"`
	CompletedOrders int64                       `json:"completed_orders"`
	MonthSales      float64                     `json:"month_sales"`
	UserCount       int64                       `json:"user_count"`
	CardCount       int64                       `json:"card_count"`
	AppCount        int                         `json:"app_count"`
	RecentOrders    []agentDashboardRecentOrder `json:"recent_orders"`
}

// agentDashboardRecentOrder contains only the order summary needed by a
// dashboard. Card keys and operator-only order fields stay out of MCP output.
type agentDashboardRecentOrder struct {
	OrderNo     string     `json:"order_no"`
	AppID       string     `json:"app_id"`
	ProductID   string     `json:"product_id"`
	ProductName string     `json:"product_name"`
	ProductType string     `json:"product_type"`
	Quantity    int        `json:"quantity"`
	UnitPrice   float64    `json:"unit_price"`
	TotalPrice  float64    `json:"total_price"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

// agentDashboardStatsHandler returns the authenticated agent's dashboard
// metrics. Application access is rechecked against current enabled apps.
func agentDashboardStatsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	if err := requireEmptyToolArguments(request); err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(err), nil
	}
	portal := mcpAgentPortalService().WithContext(ctx)
	apps, err := portal.ListAuthorizedApps(agent)
	if err != nil {
		kit.Logger.Error("MCP 获取代理授权应用失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return toolErrorResult(ErrToolAgentDashboardStatsUnavailable), nil
	}

	stats, err := portal.GetDashboardStats(agent, agentDashboardAppIDs(apps), time.Now())
	if err != nil {
		kit.Logger.Error("MCP 获取代理仪表盘统计失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return toolErrorResult(ErrToolAgentDashboardStatsUnavailable), nil
	}
	payload, err := json.Marshal(agentDashboardStatsResultFromService(stats))
	if err != nil {
		kit.Logger.Error("MCP 序列化代理仪表盘统计失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return toolErrorResult(ErrToolAgentDashboardStatsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func agentDashboardAppIDs(apps []models.App) []string {
	appIDs := make([]string, 0, len(apps))
	for _, app := range apps {
		appIDs = append(appIDs, app.AppID)
	}
	return appIDs
}

func agentDashboardStatsResultFromService(stats services.AgentPortalDashboardStats) agentDashboardStatsResult {
	result := agentDashboardStatsResult{
		TotalOrders:     stats.TotalOrders,
		PendingOrders:   stats.PendingOrders,
		CompletedOrders: stats.CompletedOrders,
		MonthSales:      stats.MonthSales,
		UserCount:       stats.UserCount,
		CardCount:       stats.CardCount,
		AppCount:        stats.AppCount,
		RecentOrders:    make([]agentDashboardRecentOrder, 0, len(stats.RecentOrders)),
	}
	for _, order := range stats.RecentOrders {
		result.RecentOrders = append(result.RecentOrders, agentDashboardRecentOrder{
			OrderNo:     order.OrderNo,
			AppID:       order.AppID,
			ProductID:   order.ProductID,
			ProductName: order.ProductName,
			ProductType: order.ProductType,
			Quantity:    order.Quantity,
			UnitPrice:   order.UnitPrice,
			TotalPrice:  order.TotalPrice,
			Status:      order.Status,
			CreatedAt:   order.CreatedAt,
			CompletedAt: order.CompletedAt,
		})
	}
	return result
}
