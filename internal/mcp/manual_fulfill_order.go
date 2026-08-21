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

	order, err := mcpManualFulfillOrderLookup(arguments.OrderID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return toolErrorResult(ErrToolOrderNotFound), nil
		}
		if kit.Logger != nil {
			kit.Logger.Error("MCP 查询手动履约订单失败", zap.String("order_id", arguments.OrderID), zap.Error(err))
		}
		return toolErrorResult(ErrToolManualFulfillOrderUnavailable), nil
	}
	if !mcpManualFulfillOrderOwnsApp(invocation.Principal.UserID, order.AppID) {
		return toolErrorResult(ErrToolAppNotAuthorized), nil
	}
	if order.Status != models.OrderStatusPaid {
		return toolErrorResult(ErrToolManualFulfillOrderConflict), nil
	}

	if err := mcpManualFulfillOrder(ctx, order, arguments.AdminRemark); err != nil {
		switch {
		case errors.Is(err, services.ErrShopOrderFulfillmentRequired),
			errors.Is(err, services.ErrShopFulfillmentStateInvalid),
			errors.Is(err, services.ErrShopFulfillmentClaimLost),
			errors.Is(err, services.ErrShopAppClaimBusy),
			errors.Is(err, services.ErrShopCardFulfillmentNotFound):
			return toolErrorResult(ErrToolManualFulfillOrderConflict), nil
		default:
			if kit.Logger != nil {
				kit.Logger.Error("MCP 手动履约订单失败", zap.String("order_id", arguments.OrderID), zap.Error(err))
			}
			return toolErrorResult(ErrToolManualFulfillOrderUnavailable), nil
		}
	}

	updated, err := mcpManualFulfillOrderLookup(arguments.OrderID)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("MCP 读取手动履约结果失败", zap.String("order_id", arguments.OrderID), zap.Error(err))
		}
		return toolErrorResult(ErrToolManualFulfillOrderUnavailable), nil
	}
	if updated.Status != models.OrderStatusDelivered || updated.DeliveredAt == nil {
		return toolErrorResult(ErrToolManualFulfillOrderConflict), nil
	}

	payload, err := json.Marshal(mcpManualFulfillOrderResult{
		Fulfilled:   true,
		OrderID:     updated.OrderID,
		OrderNo:     updated.OrderNo,
		Status:      updated.Status,
		DeliveredAt: updated.DeliveredAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
	})
	if err != nil {
		return toolErrorResult(ErrToolManualFulfillOrderUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseManualFulfillOrderArguments(request *mcpgo.CallToolRequest) (manualFulfillOrderArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return manualFulfillOrderArguments{}, ErrToolManualFulfillOrderInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return manualFulfillOrderArguments{}, ErrToolManualFulfillOrderInvalidArguments
	}
	for key := range raw {
		switch key {
		case "order_id", "confirm", "reason", "admin_remark":
		default:
			return manualFulfillOrderArguments{}, ErrToolManualFulfillOrderInvalidArguments
		}
	}
	var arguments manualFulfillOrderArguments
	if !decodeRequiredMCPString(raw, "order_id", &arguments.OrderID) ||
		!decodeRequiredMCPString(raw, "reason", &arguments.Reason) ||
		!decodeOptionalMCPString(raw, "admin_remark", &arguments.AdminRemark) {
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
