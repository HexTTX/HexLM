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
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/payment"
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
	orderStatusUpdateSuccess = "状态更新成功"
)

var validOrderStatusTransitions = map[string][]string{
	models.OrderStatusPending:   {models.OrderStatusPaid, models.OrderStatusCancelled},
	models.OrderStatusPaid:      {models.OrderStatusDelivered, models.OrderStatusCancelled},
	models.OrderStatusDelivered: {models.OrderStatusCompleted},
	models.OrderStatusCompleted: {},
	models.OrderStatusCancelled: {},
}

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

// CreateOrderRequest 创建订单请求（管理员手动创建）
type CreateOrderRequest struct {
	AppID             string   `json:"app_id" binding:"required"`
	UserID            string   `json:"user_id"`
	Username          string   `json:"username"`
	ProductID         string   `json:"product_id"`
	ProductName       string   `json:"product_name"`
	ProductType       string   `json:"product_type"`
	TimeValue         int      `json:"time_value"`
	PointsValue       int      `json:"points_value"`
	IsPermanent       bool     `json:"is_permanent"`
	IsUnlimitedPoints bool     `json:"is_unlimited_points"`
	CardUsageType     string   `json:"card_usage_type"`
	UnbindQuota       int      `json:"unbind_quota"`
	Quantity          *float64 `json:"quantity"`
	UnitPrice         *float64 `json:"unit_price"`
	TotalAmount       *float64 `json:"total_amount"`
	PaymentMethod     string   `json:"payment_method"`
	Status            string   `json:"status"`
	Source            string   `json:"source"`
	Remark            string   `json:"remark"`
}

// CreateOrder 创建订单（管理员手动）
func CreateOrder(c *gin.Context) {
	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请检查输入的参数是否正确"})
		return
	}
	status, err := services.NormalizeManualOrderStatus(req.Status)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "手工创建订单初始状态只能为 pending，请先创建订单再进行履约"})
		return
	}
	req.Status = status

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	orderService := serviceProvider().Order()
	product, ok := resolveManualOrderProduct(c, orderService, &req)
	if !ok {
		return
	}

	quantity, unitPrice, totalAmount, totalAmountMinor, err := validateManualOrderAmounts(&req, product)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if !normalizeManualOrderContract(c, &req) {
		return
	}

	if !resolveManualOrderUsername(c, orderService, &req) {
		return
	}

	status = req.Status
	source := req.Source
	if source == "" {
		source = "admin"
	}

	order := newManualOrder(req, manualOrderInput{
		Quantity:         quantity,
		UnitPrice:        unitPrice,
		TotalAmount:      totalAmount,
		TotalAmountMinor: totalAmountMinor,
		Status:           status,
		Source:           source,
		ClientIP:         c.ClientIP(),
	})

	if err := orderService.CreateOrder(&order); err != nil {
		kit.Logger.Error("创建订单失败",
			zap.String("order_no", order.OrderID),
			zap.String("app_id", order.AppID),
			zap.String("username", order.Username),
			zap.Float64("amount", order.TotalAmount),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建订单失败，请稍后再试"})
		return
	}

	kit.Logger.Info("创建订单成功",
		zap.String("order_no", order.OrderID),
		zap.String("app_id", order.AppID),
		zap.String("username", order.Username),
		zap.String("product_name", order.ProductName),
		zap.Float64("amount", order.TotalAmount),
		zap.String("status", order.Status),
		zap.String("source", order.Source))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "order",
		Action:   "create",
		TargetID: order.OrderID,
		Detail:   "创建订单: " + order.OrderID,
	})

	c.JSON(http.StatusOK, order)
}

func resolveManualOrderProduct(c *gin.Context, service *services.OrderService, req *CreateOrderRequest) (*models.Product, bool) {
	if req.ProductID == "" {
		return nil, true
	}
	product, err := service.FindProductForApp(req.AppID, req.ProductID)
	if err != nil {
		writeManualOrderProductLookupError(c, req, err)
		return nil, false
	}
	if err := services.ValidateProductCardContract(services.ProductCardContractFromProduct(product)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品的制卡配置无效"})
		return nil, false
	}
	applyManualOrderProductSnapshot(req, product)
	return product, true
}

func writeManualOrderProductLookupError(c *gin.Context, req *CreateOrderRequest, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品不存在"})
		return
	}
	kit.Logger.Error("查询订单商品失败",
		zap.String("app_id", req.AppID),
		zap.String("product_id", req.ProductID),
		zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": "查询商品失败，请稍后再试"})
}

func applyManualOrderProductSnapshot(req *CreateOrderRequest, product *models.Product) {
	req.ProductName = product.Name
	req.ProductType = product.Type
	req.TimeValue = product.TimeValue
	req.PointsValue = product.PointsValue
	req.IsPermanent = product.IsPermanent
	req.IsUnlimitedPoints = product.IsUnlimitedPoints
	req.CardUsageType = product.CardUsageType
	req.UnbindQuota = product.UnbindQuota
}

func normalizeManualOrderContract(c *gin.Context, req *CreateOrderRequest) bool {
	contractOrder := &models.Order{
		ProductType:       req.ProductType,
		TimeValue:         req.TimeValue,
		PointsValue:       req.PointsValue,
		IsPermanent:       req.IsPermanent,
		IsUnlimitedPoints: req.IsUnlimitedPoints,
		CardUsageType:     req.CardUsageType,
		UnbindQuota:       req.UnbindQuota,
	}
	if err := services.PrepareOrderCardContract(contractOrder); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	req.ProductType = contractOrder.ProductType
	req.TimeValue = contractOrder.TimeValue
	req.PointsValue = contractOrder.PointsValue
	req.IsPermanent = contractOrder.IsPermanent
	req.IsUnlimitedPoints = contractOrder.IsUnlimitedPoints
	req.CardUsageType = contractOrder.CardUsageType
	req.UnbindQuota = contractOrder.UnbindQuota
	return true
}

func resolveManualOrderUsername(c *gin.Context, service *services.OrderService, req *CreateOrderRequest) bool {
	if req.UserID == "" {
		return true
	}
	user, err := service.FindLicenseUserForApp(req.AppID, req.UserID)
	if err != nil {
		writeManualOrderUserLookupError(c, req, err)
		return false
	}
	req.Username = user.Username
	return true
}

func writeManualOrderUserLookupError(c *gin.Context, req *CreateOrderRequest, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户不存在"})
		return
	}
	kit.Logger.Error("查询订单用户失败",
		zap.String("app_id", req.AppID),
		zap.String("user_id", req.UserID),
		zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败，请稍后再试"})
}

type manualOrderInput struct {
	Quantity         float64
	UnitPrice        float64
	TotalAmount      float64
	TotalAmountMinor int64
	Status           string
	Source           string
	ClientIP         string
}

func newManualOrder(req CreateOrderRequest, input manualOrderInput) models.Order {
	return models.Order{
		AppID:             req.AppID,
		UserID:            req.UserID,
		Username:          req.Username,
		ProductID:         req.ProductID,
		ProductName:       req.ProductName,
		ProductType:       req.ProductType,
		TimeValue:         req.TimeValue,
		PointsValue:       req.PointsValue,
		IsPermanent:       req.IsPermanent,
		IsUnlimitedPoints: req.IsUnlimitedPoints,
		CardUsageType:     req.CardUsageType,
		UnbindQuota:       req.UnbindQuota,
		Quantity:          input.Quantity,
		UnitPrice:         input.UnitPrice,
		TotalAmount:       input.TotalAmount,
		TotalAmountMinor:  input.TotalAmountMinor,
		Currency:          "CNY",
		PaymentMethod:     req.PaymentMethod,
		Status:            input.Status,
		Source:            input.Source,
		Remark:            req.Remark,
		IP:                input.ClientIP,
	}
}

const (
	maxManualOrderQuantity    = 1000
	maxManualOrderAmountMinor = int64(9_999_999_999) // decimal(10,2)
)

func validateManualOrderAmounts(req *CreateOrderRequest, product *models.Product) (float64, float64, float64, int64, error) {
	quantity, err := manualOrderQuantity(req)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	unitPrice, err := manualOrderUnitPrice(req, product)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	totalAmount, totalAmountMinor, err := manualOrderTotalAmount(req, quantity, unitPrice)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	return quantity, unitPrice, totalAmount, totalAmountMinor, nil
}

func manualOrderQuantity(req *CreateOrderRequest) (float64, error) {
	quantity := 1.0
	if req.Quantity != nil {
		quantity = *req.Quantity
	}
	if math.IsNaN(quantity) || math.IsInf(quantity, 0) || quantity < 1 || quantity > maxManualOrderQuantity || quantity != math.Trunc(quantity) {
		return 0, errors.New("订单数量必须为 1 到 1000 的整数")
	}
	return quantity, nil
}

func manualOrderUnitPrice(req *CreateOrderRequest, product *models.Product) (float64, error) {
	unitPrice := 0.0
	if req.UnitPrice != nil {
		unitPrice = *req.UnitPrice
	}
	if product == nil {
		_, unitMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: unitPrice, Currency: "CNY"})
		if err != nil {
			return 0, errors.New("订单单价必须为非负且最多两位小数的有效金额")
		}
		return float64(unitMinor) / 100, nil
	}

	serverCurrency, serverUnitMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: product.Price, Currency: "CNY"})
	if err != nil || serverCurrency != "CNY" {
		return 0, errors.New("商品价格无效")
	}
	if req.UnitPrice != nil {
		_, clientUnitMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: unitPrice, Currency: "CNY"})
		if err != nil || clientUnitMinor != serverUnitMinor {
			return 0, errors.New("订单单价与商品报价不一致，请刷新后重试")
		}
	}
	return float64(serverUnitMinor) / 100, nil
}

func manualOrderTotalAmount(req *CreateOrderRequest, quantity, unitPrice float64) (float64, int64, error) {
	_, unitMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: unitPrice, Currency: "CNY"})
	if err != nil || unitMinor > maxManualOrderAmountMinor || unitMinor > math.MaxInt64/int64(quantity) {
		return 0, 0, errors.New("订单金额超出允许范围")
	}
	totalMinor := unitMinor * int64(quantity)
	if totalMinor > maxManualOrderAmountMinor {
		return 0, 0, errors.New("订单金额超出允许范围")
	}
	if req.TotalAmount != nil {
		_, clientTotalMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: *req.TotalAmount, Currency: "CNY"})
		if err != nil {
			return 0, 0, errors.New("订单总额必须为非负且最多两位小数的有效金额")
		}
		if clientTotalMinor != totalMinor {
			return 0, 0, errors.New("订单总额与服务端报价不一致，请刷新后重试")
		}
	}
	return float64(totalMinor) / 100, totalMinor, nil
}

// UpdateOrderStatus 更新订单状态
func UpdateOrderStatus(c *gin.Context) {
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

	var req struct {
		Status      string `json:"status" binding:"required"`
		AdminRemark string `json:"admin_remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定订单状态"})
		return
	}
	if isRefundWorkflowStatus(order.Status) || isRefundWorkflowStatus(req.Status) {
		c.JSON(http.StatusConflict, gin.H{
			"error":  ErrRefundSettlementConflictMessage,
			"action": "use_refund_workflow",
		})
		return
	}

	if message := validateOrderStatusTransition(order.Status, req.Status); message != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
		return
	}

	change, err := executeOrderStatusChange(c.Request.Context(), orderService, order, req.Status, req.AdminRemark)
	if err != nil {
		handleOrderStatusUpdateError(c, order, req.Status, change.manualDelivery, err)
		return
	}

	kit.Logger.Info("更新订单状态成功",
		zap.String("order_no", order.OrderID),
		zap.String("old_status", order.Status),
		zap.String("new_status", change.finalStatus),
		zap.String("admin_remark", req.AdminRemark),
		zap.Bool("auto_deliver", change.autoDeliver))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "order",
		Action:   "status_change",
		TargetID: order.OrderID,
		Detail:   fmt.Sprintf("更新订单状态: %s -> %s", order.OrderID, change.finalStatus),
	})

	c.JSON(http.StatusOK, gin.H{"message": orderStatusUpdateSuccess})
}

type orderStatusChangeResult struct {
	finalStatus    string
	autoDeliver    bool
	manualDelivery bool
}

func executeOrderStatusChange(ctx context.Context, orderService *services.OrderService, order *models.Order, targetStatus, adminRemark string) (orderStatusChangeResult, error) {
	autoDeliver, err := shouldAutoDeliverOrder(orderService, order, targetStatus)
	if err != nil {
		return orderStatusChangeResult{}, err
	}
	if autoDeliver {
		if err := orderService.WithContext(ctx).AutoDeliverPendingOrder(order, adminRemark); err != nil {
			return orderStatusChangeResult{autoDeliver: true, manualDelivery: true}, err
		}
		return orderStatusChangeResult{finalStatus: models.OrderStatusDelivered, autoDeliver: true}, nil
	}
	updates := buildOrderStatusUpdates(order, targetStatus, adminRemark, time.Now())
	manualDelivery, err := applyOrderStatusUpdate(ctx, orderService, order, targetStatus, adminRemark, updates)
	if err != nil {
		return orderStatusChangeResult{manualDelivery: manualDelivery}, err
	}
	finalStatus, _ := updates["status"].(string)
	return orderStatusChangeResult{finalStatus: finalStatus, manualDelivery: manualDelivery}, nil
}

const ErrRefundSettlementConflictMessage = "退款状态只能通过退款申请、渠道结算或人工对账流程变更"

func isRefundWorkflowStatus(status string) bool {
	switch status {
	case models.OrderStatusRefunding, models.OrderStatusRefunded, models.OrderStatusRefundFailed:
		return true
	default:
		return false
	}
}

func applyOrderStatusUpdate(ctx context.Context, orderService *services.OrderService, order *models.Order, targetStatus, adminRemark string, updates map[string]interface{}) (bool, error) {
	manualDelivery := order.Status == models.OrderStatusPaid && targetStatus == models.OrderStatusDelivered
	if manualDelivery {
		if order.ShopContractVersion > 0 || order.Source == "shop" {
			return true, serviceProvider().ShopCardFulfillment().DeliverOrder(ctx, order.OrderID, adminRemark)
		}
		return true, orderService.DeliverOrderWithAdminRemark(order, adminRemark)
	}
	return false, orderService.UpdateOrderWithExpectedStatus(order, order.Status, updates)
}

func handleOrderStatusUpdateError(c *gin.Context, order *models.Order, targetStatus string, manualDelivery bool, err error) {
	if errors.Is(err, services.ErrShopOrderStateManaged) || errors.Is(err, services.ErrShopOrderFulfillmentRequired) {
		c.JSON(http.StatusConflict, gin.H{"error": "商城订单状态只能通过支付确认与履约流程变更"})
		return
	}
	if manualDelivery {
		kit.Logger.Error("订单发货失败",
			zap.String("order_no", order.OrderID),
			zap.String("user_id", order.UserID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "订单发货失败，请稍后再试"})
		return
	}

	kit.Logger.Error("更新订单状态失败",
		zap.String("order_no", order.OrderID),
		zap.String("old_status", order.Status),
		zap.String("new_status", targetStatus),
		zap.Error(err))
	if errors.Is(err, services.ErrOrderStatusChanged) {
		c.JSON(http.StatusConflict, gin.H{"error": "订单状态已变化，请刷新后重试"})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "更新订单状态失败，请稍后再试"})
}

func validateOrderStatusTransition(currentStatus, nextStatus string) string {
	allowedTransitions, ok := validOrderStatusTransitions[currentStatus]
	if !ok {
		return "当前订单状态无效"
	}
	for _, allowed := range allowedTransitions {
		if allowed == nextStatus {
			return ""
		}
	}
	return "不允许的状态转换"
}

func buildOrderStatusUpdates(order *models.Order, status, adminRemark string, now time.Time) map[string]interface{} {
	updates := map[string]interface{}{"status": status}
	if adminRemark != "" {
		updates["admin_remark"] = adminRemark
	}

	switch status {
	case models.OrderStatusPaid:
		if order.PaidAt == nil {
			for key, value := range models.PaymentTimeFields(now) {
				updates[key] = value
			}
		}
	case models.OrderStatusDelivered:
		if order.DeliveredAt == nil {
			updates["delivered_at"] = now
		}
	case models.OrderStatusCompleted:
		if order.CompletedAt == nil {
			updates["completed_at"] = now
		}
	case models.OrderStatusRefunded:
		updates["refunded_at"] = now
	case models.OrderStatusCancelled:
		updates["cancelled_at"] = now
	}

	return updates
}

func shouldAutoDeliverOrder(orderService *services.OrderService, order *models.Order, targetStatus string) (bool, error) {
	if targetStatus != models.OrderStatusPaid {
		return false, nil
	}
	app, err := orderService.FindApp(order.AppID)
	if err != nil {
		return false, err
	}
	return app.MarketAutoDeliver, nil
}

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
	if order.ShopContractVersion > 0 || order.Source == "shop" {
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
		return
	}

	// 执行发货
	if err := orderService.DeliverOrder(order); err != nil {
		if errors.Is(err, services.ErrShopOrderFulfillmentRequired) {
			c.JSON(http.StatusConflict, gin.H{"error": "商城订单必须通过商城履约流程发货"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "订单发货失败，请稍后再试"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "order",
		Action:   "deliver",
		TargetID: order.OrderID,
		Detail:   "订单发货: " + order.OrderID,
	})

	c.JSON(http.StatusOK, gin.H{"message": "发货成功"})
}
