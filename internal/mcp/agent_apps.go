/******************************************************************************
 *  File: internal/mcp/agent_apps.go
 *  Description: MCP tools for agent, with helper functions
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

var (
	ErrToolUnexpectedArguments = errors.New("MCP list_apps does not accept arguments")
	ErrToolListAppsUnavailable = errors.New("MCP list_apps is temporarily unavailable")
)

var mcpAgentPortalService = func() *services.AgentPortalService {
	return services.DefaultProvider().AgentPortal()
}

// listAppsHandler returns only applications authorized for the authenticated
// agent. Its owner and application scope are resolved by MCP authentication,
// rather than accepting either value from tool arguments.
func listAppsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	if err := requireEmptyToolArguments(request); err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if mcpAgentPortalService == nil {
		return toolErrorResult(ErrToolListAppsUnavailable), nil
	}
	portal := mcpAgentPortalService()
	if portal == nil {
		return toolErrorResult(ErrToolListAppsUnavailable), nil
	}
	apps, err := portal.ListAuthorizedAppsContext(ctx, agent)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("MCP 获取代理应用列表失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		}
		return toolErrorResult(ErrToolListAppsUnavailable), nil
	}
	summaries, err := portal.BuildAppSummariesContext(ctx, agent, apps, time.Now())
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("MCP 获取代理应用概览失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		}
		return toolErrorResult(ErrToolListAppsUnavailable), nil
	}

	payload, err := json.Marshal(summaries)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("MCP 序列化代理应用概览失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		}
		return toolErrorResult(ErrToolListAppsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func agentFromInvocation(invocation ToolInvocation) (*models.Agent, error) {
	if invocation.AgentScope == nil {
		return nil, ErrToolAgentScopeRequired
	}
	return &models.Agent{
		AgentID:        invocation.AgentScope.AgentID,
		UserID:         invocation.AgentScope.AgentOwnerUserID,
		AuthorizedApps: append(models.StringArray(nil), invocation.AgentScope.AuthorizedAppIDs...),
	}, nil
}

func requireEmptyToolArguments(request *mcpgo.CallToolRequest) error {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return nil
	}

	var arguments map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil || arguments == nil || len(arguments) != 0 {
		return ErrToolUnexpectedArguments
	}
	return nil
}
