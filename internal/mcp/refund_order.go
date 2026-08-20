package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	ErrToolRefundOrderInvalidArguments = errors.New("MCP refund_order requires a valid order_id, amount_minor, currency, and reason")
	ErrToolRefundOrderConflict         = errors.New("MCP refund_order cannot be started for the current order state")
	ErrToolRefundOrderUnavailable      = errors.New("MCP refund_order is temporarily unavailable")
)

type refundOrderArguments struct {
	OrderID     string
	AmountMinor int64
	Currency    string
	Reason      string
}

type mcpRefundOrderResult struct {
	RefundID          string     `json:"refund_id"`
	OrderID           string     `json:"order_id"`
	RefundNo          string     `json:"refund_no"`
	Currency          string     `json:"currency"`
	RefundAmountMinor int64      `json:"refund_amount_minor"`
	Status            string     `json:"status"`
	CreatedAt         time.Time  `json:"created_at"`
	NextRetryAt       *time.Time `json:"next_retry_at,omitempty"`
}

var mcpRefundOrderLookup = func(orderID string) (*models.Order, error) {
	return services.DefaultProvider().Order().GetOrderByID(orderID)
}

var mcpRefundOrderOwnsApp = func(userID, appID string) bool {
	return services.DefaultProvider().AppOwnership().OwnsApp(userID, appID)
}

var mcpRefundOrderRequest = func(orderID, currency string, amountMinor int64, reason, applicantID string) (*models.Refund, error) {
	service := services.DefaultProvider().RefundRetry()
	if amountMinor != 0 || currency != "" {
		return service.RequestRefundCanonical(orderID, currency, amountMinor, reason, applicantID)
	}
	return service.RequestRefund(orderID, 0, reason, applicantID)
}

func refundOrderTool() ToolDefinition {
	return ToolDefinition{
		Name:        "refund_order",
		Description: "提交订单退款申请",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"order_id", "confirm", "reason"},
			"properties": map[string]any{
				"order_id":     map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"amount_minor": map[string]any{"type": "integer", "minimum": 0},
				"currency":     map[string]any{"type": "string", "maxLength": 3},
				"confirm":      map[string]any{"type": "boolean"},
				"reason":       map[string]any{"type": "string", "minLength": 1, "maxLength": 500},
			},
		},
		Handler:      refundOrderHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeRoleScoped,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "payment.refund",
	}
}

func refundOrderHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseRefundOrderArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	order, err := mcpRefundOrderLookup(arguments.OrderID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return toolErrorResult(ErrToolOrderNotFound), nil
		}
		if kit.Logger != nil {
			kit.Logger.Error("MCP 查询退款订单失败", zap.String("order_id", arguments.OrderID), zap.Error(err))
		}
		return toolErrorResult(ErrToolRefundOrderUnavailable), nil
	}
	if !mcpRefundOrderOwnsApp(invocation.Principal.UserID, order.AppID) {
		return toolErrorResult(ErrToolAppNotAuthorized), nil
	}

	refund, err := mcpRefundOrderRequest(arguments.OrderID, arguments.Currency, arguments.AmountMinor, arguments.Reason, invocation.Principal.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return toolErrorResult(ErrToolOrderNotFound), nil
		}
		if errors.Is(err, services.ErrRefundNotAllowed) ||
			errors.Is(err, services.ErrRefundNotEligible) ||
			errors.Is(err, services.ErrRefundAmountInvalid) ||
			errors.Is(err, services.ErrShopOrderStateManaged) ||
			errors.Is(err, services.ErrShopRefundCardConsumed) ||
			errors.Is(err, services.ErrShopRefundBusy) ||
			errors.Is(err, services.ErrShopRefundEvidence) ||
			errors.Is(err, services.ErrRefundAlreadyExists) ||
			errors.Is(err, services.ErrOrderStatusChanged) {
			return toolErrorResult(ErrToolRefundOrderConflict), nil
		}
		if kit.Logger != nil {
			kit.Logger.Error("MCP 提交退款申请失败", zap.String("order_id", arguments.OrderID), zap.Error(err))
		}
		return toolErrorResult(ErrToolRefundOrderUnavailable), nil
	}

	payload, err := json.Marshal(mcpRefundOrderResult{
		RefundID:          refund.RefundID,
		OrderID:           refund.OrderID,
		RefundNo:          refund.RefundNo,
		Currency:          refund.Currency,
		RefundAmountMinor: refund.RefundAmountMinor,
		Status:            refund.Status,
		CreatedAt:         refund.CreatedAt,
		NextRetryAt:       refund.NextRetryAt,
	})
	if err != nil {
		return toolErrorResult(ErrToolRefundOrderUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseRefundOrderArguments(request *mcpgo.CallToolRequest) (refundOrderArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return refundOrderArguments{}, ErrToolRefundOrderInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return refundOrderArguments{}, ErrToolRefundOrderInvalidArguments
	}
	for key := range raw {
		switch key {
		case "order_id", "amount_minor", "currency", "confirm", "reason":
		default:
			return refundOrderArguments{}, ErrToolRefundOrderInvalidArguments
		}
	}
	var arguments refundOrderArguments
	if !decodeRequiredMCPString(raw, "order_id", &arguments.OrderID) || !decodeRequiredMCPString(raw, "reason", &arguments.Reason) ||
		!decodeOptionalMCPString(raw, "currency", &arguments.Currency) {
		return refundOrderArguments{}, ErrToolRefundOrderInvalidArguments
	}
	if amountRaw, ok := raw["amount_minor"]; ok && (isJSONNull(amountRaw) || json.Unmarshal(amountRaw, &arguments.AmountMinor) != nil) {
		return refundOrderArguments{}, ErrToolRefundOrderInvalidArguments
	}
	arguments.OrderID = strings.TrimSpace(arguments.OrderID)
	arguments.Currency = strings.ToUpper(strings.TrimSpace(arguments.Currency))
	arguments.Reason = strings.TrimSpace(arguments.Reason)
	if arguments.OrderID == "" || len(arguments.OrderID) > 36 ||
		arguments.AmountMinor < 0 || len(arguments.Currency) > 3 ||
		arguments.Reason == "" || utf8.RuneCountInString(arguments.Reason) > 500 {
		return refundOrderArguments{}, ErrToolRefundOrderInvalidArguments
	}
	return arguments, nil
}
