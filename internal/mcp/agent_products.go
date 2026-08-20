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
func listProductsHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseListProductsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if _, ok := mcpAgentPortalService().GetAuthorizedApp(agent, arguments.AppID); !ok {
		return toolErrorResult(ErrToolAppNotAuthorized), nil
	}

	products, err := mcpAgentPortalOrderService().ListProducts(arguments.AppID, arguments.Keyword)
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
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return listProductsArguments{}, ErrToolListProductsInvalidArguments
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return listProductsArguments{}, ErrToolListProductsInvalidArguments
	}
	for key := range raw {
		if key != "app_id" && key != "keyword" {
			return listProductsArguments{}, ErrToolListProductsInvalidArguments
		}
	}

	appIDRaw, ok := raw["app_id"]
	if !ok || isJSONNull(appIDRaw) {
		return listProductsArguments{}, ErrToolListProductsInvalidArguments
	}
	var arguments listProductsArguments
	if err := json.Unmarshal(appIDRaw, &arguments.AppID); err != nil {
		return listProductsArguments{}, ErrToolListProductsInvalidArguments
	}
	if keywordRaw, ok := raw["keyword"]; ok {
		if isJSONNull(keywordRaw) || json.Unmarshal(keywordRaw, &arguments.Keyword) != nil {
			return listProductsArguments{}, ErrToolListProductsInvalidArguments
		}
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
