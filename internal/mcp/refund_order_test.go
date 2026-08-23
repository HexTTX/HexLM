/******************************************************************************
 *  File: internal/mcp/refund_order_test.go
 *  Description: Unit tests for refund_order module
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
	"errors"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRefundOrderHandlerRequiresConfirmationBeforeLookup(t *testing.T) {
	originalLookup := mcpRefundOrderLookup
	mcpRefundOrderLookup = func(string) (*models.Order, error) {
		t.Fatal("refund_order must reject missing confirmation before loading the order")
		return nil, nil
	}
	t.Cleanup(func() { mcpRefundOrderLookup = originalLookup })

	result, err := refundOrderTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_id":"order-1","reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))
}

func TestRefundOrderHandlerVerifiesOwnershipAndDelegatesCanonicalAmount(t *testing.T) {
	originalLookup := mcpRefundOrderLookup
	originalOwnsApp := mcpRefundOrderOwnsApp
	originalRequest := mcpRefundOrderRequest
	t.Cleanup(func() {
		mcpRefundOrderLookup = originalLookup
		mcpRefundOrderOwnsApp = originalOwnsApp
		mcpRefundOrderRequest = originalRequest
	})

	mcpRefundOrderLookup = func(orderID string) (*models.Order, error) {
		require.Equal(t, "order-1", orderID)
		return &models.Order{OrderID: orderID, AppID: "app-owned"}, nil
	}
	mcpRefundOrderOwnsApp = func(userID, appID string) bool {
		require.Equal(t, "owner-a", userID)
		require.Equal(t, "app-owned", appID)
		return true
	}
	var gotOrderID, gotCurrency, gotReason, gotApplicant string
	var gotAmount int64
	mcpRefundOrderRequest = func(orderID, currency string, amountMinor int64, reason, applicantID string) (*models.Refund, error) {
		gotOrderID, gotCurrency, gotAmount, gotReason, gotApplicant = orderID, currency, amountMinor, reason, applicantID
		nextRetry := time.Now().UTC().Add(time.Minute)
		return &models.Refund{
			RefundID: "refund-1", OrderID: orderID, RefundNo: "REF-1", Currency: currency,
			RefundAmountMinor: amountMinor, Status: models.RefundStatusPending, CreatedAt: time.Now().UTC(), NextRetryAt: &nextRetry,
		}, nil
	}

	result, err := refundOrderTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_id":"order-1","amount_minor":1250,"currency":"cny","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Equal(t, "order-1", gotOrderID)
	require.Equal(t, "CNY", gotCurrency)
	require.Equal(t, int64(1250), gotAmount)
	require.Equal(t, "customer request", gotReason)
	require.Equal(t, "owner-a", gotApplicant)
	require.Contains(t, toolErrorText(t, result), `"refund_amount_minor":1250`)
}

func TestRefundOrderHandlerRejectsUnauthorizedAndMapsStateConflicts(t *testing.T) {
	originalLookup := mcpRefundOrderLookup
	originalOwnsApp := mcpRefundOrderOwnsApp
	originalRequest := mcpRefundOrderRequest
	t.Cleanup(func() {
		mcpRefundOrderLookup = originalLookup
		mcpRefundOrderOwnsApp = originalOwnsApp
		mcpRefundOrderRequest = originalRequest
	})
	mcpRefundOrderLookup = func(string) (*models.Order, error) {
		return &models.Order{OrderID: "order-1", AppID: "app-other"}, nil
	}
	mcpRefundOrderOwnsApp = func(string, string) bool { return false }
	mcpRefundOrderRequest = func(string, string, int64, string, string) (*models.Refund, error) {
		t.Fatal("refund_order must not call the refund service for an unauthorized app")
		return nil, nil
	}

	result, err := refundOrderTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_id":"order-1","amount_minor":100,"currency":"CNY","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))

	mcpRefundOrderLookup = func(string) (*models.Order, error) { return nil, gorm.ErrRecordNotFound }
	result, err = refundOrderTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_id":"missing-order","amount_minor":100,"currency":"CNY","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))

	mcpRefundOrderLookup = func(string) (*models.Order, error) { return &models.Order{OrderID: "order-1", AppID: "app-owned"}, nil }
	mcpRefundOrderOwnsApp = func(string, string) bool { return true }
	mcpRefundOrderRequest = func(string, string, int64, string, string) (*models.Refund, error) {
		return nil, services.ErrRefundAlreadyExists
	}
	result, err = refundOrderTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_id":"order-1","amount_minor":100,"currency":"CNY","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolRefundOrderConflict.Error(), toolErrorText(t, result))
}

func TestRefundOrderHandlerMapsUnexpectedServiceFailure(t *testing.T) {
	originalLookup := mcpRefundOrderLookup
	originalOwnsApp := mcpRefundOrderOwnsApp
	originalRequest := mcpRefundOrderRequest
	t.Cleanup(func() {
		mcpRefundOrderLookup = originalLookup
		mcpRefundOrderOwnsApp = originalOwnsApp
		mcpRefundOrderRequest = originalRequest
	})
	mcpRefundOrderLookup = func(string) (*models.Order, error) { return &models.Order{AppID: "app-owned"}, nil }
	mcpRefundOrderOwnsApp = func(string, string) bool { return true }
	mcpRefundOrderRequest = func(string, string, int64, string, string) (*models.Refund, error) {
		return nil, errors.New("provider unavailable")
	}

	result, err := refundOrderTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_id":"order-1","amount_minor":100,"currency":"CNY","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolRefundOrderUnavailable.Error(), toolErrorText(t, result))
}

func TestRefundOrderHandlerRejectsNilRefundResult(t *testing.T) {
	originalLookup := mcpRefundOrderLookup
	originalOwnsApp := mcpRefundOrderOwnsApp
	originalRequest := mcpRefundOrderRequest
	t.Cleanup(func() {
		mcpRefundOrderLookup = originalLookup
		mcpRefundOrderOwnsApp = originalOwnsApp
		mcpRefundOrderRequest = originalRequest
	})

	mcpRefundOrderLookup = func(string) (*models.Order, error) { return &models.Order{AppID: "app-owned"}, nil }
	mcpRefundOrderOwnsApp = func(string, string) bool { return true }
	mcpRefundOrderRequest = func(string, string, int64, string, string) (*models.Refund, error) {
		return nil, nil
	}

	result, err := refundOrderTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_id":"order-1","amount_minor":100,"currency":"CNY","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolRefundOrderUnavailable.Error(), toolErrorText(t, result))
}

func TestParseRefundOrderArgumentsRejectsFractionalMinorUnits(t *testing.T) {
	_, err := parseRefundOrderArguments(toolCallRequest(`{"order_id":"order-1","amount_minor":12.5,"reason":"customer request"}`))
	require.ErrorIs(t, err, ErrToolRefundOrderInvalidArguments)
}

func TestParseRefundOrderArgumentsRequiresCanonicalRefundFields(t *testing.T) {
	_, err := parseRefundOrderArguments(toolCallRequest(`{"order_id":"order-1","reason":"customer request"}`))
	require.ErrorIs(t, err, ErrToolRefundOrderInvalidArguments)

	arguments, err := parseRefundOrderArguments(toolCallRequest(`{"order_id":"order-1","amount_minor":0,"currency":"cny","reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, arguments.AmountMinorSet)
	require.True(t, arguments.CurrencySet)
}
