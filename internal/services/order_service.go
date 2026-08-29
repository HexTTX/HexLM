/******************************************************************************
 *  File: internal/services/order_service.go
 *  Description: Business service for order / service, providing OrderService and related types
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

package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OrderService 订单服务
type OrderService struct {
	db *gorm.DB
}

// NewOrderService 创建订单服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewOrderService(db ...*gorm.DB) *OrderService {
	selectedDB := selectServiceDB(db...)
	return &OrderService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *OrderService) WithContext(ctx context.Context) *OrderService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// AdminOrderListParams 管理后台订单列表筛选条件。
type AdminOrderListParams struct {
	AppIDs        []string
	Status        string
	PaymentMethod string
	Keyword       string
	StartDate     string
	EndDate       string
	Page          int
	PageSize      int
}

// AdminOrderStats 管理后台订单统计。
type AdminOrderStats struct {
	Total       int64   `json:"total"`
	Pending     int64   `json:"pending"`
	Paid        int64   `json:"paid"`
	Completed   int64   `json:"completed"`
	Refunded    int64   `json:"refunded"`
	Cancelled   int64   `json:"cancelled"`
	TotalAmount float64 `json:"total_amount"`
	TodayAmount float64 `json:"today_amount"`
	TodayCount  int64   `json:"today_count"`
}

// StatusTransitionResult 状态转换结果
type StatusTransitionResult struct {
	Valid   bool
	Message string
}

// ValidOrderTransitions 定义合法的订单状态转换
var validOrderTransitions = map[string][]string{
	models.OrderStatusPending:      {models.OrderStatusPaid, models.OrderStatusCancelled},
	models.OrderStatusPaid:         {models.OrderStatusRecharging, models.OrderStatusDelivered, models.OrderStatusCancelled},
	models.OrderStatusRecharging:   {models.OrderStatusDelivered, models.OrderStatusCompleted}, // 充值完成或失败
	models.OrderStatusDelivered:    {models.OrderStatusCompleted},
	models.OrderStatusCompleted:    {}, // 已完成不能变更
	models.OrderStatusRefunding:    {}, // refund workflow owns settlement and recovery transitions
	models.OrderStatusRefunded:     {}, // 已退款不能变更
	models.OrderStatusRefundFailed: {}, // 退款失败由退款服务重试
	models.OrderStatusCancelled:    {}, // 已取消不能变更
}

var (
	ErrOrderStatusChanged         = errors.New("order status changed")
	ErrOrderFulfillmentRecovering = errors.New("order fulfillment is awaiting recovery")
)

const (
	orderServiceOrderIDScope     = "order_id = ?"
	orderServiceAppStatusScope   = "app_id IN ? AND status = ?"
	orderServiceOrderStatusScope = serviceOrderIDStatusScope
)

var (
	ErrManualOrderStatus     = errors.New("manual order creation requires pending status")
	ErrManualOrderTimestamps = errors.New("manual order creation cannot set lifecycle timestamps")
)

// NormalizeManualOrderStatus validates and normalizes the only initial status
// supported by the normal administrator order-creation command.
func NormalizeManualOrderStatus(status string) (string, error) {
	status = strings.TrimSpace(status)
	if status == "" {
		return models.OrderStatusPending, nil
	}
	if status != models.OrderStatusPending {
		return "", fmt.Errorf("%w: %s", ErrManualOrderStatus, status)
	}
	return status, nil
}

// ValidateStatusTransition 验证订单状态转换是否合法
func (s *OrderService) ValidateStatusTransition(currentStatus, newStatus string) *StatusTransitionResult {
	allowedTransitions, isValid := validOrderTransitions[currentStatus]
	if !isValid {
		return &StatusTransitionResult{Valid: false, Message: "当前订单状态无效"}
	}

	for _, allowed := range allowedTransitions {
		if allowed == newStatus {
			return &StatusTransitionResult{Valid: true}
		}
	}

	return &StatusTransitionResult{Valid: false, Message: "不允许的状态转换"}
}

// GetStatusTimestampUpdates 获取状态更新对应的时间戳字段
func (s *OrderService) GetStatusTimestampUpdates(status string) map[string]interface{} {
	now := time.Now()
	updates := make(map[string]interface{})

	switch status {
	case models.OrderStatusPaid:
		for key, value := range models.PaymentTimeFields(now) {
			updates[key] = value
		}
	case models.OrderStatusRecharging:
		// 充值处理中不更新时间戳，但可以记录开始充值时间
	case models.OrderStatusDelivered:
		updates["delivered_at"] = now
	case models.OrderStatusCompleted:
		updates["completed_at"] = now
	case models.OrderStatusRefunded:
		updates["refunded_at"] = now
	case models.OrderStatusCancelled:
		updates["cancelled_at"] = now
	}

	return updates
}

// ListOwnedAppIDs 查询管理员名下应用 ID。
func (s *OrderService) ListOwnedAppIDs(userID string) ([]string, error) {
	var appIDs []string
	err := s.db.Model(&models.App{}).Where(serviceUserIDScope, userID).Pluck("app_id", &appIDs).Error
	return appIDs, err
}

// ListOrders 查询管理后台订单列表。
func (s *OrderService) ListOrders(params AdminOrderListParams) ([]models.Order, int64, error) {
	if len(params.AppIDs) == 0 {
		return []models.Order{}, 0, nil
	}
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PageSize < 1 || params.PageSize > 100 {
		params.PageSize = 20
	}

	query := s.db.Model(&models.Order{}).Where("app_id IN ?", params.AppIDs)
	query = s.applyAdminOrderFilters(query, params)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var orders []models.Order
	if err := query.Order(serviceCreatedAtDescOrder).
		Offset((params.Page - 1) * params.PageSize).
		Limit(params.PageSize).
		Find(&orders).Error; err != nil {
		return nil, 0, err
	}

	return orders, total, nil
}

// GetOrderStats 统计管理后台订单状态和收入。
func (s *OrderService) GetOrderStats(appIDs []string, today time.Time) (AdminOrderStats, error) {
	var stats AdminOrderStats
	if len(appIDs) == 0 {
		return stats, nil
	}

	if err := s.db.Model(&models.Order{}).Where("app_id IN ?", appIDs).Count(&stats.Total).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.Order{}).Where(orderServiceAppStatusScope, appIDs, models.OrderStatusPending).Count(&stats.Pending).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.Order{}).Where(orderServiceAppStatusScope, appIDs, models.OrderStatusPaid).Count(&stats.Paid).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.Order{}).Where(orderServiceAppStatusScope, appIDs, models.OrderStatusCompleted).Count(&stats.Completed).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.Order{}).Where(orderServiceAppStatusScope, appIDs, models.OrderStatusRefunded).Count(&stats.Refunded).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.Order{}).Where(orderServiceAppStatusScope, appIDs, models.OrderStatusCancelled).Count(&stats.Cancelled).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.Order{}).
		Where(serviceAppIDsStatusScope, appIDs, models.OrderStatusCompleted).
		Select(serviceSumTotalAmountExpression).
		Scan(&stats.TotalAmount).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.Order{}).
		Where("app_id IN ? AND status = ? AND created_at >= ?", appIDs, models.OrderStatusCompleted, today).
		Count(&stats.TodayCount).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.Order{}).
		Where("app_id IN ? AND status = ? AND created_at >= ?", appIDs, models.OrderStatusCompleted, today).
		Select(serviceSumTotalAmountExpression).
		Scan(&stats.TodayAmount).Error; err != nil {
		return stats, err
	}

	return stats, nil
}

// StartRecharging 开始充值处理（防止并发充值）
// 使用 CAS 更新确保只有一个请求能成功
func (s *OrderService) StartRecharging(orderID string) (bool, error) {
	var current models.Order
	if err := s.db.Select("order_id", "source", "shop_contract_version").Where(orderServiceOrderIDScope, orderID).First(&current).Error; err == nil && isManagedShopOrder(&current) {
		return false, ErrShopOrderStateManaged
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, err
	}
	appID, found, err := s.orderAppIDWithStatus(orderID, models.OrderStatusPaid)
	if err != nil {
		return false, err
	}
	if !found {
		return false, nil
	}

	result := s.db.Model(&models.Order{}).
		Where(orderServiceOrderStatusScope, orderID, models.OrderStatusPaid).
		Update("status", models.OrderStatusRecharging)

	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected > 0 {
		s.ClearOrderStatsCache(appID)
	}

	return result.RowsAffected > 0, nil
}

// FinishRecharging 完成充值处理
func (s *OrderService) FinishRecharging(orderID string, success bool) error {
	var current models.Order
	if err := s.db.Select("order_id", "source", "shop_contract_version").Where(orderServiceOrderIDScope, orderID).First(&current).Error; err == nil && isManagedShopOrder(&current) {
		return ErrShopOrderStateManaged
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	var newStatus string
	if success {
		newStatus = models.OrderStatusDelivered
	} else {
		newStatus = models.OrderStatusPaid // 充值失败，回退到已支付状态
	}

	appID, found, err := s.orderAppIDWithStatus(orderID, models.OrderStatusRecharging)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}

	result := s.db.Model(&models.Order{}).
		Where(orderServiceOrderStatusScope, orderID, models.OrderStatusRecharging).
		Update("status", newStatus)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		s.ClearOrderStatsCache(appID)
	}
	return nil
}

// DeliverOrder 发货订单
// 如果订单关联用户，为用户充值余额
func (s *OrderService) DeliverOrder(order *models.Order) error {
	return s.deliverOrder(order, "", "订单充值")
}

// DeliverOrderWithAdminRemark 发货订单并在同一事务内保存管理员备注。
func (s *OrderService) DeliverOrderWithAdminRemark(order *models.Order, adminRemark string) error {
	return s.deliverOrder(order, adminRemark, "订单充值")
}

// AutoDeliverPendingOrder advances a pending direct-recharge order and its
// durable fulfillment intent together. A failed recharge leaves a paid order
// with a retryable task; no entitlement mutation escapes the nested attempt.
func (s *OrderService) AutoDeliverPendingOrder(order *models.Order, adminRemark string) error {
	if order == nil {
		return errors.New("order is required")
	}
	if isManagedShopOrder(order) {
		return ErrShopOrderFulfillmentRequired
	}

	var resultOrder models.Order
	var deliveryErr error
	now := models.NormalizePaymentTime(time.Now())
	err := s.autoDeliverPendingOrderTransaction(order, adminRemark, now, &resultOrder, &deliveryErr)
	if err != nil {
		return err
	}

	*order = resultOrder
	s.ClearOrderStatsCache(order.AppID)
	if deliveryErr != nil {
		kit.Logger.Error("订单自动发货失败，已保留履约重试任务",
			zap.String("order_no", order.OrderNo),
			zap.String("app_id", order.AppID),
			zap.Error(deliveryErr))
		return fmt.Errorf("%w: %v", ErrOrderFulfillmentRecovering, deliveryErr)
	}
	if order.UserID != "" {
		refreshSessionAuthUserCache(s.db, order.AppID, order.UserID)
	}
	logOrderDeliverySuccess(order)
	return nil
}

func (s *OrderService) autoDeliverPendingOrderTransaction(order *models.Order, adminRemark string, now time.Time, resultOrder *models.Order, deliveryErr *error) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		current, err := s.lockAutoDeliveryOrder(tx, order.OrderID)
		if err != nil {
			return err
		}
		if err := markAutoDeliveryOrderPaid(tx, current, adminRemark, now); err != nil {
			return err
		}
		*resultOrder = *current
		if err := createDirectRechargeFulfillmentIntent(tx, current); err != nil {
			return err
		}

		deliveredOrder, err := s.deliverAutoDelivery(tx, current, adminRemark, now)
		if err != nil {
			*deliveryErr = err
			return recordDirectRechargeFulfillmentFailure(tx, current, err, directRechargeFulfillmentFailureAudit{
				OperatorName: "后台自动发货",
				OperatorType: "system",
				Source:       "admin_auto_deliver",
			})
		}
		if err := markDirectRechargeFulfillmentDelivered(tx, current, now); err != nil {
			return err
		}
		finalizeAutoDeliveredOrder(&deliveredOrder, adminRemark, now)
		*resultOrder = deliveredOrder
		return nil
	})
}

func (s *OrderService) lockAutoDeliveryOrder(tx *gorm.DB, orderID string) (*models.Order, error) {
	var current models.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(orderServiceOrderIDScope, orderID).First(&current).Error; err != nil {
		return nil, err
	}
	if isManagedShopOrder(&current) {
		return nil, ErrShopOrderFulfillmentRequired
	}
	return &current, nil
}

func markAutoDeliveryOrderPaid(tx *gorm.DB, order *models.Order, adminRemark string, now time.Time) error {
	updates := models.PaymentTimeFields(now)
	updates["status"] = models.OrderStatusPaid
	if adminRemark != "" {
		updates["admin_remark"] = adminRemark
	}
	result := tx.Model(&models.Order{}).
		Where(orderServiceOrderStatusScope, order.OrderID, models.OrderStatusPending).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrOrderStatusChanged
	}

	order.Status = models.OrderStatusPaid
	order.PaidAt = &now
	paidAtUnixMS := now.UTC().UnixMilli()
	order.PaidAtUnixMS = &paidAtUnixMS
	if adminRemark != "" {
		order.AdminRemark = adminRemark
	}
	return nil
}

func (s *OrderService) deliverAutoDelivery(tx *gorm.DB, order *models.Order, adminRemark string, now time.Time) (models.Order, error) {
	var deliveredOrder models.Order
	if err := tx.Transaction(func(deliveryTx *gorm.DB) error {
		return s.updateOrderDeliveryState(deliveryTx, order, &deliveredOrder, adminRemark, "订单自动充值", now)
	}); err != nil {
		return models.Order{}, err
	}
	return deliveredOrder, nil
}

func finalizeAutoDeliveredOrder(order *models.Order, adminRemark string, now time.Time) {
	order.Status = models.OrderStatusDelivered
	order.DeliveredAt = &now
	if adminRemark != "" {
		order.AdminRemark = adminRemark
	}
}

func (s *OrderService) deliverOrder(order *models.Order, adminRemark, rechargeRemark string) error {
	if err := s.deliverOrderTransaction(order, adminRemark, rechargeRemark); err != nil {
		kit.Logger.Error("订单发货失败",
			zap.String("order_no", order.OrderID),
			zap.String("app_id", order.AppID),
			zap.Error(err))
		return err
	}

	// 清除订单统计缓存
	s.ClearOrderStatsCache(order.AppID)
	if order.UserID != "" {
		refreshSessionAuthUserCache(s.db, order.AppID, order.UserID)
	}
	logOrderDeliverySuccess(order)

	return nil
}

// deliverOrderTransaction 在单个事务内校验并发货订单，成功后同步交出已发货订单快照。
func (s *OrderService) deliverOrderTransaction(order *models.Order, adminRemark, rechargeRemark string) error {
	if isManagedShopOrder(order) {
		return ErrShopOrderFulfillmentRequired
	}
	if canDeliver, msg := s.CanDeliver(order); !canDeliver {
		return fmt.Errorf("%s", msg)
	}

	now := time.Now()
	var deliveredOrder models.Order
	err := s.db.Transaction(func(tx *gorm.DB) error {
		return s.updateOrderDeliveryState(tx, order, &deliveredOrder, adminRemark, rechargeRemark, now)
	})
	if err != nil {
		return err
	}
	*order = deliveredOrder

	order.Status = models.OrderStatusDelivered
	order.DeliveredAt = &now
	if adminRemark != "" {
		order.AdminRemark = adminRemark
	}
	return nil
}

// updateOrderDeliveryState 在发货事务内校验、充值并更新订单与任务状态。
func (s *OrderService) updateOrderDeliveryState(tx *gorm.DB, order *models.Order, deliveredOrder *models.Order, adminRemark, rechargeRemark string, now time.Time) error {
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", order.OrderID).First(deliveredOrder).Error; err != nil {
		return err
	}
	if isManagedShopOrder(deliveredOrder) {
		return ErrShopOrderFulfillmentRequired
	}
	if canDeliver, msg := s.CanDeliver(deliveredOrder); !canDeliver {
		return fmt.Errorf("%s", msg)
	}
	if deliveredOrder.UserID != "" {
		if err := s.rechargeUserFromOrderTx(tx, deliveredOrder, rechargeRemark); err != nil {
			kit.Logger.Error("订单发货：用户充值失败",
				zap.String("order_no", deliveredOrder.OrderID),
				zap.String("user_id", deliveredOrder.UserID),
				zap.Error(err))
			return err
		}
	}

	updates := map[string]interface{}{
		"status":       models.OrderStatusDelivered,
		"delivered_at": now,
	}
	if adminRemark != "" {
		updates["admin_remark"] = adminRemark
	}

	result := tx.Model(&models.Order{}).
		Where(orderServiceOrderStatusScope, deliveredOrder.OrderID, models.OrderStatusPaid).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("订单状态已变化，无法发货")
	}
	return nil
}

// logOrderDeliverySuccess 记录发货成功的日志。
func logOrderDeliverySuccess(order *models.Order) {
	if order.UserID == "" {
		kit.Logger.Info("匿名订单发货成功",
			zap.String("order_no", order.OrderID),
			zap.String("app_id", order.AppID))
	} else {
		kit.Logger.Info("订单发货成功",
			zap.String("order_no", order.OrderID),
			zap.String("app_id", order.AppID),
			zap.String("user_id", order.UserID),
			zap.String("username", order.Username),
			zap.Int("time_value", order.TimeValue),
			zap.Int("points_value", order.PointsValue))
	}
}

// RechargeUserFromOrder 为用户充值订单对应的余额并写入余额日志。
func (s *OrderService) RechargeUserFromOrder(order *models.Order, remark string) error {
	// Keep the exported compatibility entry point atomic: a caller must move
	// the order from paid to delivered in the same transaction as the ledger
	// mutation. This prevents an independent recharge from minting entitlement.
	if remark == "" {
		remark = "订单充值"
	}
	return s.deliverOrder(order, "", remark)
}

func (s *OrderService) rechargeUserFromOrderTx(tx *gorm.DB, order *models.Order, remark string) error {
	var user models.LicenseUser
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND app_id = ?", order.UserID, order.AppID).First(&user).Error; err != nil {
		return err
	}
	if _, _, err := NormalizeProductEntitlements(order.ProductType, order.IsPermanent, order.IsUnlimitedPoints, order.TimeValue, order.PointsValue); err != nil {
		return err
	}
	if order.TimeValue < 0 || order.PointsValue < 0 {
		return ErrInvalidProductCardContract
	}
	beforeTime := user.BalanceTime
	beforePoints := user.BalancePoints
	afterTime, overflow := addIntWithoutOverflow(beforeTime, order.TimeValue)
	if overflow {
		return ErrInvalidProductCardContract
	}
	afterPoints, overflow := addIntWithoutOverflow(beforePoints, order.PointsValue)
	if overflow {
		return ErrInvalidProductCardContract
	}
	updates := map[string]interface{}{
		"balance_time":   afterTime,
		"balance_points": afterPoints,
	}
	if order.IsPermanent {
		updates["is_permanent"] = true
		if user.Status == models.UserStatusExpired {
			updates["status"] = models.UserStatusActive
			user.Status = models.UserStatusActive
		}
		user.IsPermanent = true
	}
	if order.IsUnlimitedPoints {
		updates["is_unlimited_points"] = true
		if user.Status == models.UserStatusExpired {
			updates["status"] = models.UserStatusActive
			user.Status = models.UserStatusActive
		}
		user.IsUnlimitedPoints = true
	}
	if err := tx.Model(&user).Updates(updates).Error; err != nil {
		return err
	}

	balanceLog := models.BalanceLog{
		UserID:        user.UserID,
		AppID:         order.AppID,
		LicenseUserID: user.UserID,
		Username:      user.Username,
		Type:          models.BalanceLogTypeRecharge,
		TimeChange:    order.TimeValue,
		PointsChange:  order.PointsValue,
		BeforeTime:    beforeTime,
		BeforePoints:  beforePoints,
		AfterTime:     afterTime,
		AfterPoints:   afterPoints,
		RelatedType:   "order",
		RelatedID:     order.OrderID,
		Remark:        remark,
	}
	return tx.Create(&balanceLog).Error
}

// UpdateOrderStatus 更新订单状态
func (s *OrderService) UpdateOrderStatus(order *models.Order, newStatus, adminRemark string) error {
	if isManagedShopOrder(order) {
		return ErrShopOrderStateManaged
	}
	if isRefundWorkflowStatus(order.Status) || isRefundWorkflowStatus(newStatus) {
		return ErrRefundSettlementRequired
	}
	transition := s.ValidateStatusTransition(order.Status, newStatus)
	if !transition.Valid {
		return errors.New(transition.Message)
	}
	updates := map[string]interface{}{
		"status": newStatus,
	}
	if adminRemark != "" {
		updates["admin_remark"] = adminRemark
	}

	// 添加时间戳
	timestampUpdates := s.GetStatusTimestampUpdates(newStatus)
	for k, v := range timestampUpdates {
		updates[k] = v
	}

	if err := s.UpdateOrderWithExpectedStatus(order, order.Status, updates); err != nil {
		kit.Logger.Error("更新订单状态失败",
			zap.String("order_no", order.OrderID),
			zap.String("old_status", order.Status),
			zap.String("new_status", newStatus),
			zap.Error(err))
		return err
	}

	kit.Logger.Info("更新订单状态成功",
		zap.String("order_no", order.OrderID),
		zap.String("old_status", order.Status),
		zap.String("new_status", newStatus))

	return nil
}

func isRefundWorkflowStatus(status string) bool {
	switch status {
	case models.OrderStatusRefunding, models.OrderStatusRefunded, models.OrderStatusRefundFailed:
		return true
	default:
		return false
	}
}

// GetOrderByID 根据ID获取订单
func (s *OrderService) GetOrderByID(orderID string) (*models.Order, error) {
	var order models.Order
	if err := s.db.Where(orderServiceOrderIDScope, orderID).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

// FindProduct 按商品 ID 查询商品。
func (s *OrderService) FindProduct(productID string) (*models.Product, error) {
	var product models.Product
	if err := s.db.Where("product_id = ?", productID).First(&product).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

// FindProductForApp 按应用 ID 和商品 ID 查询商品。
func (s *OrderService) FindProductForApp(appID, productID string) (*models.Product, error) {
	var product models.Product
	if err := s.db.Where("app_id = ? AND product_id = ?", appID, productID).First(&product).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

// FindLicenseUser 按授权用户 ID 查询用户。
func (s *OrderService) FindLicenseUser(userID string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where(serviceUserIDScope, userID).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// FindLicenseUserForApp 按应用 ID 和授权用户 ID 查询用户。
func (s *OrderService) FindLicenseUserForApp(appID, userID string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where(serviceAppUserScope, appID, userID).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// CreateOrder 创建订单。
func (s *OrderService) CreateOrder(order *models.Order) error {
	if order == nil {
		return errors.New("order is required")
	}
	status, err := NormalizeManualOrderStatus(order.Status)
	if err != nil {
		return err
	}
	if hasManualOrderControlledFacts(order) {
		return ErrManualOrderTimestamps
	}
	if err := PrepareOrderCardContract(order); err != nil {
		return err
	}
	order.Status = status
	if err := createOrderWithRetry(s.db, order); err != nil {
		return err
	}
	s.ClearOrderStatsCache(order.AppID)
	return nil
}

func hasManualOrderControlledFacts(order *models.Order) bool {
	if order == nil {
		return false
	}
	return order.PaidAt != nil || order.PaidAtUnixMS != nil ||
		order.DeliveredAt != nil || order.CompletedAt != nil || order.RefundedAt != nil || order.CancelledAt != nil ||
		order.PaymentChannelID != nil || strings.TrimSpace(order.PaymentNo) != "" ||
		order.ShopContractVersion != 0 || order.ExpiresAt != nil ||
		strings.TrimSpace(order.PaymentProvider) != "" || strings.TrimSpace(order.PaymentChannelSnapshotEncrypted) != "" ||
		strings.TrimSpace(order.PaymentChannelSnapshotFingerprint) != "" || strings.TrimSpace(order.CancelReason) != "" ||
		strings.TrimSpace(order.PaymentInitStatus) != "" || strings.TrimSpace(order.PaymentPayloadEncrypted) != "" ||
		order.PaymentInitAttempts != 0 || order.PaymentNextCheckAt != nil || strings.TrimSpace(order.PaymentClaimToken) != "" ||
		order.PaymentClaimedAt != nil || order.PaymentClaimExpiresAt != nil || strings.TrimSpace(order.PaymentInitError) != "" ||
		order.LifecycleFence != 0
}

// FindApp 按应用 ID 查询应用。
func (s *OrderService) FindApp(appID string) (*models.App, error) {
	var app models.App
	if err := s.db.Where(serviceAppIDScope, appID).First(&app).Error; err != nil {
		return nil, err
	}
	return &app, nil
}

// UpdateOrder 更新订单字段。
func (s *OrderService) UpdateOrder(order *models.Order, updates map[string]interface{}) error {
	if isManagedShopOrder(order) && hasShopControlledStatusUpdate(updates) {
		return ErrShopOrderStateManaged
	}
	result := s.db.Model(order).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		s.ClearOrderStatsCache(order.AppID)
	}
	return nil
}

// UpdateOrderWithExpectedStatus updates an order only if its current status matches expectedStatus.
func (s *OrderService) UpdateOrderWithExpectedStatus(order *models.Order, expectedStatus string, updates map[string]interface{}) error {
	if isManagedShopOrder(order) && hasShopControlledStatusUpdate(updates) {
		return ErrShopOrderStateManaged
	}
	result := s.db.Model(&models.Order{}).
		Where(orderServiceOrderStatusScope, order.OrderID, expectedStatus).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrOrderStatusChanged
	}
	s.ClearOrderStatsCache(order.AppID)
	return nil
}

// UpdateOrderRemark 更新订单管理备注。
func (s *OrderService) UpdateOrderRemark(order *models.Order, remark string) error {
	return s.db.Model(order).Update("admin_remark", remark).Error
}

// DeleteOrder 删除订单。
func (s *OrderService) DeleteOrder(order *models.Order) error {
	if isManagedShopOrder(order) {
		return ErrShopOrderDeletionForbidden
	}
	result := s.db.Delete(order)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		s.ClearOrderStatsCache(order.AppID)
	}
	return nil
}

// CanDeliver 检查订单是否可以发货
func (s *OrderService) CanDeliver(order *models.Order) (bool, string) {
	if order.Status != models.OrderStatusPaid {
		return false, "只能发货已支付的订单"
	}
	return true, ""
}

// ClearOrderStatsCache 清除订单统计缓存
func (s *OrderService) ClearOrderStatsCache(appID string) {
	if err := core.CacheDelete(fmt.Sprintf("order_stats:%s", appID)); err != nil {
		if kit.Logger != nil {
			kit.Logger.Warn("failed to invalidate order statistics cache", zap.Error(err))
		}
	}
	if err := core.CacheDeleteByPattern("order_stats:scope:*"); err != nil {
		if kit.Logger != nil {
			kit.Logger.Warn("failed to invalidate scoped order statistics cache", zap.Error(err))
		}
	}
}

func (s *OrderService) orderAppIDWithStatus(orderID, status string) (string, bool, error) {
	var order models.Order
	result := s.db.Select("app_id").
		Where(orderServiceOrderStatusScope, orderID, status).
		First(&order)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if result.Error != nil {
		return "", false, result.Error
	}
	return order.AppID, true, nil
}

func (s *OrderService) applyAdminOrderFilters(query *gorm.DB, params AdminOrderListParams) *gorm.DB {
	if params.Status != "" && params.Status != "all" {
		query = query.Where(serviceStatusScope, params.Status)
	}
	if params.PaymentMethod != "" && params.PaymentMethod != "all" {
		query = query.Where("payment_method = ?", params.PaymentMethod)
	}
	if params.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(params.Keyword)
		if keyword != "" {
			query = query.Where("order_no LIKE ? OR username LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	if params.StartDate != "" {
		if t, err := time.Parse("2006-01-02", params.StartDate); err == nil {
			query = query.Where("created_at >= ?", t)
		}
	}
	if params.EndDate != "" {
		if t, err := time.Parse("2006-01-02", params.EndDate); err == nil {
			nextDay := t.AddDate(0, 0, 1)
			query = query.Where("created_at < ?", nextDay)
		}
	}
	return query
}
