/******************************************************************************
 *  File: internal/mcp/cancel_order_test.go
 *  Description: Unit tests for cancel_order module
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
)

func mcpAdminOperationsPrincipal(userID string) Principal {
	return Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          userID,
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}
}

func TestCancelOrderHandlerRequiresConfirmationBeforeLookup(t *testing.T) {
	originalLookup := mcpCancelOrderLookup
	mcpCancelOrderLookup = func(context.Context, string) (*models.Order, error) {
		t.Fatal("cancel_order must reject missing confirmation before loading the order")
		return nil, nil
	}
	t.Cleanup(func() { mcpCancelOrderLookup = originalLookup })

	result, err := cancelOrderTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))
}

func TestCancelOrderHandlerVerifiesOwnershipAndReturnsCancelledOrder(t *testing.T) {
	originalLookup := mcpCancelOrderLookup
	originalOwnsApp := mcpCancelOrderOwnsApp
	originalCancel := mcpCancelOrder
	t.Cleanup(func() {
		mcpCancelOrderLookup = originalLookup
		mcpCancelOrderOwnsApp = originalOwnsApp
		mcpCancelOrder = originalCancel
	})

	cancelledAt := time.Date(2026, time.August, 21, 9, 30, 0, 0, time.UTC)
	lookupCalls := 0
	mcpCancelOrderLookup = func(_ context.Context, orderID string) (*models.Order, error) {
		require.Equal(t, "order-1", orderID)
		lookupCalls++
		if lookupCalls == 1 {
			return &models.Order{OrderID: orderID, AppID: "app-owned", Status: models.OrderStatusPending}, nil
		}
		return &models.Order{OrderID: orderID, OrderNo: "ORD-1", AppID: "app-owned", Status: models.OrderStatusCancelled, CancelledAt: &cancelledAt}, nil
	}
	mcpCancelOrderOwnsApp = func(_ context.Context, userID, appID string) (bool, error) {
		require.Equal(t, "owner-a", userID)
		require.Equal(t, "app-owned", appID)
		return true, nil
	}
	var gotOrderID, gotReason string
	mcpCancelOrder = func(_ context.Context, orderID, reason string) error {
		gotOrderID, gotReason = orderID, reason
		return nil
	}

	result, err := cancelOrderTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Equal(t, "order-1", gotOrderID)
	require.Equal(t, "customer request", gotReason)
	require.Equal(t, 2, lookupCalls)
	require.JSONEq(t, `{"cancelled":true,"order_id":"order-1","order_no":"ORD-1","status":"cancelled","cancelled_at":"2026-08-21T09:30:00Z"}`, toolErrorText(t, result))
}

func TestCancelOrderHandlerRejectsUnauthorizedAndStateConflicts(t *testing.T) {
	originalLookup := mcpCancelOrderLookup
	originalOwnsApp := mcpCancelOrderOwnsApp
	originalCancel := mcpCancelOrder
	t.Cleanup(func() {
		mcpCancelOrderLookup = originalLookup
		mcpCancelOrderOwnsApp = originalOwnsApp
		mcpCancelOrder = originalCancel
	})
	mcpCancelOrderLookup = func(context.Context, string) (*models.Order, error) {
		return &models.Order{OrderID: "order-1", AppID: "app-other", Status: models.OrderStatusPending}, nil
	}
	mcpCancelOrderOwnsApp = func(context.Context, string, string) (bool, error) { return false, nil }
	mcpCancelOrder = func(context.Context, string, string) error {
		t.Fatal("cancel_order must not cancel an unauthorized order")
		return nil
	}

	result, err := cancelOrderTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))

	mcpCancelOrderOwnsApp = func(context.Context, string, string) (bool, error) { return true, nil }
	mcpCancelOrderLookup = func(context.Context, string) (*models.Order, error) {
		return &models.Order{OrderID: "order-1", AppID: "app-owned", Status: models.OrderStatusPaid}, nil
	}
	result, err = cancelOrderTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCancelOrderConflict.Error(), toolErrorText(t, result))
}

func TestCancelOrderHandlerMapsManagedShopAndConcurrentStateConflicts(t *testing.T) {
	originalLookup := mcpCancelOrderLookup
	originalOwnsApp := mcpCancelOrderOwnsApp
	originalCancel := mcpCancelOrder
	t.Cleanup(func() {
		mcpCancelOrderLookup = originalLookup
		mcpCancelOrderOwnsApp = originalOwnsApp
		mcpCancelOrder = originalCancel
	})
	mcpCancelOrderOwnsApp = func(context.Context, string, string) (bool, error) { return true, nil }
	mcpCancelOrderLookup = func(context.Context, string) (*models.Order, error) {
		return &models.Order{OrderID: "order-1", AppID: "app-owned", Status: models.OrderStatusPending}, nil
	}
	mcpCancelOrder = func(context.Context, string, string) error { return services.ErrShopOrderStateManaged }

	result, err := cancelOrderTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCancelOrderConflict.Error(), toolErrorText(t, result))

	lookupCalls := 0
	mcpCancelOrderLookup = func(context.Context, string) (*models.Order, error) {
		lookupCalls++
		if lookupCalls == 1 {
			return &models.Order{OrderID: "order-1", AppID: "app-owned", Status: models.OrderStatusPending}, nil
		}
		return &models.Order{OrderID: "order-1", AppID: "app-owned", Status: models.OrderStatusPaid}, nil
	}
	mcpCancelOrder = func(context.Context, string, string) error { return nil }
	result, err = cancelOrderTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCancelOrderConflict.Error(), toolErrorText(t, result))
}

func TestCancelOrderHandlerMapsUnexpectedFailureAndRejectsInvalidArguments(t *testing.T) {
	originalLookup := mcpCancelOrderLookup
	originalOwnsApp := mcpCancelOrderOwnsApp
	originalCancel := mcpCancelOrder
	t.Cleanup(func() {
		mcpCancelOrderLookup = originalLookup
		mcpCancelOrderOwnsApp = originalOwnsApp
		mcpCancelOrder = originalCancel
	})
	mcpCancelOrderLookup = func(context.Context, string) (*models.Order, error) {
		return &models.Order{OrderID: "order-1", AppID: "app-owned", Status: models.OrderStatusPending}, nil
	}
	mcpCancelOrderOwnsApp = func(context.Context, string, string) (bool, error) { return true, nil }
	mcpCancelOrder = func(context.Context, string, string) error { return errors.New("database unavailable") }

	result, err := cancelOrderTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"customer request"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolCancelOrderUnavailable.Error(), toolErrorText(t, result))

	_, err = parseCancelOrderArguments(toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"customer request","unexpected":true}`))
	require.ErrorIs(t, err, ErrToolCancelOrderInvalidArguments)
}
