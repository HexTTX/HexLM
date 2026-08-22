package mcp

import (
	"context"
	"encoding/json"
	"errors"

	"hexlm/internal/kit"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var ErrToolBalanceStatsUnavailable = errors.New("MCP balance_stats is temporarily unavailable")

type balanceStatsResult struct {
	Balance      float64 `json:"balance"`
	TotalIncome  float64 `json:"total_income"`
	TotalExpense float64 `json:"total_expense"`
}

// balanceStatsHandler returns the authenticated agent's current balance and
// historical amounts for applications that remain authorized at call time.
func balanceStatsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	if err := requireEmptyToolArguments(request); err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(err), nil
	}

	apps, err := mcpAgentPortalService().WithContext(ctx).ListAuthorizedApps(agent)
	if err != nil {
		kit.Logger.Error("MCP 获取代理授权应用失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return toolErrorResult(ErrToolBalanceStatsUnavailable), nil
	}
	stats, err := mcpAgentPortalFinanceService().WithContext(ctx).GetBalanceStatsForApps(agent.UserID, agent.AgentID, agentDashboardAppIDs(apps))
	if err != nil {
		kit.Logger.Error("MCP 获取代理余额统计失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return toolErrorResult(ErrToolBalanceStatsUnavailable), nil
	}

	payload, err := json.Marshal(balanceStatsResult{
		Balance:      stats.Balance,
		TotalIncome:  stats.TotalIncome,
		TotalExpense: stats.TotalExpense,
	})
	if err != nil {
		kit.Logger.Error("MCP 序列化代理余额统计失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return toolErrorResult(ErrToolBalanceStatsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}
