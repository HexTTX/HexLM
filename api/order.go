/******************************************************************************
 *  File: api/order.go
 *  Description: HTTP API handlers for order, providing OrderListResponse and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/services"
)

// OrderListResponse 订单列表响应
type OrderListResponse struct {
	Total int64                    `json:"total"`
	Items []adminShopOrderResponse `json:"items"`
}

const (
	orderNotFoundError       = "订单不存在"
	orderNotFoundOrDenied    = "订单不存在或无权访问"
	orderAccessDenied        = "无权访问此应用"
	orderOperationDenied     = "无权操作此订单"
)

// GetOrders 获取订单列表
func GetOrders(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	paymentMethod := c.Query("payment_method")
	keyword := c.Query("keyword")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// 验证应用归属
	if appID != "" && !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": orderAccessDenied})
		return
	}

	orderService := serviceProvider().Order()
	userID, _ := getUserID(c)
	appIDs := []string{appID}

	if appID == "" {
		var err error
		appIDs, err = orderService.ListOwnedAppIDs(userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "获取订单列表失败，请稍后再试"})
			return
		}
		if len(appIDs) == 0 {
			c.JSON(http.StatusOK, OrderListResponse{Total: 0, Items: []adminShopOrderResponse{}})
			return
		}
	}

	orders, total, err := orderService.ListOrders(services.AdminOrderListParams{
		AppIDs:        appIDs,
		Status:        status,
		PaymentMethod: paymentMethod,
		Keyword:       keyword,
		StartDate:     startDate,
		EndDate:       endDate,
		Page:          page,
		PageSize:      pageSize,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取订单列表失败，请稍后再试"})
		return
	}

	items, err := buildAdminShopOrderResponses(serviceProvider().DB(), orders)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取商城订单状态失败，请稍后再试"})
		return
	}
	c.JSON(http.StatusOK, OrderListResponse{Total: total, Items: items})
}

// GetOrderStats 获取订单统计
func GetOrderStats(c *gin.Context) {
	appID := c.Query("app_id")

	userID, _ := getUserID(c)
	var appIDs []string
	orderService := serviceProvider().Order()

	if appID != "" {
		if !verifyAppOwnership(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": orderAccessDenied})
			return
		}
		appIDs = []string{appID}
	} else {
		var err error
		appIDs, err = orderService.ListOwnedAppIDs(userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "获取订单统计失败，请稍后再试"})
			return
		}
	}

	if len(appIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"total": 0, "pending": 0, "paid": 0, "completed": 0, "refunded": 0, "cancelled": 0,
			"total_amount": 0, "today_amount": 0, "today_count": 0,
		})
		return
	}

	cacheKey := fmt.Sprintf("order_stats:%s", appID)
	if appID == "" {
		cacheKey = orderStatsScopeCacheKey(userID, appIDs)
	}

	// 尝试从缓存获取数据
	var cachedStats map[string]interface{}
	if err := core.CacheGet(cacheKey, &cachedStats); err == nil {
		c.JSON(http.StatusOK, cachedStats)
		return
	}

	today := orderStatsDayStart(time.Now())
	statsResult, err := orderService.GetOrderStats(appIDs, today)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取订单统计失败，请稍后再试"})
		return
	}

	stats := gin.H{
		"total":        statsResult.Total,
		"pending":      statsResult.Pending,
		"paid":         statsResult.Paid,
		"completed":    statsResult.Completed,
		"refunded":     statsResult.Refunded,
		"cancelled":    statsResult.Cancelled,
		"total_amount": statsResult.TotalAmount,
		"today_amount": statsResult.TodayAmount,
		"today_count":  statsResult.TodayCount,
	}

	// 将结果存入缓存（1分钟过期，因为今日统计会变化）
	if err := core.CacheSet(cacheKey, stats, 1*time.Minute); err != nil {
		kit.Logger.Warn("缓存订单统计数据失败", zap.Error(err))
	}

	c.JSON(http.StatusOK, stats)
}

func orderStatsDayStart(now time.Time) time.Time {
	return biztime.GetBizDayStart(now).UTC()
}

// GetOrder 获取单个订单
func GetOrder(c *gin.Context) {
	id := c.Param("id")

	orderService := serviceProvider().Order()
	order, err := orderService.GetOrderByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": orderNotFoundError})
		return
	}

	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问"})
		return
	}

	items, err := buildAdminShopOrderResponses(serviceProvider().DB(), []models.Order{*order})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取商城订单状态失败，请稍后再试"})
		return
	}
	c.JSON(http.StatusOK, items[0])
}

const (
	maxManualOrderQuantity    = 1000
	maxManualOrderAmountMinor = int64(9_999_999_999) // decimal(10,2)
)

func orderStatsScopeCacheKey(userID string, appIDs []string) string {
	canonicalScope := append([]string(nil), appIDs...)
	sort.Strings(canonicalScope)
	digest := sha256.Sum256([]byte(fmt.Sprintf("%q:%q", userID, canonicalScope)))
	return fmt.Sprintf("order_stats:scope:%x", digest)
}

// UpdateOrderRemark 更新订单备注
func UpdateOrderRemark(c *gin.Context) {
	id := c.Param("id")

	orderService := serviceProvider().Order()
	order, err := orderService.GetOrderByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": orderNotFoundError})
		return
	}

	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	var req struct {
		AdminRemark string `json:"admin_remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	if err := orderService.UpdateOrderRemark(order, req.AdminRemark); err != nil {
		kit.Logger.Error("更新订单备注失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新订单备注失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "order",
		Action:   "update_remark",
		TargetID: order.OrderID,
		Detail:   "更新订单备注: " + order.OrderID,
	})
	c.JSON(http.StatusOK, gin.H{"message": "备注更新成功"})
}

// DeleteOrder 删除订单（仅限未支付订单）
func DeleteOrder(c *gin.Context) {
	id := c.Param("id")

	orderService := serviceProvider().Order()
	order, err := orderService.GetOrderByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": orderNotFoundOrDenied})
		return
	}

	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": orderOperationDenied})
		return
	}

	// 只能删除未支付或已取消的订单
	if order.Status != models.OrderStatusPending && order.Status != models.OrderStatusCancelled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只能删除未支付或已取消的订单"})
		return
	}

	if err := orderService.DeleteOrder(order); err != nil {
		kit.Logger.Error("删除订单失败",
			zap.String("order_no", order.OrderID),
			zap.String("app_id", order.AppID),
			zap.String("status", order.Status),
			zap.Error(err))
		if errors.Is(err, services.ErrShopOrderDeletionForbidden) {
			c.JSON(http.StatusConflict, gin.H{"error": "商城订单必须通过商城履约或退款流程处理"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除订单失败，请稍后再试"})
		return
	}

	kit.Logger.Warn("删除订单成功",
		zap.String("order_no", order.OrderID),
		zap.String("app_id", order.AppID),
		zap.String("status", order.Status),
		zap.String("ip", c.ClientIP()))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "order",
		Action:   "delete",
		TargetID: order.OrderID,
		Detail:   "删除订单: " + order.OrderID,
	})

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// DeliverOrder 订单发货
func DeliverOrder(c *gin.Context) {
	id := c.Param("id")

	orderService := serviceProvider().Order()
	order, err := orderService.GetOrderByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": orderNotFoundOrDenied})
		return
	}

	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": orderOperationDenied})
		return
	}

	// 检查是否可以发货
	if canDeliver, msg := orderService.CanDeliver(order); !canDeliver {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}
	// Only shop orders are fulfilled here: trial and wholesale batches are minted when they are created.
	if order.ShopContractVersion == 0 && order.Source != "shop" {
		c.JSON(http.StatusConflict, gin.H{"error": "只有商城订单能发货"})
		return
	}
	if err := serviceProvider().ShopCardFulfillment().DeliverOrder(c.Request.Context(), order.OrderID, ""); err != nil {
		if errors.Is(err, services.ErrShopCardFulfillmentNotFound) {
			c.JSON(http.StatusConflict, gin.H{"error": "商城订单暂无可履约任务"})
			return
		}
		c.JSON(http.StatusConflict, gin.H{"error": "商城订单发卡失败，请稍后重试"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: order.AppID, Module: "order", Action: "deliver", TargetID: order.OrderID, Detail: "商城订单发卡: " + order.OrderID})
	c.JSON(http.StatusOK, gin.H{"message": "发货成功"})
}
