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
	"gorm.io/gorm"
)

var (
	ErrToolCancelOrderInvalidArguments = errors.New("MCP cancel_order requires a valid order_id and reason")
	ErrToolCancelOrderConflict         = errors.New("MCP cancel_order cannot be started for the current order state")
	ErrToolCancelOrderUnavailable      = errors.New("MCP cancel_order is temporarily unavailable")
)

type cancelOrderArguments struct {
	OrderID string
	Reason  string
}

type mcpCancelOrderResult struct {
	Cancelled   bool   `json:"cancelled"`
	OrderID     string `json:"order_id"`
	OrderNo     string `json:"order_no"`
	Status      string `json:"status"`
	CancelledAt string `json:"cancelled_at"`
}

var mcpCancelOrderLookup = func(orderID string) (*models.Order, error) {
	return services.DefaultProvider().Order().GetOrderByID(orderID)
}

var mcpCancelOrderOwnsApp = func(userID, appID string) bool {
	return services.DefaultProvider().AppOwnership().OwnsApp(userID, appID)
}

var mcpCancelOrder = func(orderID, reason string) error {
	return services.NewOrderTimeoutService().CancelOrder(orderID, reason)
}

func cancelOrderTool() ToolDefinition {
	return ToolDefinition{
		Name:        "cancel_order",
		Description: "取消待支付订单",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"order_id", "confirm", "reason"},
			"properties": map[string]any{
				"order_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"confirm":  map[string]any{"type": "boolean"},
				"reason":   map[string]any{"type": "string", "minLength": 1, "maxLength": 255},
			},
		},
		Handler:      cancelOrderHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeRoleScoped,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "order.cancel",
	}
}

func cancelOrderHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseCancelOrderArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	order, err := mcpCancelOrderLookup(arguments.OrderID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return toolErrorResult(ErrToolOrderNotFound), nil
		}
		if kit.Logger != nil {
			kit.Logger.Error("MCP 查询取消订单失败", zap.String("order_id", arguments.OrderID), zap.Error(err))
		}
		return toolErrorResult(ErrToolCancelOrderUnavailable), nil
	}
	if !mcpCancelOrderOwnsApp(invocation.Principal.UserID, order.AppID) {
		return toolErrorResult(ErrToolAppNotAuthorized), nil
	}
	if order.Status != models.OrderStatusPending {
		return toolErrorResult(ErrToolCancelOrderConflict), nil
	}

	if err := mcpCancelOrder(arguments.OrderID, arguments.Reason); err != nil {
		if errors.Is(err, services.ErrShopOrderStateManaged) {
			return toolErrorResult(ErrToolCancelOrderConflict), nil
		}
		if kit.Logger != nil {
			kit.Logger.Error("MCP 取消订单失败", zap.String("order_id", arguments.OrderID), zap.Error(err))
		}
		return toolErrorResult(ErrToolCancelOrderUnavailable), nil
	}

	updated, err := mcpCancelOrderLookup(arguments.OrderID)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("MCP 读取取消订单结果失败", zap.String("order_id", arguments.OrderID), zap.Error(err))
		}
		return toolErrorResult(ErrToolCancelOrderUnavailable), nil
	}
	if updated.Status != models.OrderStatusCancelled || updated.CancelledAt == nil {
		return toolErrorResult(ErrToolCancelOrderConflict), nil
	}

	payload, err := json.Marshal(mcpCancelOrderResult{
		Cancelled:   true,
		OrderID:     updated.OrderID,
		OrderNo:     updated.OrderNo,
		Status:      updated.Status,
		CancelledAt: updated.CancelledAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
	})
	if err != nil {
		return toolErrorResult(ErrToolCancelOrderUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseCancelOrderArguments(request *mcpgo.CallToolRequest) (cancelOrderArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return cancelOrderArguments{}, ErrToolCancelOrderInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return cancelOrderArguments{}, ErrToolCancelOrderInvalidArguments
	}
	for key := range raw {
		switch key {
		case "order_id", "confirm", "reason":
		default:
			return cancelOrderArguments{}, ErrToolCancelOrderInvalidArguments
		}
	}
	var arguments cancelOrderArguments
	if !decodeRequiredMCPString(raw, "order_id", &arguments.OrderID) ||
		!decodeRequiredMCPString(raw, "reason", &arguments.Reason) {
		return cancelOrderArguments{}, ErrToolCancelOrderInvalidArguments
	}
	arguments.OrderID = strings.TrimSpace(arguments.OrderID)
	arguments.Reason = strings.TrimSpace(arguments.Reason)
	if arguments.OrderID == "" || len(arguments.OrderID) > 36 ||
		arguments.Reason == "" || utf8.RuneCountInString(arguments.Reason) > 255 {
		return cancelOrderArguments{}, ErrToolCancelOrderInvalidArguments
	}
	return arguments, nil
}
