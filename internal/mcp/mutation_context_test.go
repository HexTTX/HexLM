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

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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
		{name: "create card", handler: createCardHandler, request: `{"app_id":"app-1","code":"CARD-1","type":"month"}`},
		{name: "batch create users", handler: batchCreateUsersHandler, request: `{"users":[{"app_id":"app-1","username":"user-1"}]}`},
		{name: "delete user", handler: deleteUserHandler, request: `{"user_id":"user-1","confirm":true,"reason":"cleanup"}`},
		{name: "unbind device", handler: unbindDeviceHandler, request: `{"user_id":"user-1"}`},
		{name: "update user", handler: updateUserHandler, request: `{"user_id":"user-1","email":"user@example.test"}`},
		{name: "create user", handler: createUserHandler, request: `{"app_id":"app-1","username":"user-1"}`},
		{name: "reset password", handler: resetPasswordHandler, request: `{"user_id":"user-1","new_password":"Password1!"}`},
		{name: "suspend user", handler: suspendUserHandler, request: `{"user_id":"user-1","confirm":true,"reason":"abuse"}`},
		{name: "create supply order", handler: createSupplyOrderHandler, request: `{"app_id":"app-1","product_id":"product-1","quantity":1}`},
		{name: "grant trial", handler: grantTrialHandler, request: `{"user_id":"user-1","time_value":1}`},
		{name: "reconcile payment", handler: reconcilePaymentHandler, request: `{"order_no":"ORDER-1","confirm":true,"reason":"check"}`},
		{name: "cancel order", handler: cancelOrderHandler, request: `{"order_id":"order-1","confirm":true,"reason":"cancel"}`},
		{name: "reset secret", handler: resetSecretHandler, request: `{"app_id":"app-1","type":"lightweight","confirm":true,"reason":"rotate"}`},
		{name: "rotate app keys", handler: rotateAppKeysHandler, request: `{"confirm":true,"reason":"rotate"}`},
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

	t.Run("reset secret", func(t *testing.T) {
		original := mcpResetAppSecret
		mcpResetAppSecret = func(got context.Context, request services.ResetAppSecretRequest) (*services.ResetAppSecretResult, error) {
			require.Same(t, ctx, got)
			return &services.ResetAppSecretResult{AppID: request.AppID, Type: request.Type}, nil
		}
		t.Cleanup(func() { mcpResetAppSecret = original })

		result, err := resetSecretHandler(ctx, ToolInvocation{Principal: mcpAdminOperationsPrincipal("owner-a")}, toolCallRequest(`{"app_id":"app-1","type":"lightweight","confirm":true,"reason":"rotate"}`))
		require.NoError(t, err)
		require.False(t, result.IsError)
	})

	t.Run("rotate app keys", func(t *testing.T) {
		original := mcpRotateAppKeys
		mcpRotateAppKeys = func(got context.Context, input services.AppKeyReencryptionRequest) (*services.AppKeyReencryptionResult, error) {
			require.Same(t, ctx, got)
			return &services.AppKeyReencryptionResult{DryRun: input.DryRun}, nil
		}
		t.Cleanup(func() { mcpRotateAppKeys = original })

		result, err := rotateAppKeysHandler(ctx, ToolInvocation{Principal: mcpAdminOperationsPrincipal("owner-a")}, toolCallRequest(`{"dry_run":true,"confirm":true,"reason":"rotate"}`))
		require.NoError(t, err)
		require.False(t, result.IsError)
	})

	t.Run("suspend user", func(t *testing.T) {
		originalLookup := mcpSuspendUserLookup
		originalSuspend := mcpSuspendUser
		originalAudit := mcpSuspendUserAudit
		mcpSuspendUserLookup = func(got context.Context, userID string) (*models.LicenseUser, error) {
			require.Same(t, ctx, got)
			return &models.LicenseUser{UserID: userID, AppID: "app-1", Status: models.UserStatusActive}, nil
		}
		mcpSuspendUser = func(got context.Context, user *models.LicenseUser) error {
			require.Same(t, ctx, got)
			require.Equal(t, "user-1", user.UserID)
			return nil
		}
		mcpSuspendUserAudit = func(got context.Context, _ *models.OperationLog) error {
			require.Same(t, ctx, got)
			return nil
		}
		t.Cleanup(func() {
			mcpSuspendUserLookup = originalLookup
			mcpSuspendUser = originalSuspend
			mcpSuspendUserAudit = originalAudit
		})

		result, err := suspendUserHandler(ctx, ToolInvocation{Principal: mcpAdminOperationsPrincipal("owner-a")}, toolCallRequest(`{"user_id":"user-1","confirm":true,"reason":"abuse"}`))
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

func TestCreateCardHandlerCancelsBeforePersisting(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}))
	require.NoError(t, db.Create(&models.App{AppID: "app-1", UserID: "owner-a", Name: "App"}).Error)
	useMCPCardTestService(t, db)
	useMCPQueryContextTestLogger(t)

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("mcp-mutation-context", func(*gorm.DB) {
		entered <- struct{}{}
		<-release
	}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type handlerResult struct {
		result *mcpgo.CallToolResult
		err    error
	}
	completed := make(chan handlerResult, 1)
	go func() {
		result, err := createCardHandler(ctx, ToolInvocation{Principal: mcpAdminOperationsPrincipal("owner-a")}, toolCallRequest(`{"app_id":"app-1","code":"CARD-1","type":"month"}`))
		completed <- handlerResult{result: result, err: err}
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("handler did not reach the ownership query")
	}
	cancel()
	close(release)

	select {
	case outcome := <-completed:
		require.NoError(t, outcome.err)
		require.True(t, outcome.result.IsError)
	case <-time.After(time.Second):
		t.Fatal("handler did not return after context cancellation")
	}

	var count int64
	require.NoError(t, db.Model(&models.Card{}).Count(&count).Error)
	require.Zero(t, count)
}
