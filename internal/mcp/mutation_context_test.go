/******************************************************************************
 *  File: internal/mcp/mutation_context_test.go
 *  Description: Unit tests for mutation_context module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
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
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

type mutationContextKey struct{}

func TestMCPMutationHandlersRejectCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name    string
		handler ToolHandler
		request string
	}{
		{name: "create user", handler: createUserHandler, request: `{"app_id":"app-1","user_name":"user-1"}`},
		{name: "reset password", handler: resetPasswordHandler, request: `{"user_id":"user-1"}`},
		{name: "issue trial cards", handler: issueTrialCardsHandler, request: `{"app_id":"app-1","item_code":"Days","count":1,"remark":"trial"}`},
		{name: "hold user", handler: holdUserHandler, request: `{"user_id":"user-1","confirm":true,"reason":"abuse"}`},
		{name: "release user", handler: releaseUserHandler, request: `{"user_id":"user-1"}`},
		{name: "create supply order", handler: createSupplyOrderHandler, request: `{"app_id":"app-1","product_id":"product-1","quantity":1}`},
		{name: "reconcile payment", handler: reconcilePaymentHandler, request: `{"order_no":"ORDER-1","confirm":true,"reason":"check"}`},
		{name: "cancel order", handler: cancelOrderHandler, request: `{"order_id":"order-1","confirm":true,"reason":"cancel"}`},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := testCase.handler(ctx, ToolInvocation{}, toolCallRequest(testCase.request))
			require.NoError(t, err)
			require.NotNil(t, result)
			require.True(t, result.IsError)
		})
	}
}

func TestMCPMutationSeamsReceiveInvocationContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), mutationContextKey{}, "request")

	t.Run("reconcile payment", func(t *testing.T) {
		original := mcpReconcilePayment
		mcpReconcilePayment = func(got context.Context, userID, orderNo string) (*services.ReconciliationResult, error) {
			require.Same(t, ctx, got)
			require.Equal(t, "owner-a", userID)
			require.Equal(t, "ORD-1", orderNo)
			return &services.ReconciliationResult{OrderNo: orderNo}, nil
		}
		t.Cleanup(func() { mcpReconcilePayment = original })

		result, err := reconcilePaymentHandler(ctx, ToolInvocation{Principal: mcpAdminOperationsPrincipal("owner-a")}, toolCallRequest(`{"order_no":"ORD-1","confirm":true,"reason":"check"}`))
		require.NoError(t, err)
		require.False(t, result.IsError)
	})

	t.Run("cancel order", func(t *testing.T) {
		originalLookup := mcpCancelOrderLookup
		originalOwnsApp := mcpCancelOrderOwnsApp
		originalCancel := mcpCancelOrder
		calls := 0
		mcpCancelOrderLookup = func(got context.Context, orderID string) (*models.Order, error) {
			require.Same(t, ctx, got)
			calls++
			if calls == 1 {
				return &models.Order{OrderID: orderID, AppID: "app-1", Status: models.OrderStatusPending}, nil
			}
			cancelledAt := time.Now().UTC()
			return &models.Order{OrderID: orderID, AppID: "app-1", Status: models.OrderStatusCancelled, CancelledAt: &cancelledAt}, nil
		}
		mcpCancelOrderOwnsApp = func(got context.Context, _, _ string) (bool, error) {
			require.Same(t, ctx, got)
			return true, nil
		}
		mcpCancelOrder = func(got context.Context, _, _ string) error {
			require.Same(t, ctx, got)
			return nil
		}
		t.Cleanup(func() {
			mcpCancelOrderLookup = originalLookup
			mcpCancelOrderOwnsApp = originalOwnsApp
			mcpCancelOrder = originalCancel
		})

		result, err := cancelOrderHandler(ctx, ToolInvocation{Principal: mcpAdminOperationsPrincipal("owner-a")}, toolCallRequest(`{"order_id":"order-1","confirm":true,"reason":"cancel"}`))
		require.NoError(t, err)
		require.False(t, result.IsError)
	})
}
