/******************************************************************************
 *  File: internal/mcp/manual_fulfill_order_test.go
 *  Description: Unit tests for manual_fulfill_order module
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

func manualFulfillAdminPrincipal(userID string) Principal {
	return Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          userID,
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}
}

func TestManualFulfillOrderHandlerRequiresConfirmationBeforeLookup(t *testing.T) {
	originalLookup := mcpManualFulfillOrderLookup
	mcpManualFulfillOrderLookup = func(string) (*models.Order, error) {
		t.Fatal("manual_fulfill_order must reject missing confirmation before loading the order")
		return nil, nil
	}
	t.Cleanup(func() { mcpManualFulfillOrderLookup = originalLookup })

	result, err := manualFulfillOrderTool().call(context.Background(), manualFulfillAdminPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","reason":"operator approved"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))
}

func TestManualFulfillOrderParserValidatesConfirmation(t *testing.T) {
	for _, raw := range []string{
		`{"order_id":"order-1","reason":"manual review"}`,
		`{"order_id":"order-1","confirm":false,"reason":"manual review"}`,
		`{"order_id":"order-1","confirm":"true","reason":"manual review"}`,
	} {
		_, err := parseManualFulfillOrderArguments(toolCallRequest(raw))
		require.ErrorIs(t, err, ErrToolManualFulfillOrderInvalidArguments)
	}
	arguments, err := parseManualFulfillOrderArguments(toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"manual review"}`))
	require.NoError(t, err)
	require.True(t, arguments.Confirm)
}

func TestManualFulfillOrderHandlerUsesLegacyServiceAndReturnsSafeSummary(t *testing.T) {
	originalLookup := mcpManualFulfillOrderLookup
	originalOwnsApp := mcpManualFulfillOrderOwnsApp
	originalFulfill := mcpManualFulfillOrder
	t.Cleanup(func() {
		mcpManualFulfillOrderLookup = originalLookup
		mcpManualFulfillOrderOwnsApp = originalOwnsApp
		mcpManualFulfillOrder = originalFulfill
	})

	deliveredAt := time.Date(2026, time.August, 21, 10, 15, 0, 0, time.UTC)
	lookupCalls := 0
	mcpManualFulfillOrderLookup = func(orderID string) (*models.Order, error) {
		require.Equal(t, "order-1", orderID)
		lookupCalls++
		if lookupCalls == 1 {
			return &models.Order{OrderID: orderID, AppID: "app-owned", Status: models.OrderStatusPaid}, nil
		}
		return &models.Order{OrderID: orderID, OrderNo: "ORD-1", AppID: "app-owned", Status: models.OrderStatusDelivered, DeliveredAt: &deliveredAt}, nil
	}
	mcpManualFulfillOrderOwnsApp = func(userID, appID string) bool {
		require.Equal(t, "owner-a", userID)
		require.Equal(t, "app-owned", appID)
		return true
	}
	var gotOrderID, gotRemark string
	mcpManualFulfillOrder = func(_ context.Context, order *models.Order, adminRemark string) error {
		gotOrderID, gotRemark = order.OrderID, adminRemark
		return nil
	}

	result, err := manualFulfillOrderTool().call(context.Background(), manualFulfillAdminPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"operator approved","admin_remark":"retry delivery"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Equal(t, "order-1", gotOrderID)
	require.Equal(t, "operator approved; retry delivery", gotRemark)
	require.Equal(t, 2, lookupCalls)
	require.JSONEq(t, `{"fulfilled":true,"order_id":"order-1","order_no":"ORD-1","status":"delivered","delivered_at":"2026-08-21T10:15:00Z"}`, toolErrorText(t, result))
	require.NotContains(t, toolErrorText(t, result), "card")
}

func TestManualFulfillOrderHandlerUsesShopWorkflow(t *testing.T) {
	originalLookup := mcpManualFulfillOrderLookup
	originalOwnsApp := mcpManualFulfillOrderOwnsApp
	originalFulfill := mcpManualFulfillOrder
	t.Cleanup(func() {
		mcpManualFulfillOrderLookup = originalLookup
		mcpManualFulfillOrderOwnsApp = originalOwnsApp
		mcpManualFulfillOrder = originalFulfill
	})
	deliveredAt := time.Now().UTC()
	lookupCalls := 0
	mcpManualFulfillOrderLookup = func(string) (*models.Order, error) {
		lookupCalls++
		if lookupCalls == 1 {
			return &models.Order{OrderID: "order-shop", AppID: "app-owned", Source: "shop", Status: models.OrderStatusPaid}, nil
		}
		return &models.Order{OrderID: "order-shop", AppID: "app-owned", Source: "shop", Status: models.OrderStatusDelivered, DeliveredAt: &deliveredAt}, nil
	}
	mcpManualFulfillOrderOwnsApp = func(string, string) bool { return true }
	mcpManualFulfillOrder = func(_ context.Context, order *models.Order, _ string) error {
		require.Equal(t, "shop", order.Source)
		require.Equal(t, 0, order.ShopContractVersion)
		return nil
	}

	result, err := manualFulfillOrderTool().call(context.Background(), manualFulfillAdminPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-shop","confirm":true,"reason":"manual review"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Equal(t, 2, lookupCalls)
}

func TestManualFulfillOrderHandlerRejectsUnauthorizedAndStateConflicts(t *testing.T) {
	originalLookup := mcpManualFulfillOrderLookup
	originalOwnsApp := mcpManualFulfillOrderOwnsApp
	originalFulfill := mcpManualFulfillOrder
	t.Cleanup(func() {
		mcpManualFulfillOrderLookup = originalLookup
		mcpManualFulfillOrderOwnsApp = originalOwnsApp
		mcpManualFulfillOrder = originalFulfill
	})
	mcpManualFulfillOrderLookup = func(string) (*models.Order, error) {
		return &models.Order{OrderID: "order-1", AppID: "app-other", Status: models.OrderStatusPaid}, nil
	}
	mcpManualFulfillOrderOwnsApp = func(string, string) bool { return false }
	mcpManualFulfillOrder = func(context.Context, *models.Order, string) error {
		t.Fatal("manual_fulfill_order must not fulfill an unauthorized order")
		return nil
	}
	result, err := manualFulfillOrderTool().call(context.Background(), manualFulfillAdminPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"manual review"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))

	mcpManualFulfillOrderOwnsApp = func(string, string) bool { return true }
	mcpManualFulfillOrderLookup = func(string) (*models.Order, error) {
		return &models.Order{OrderID: "order-1", AppID: "app-owned", Status: models.OrderStatusPending}, nil
	}
	result, err = manualFulfillOrderTool().call(context.Background(), manualFulfillAdminPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"manual review"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolManualFulfillOrderConflict.Error(), toolErrorText(t, result))
}

func TestManualFulfillOrderHandlerMapsServiceFailuresAndInvalidArguments(t *testing.T) {
	originalLookup := mcpManualFulfillOrderLookup
	originalOwnsApp := mcpManualFulfillOrderOwnsApp
	originalFulfill := mcpManualFulfillOrder
	t.Cleanup(func() {
		mcpManualFulfillOrderLookup = originalLookup
		mcpManualFulfillOrderOwnsApp = originalOwnsApp
		mcpManualFulfillOrder = originalFulfill
	})
	mcpManualFulfillOrderLookup = func(string) (*models.Order, error) {
		return &models.Order{OrderID: "order-1", AppID: "app-owned", Status: models.OrderStatusPaid}, nil
	}
	mcpManualFulfillOrderOwnsApp = func(string, string) bool { return true }
	mcpManualFulfillOrder = func(context.Context, *models.Order, string) error { return services.ErrShopFulfillmentStateInvalid }
	result, err := manualFulfillOrderTool().call(context.Background(), manualFulfillAdminPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"manual review"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolManualFulfillOrderConflict.Error(), toolErrorText(t, result))

	mcpManualFulfillOrder = func(context.Context, *models.Order, string) error { return errors.New("provider unavailable") }
	result, err = manualFulfillOrderTool().call(context.Background(), manualFulfillAdminPrincipal("owner-a"), toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"manual review"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolManualFulfillOrderUnavailable.Error(), toolErrorText(t, result))

	_, err = parseManualFulfillOrderArguments(toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"manual review","unknown":true}`))
	require.ErrorIs(t, err, ErrToolManualFulfillOrderInvalidArguments)
}
