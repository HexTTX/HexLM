/******************************************************************************
 *  File: api/shop_order_operations_test.go
 *  Description: Unit tests for shop_order_operations module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-14
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"net/http"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestReconcileShopOrderReceiptRejectsNonShopOrderAndInvalidReceipts(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.AutoMigrate(&models.ShopPaymentReceipt{}))
	require.NoError(t, db.Create(&models.Order{
		OrderID: "operations-reconcile-non-shop", OrderNo: "ORD-OPERATIONS-NON-SHOP", AppID: "shop-limit-app",
		Source: "market", ShopContractVersion: 1, Status: models.OrderStatusPaid,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "operations-reconcile-missing", OrderNo: "ORD-OPERATIONS-MISSING", AppID: "shop-limit-app",
		Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPaid,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "operations-reconcile-verified", OrderNo: "ORD-OPERATIONS-VERIFIED", AppID: "shop-limit-app",
		Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPaid,
	}).Error)
	require.NoError(t, db.Create(&models.ShopPaymentReceipt{
		ReceiptID: "operations-verified-receipt", OrderID: "operations-reconcile-verified", AppID: "shop-limit-app",
		Status: models.ShopPaymentReceiptStatusVerified,
	}).Error)
	withOrderAndUser := func(orderID string) func(*gin.Context, *http.Request) {
		return func(c *gin.Context, _ *http.Request) {
			c.Params = gin.Params{{Key: "id", Value: orderID}}
			c.Set("user_id", "admin-shop-limit")
		}
	}
	nonShop := invokeJSONHandler(t, ReconcileShopOrderReceipt, http.MethodPost, "/api/admin/shop/orders/operations-reconcile-non-shop/reconcile", map[string]any{}, withOrderAndUser("operations-reconcile-non-shop"))
	require.Equal(t, http.StatusConflict, nonShop.Code)
	require.Equal(t, "仅商城订单支持此操作", decodeJSONBody(t, nonShop)["error"])

	missing := invokeJSONHandler(t, ReconcileShopOrderReceipt, http.MethodPost, "/api/admin/shop/orders/operations-reconcile-missing/reconcile", map[string]any{}, withOrderAndUser("operations-reconcile-missing"))
	require.Equal(t, http.StatusConflict, missing.Code)
	require.Equal(t, "该订单没有待核对的付款收据", decodeJSONBody(t, missing)["error"])
	verified := invokeJSONHandler(t, ReconcileShopOrderReceipt, http.MethodPost, "/api/admin/shop/orders/operations-reconcile-verified/reconcile", map[string]any{}, withOrderAndUser("operations-reconcile-verified"))
	require.Equal(t, http.StatusConflict, verified.Code)
	require.Equal(t, "当前付款收据无需人工核对", decodeJSONBody(t, verified)["error"])
}

func TestResendShopOrderNotificationRejectsForbiddenOrInvalidState(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.AutoMigrate(&models.ShopNotificationDelivery{}, &models.ShopNotificationDeliverySequence{}))
	order := &models.Order{
		OrderID: "operations-resend-order", OrderNo: "ORD-OPERATIONS-RESEND", AppID: "shop-limit-app",
		Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPaid,
	}
	require.NoError(t, db.Create(order).Error)
	setup := func(c *gin.Context, _ *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: order.OrderID}}
		c.Set("user_id", "admin-shop-limit")
	}
	forbidden := invokeJSONHandler(t, ResendShopOrderNotification, http.MethodPost, "/api/admin/shop/orders/operations-resend-order/notifications", map[string]any{"event_type": services.ShopRecoveryNotificationEvent}, setup)
	require.Equal(t, http.StatusBadRequest, forbidden.Code)
	require.Equal(t, "该通知类型不允许重发", decodeJSONBody(t, forbidden)["error"])

	invalidState := invokeJSONHandler(t, ResendShopOrderNotification, http.MethodPost, "/api/admin/shop/orders/operations-resend-order/notifications", map[string]any{"event_type": services.ShopDeliveryNotificationEvent}, setup)
	require.Equal(t, http.StatusConflict, invalidState.Code)
	require.Equal(t, "当前订单状态不允许重发此通知", decodeJSONBody(t, invalidState)["error"])
}

func TestShopOrderOperationsEnforceOrderOwnershipAndShopSource(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "operations-shop-order", OrderNo: "ORD-OPERATIONS-SHOP", AppID: "shop-limit-app",
		Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPaid,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "operations-market-order", OrderNo: "ORD-OPERATIONS-MARKET", AppID: "shop-limit-app",
		Source: "market", Status: models.OrderStatusPaid,
	}).Error)

	withOrderAndUser := func(orderID, userID string) func(*gin.Context, *http.Request) {
		return func(c *gin.Context, _ *http.Request) {
			c.Params = gin.Params{{Key: "id", Value: orderID}}
			c.Set("user_id", userID)
		}
	}
	missing := invokeJSONHandler(t, ResendShopOrderNotification, http.MethodPost, "/api/admin/shop/orders/missing", map[string]any{}, withOrderAndUser("missing", "admin-shop-limit"))
	require.Equal(t, http.StatusNotFound, missing.Code)
	require.Equal(t, "订单不存在", decodeJSONBody(t, missing)["error"])

	forbidden := invokeJSONHandler(t, ResendShopOrderNotification, http.MethodPost, "/api/admin/shop/orders/operations-shop-order", map[string]any{}, withOrderAndUser("operations-shop-order", "different-user"))
	require.Equal(t, http.StatusForbidden, forbidden.Code)
	require.Equal(t, "无权操作此订单", decodeJSONBody(t, forbidden)["error"])

	nonShop := invokeJSONHandler(t, ResendShopOrderNotification, http.MethodPost, "/api/admin/shop/orders/operations-market-order", map[string]any{}, withOrderAndUser("operations-market-order", "admin-shop-limit"))
	require.Equal(t, http.StatusConflict, nonShop.Code)
	require.Equal(t, "仅商城订单支持此操作", decodeJSONBody(t, nonShop)["error"])

	malformed := invokeJSONHandler(t, ResendShopOrderNotification, http.MethodPost, "/api/admin/shop/orders/operations-shop-order", nil, withOrderAndUser("operations-shop-order", "admin-shop-limit"))
	require.Equal(t, http.StatusBadRequest, malformed.Code)
	require.Equal(t, "请选择需要重发的通知类型", decodeJSONBody(t, malformed)["error"])
}
