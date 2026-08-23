/******************************************************************************
 *  File: api/shop_order_operations.go
 *  Description: HTTP API handlers for shop / order, providing resendShopOrderNotificationRequest
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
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
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"hexlm/database/models"
	"hexlm/internal/services"
)

type resendShopOrderNotificationRequest struct {
	EventType string `json:"event_type" binding:"required"`
}

// ResendShopOrderNotification starts a new customer-mail generation for an
// eligible terminal order event. Recovery codes are deliberately never
// reachable through this administrative endpoint.
func ResendShopOrderNotification(c *gin.Context) {
	order, ok := getOwnedShopOrder(c)
	if !ok {
		return
	}
	var request resendShopOrderNotificationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择需要重发的通知类型"})
		return
	}
	delivery, err := serviceProvider().ShopNotificationDelivery().Resend(c.Request.Context(), order.AppID, order.OrderID, strings.TrimSpace(request.EventType), time.Now().UTC())
	if err != nil {
		switch {
		case errors.Is(err, services.ErrShopNotificationResendForbidden):
			c.JSON(http.StatusBadRequest, gin.H{"error": "该通知类型不允许重发"})
		case errors.Is(err, services.ErrShopNotificationStateInvalid):
			c.JSON(http.StatusConflict, gin.H{"error": "当前订单状态不允许重发此通知"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建重发任务失败"})
		}
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: order.AppID, Module: "shop_order", Action: "resend_notification", TargetID: order.OrderID,
		Detail: "重发商城订单通知: " + order.OrderNo + " (" + delivery.EventType + ")",
	})
	c.JSON(http.StatusAccepted, gin.H{"delivery": delivery})
}

// ReconcileShopOrderReceipt asks the existing payment-provider reconciliation
// path to fetch evidence. Administrators cannot supply a paid/rejected result
// themselves, preserving the single payment confirmation boundary.
func ReconcileShopOrderReceipt(c *gin.Context) {
	order, ok := getOwnedShopOrder(c)
	if !ok {
		return
	}
	var receipt models.ShopPaymentReceipt
	err := serviceProvider().DB().Where("order_id = ? AND app_id = ?", order.OrderID, order.AppID).First(&receipt).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusConflict, gin.H{"error": "该订单没有待核对的付款收据"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取付款收据失败"})
		return
	}
	if receipt.Status != models.ShopPaymentReceiptStatusPending && receipt.Status != models.ShopPaymentReceiptStatusManualReview {
		c.JSON(http.StatusConflict, gin.H{"error": "当前付款收据无需人工核对"})
		return
	}
	result, err := services.NewReconciliationService(serviceProvider().DB()).ReconcileSingleOrder(order.OrderNo)
	if err != nil {
		recordAdminOperation(c, adminOperationAuditInput{
			AppID: order.AppID, Module: "shop_order", Action: "reconcile_receipt", TargetID: order.OrderID,
			Detail: "核对商城订单付款收据失败: " + order.OrderNo, Success: false, Error: err.Error(),
		})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "付款收据核对失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: order.AppID, Module: "shop_order", Action: "reconcile_receipt", TargetID: order.OrderID,
		Detail: "核对商城订单付款收据: " + order.OrderNo,
	})
	c.JSON(http.StatusOK, gin.H{"result": result})
}

func getOwnedShopOrder(c *gin.Context) (*models.Order, bool) {
	order, err := serviceProvider().Order().GetOrderByID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
		return nil, false
	}
	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此订单"})
		return nil, false
	}
	if order.Source != "shop" && order.ShopContractVersion <= 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "仅商城订单支持此操作"})
		return nil, false
	}
	return order, true
}
