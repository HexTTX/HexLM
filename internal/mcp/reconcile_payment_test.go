/******************************************************************************
 *  File: internal/mcp/reconcile_payment_test.go
 *  Description: Unit tests for reconcile_payment module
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
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func TestReconcilePaymentHandlerUsesAuthenticatedOwnerAndReturnsResult(t *testing.T) {
	original := mcpReconcilePayment
	t.Cleanup(func() { mcpReconcilePayment = original })
	var gotUserID, gotOrderNo string
	mcpReconcilePayment = func(_ context.Context, userID, orderNo string) (*services.ReconciliationResult, error) {
		gotUserID = userID
		gotOrderNo = orderNo
		return &services.ReconciliationResult{OrderNo: orderNo, LocalStatus: models.OrderStatusPending, Action: "synced", Message: "已完成对账"}, nil
	}
	discardMCPToolCallAudit(t)

	result, err := reconcilePaymentTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_no":"ORD-100","confirm":true,"reason":"manual check"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Equal(t, "owner-a", gotUserID)
	require.Equal(t, "ORD-100", gotOrderNo)

	var response services.ReconciliationResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &response))
	require.Equal(t, "ORD-100", response.OrderNo)
	require.Equal(t, "synced", response.Action)
}

func TestReconcilePaymentHandlerHidesOrdersOutsideOwnerScope(t *testing.T) {
	original := mcpReconcilePayment
	t.Cleanup(func() { mcpReconcilePayment = original })
	mcpReconcilePayment = func(context.Context, string, string) (*services.ReconciliationResult, error) {
		return nil, errors.Join(services.ErrReconciliationOrderNotFound, errors.New("ORD-OUTSIDE"))
	}
	discardMCPToolCallAudit(t)

	result, err := reconcilePaymentTool().call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_no":"ORD-OUTSIDE","confirm":true,"reason":"manual check"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolOrderNotFound.Error(), toolErrorText(t, result))
}

func TestReconcilePaymentHandlerRejectsMissingConfirmationAndInvalidArguments(t *testing.T) {
	definition := reconcilePaymentTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])

	result, err := definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_no":"ORD-100"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))

	result, err = definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "owner-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}, toolCallRequest(`{"order_no":"","confirm":true,"reason":"manual check"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolReconcilePaymentInvalidArguments.Error(), toolErrorText(t, result))
}
