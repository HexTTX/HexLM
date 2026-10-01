package mcp

import (
	"context"
	"encoding/json"
	"errors"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var ErrToolAgentDashboardStatsUnavailable = errors.New("MCP agent_dashboard_stats is temporarily unavailable")

// agentDashboardStatsResult is what the agent's dashboard counts: the customers the agent brought
// in, the agent's cards and the lines open to the agent.
type agentDashboardStatsResult struct {
	UserCount int64 `json:"user_count"`
	CardCount int64 `json:"card_count"`
	AppCount  int   `json:"app_count"`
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

	stats, err := portal.GetDashboardStats(agent, agentDashboardAppIDs(apps))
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
	return agentDashboardStatsResult{UserCount: stats.UserCount, CardCount: stats.CardCount, AppCount: stats.AppCount}
}
