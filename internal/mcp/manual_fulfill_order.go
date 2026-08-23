/******************************************************************************
 *  File: internal/mcp/manual_fulfill_order.go
 *  Description: MCP tools for order, providing manualFulfillOrderArguments and related types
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
	ErrToolManualFulfillOrderInvalidArguments = errors.New("MCP manual_fulfill_order requires a valid order_id and reason")
	ErrToolManualFulfillOrderConflict         = errors.New("MCP manual_fulfill_order cannot be started for the current order state")
	ErrToolManualFulfillOrderUnavailable      = errors.New("MCP manual_fulfill_order is temporarily unavailable")
)

type manualFulfillOrderArguments struct {
	OrderID     string
	Confirm     bool
	Reason      string
	AdminRemark string
}

type mcpManualFulfillOrderResult struct {
	Fulfilled   bool   `json:"fulfilled"`
	OrderID     string `json:"order_id"`
	OrderNo     string `json:"order_no"`
	Status      string `json:"status"`
	DeliveredAt string `json:"delivered_at"`
}

var mcpManualFulfillOrderLookup = func(orderID string) (*models.Order, error) {
	return services.DefaultProvider().Order().GetOrderByID(orderID)
}

var mcpManualFulfillOrderOwnsApp = func(userID, appID string) bool {
	return services.DefaultProvider().AppOwnership().OwnsApp(userID, appID)
}

var mcpManualFulfillOrder = func(ctx context.Context, order *models.Order, adminRemark string) error {
	if order.ShopContractVersion > 0 || order.Source == "shop" {
		return services.DefaultProvider().ShopCardFulfillment().DeliverOrder(ctx, order.OrderID, adminRemark)
	}
	return services.DefaultProvider().Order().DeliverOrderWithAdminRemark(order, adminRemark)
}

func manualFulfillOrderTool() ToolDefinition {
	return ToolDefinition{
		Name:        "manual_fulfill_order",
		Description: "手动履约并发放订单权益",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"order_id", "confirm", "reason"},
			"properties": map[string]any{
				"order_id":     map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"confirm":      map[string]any{"type": "boolean"},
				"reason":       map[string]any{"type": "string", "minLength": 1, "maxLength": 500},
				"admin_remark": map[string]any{"type": "string", "maxLength": 255},
			},
		},
		Handler:      manualFulfillOrderHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeRoleScoped,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "order.fulfill",
	}
}

func manualFulfillOrderHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseManualFulfillOrderArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	order, err := lookupManualFulfillOrder(arguments.OrderID)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := validateManualFulfillOrder(invocation, order); err != nil {
		return toolErrorResult(err), nil
	}

	fulfillmentRemark := arguments.Reason
	if arguments.AdminRemark != "" {
		fulfillmentRemark = fulfillmentRemark + "; " + arguments.AdminRemark
	}
	if err := mcpManualFulfillOrder(ctx, order, fulfillmentRemark); err != nil {
		return toolErrorResult(mapManualFulfillOrderError(arguments.OrderID, err)), nil
	}

	updated, err := reloadManualFulfillOrder(arguments.OrderID)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if updated.Status != models.OrderStatusDelivered || updated.DeliveredAt == nil {
		return toolErrorResult(ErrToolManualFulfillOrderConflict), nil
	}
	result, err := marshalManualFulfillOrderResult(updated)
	if err != nil {
		return toolErrorResult(ErrToolManualFulfillOrderUnavailable), nil
	}
	return result, nil
}

func lookupManualFulfillOrder(orderID string) (*models.Order, error) {
	order, err := mcpManualFulfillOrderLookup(orderID)
	if err == nil {
		return order, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrToolOrderNotFound
	}
	if kit.Logger != nil {
		kit.Logger.Error("MCP 查询手动履约订单失败", zap.String("order_id", orderID), zap.Error(err))
	}
	return nil, ErrToolManualFulfillOrderUnavailable
}

func validateManualFulfillOrder(invocation ToolInvocation, order *models.Order) error {
	if !mcpManualFulfillOrderOwnsApp(invocation.Principal.UserID, order.AppID) {
		return ErrToolAppNotAuthorized
	}
	if order.Status != models.OrderStatusPaid {
		return ErrToolManualFulfillOrderConflict
	}
	return nil
}

func mapManualFulfillOrderError(orderID string, err error) error {
	if errors.Is(err, services.ErrShopOrderFulfillmentRequired) ||
		errors.Is(err, services.ErrShopFulfillmentStateInvalid) ||
		errors.Is(err, services.ErrShopFulfillmentClaimLost) ||
		errors.Is(err, services.ErrShopAppClaimBusy) ||
		errors.Is(err, services.ErrShopCardFulfillmentNotFound) {
		return ErrToolManualFulfillOrderConflict
	}
	if kit.Logger != nil {
		kit.Logger.Error("MCP 手动履约订单失败", zap.String("order_id", orderID), zap.Error(err))
	}
	return ErrToolManualFulfillOrderUnavailable
}

func reloadManualFulfillOrder(orderID string) (*models.Order, error) {
	updated, err := mcpManualFulfillOrderLookup(orderID)
	if err == nil {
		return updated, nil
	}
	if kit.Logger != nil {
		kit.Logger.Error("MCP 读取手动履约结果失败", zap.String("order_id", orderID), zap.Error(err))
	}
	return nil, ErrToolManualFulfillOrderUnavailable
}

func marshalManualFulfillOrderResult(updated *models.Order) (*mcpgo.CallToolResult, error) {
	payload, err := json.Marshal(mcpManualFulfillOrderResult{
		Fulfilled:   true,
		OrderID:     updated.OrderID,
		OrderNo:     updated.OrderNo,
		Status:      updated.Status,
		DeliveredAt: updated.DeliveredAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
	})
	if err != nil {
		return nil, err
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseManualFulfillOrderArguments(request *mcpgo.CallToolRequest) (manualFulfillOrderArguments, error) {
	raw, err := parseMCPRawArguments(request)
	if err != nil || raw == nil || !hasOnlyMCPArguments(raw, "order_id", "confirm", "reason", "admin_remark") {
		return manualFulfillOrderArguments{}, ErrToolManualFulfillOrderInvalidArguments
	}
	var arguments manualFulfillOrderArguments
	confirmRaw, confirmOK := raw["confirm"]
	if !decodeRequiredMCPString(raw, "order_id", &arguments.OrderID) ||
		!decodeRequiredMCPString(raw, "reason", &arguments.Reason) ||
		!decodeMCPOptionalString(raw, "admin_remark", &arguments.AdminRemark) ||
		!confirmOK || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &arguments.Confirm) != nil || !arguments.Confirm {
		return manualFulfillOrderArguments{}, ErrToolManualFulfillOrderInvalidArguments
	}
	arguments.OrderID = strings.TrimSpace(arguments.OrderID)
	arguments.Reason = strings.TrimSpace(arguments.Reason)
	arguments.AdminRemark = strings.TrimSpace(arguments.AdminRemark)
	if arguments.OrderID == "" || len(arguments.OrderID) > 36 ||
		arguments.Reason == "" || utf8.RuneCountInString(arguments.Reason) > 500 ||
		utf8.RuneCountInString(arguments.AdminRemark) > 255 {
		return manualFulfillOrderArguments{}, ErrToolManualFulfillOrderInvalidArguments
	}
	return arguments, nil
}
