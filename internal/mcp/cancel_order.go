/******************************************************************************
 *  File: internal/mcp/cancel_order.go
 *  Description: MCP tools for order, providing cancelOrderArguments and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-21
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
	"gorm.io/gorm"
)

var (
	ErrToolCancelOrderInvalidArguments = errors.New("MCP cancel_order requires a valid order_id and reason")
	ErrToolCancelOrderConflict         = errors.New("MCP cancel_order cannot be started for the current order state")
	ErrToolCancelOrderUnavailable      = errors.New("MCP cancel_order is temporarily unavailable")
)

type cancelOrderArguments struct {
	OrderID string
	Confirm bool
	Reason  string
}

type mcpCancelOrderResult struct {
	Cancelled   bool   `json:"cancelled"`
	OrderID     string `json:"order_id"`
	OrderNo     string `json:"order_no"`
	Status      string `json:"status"`
	CancelledAt string `json:"cancelled_at"`
}

var mcpCancelOrderLookup = func(ctx context.Context, orderID string) (*models.Order, error) {
	return services.DefaultProvider().Order().WithContext(ctx).GetOrderByID(orderID)
}

var mcpCancelOrderOwnsApp = func(ctx context.Context, userID, appID string) (bool, error) {
	return services.DefaultProvider().AppOwnership().WithContext(ctx).OwnsAppWithError(userID, appID)
}

var mcpCancelOrder = func(ctx context.Context, orderID, reason string) error {
	return services.NewOrderTimeoutService().WithContext(ctx).CancelOrder(orderID, reason)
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

func cancelOrderHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseCancelOrderArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolCancelOrderUnavailable), nil
	}
	order, err := lookupCancelOrder(ctx, arguments.OrderID)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := validateCancelOrder(ctx, invocation, order); err != nil {
		return toolErrorResult(err), nil
	}

	if err := mcpCancelOrder(ctx, arguments.OrderID, arguments.Reason); err != nil {
		return toolErrorResult(mapCancelOrderError(arguments.OrderID, err)), nil
	}

	updated, err := reloadCancelOrder(ctx, arguments.OrderID)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if updated.Status != models.OrderStatusCancelled || updated.CancelledAt == nil {
		return toolErrorResult(ErrToolCancelOrderConflict), nil
	}
	result, err := marshalCancelOrderResult(updated)
	if err != nil {
		return toolErrorResult(ErrToolCancelOrderUnavailable), nil
	}
	return result, nil
}

func lookupCancelOrder(ctx context.Context, orderID string) (*models.Order, error) {
	order, err := mcpCancelOrderLookup(ctx, orderID)
	if err == nil {
		return order, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrToolOrderNotFound
	}
	if kit.Logger != nil {
		kit.Logger.Error("MCP 查询取消订单失败", zap.String("order_id", orderID), zap.Error(err))
	}
	return nil, ErrToolCancelOrderUnavailable
}

func validateCancelOrder(ctx context.Context, invocation ToolInvocation, order *models.Order) error {
	owned, err := mcpCancelOrderOwnsApp(ctx, invocation.Principal.UserID, order.AppID)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("MCP 校验取消订单应用归属失败", zap.String("order_id", order.OrderID), zap.String("app_id", order.AppID), zap.Error(err))
		}
		return ErrToolCancelOrderUnavailable
	}
	if !owned {
		return ErrToolAppNotAuthorized
	}
	if order.Status != models.OrderStatusPending {
		return ErrToolCancelOrderConflict
	}
	return nil
}

func mapCancelOrderError(orderID string, err error) error {
	if errors.Is(err, services.ErrShopOrderStateManaged) {
		return ErrToolCancelOrderConflict
	}
	if kit.Logger != nil {
		kit.Logger.Error("MCP 取消订单失败", zap.String("order_id", orderID), zap.Error(err))
	}
	return ErrToolCancelOrderUnavailable
}

func reloadCancelOrder(ctx context.Context, orderID string) (*models.Order, error) {
	updated, err := mcpCancelOrderLookup(ctx, orderID)
	if err == nil {
		return updated, nil
	}
	if kit.Logger != nil {
		kit.Logger.Error("MCP 读取取消订单结果失败", zap.String("order_id", orderID), zap.Error(err))
	}
	return nil, ErrToolCancelOrderUnavailable
}

func marshalCancelOrderResult(updated *models.Order) (*mcpgo.CallToolResult, error) {
	payload, err := json.Marshal(mcpCancelOrderResult{
		Cancelled:   true,
		OrderID:     updated.OrderID,
		OrderNo:     updated.OrderNo,
		Status:      updated.Status,
		CancelledAt: updated.CancelledAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
	})
	if err != nil {
		return nil, err
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseCancelOrderArguments(request *mcpgo.CallToolRequest) (cancelOrderArguments, error) {
	raw, err := parseMCPRawArguments(request)
	if err != nil || raw == nil || !hasOnlyMCPArguments(raw, "order_id", "confirm", "reason") {
		return cancelOrderArguments{}, ErrToolCancelOrderInvalidArguments
	}
	var arguments cancelOrderArguments
	confirmRaw, confirmOK := raw["confirm"]
	if !confirmOK || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &arguments.Confirm) != nil || !arguments.Confirm ||
		!decodeRequiredMCPString(raw, "order_id", &arguments.OrderID) ||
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
