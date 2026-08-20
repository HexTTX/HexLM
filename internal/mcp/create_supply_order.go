package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolCreateSupplyOrderInvalidArguments  = errors.New("MCP create_supply_order requires valid app_id, product_id, quantity, and remark")
	ErrToolCreateSupplyOrderProduct           = errors.New("MCP supply order product is unavailable")
	ErrToolCreateSupplyOrderInsufficientFunds = errors.New("MCP agent balance is insufficient for this supply order")
	ErrToolCreateSupplyOrderUnavailable       = errors.New("MCP create_supply_order is temporarily unavailable")
)

type createSupplyOrderArguments struct {
	AppID     string
	ProductID string
	Quantity  int
	Remark    string
}

func createSupplyOrderTool() ToolDefinition {
	return ToolDefinition{
		Name:        "create_supply_order",
		Description: "创建代理商供货订单",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id", "product_id", "quantity"},
			"properties": map[string]any{
				"app_id":     map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"product_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"quantity":   map[string]any{"type": "integer", "minimum": 1, "maximum": services.MaxSupplyOrderQuantity},
				"remark":     map[string]any{"type": "string", "maxLength": 255},
			},
		},
		Handler:      createSupplyOrderHandler,
		Role:         ToolRoleAgent,
		Scope:        ToolScopeAgentApp,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.supply_order.create",
	}
}

func createSupplyOrderHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseCreateSupplyOrderArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	scopedAgent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(ErrToolAgentScopeRequired), nil
	}
	if _, ok := mcpAgentPortalService().GetAuthorizedApp(scopedAgent, arguments.AppID); !ok {
		return toolErrorResult(ErrToolAppNotAuthorized), nil
	}

	agent, err := mcpAdminSupplyOrderService().FindAgentForUser(scopedAgent.AgentID, scopedAgent.UserID)
	if err != nil {
		kit.Logger.Error("MCP 获取供货代理信息失败", zap.String("agent_id", scopedAgent.AgentID), zap.Error(err))
		return toolErrorResult(ErrToolCreateSupplyOrderUnavailable), nil
	}
	order, err := mcpAgentPortalOrderService().CreateSupplyOrder(agent, services.AgentPortalCreateSupplyOrderRequest{
		AppID:     arguments.AppID,
		ProductID: arguments.ProductID,
		Quantity:  arguments.Quantity,
		Remark:    arguments.Remark,
	})
	if err != nil {
		switch {
		case errors.Is(err, services.ErrAgentPortalOrderProductUnavailable), errors.Is(err, services.ErrInvalidProductCardContract):
			return toolErrorResult(ErrToolCreateSupplyOrderProduct), nil
		case errors.Is(err, services.ErrAgentPortalOrderInsufficientFunds), errors.Is(err, services.ErrAgentPortalOrderConcurrentBalanceChange):
			return toolErrorResult(ErrToolCreateSupplyOrderInsufficientFunds), nil
		default:
			kit.Logger.Error("MCP 创建供货订单失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", arguments.AppID), zap.String("product_id", arguments.ProductID), zap.Error(err))
			return toolErrorResult(ErrToolCreateSupplyOrderUnavailable), nil
		}
	}
	payload, err := json.Marshal(mcpSupplyOrderSummary{
		OrderNo:        order.OrderNo,
		AppID:          order.AppID,
		ProductID:      order.ProductID,
		ProductName:    order.ProductName,
		ProductType:    order.ProductType,
		Quantity:       order.Quantity,
		UnitPrice:      order.UnitPrice,
		TotalPrice:     order.TotalPrice,
		Status:         order.Status,
		SnapshotStatus: order.SnapshotStatus,
		CreatedAt:      order.CreatedAt,
		CompletedAt:    order.CompletedAt,
	})
	if err != nil {
		return toolErrorResult(ErrToolCreateSupplyOrderUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseCreateSupplyOrderArguments(request *mcpgo.CallToolRequest) (createSupplyOrderArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return createSupplyOrderArguments{}, ErrToolCreateSupplyOrderInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return createSupplyOrderArguments{}, ErrToolCreateSupplyOrderInvalidArguments
	}
	for key := range raw {
		switch key {
		case "app_id", "product_id", "quantity", "remark":
		default:
			return createSupplyOrderArguments{}, ErrToolCreateSupplyOrderInvalidArguments
		}
	}
	var arguments createSupplyOrderArguments
	if !decodeRequiredMCPString(raw, "app_id", &arguments.AppID) ||
		!decodeRequiredMCPString(raw, "product_id", &arguments.ProductID) {
		return createSupplyOrderArguments{}, ErrToolCreateSupplyOrderInvalidArguments
	}
	quantityRaw, ok := raw["quantity"]
	if !ok || isJSONNull(quantityRaw) || json.Unmarshal(quantityRaw, &arguments.Quantity) != nil {
		return createSupplyOrderArguments{}, ErrToolCreateSupplyOrderInvalidArguments
	}
	if remarkRaw, ok := raw["remark"]; ok {
		if isJSONNull(remarkRaw) || json.Unmarshal(remarkRaw, &arguments.Remark) != nil {
			return createSupplyOrderArguments{}, ErrToolCreateSupplyOrderInvalidArguments
		}
	}
	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.ProductID = strings.TrimSpace(arguments.ProductID)
	arguments.Remark = strings.TrimSpace(arguments.Remark)
	if arguments.AppID == "" || arguments.ProductID == "" ||
		utf8.RuneCountInString(arguments.AppID) > 36 || utf8.RuneCountInString(arguments.ProductID) > 36 ||
		arguments.Quantity < 1 || arguments.Quantity > services.MaxSupplyOrderQuantity ||
		utf8.RuneCountInString(arguments.Remark) > 255 {
		return createSupplyOrderArguments{}, ErrToolCreateSupplyOrderInvalidArguments
	}
	return arguments, nil
}
