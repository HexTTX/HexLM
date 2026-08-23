/******************************************************************************
 *  File: api/order_refund_test.go
 *  Description: Unit tests for order_refund module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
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
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupReviewFUL021APITestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldCache := core.Cache
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.Order{},
		&models.Refund{},
		&models.RefundReconciliationCase{},
		&models.OrderAuditLog{},
		&models.OperationLog{},
	))
	core.DB = db
	core.Cache = nil
	t.Cleanup(func() {
		core.DB = oldDB
		core.Cache = oldCache
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestReviewFUL021StatusEndpointRequiresRefundSettlement(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "owner-ful021"
	const appID = "app-ful021"
	const orderID = "order-ful021"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             appID,
		UserID:            ownerID,
		Name:              "FUL-021 refund app",
		MarketAllowRefund: false,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     orderID,
		OrderNo:     "ORD-FUL021",
		AppID:       appID,
		PaymentNo:   "TRADE-FUL021",
		TotalAmount: 20,
		Status:      models.OrderStatusPaid,
	}).Error)

	for _, target := range []string{models.OrderStatusRefunding, models.OrderStatusRefunded, models.OrderStatusRefundFailed} {
		response := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/"+orderID+"/status", map[string]any{
			"status": target,
		}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
		require.Equal(t, http.StatusConflict, response.Code, target)
	}

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusPaid, storedOrder.Status)
	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", orderID).Count(&refundCount).Error)
	require.Zero(t, refundCount)
	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", orderID).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestReviewFUL021RefundHandlersUseControlledWorkflow(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "owner-ful021-handler"
	const appID = "app-ful021-handler"
	const orderID = "order-ful021-handler"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             appID,
		UserID:            ownerID,
		Name:              "FUL-021 handler app",
		MarketAllowRefund: true,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     orderID,
		OrderNo:     "ORD-FUL021-HANDLER",
		AppID:       appID,
		TotalAmount: 20,
		Status:      models.OrderStatusPaid,
	}).Error)

	response := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"amount": 10,
		"reason": "customer request",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, response.Code)
	var refund models.Refund
	require.NoError(t, db.Where("order_id = ?", orderID).First(&refund).Error)
	require.Equal(t, models.RefundStatusPending, refund.Status)

	require.NoError(t, db.Create(&models.RefundReconciliationCase{
		CaseID:         "case-ful021-handler",
		OrderID:        orderID,
		OrderNo:        "ORD-FUL021-HANDLER",
		AppID:          appID,
		OriginalStatus: models.OrderStatusRefunding,
		Reason:         "historical state",
	}).Error)
	response = invokeJSONHandler(t, ReconcileOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund/reconcile", map[string]any{
		"refund_id":          refund.RefundID,
		"external_reference": "bank-ref-ful021",
		"reason":             "bank settlement confirmed",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, response.Code)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", orderID).Error)
	require.Equal(t, models.OrderStatusRefunded, storedOrder.Status)
}

func TestRequestOrderRefundRejectsManagedShopOrderWithoutMutation(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "owner-managed-refund-request"
	const appID = "app-managed-refund-request"
	const orderID = "order-managed-refund-request"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             appID,
		UserID:            ownerID,
		Name:              "Managed shop refund request",
		MarketAllowRefund: true,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:             orderID,
		OrderNo:             "ORD-MANAGED-REFUND-REQUEST",
		AppID:               appID,
		Source:              "shop",
		ShopContractVersion: 1,
		TotalAmount:         20,
		Status:              models.OrderStatusPaid,
	}).Error)

	response := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"amount": 20,
		"reason": "must wait for card revocation",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusConflict, response.Code)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusPaid, storedOrder.Status)
	require.Nil(t, storedOrder.RefundedAt)
	var refundCount, auditCount, operationCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", orderID).Count(&refundCount).Error)
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", orderID).Count(&auditCount).Error)
	require.NoError(t, db.Model(&models.OperationLog{}).Count(&operationCount).Error)
	require.Zero(t, refundCount)
	require.Zero(t, auditCount)
	require.Zero(t, operationCount)
}

func TestRequestOrderRefundRejectsMissingMinorForPartialShopAmount(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "owner-refund-presence"
	const appID = "app-refund-presence"
	const orderID = "order-refund-presence"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Refund amount presence", MarketAllowRefund: true,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID, OrderNo: "ORD-REFUND-PRESENCE", AppID: appID, Source: "shop",
		ShopContractVersion: 1, Currency: "CNY", TotalAmount: 20, TotalAmountMinor: 2000,
		Status: models.OrderStatusDelivered,
	}).Error)

	response := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"amount": 10, "currency": "CNY", "reason": "partial request",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusBadRequest, response.Code)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", orderID).Count(&refundCount).Error)
	require.Zero(t, refundCount)
}

func TestRequestOrderRefundRejectsExplicitZeroMinorForShopOrder(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "owner-refund-zero-minor"
	const appID = "app-refund-zero-minor"
	const orderID = "order-refund-zero-minor"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Refund explicit zero", MarketAllowRefund: true,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID, OrderNo: "ORD-REFUND-ZERO-MINOR", AppID: appID, Source: "shop",
		ShopContractVersion: 1, Currency: "CNY", TotalAmount: 20, TotalAmountMinor: 2000,
		Status: models.OrderStatusDelivered,
	}).Error)

	response := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"amount_minor": 0, "currency": "CNY", "reason": "invalid zero amount",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusBadRequest, response.Code)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", orderID).Count(&refundCount).Error)
	require.Zero(t, refundCount)
}

func TestReconcileOrderRefundRejectsManagedShopOrderWithoutMutation(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "owner-managed-refund-reconcile"
	const appID = "app-managed-refund-reconcile"
	const orderID = "order-managed-refund-reconcile"
	const refundID = "refund-managed-refund-reconcile"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  appID,
		UserID: ownerID,
		Name:   "Managed shop refund reconciliation",
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:             orderID,
		OrderNo:             "ORD-MANAGED-REFUND-RECONCILE",
		AppID:               appID,
		Source:              "shop",
		ShopContractVersion: 1,
		TotalAmount:         20,
		Status:              models.OrderStatusRefunding,
	}).Error)
	nextRetryAt := time.Now().Add(time.Hour).UTC().Truncate(time.Millisecond)
	require.NoError(t, db.Create(&models.Refund{
		RefundID:     refundID,
		RefundNo:     "REF-MANAGED-REFUND-RECONCILE",
		OrderID:      orderID,
		OrderNo:      "ORD-MANAGED-REFUND-RECONCILE",
		AppID:        appID,
		RefundAmount: 20,
		RefundReason: "original reason",
		Status:       models.RefundStatusPending,
		NextRetryAt:  &nextRetryAt,
		LastError:    "original error",
	}).Error)

	response := invokeJSONHandler(t, ReconcileOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund/reconcile", map[string]any{
		"refund_id":          refundID,
		"external_reference": "external-ref-must-not-persist",
		"reason":             "must wait for card revocation",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusConflict, response.Code)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusRefunding, storedOrder.Status)
	require.Nil(t, storedOrder.RefundedAt)
	var storedRefund models.Refund
	require.NoError(t, db.Where("refund_id = ?", refundID).First(&storedRefund).Error)
	require.Equal(t, models.RefundStatusPending, storedRefund.Status)
	require.Equal(t, "original reason", storedRefund.RefundReason)
	require.Equal(t, "original error", storedRefund.LastError)
	require.Zero(t, storedRefund.RetryCount)
	require.Empty(t, storedRefund.ThirdPartyNo)
	require.Empty(t, storedRefund.ApproverID)
	require.Nil(t, storedRefund.ApprovedAt)
	require.Nil(t, storedRefund.CompletedAt)
	require.NotNil(t, storedRefund.RefundOrderKey)
	require.Equal(t, orderID, *storedRefund.RefundOrderKey)
	require.NotNil(t, storedRefund.NextRetryAt)
	require.WithinDuration(t, nextRetryAt, *storedRefund.NextRetryAt, time.Millisecond)
	var auditCount, operationCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", orderID).Count(&auditCount).Error)
	require.NoError(t, db.Model(&models.OperationLog{}).Count(&operationCount).Error)
	require.Zero(t, auditCount)
	require.Zero(t, operationCount)
}
