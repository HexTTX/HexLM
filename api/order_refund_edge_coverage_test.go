/******************************************************************************
 *  File: api/order_refund_edge_coverage_test.go
 *  Description: Supplementary coverage tests for order_refund_edge
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRequestOrderRefundRejectsMissingForeignAndMalformedRequests(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "order-refund-edge-owner"
	const appID = "order-refund-edge-app"
	const orderID = "order-refund-edge-order"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Order refund edge app", MarketAllowRefund: true,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID, OrderNo: "ORD-REFUND-EDGE", AppID: appID,
		TotalAmount: 20, Status: models.OrderStatusPaid,
	}).Error)

	missing := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/missing/refund", map[string]any{
		"reason": "missing order",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: "missing"}))
	require.Equal(t, http.StatusNotFound, missing.Code)
	require.Contains(t, missing.Body.String(), "订单不存在")

	foreign := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"reason": "foreign order",
	}, withAPI006User("different-owner", gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusForbidden, foreign.Code)
	require.Contains(t, foreign.Body.String(), "无权操作此订单")

	malformed := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"reason": 123,
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusBadRequest, malformed.Code)
	require.Contains(t, malformed.Body.String(), "请提供退款原因")

	blankReason := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"reason": "  ",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusBadRequest, blankReason.Code)
	require.Contains(t, blankReason.Body.String(), "请提供退款原因")
}

func TestRequestOrderRefundMapsLegacyWorkflowErrorsAndDuplicateClaims(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "order-refund-error-owner"
	const appID = "order-refund-error-app"
	const orderID = "order-refund-error-order"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Order refund error app",
	}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", appID).Update("market_allow_refund", false).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID, OrderNo: "ORD-REFUND-ERROR", AppID: appID,
		TotalAmount: 20, Status: models.OrderStatusPaid,
	}).Error)

	policyDenied := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"reason": "policy denied",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusBadRequest, policyDenied.Code)
	require.Contains(t, policyDenied.Body.String(), services.ErrRefundNotAllowed.Error())

	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", appID).Update("market_allow_refund", true).Error)
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", orderID).Update("status", models.OrderStatusPending).Error)
	notEligible := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"reason": "not eligible",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusBadRequest, notEligible.Code)
	require.Contains(t, notEligible.Body.String(), services.ErrRefundNotEligible.Error())

	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", orderID).Update("status", models.OrderStatusPaid).Error)
	invalidAmount := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"amount": 25, "reason": "invalid amount",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusBadRequest, invalidAmount.Code)
	require.Contains(t, invalidAmount.Body.String(), services.ErrRefundAmountInvalid.Error())

	accepted := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"amount": 10, "reason": "customer request",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, accepted.Code)

	duplicate := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"amount": 10, "reason": "duplicate request",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusConflict, duplicate.Code)
	require.Contains(t, duplicate.Body.String(), services.ErrRefundAlreadyExists.Error())
}

func TestReconcileOrderRefundRejectsMissingForeignMalformedAndUnknownRecords(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "order-reconcile-edge-owner"
	const appID = "order-reconcile-edge-app"
	const orderID = "order-reconcile-edge-order"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Order reconcile edge app",
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID, OrderNo: "ORD-RECONCILE-EDGE", AppID: appID,
		TotalAmount: 20, Status: models.OrderStatusRefunding,
	}).Error)

	missing := invokeJSONHandler(t, ReconcileOrderRefund, http.MethodPost, "/api/orders/missing/refund/reconcile", map[string]any{
		"refund_id": "missing", "external_reference": "external", "reason": "evidence",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: "missing"}))
	require.Equal(t, http.StatusNotFound, missing.Code)

	foreign := invokeJSONHandler(t, ReconcileOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund/reconcile", map[string]any{
		"refund_id": "missing", "external_reference": "external", "reason": "evidence",
	}, withAPI006User("different-owner", gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusForbidden, foreign.Code)

	malformed := invokeJSONHandler(t, ReconcileOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund/reconcile", map[string]any{
		"refund_id": 123, "external_reference": "external", "reason": "evidence",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusBadRequest, malformed.Code)
	require.Contains(t, malformed.Body.String(), "请提供退款记录、外部结算参考和原因")

	unknown := invokeJSONHandler(t, ReconcileOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund/reconcile", map[string]any{
		"refund_id": "missing", "external_reference": "external", "reason": "evidence",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusNotFound, unknown.Code)
	require.Contains(t, unknown.Body.String(), "退款记录或订单不存在")
}

func TestReconcileOrderRefundMapsEligibilityAndSettlementConflicts(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "order-reconcile-error-owner"
	const appID = "order-reconcile-error-app"
	const orderID = "order-reconcile-error-order"
	const refundID = "order-reconcile-error-refund"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Order reconcile error app",
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID, OrderNo: "ORD-RECONCILE-ERROR", AppID: appID,
		TotalAmount: 20, Status: models.OrderStatusPaid,
	}).Error)
	require.NoError(t, db.Create(&models.Refund{
		RefundID: refundID, RefundNo: "REF-RECONCILE-ERROR", OrderID: orderID,
		OrderNo: "ORD-RECONCILE-ERROR", AppID: appID, RefundAmount: 20,
		Status: models.RefundStatusPending,
	}).Error)

	notEligible := invokeJSONHandler(t, ReconcileOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund/reconcile", map[string]any{
		"refund_id": refundID, "external_reference": "external", "reason": "evidence",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusBadRequest, notEligible.Code)
	require.Contains(t, notEligible.Body.String(), services.ErrRefundNotEligible.Error())

	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", orderID).Update("status", models.OrderStatusRefunded).Error)
	require.NoError(t, db.Model(&models.Refund{}).Where("refund_id = ?", refundID).Updates(map[string]any{
		"status": models.RefundStatusSuccess, "third_party_no": "settled-reference",
	}).Error)
	mismatch := invokeJSONHandler(t, ReconcileOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund/reconcile", map[string]any{
		"refund_id": refundID, "external_reference": "different-reference", "reason": "duplicate evidence",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusConflict, mismatch.Code)
	require.Contains(t, mismatch.Body.String(), services.ErrRefundAlreadySettled.Error())
}

func TestWriteRefundWorkflowErrorCoversResponseMappings(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		status   int
		wantBody string
	}{
		{name: "managed order", err: services.ErrShopOrderStateManaged, status: http.StatusConflict, wantBody: "商城订单退款需等待卡密撤销流程完成"},
		{name: "consumed card", err: services.ErrShopRefundCardConsumed, status: http.StatusConflict, wantBody: "商城卡密已被使用，需人工处理退款"},
		{name: "busy refund", err: services.ErrShopRefundBusy, status: http.StatusConflict, wantBody: "商城订单正在发货，请稍后重试退款"},
		{name: "missing evidence", err: services.ErrShopRefundEvidence, status: http.StatusConflict, wantBody: "商城订单缺少可验证的支付或卡密事实，需人工核对"},
		{name: "bad request wrapper", err: fmt.Errorf("%w: detail", services.ErrRefundAmountInvalid), status: http.StatusBadRequest, wantBody: services.ErrRefundAmountInvalid.Error()},
		{name: "missing record", err: services.ErrRefundRecordRequired, status: http.StatusNotFound, wantBody: "退款记录或订单不存在"},
		{name: "gorm missing record", err: gorm.ErrRecordNotFound, status: http.StatusNotFound, wantBody: "退款记录或订单不存在"},
		{name: "already exists", err: fmt.Errorf("%w: refund-id", services.ErrRefundAlreadyExists), status: http.StatusConflict, wantBody: services.ErrRefundAlreadyExists.Error()},
		{name: "generic failure", err: errors.New("provider unavailable"), status: http.StatusInternalServerError, wantBody: "退款流程处理失败，请稍后再试"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			writeRefundWorkflowError(c, test.err)
			require.Equal(t, test.status, w.Code)
			require.Contains(t, w.Body.String(), test.wantBody)
		})
	}
}
