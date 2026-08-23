/******************************************************************************
 *  File: internal/mcp/reconcile_payment.go
 *  Description: MCP tools for payment, providing reconcilePaymentArguments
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

	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolReconcilePaymentInvalidArguments = errors.New("MCP reconcile_payment requires a valid order_no")
	ErrToolReconcilePaymentUnavailable      = errors.New("MCP reconcile_payment is temporarily unavailable")
)

type reconcilePaymentArguments struct {
	OrderNo string
}

var mcpReconcilePayment = func(ctx context.Context, userID, orderNo string) (*services.ReconciliationResult, error) {
	return services.DefaultProvider().Reconciliation().WithContext(ctx).ReconcileSingleOrderForOwner(userID, orderNo)
}

func reconcilePaymentTool() ToolDefinition {
	return ToolDefinition{
		Name:        "reconcile_payment",
		Description: "执行支付订单对账",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"order_no", "confirm", "reason"},
			"properties": map[string]any{
				"order_no": map[string]any{"type": "string", "minLength": 1, "maxLength": 64},
				"confirm":  map[string]any{"type": "boolean"},
				"reason":   map[string]any{"type": "string", "minLength": 1, "maxLength": 500},
			},
		},
		Handler:      reconcilePaymentHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeGlobal,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "payment.reconcile",
	}
}

func reconcilePaymentHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseReconcilePaymentArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolReconcilePaymentUnavailable), nil
	}

	result, err := mcpReconcilePayment(ctx, invocation.Principal.UserID, arguments.OrderNo)
	if err != nil {
		if errors.Is(err, services.ErrReconciliationOrderNotFound) {
			return toolErrorResult(ErrToolOrderNotFound), nil
		}
		kit.Logger.Error("MCP 执行支付订单对账失败", zap.String("order_no", arguments.OrderNo), zap.Error(err))
		return toolErrorResult(ErrToolReconcilePaymentUnavailable), nil
	}

	payload, err := json.Marshal(result)
	if err != nil {
		kit.Logger.Error("MCP 序列化支付对账结果失败", zap.String("order_no", arguments.OrderNo), zap.Error(err))
		return toolErrorResult(ErrToolReconcilePaymentUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

var ErrToolOrderNotFound = errors.New("MCP order was not found in the authorized scope")

func parseReconcilePaymentArguments(request *mcpgo.CallToolRequest) (reconcilePaymentArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return reconcilePaymentArguments{}, ErrToolReconcilePaymentInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return reconcilePaymentArguments{}, ErrToolReconcilePaymentInvalidArguments
	}
	for key := range raw {
		switch key {
		case "order_no", "confirm", "reason":
		default:
			return reconcilePaymentArguments{}, ErrToolReconcilePaymentInvalidArguments
		}
	}
	var arguments reconcilePaymentArguments
	if !decodeRequiredMCPString(raw, "order_no", &arguments.OrderNo) {
		return reconcilePaymentArguments{}, ErrToolReconcilePaymentInvalidArguments
	}
	arguments.OrderNo = strings.TrimSpace(arguments.OrderNo)
	if arguments.OrderNo == "" || utf8.RuneCountInString(arguments.OrderNo) > 64 {
		return reconcilePaymentArguments{}, ErrToolReconcilePaymentInvalidArguments
	}
	return arguments, nil
}
