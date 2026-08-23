/******************************************************************************
 *  File: internal/mcp/agent_products.go
 *  Description: MCP tools for agent, providing listProductsArguments and related types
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

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

const maxMCPProductKeywordRunes = 100

var (
	ErrToolListProductsInvalidArguments = errors.New("MCP list_products requires a valid app_id and optional keyword")
	ErrToolAppNotAuthorized             = errors.New("MCP tool is not authorized for this application")
	ErrToolListProductsUnavailable      = errors.New("MCP list_products is temporarily unavailable")
)

type listProductsArguments struct {
	AppID   string
	Keyword string
}

type listProductsResult struct {
	Total int64            `json:"total"`
	Items []models.Product `json:"items"`
}

var mcpAgentPortalOrderService = func() *services.AgentPortalOrderService {
	return services.DefaultProvider().AgentPortalOrder()
}

// listProductsHandler mirrors the agent portal product catalog, after the
// requested application has been checked against the server-derived scope.
func listProductsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseListProductsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(err), nil
	}
	portal := mcpAgentPortalService().WithContext(ctx)
	if _, ok, err := portal.GetAuthorizedAppWithError(agent, arguments.AppID); err != nil {
		kit.Logger.Error("MCP 校验代理应用授权失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolListProductsUnavailable), nil
	} else if !ok {
		return toolErrorResult(ErrToolAppNotAuthorized), nil
	}

	products, err := mcpAgentPortalOrderService().WithContext(ctx).ListProducts(agent, arguments.AppID, arguments.Keyword)
	if err != nil {
		kit.Logger.Error("MCP 获取代理商品列表失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolListProductsUnavailable), nil
	}
	payload, err := json.Marshal(listProductsResult{Total: int64(len(products)), Items: products})
	if err != nil {
		kit.Logger.Error("MCP 序列化代理商品列表失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolListProductsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func parseListProductsArguments(request *mcpgo.CallToolRequest) (listProductsArguments, error) {
	raw, err := parseMCPRawArguments(request)
	if err != nil || raw == nil {
		return listProductsArguments{}, ErrToolListProductsInvalidArguments
	}
	if !hasOnlyMCPArguments(raw, "app_id", "keyword") {
		return listProductsArguments{}, ErrToolListProductsInvalidArguments
	}

	appIDRaw, ok := raw["app_id"]
	if !ok || isJSONNull(appIDRaw) {
		return listProductsArguments{}, ErrToolListProductsInvalidArguments
	}
	var arguments listProductsArguments
	if !decodeMCPOptionalString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "keyword", &arguments.Keyword) {
		return listProductsArguments{}, ErrToolListProductsInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	if arguments.AppID == "" || utf8.RuneCountInString(arguments.AppID) > 36 || utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes {
		return listProductsArguments{}, ErrToolListProductsInvalidArguments
	}
	return arguments, nil
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}
