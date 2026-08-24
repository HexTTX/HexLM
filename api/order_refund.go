/******************************************************************************
 *  File: api/order_refund.go
 *  Description: HTTP API handlers for order / refund, providing requestOrderRefundRequest and related types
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
	"errors"
	"net/http"
	"strings"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type requestOrderRefundRequest struct {
	Amount      *float64 `json:"amount"`
	Currency    string   `json:"currency"`
	AmountMinor *int64   `json:"amount_minor"`
	Reason      string   `json:"reason" binding:"required"`
}

// RequestOrderRefund starts the audited refund workflow for an eligible order.
func RequestOrderRefund(c *gin.Context) {
	orderID := c.Param("id")
	order, err := serviceProvider().Order().GetOrderByID(orderID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
		return
	}
	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此订单"})
		return
	}
	var req requestOrderRefundRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供退款原因"})
		return
	}
	applicantID, _ := getUserID(c)
	var refund *models.Refund
	if order.Source == "shop" || order.ShopContractVersion > 0 {
		amountInput := services.RefundRequestAmountInput{
			Currency:       req.Currency,
			AmountMinorSet: req.AmountMinor != nil,
			AmountSet:      req.Amount != nil,
		}
		if req.AmountMinor != nil {
			amountInput.AmountMinor = *req.AmountMinor
		}
		if req.Amount != nil {
			amountInput.Amount = *req.Amount
		}
		refund, err = serviceProvider().RefundRetry().RequestRefundCanonicalWithAmount(orderID, amountInput, req.Reason, applicantID)
	} else {
		amount := float64(0)
		if req.Amount != nil {
			amount = *req.Amount
		}
		refund, err = serviceProvider().RefundRetry().RequestRefund(orderID, amount, req.Reason, applicantID)
	}
	if err != nil {
		writeRefundWorkflowError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "order",
		Action:   "refund_request",
		TargetID: refund.RefundID,
		Detail:   "提交退款申请: " + refund.RefundNo,
	})
	c.JSON(http.StatusOK, gin.H{"message": "退款申请已提交", "refund": refund})
}

type reconcileOrderRefundRequest struct {
	RefundID          string `json:"refund_id" binding:"required"`
	ExternalReference string `json:"external_reference" binding:"required"`
	Reason            string `json:"reason" binding:"required"`
}

// ReconcileOrderRefund completes a refund using an external settlement
// reference and an auditable administrator reason.
func ReconcileOrderRefund(c *gin.Context) {
	orderID := c.Param("id")
	order, err := serviceProvider().Order().GetOrderByID(orderID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
		return
	}
	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此订单"})
		return
	}
	var req reconcileOrderRefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供退款记录、外部结算参考和原因"})
		return
	}
	operatorID, _ := getUserID(c)
	refund, err := serviceProvider().RefundRetry().ManualReconcileOrderRefund(orderID, req.RefundID, req.ExternalReference, req.Reason, operatorID)
	if err != nil {
		writeRefundWorkflowError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "order",
		Action:   "refund_reconcile",
		TargetID: refund.RefundID,
		Detail:   "人工退款对账: " + refund.RefundNo,
	})
	c.JSON(http.StatusOK, gin.H{"message": "退款对账已完成", "refund": refund})
}

func writeRefundWorkflowError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrShopOrderStateManaged):
		c.JSON(http.StatusConflict, gin.H{"error": "商城订单退款需等待卡密撤销流程完成"})
	case errors.Is(err, services.ErrShopRefundCardConsumed):
		c.JSON(http.StatusConflict, gin.H{"error": "商城卡密已被使用，需人工处理退款"})
	case errors.Is(err, services.ErrShopRefundBusy):
		c.JSON(http.StatusConflict, gin.H{"error": "商城订单正在发货，请稍后重试退款"})
	case errors.Is(err, services.ErrShopRefundEvidence):
		c.JSON(http.StatusConflict, gin.H{"error": "商城订单缺少可验证的支付或卡密事实，需人工核对"})
	case errors.Is(err, services.ErrRefundNotAllowed), errors.Is(err, services.ErrRefundNotEligible), errors.Is(err, services.ErrRefundEvidenceRequired), errors.Is(err, services.ErrRefundAmountInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrRefundRecordRequired), errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "退款记录或订单不存在"})
	case errors.Is(err, services.ErrRefundAlreadyExists), errors.Is(err, services.ErrRefundAlreadySettled), errors.Is(err, services.ErrOrderStatusChanged):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "退款流程处理失败，请稍后再试"})
	}
}
