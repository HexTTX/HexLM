package api

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
)

// OrderListResponse 订单列表响应
type OrderListResponse struct {
	Total int64                    `json:"total"`
	Items []adminShopOrderResponse `json:"items"`
}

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
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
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
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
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

	today := time.Now().Truncate(24 * time.Hour)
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

// GetOrder 获取单个订单
func GetOrder(c *gin.Context) {
	id := c.Param("id")

	orderService := serviceProvider().Order()
	order, err := orderService.GetOrderByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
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
	AppID             string  `json:"app_id" binding:"required"`
	UserID            string  `json:"user_id"`
	Username          string  `json:"username"`
	ProductID         string  `json:"product_id"`
	ProductName       string  `json:"product_name"`
	ProductType       string  `json:"product_type"`
	TimeValue         int     `json:"time_value"`
	PointsValue       int     `json:"points_value"`
	IsPermanent       bool    `json:"is_permanent"`
	IsUnlimitedPoints bool    `json:"is_unlimited_points"`
	CardUsageType     string  `json:"card_usage_type"`
	UnbindQuota       int     `json:"unbind_quota"`
	Quantity          float64 `json:"quantity"`
	UnitPrice         float64 `json:"unit_price"`
	TotalAmount       float64 `json:"total_amount"`
	PaymentMethod     string  `json:"payment_method"`
	Status            string  `json:"status"`
	Source            string  `json:"source"`
	Remark            string  `json:"remark"`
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

	// 如果指定了商品 ID，获取商品信息
	if req.ProductID != "" {
		product, err := orderService.FindProductForApp(req.AppID, req.ProductID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "商品不存在"})
				return
			}
			kit.Logger.Error("查询订单商品失败",
				zap.String("app_id", req.AppID),
				zap.String("product_id", req.ProductID),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "查询商品失败，请稍后再试"})
			return
		}
		if err := services.ValidateProductCardContract(services.ProductCardContractFromProduct(product)); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "商品的制卡配置无效"})
			return
		}
		// 指定商品后，制卡相关字段全部使用当前商品快照，拒绝客户端混入权益。
		req.ProductName = product.Name
		req.ProductType = product.Type
		req.TimeValue = product.TimeValue
		req.PointsValue = product.PointsValue
		req.IsPermanent = product.IsPermanent
		req.IsUnlimitedPoints = product.IsUnlimitedPoints
		req.CardUsageType = product.CardUsageType
		req.UnbindQuota = product.UnbindQuota
		if req.UnitPrice == 0 {
			req.UnitPrice = product.Price
		}
	}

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
		return
	}
	req.ProductType = contractOrder.ProductType
	req.TimeValue = contractOrder.TimeValue
	req.PointsValue = contractOrder.PointsValue
	req.IsPermanent = contractOrder.IsPermanent
	req.IsUnlimitedPoints = contractOrder.IsUnlimitedPoints
	req.CardUsageType = contractOrder.CardUsageType
	req.UnbindQuota = contractOrder.UnbindQuota

	// 如果指定了用户 ID，获取用户名
	if req.UserID != "" {
		user, err := orderService.FindLicenseUserForApp(req.AppID, req.UserID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "用户不存在"})
				return
			}
			kit.Logger.Error("查询订单用户失败",
				zap.String("app_id", req.AppID),
				zap.String("user_id", req.UserID),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败，请稍后再试"})
			return
		}
		if req.Username == "" {
			req.Username = user.Username
		}
	}

	// 默认值
	quantity := req.Quantity
	if quantity == 0 {
		quantity = 1
	}
	totalAmount := req.TotalAmount
	if totalAmount == 0 {
		totalAmount = req.UnitPrice * quantity
	}
	status = req.Status
	source := req.Source
	if source == "" {
		source = "admin"
	}

	order := models.Order{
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
		Quantity:          quantity,
		UnitPrice:         req.UnitPrice,
		TotalAmount:       totalAmount,
		PaymentMethod:     req.PaymentMethod,
		Status:            status,
		Source:            source,
		Remark:            req.Remark,
		IP:                c.ClientIP(),
	}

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

// UpdateOrderStatus 更新订单状态
func UpdateOrderStatus(c *gin.Context) {
	id := c.Param("id")

	orderService := serviceProvider().Order()
	order, err := orderService.GetOrderByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在或无权访问"})
		return
	}

	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此订单"})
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

	now := time.Now()
	updates := buildOrderStatusUpdates(order, req.Status, req.AdminRemark, now)
	autoDeliver := shouldAutoDeliverOrder(orderService, order, req.Status)

	// 如果自动发货，直接更新为 delivered 状态
	if autoDeliver {
		updates["status"] = models.OrderStatusDelivered
		updates["delivered_at"] = now
	}

	manualDelivery, err := applyOrderStatusUpdate(c.Request.Context(), orderService, order, req.Status, req.AdminRemark, updates)
	if err != nil {
		handleOrderStatusUpdateError(c, order, req.Status, manualDelivery, err)
		return
	}

	// 自动发货：为用户充值
	if autoDeliver && order.UserID != "" {
		if err := orderService.RechargeUserFromOrder(order, "订单手动充值"); err != nil {
			kit.Logger.Error("自动发货失败",
				zap.String("order_no", order.OrderID),
				zap.String("user_id", order.UserID),
				zap.Error(err))
			// 发货失败，回退状态为已支付
			if rollbackErr := orderService.UpdateOrderWithExpectedStatus(order, models.OrderStatusDelivered, map[string]interface{}{"status": models.OrderStatusPaid}); rollbackErr != nil {
				kit.Logger.Error("自动发货失败后的订单状态回退失败", zap.Error(rollbackErr))
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "自动发货失败，请手动发货"})
			return
		}
		kit.Logger.Info("订单自动发货成功",
			zap.String("order_no", order.OrderID),
			zap.String("user_id", order.UserID),
			zap.Int("time_value", order.TimeValue),
			zap.Int("points_value", order.PointsValue))
	}

	kit.Logger.Info("更新订单状态成功",
		zap.String("order_no", order.OrderID),
		zap.String("old_status", order.Status),
		zap.String("new_status", updates["status"].(string)),
		zap.String("admin_remark", req.AdminRemark),
		zap.Bool("auto_deliver", autoDeliver))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "order",
		Action:   "status_change",
		TargetID: order.OrderID,
		Detail:   fmt.Sprintf("更新订单状态: %s -> %s", order.OrderID, updates["status"].(string)),
	})

	c.JSON(http.StatusOK, gin.H{"message": "状态更新成功"})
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

func shouldAutoDeliverOrder(orderService *services.OrderService, order *models.Order, targetStatus string) bool {
	if targetStatus != models.OrderStatusPaid {
		return false
	}
	app, err := orderService.FindApp(order.AppID)
	return err == nil && app.MarketAutoDeliver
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
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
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
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在或无权访问"})
		return
	}

	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此订单"})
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
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在或无权访问"})
		return
	}

	if !verifyAppOwnershipByAppID(c, order.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此订单"})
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
