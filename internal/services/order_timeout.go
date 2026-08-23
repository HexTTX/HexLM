/******************************************************************************
 *  File: internal/services/order_timeout.go
 *  Description: Business service for order, providing OrderTimeoutScheduler and related types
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

	"gorm.io/gorm"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
)

// 订单相关错误
var (
	ErrOrderNotFound = errors.New("order not found")
)

const (
	// DefaultOrderExpireDuration 默认订单过期时间
	DefaultOrderExpireDuration = 15 * time.Minute
	// OrderExpireCheckInterval 订单过期检查间隔
	OrderExpireCheckInterval = 30 * time.Second
	// OrderExpireBatchSize 每批次处理的订单数量
	OrderExpireBatchSize = 100
)

// OrderTimeoutScheduler 订单超时调度器
type OrderTimeoutScheduler struct {
	ticker   *time.Ticker
	stopChan chan struct{}
}

// OrderTimeoutService 管理订单超时与取消 DB 访问。
type OrderTimeoutService struct {
	db *gorm.DB
}

// NewOrderTimeoutService 创建订单超时服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewOrderTimeoutService(db ...*gorm.DB) *OrderTimeoutService {
	return &OrderTimeoutService{db: selectServiceDB(db...)}
}

// WithContext returns an immutable request-scoped service instance.
func (s *OrderTimeoutService) WithContext(ctx context.Context) *OrderTimeoutService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// StartOrderTimeoutScheduler 启动订单超时调度器
func StartOrderTimeoutScheduler() {
	scheduler := &OrderTimeoutScheduler{
		ticker:   time.NewTicker(OrderExpireCheckInterval),
		stopChan: make(chan struct{}),
	}
	if !serviceSchedulerWaits.begin("order_timeout", func() { close(scheduler.stopChan) }) {
		kit.SugaredLogger.Warn("order timeout scheduler already running")
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish("order_timeout")
		scheduler.run()
	}()
	kit.SugaredLogger.Info("order timeout scheduler started, interval: %v", OrderExpireCheckInterval)
}

// StopOrderTimeoutScheduler 停止订单超时调度器
func StopOrderTimeoutScheduler() {
	serviceSchedulerWaits.stop("order_timeout")
	kit.SugaredLogger.Info("order timeout scheduler stopped")
}

func WaitOrderTimeoutScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait("order_timeout", ctx)
}

// run 运行调度器
func (s *OrderTimeoutScheduler) run() {
	defer func() {
		// recover 防止 panic 让订单超时取消永久停摆且无人察觉
		if r := recover(); r != nil {
			kit.SugaredLogger.Error("order timeout scheduler panicked: %v", r)
			alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
				"scheduler_panic:order_timeout",
				"订单超时调度器崩溃",
				fmt.Sprintf("订单超时调度器 goroutine panic，已停止，pending 订单将堆积，需运维介入: %v", r),
			)
		}
		s.ticker.Stop()
	}()

	for {
		select {
		case <-s.ticker.C:
			select {
			case <-s.stopChan:
				return
			default:
			}
			if err := ExpirePendingOrders(); err != nil {
				kit.SugaredLogger.Error("failed to expire pending orders: %v", err)
			}
		case <-s.stopChan:
			return
		}
	}
}

// ExpirePendingOrders 处理过期订单
func ExpirePendingOrders() error {
	return NewOrderTimeoutService().ExpirePendingOrders()
}

// ExpirePendingOrders 处理过期订单。
func (s *OrderTimeoutService) ExpirePendingOrders() error {
	now := time.Now()
	shopNow := now.UTC()
	expireThreshold := now.Add(-DefaultOrderExpireDuration)

	// Contract shop orders persist one authoritative expiry. Legacy shop orders
	// with NULL expiry are deliberately left to the evidence-gated migration
	// scan instead of being treated as immediately or implicitly expired.
	var orders []models.Order
	result := s.db.Where(`status = ? AND (
		(source = ? AND shop_contract_version > 0 AND expires_at IS NOT NULL AND expires_at <= ?)
		OR (COALESCE(source, '') <> ? AND created_at < ?)
	)`, models.OrderStatusPending, "shop", shopNow, "shop", expireThreshold).
		Limit(OrderExpireBatchSize).
		Order("created_at ASC, order_id ASC").
		Find(&orders)

	if result.Error != nil {
		return result.Error
	}

	if len(orders) == 0 {
		return nil
	}

	kit.SugaredLogger.Info("found %d expired orders to process", len(orders))

	// 逐个处理订单（使用 CAS 更新保证幂等）
	successCount := 0
	var processingErr error
	for _, order := range orders {
		if err := s.expireOrder(&order); err != nil {
			kit.SugaredLogger.Error("failed to expire order %s: %v", order.OrderNo, err)
			processingErr = errors.Join(processingErr, fmt.Errorf("expire order %s: %w", order.OrderNo, err))
		} else {
			successCount++
		}
	}

	if successCount > 0 {
		kit.SugaredLogger.Info("successfully expired %d orders", successCount)
	}

	return processingErr
}

// expireOrder 将单个订单标记为过期
func (s *OrderTimeoutService) expireOrder(order *models.Order) error {
	if requiresAuthoritativeShopExpiryReconciliation(order) {
		return s.reconcileExpiredManagedShopOrder(order)
	}
	changed, err := s.expireRegularOrder(order)
	if err != nil {
		return err
	}
	if changed {
		NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
		if hasReservedOrderProductStock(order) {
			invalidateScopedProductListCache()
		}
	}
	return nil
}

func (s *OrderTimeoutService) reconcileExpiredManagedShopOrder(order *models.Order) error {
	result := NewReconciliationService(s.db).reconcileOrderWithMode(order, false)
	if result.Action == "fixed" {
		return nil
	}
	message := strings.TrimSpace(result.Message)
	if message == "" {
		message = "no state-changing reconciliation outcome"
	}
	return fmt.Errorf("reconcile expired managed shop order: action=%q: %s", result.Action, message)
}

func (s *OrderTimeoutService) expireRegularOrder(order *models.Order) (bool, error) {
	changed := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		result := tx.Model(&models.Order{}).
			Where("order_id = ? AND status = ?", order.OrderID, models.OrderStatusPending).
			Updates(map[string]interface{}{
				"status":       models.OrderStatusCancelled,
				"cancelled_at": now,
				"remark":       "订单超时自动取消",
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		changed = true
		return s.releaseExpiredOrderReservations(tx, order, now)
	})
	return changed, err
}

func (s *OrderTimeoutService) releaseExpiredOrderReservations(tx *gorm.DB, order *models.Order, now time.Time) error {
	if order.Source == "shop" {
		if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, order, now); err != nil {
			return err
		}
	}
	if err := releaseReservedOrderProductStock(tx, order); err != nil {
		return err
	}
	kit.SugaredLogger.Info("order %s expired and cancelled", order.OrderNo)
	return nil
}

// CancelOrder 取消订单。
func (s *OrderTimeoutService) CancelOrder(orderID string, reason string) error {
	order, err := s.findOrderForCancellation(orderID)
	if err != nil {
		return err
	}
	if order == nil {
		return nil
	}

	changed, err := s.cancelPendingOrder(order, orderID, reason)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	s.clearCancellationCaches(order)
	return nil
}

func (s *OrderTimeoutService) findOrderForCancellation(orderID string) (*models.Order, error) {
	var order models.Order
	err := s.db.Model(&models.Order{}).
		Select("order_id", "app_id", "product_id", "quantity", "source", "shop_contract_version").
		Where("order_id = ?", orderID).
		First(&order).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func (s *OrderTimeoutService) cancelPendingOrder(order *models.Order, orderID, reason string) (bool, error) {
	changed := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		changed, err = s.cancelPendingOrderInTransaction(tx, order, orderID, reason)
		return err
	})
	return changed, err
}

func (s *OrderTimeoutService) cancelPendingOrderInTransaction(tx *gorm.DB, order *models.Order, orderID, reason string) (bool, error) {
	if isManagedShopOrder(order) {
		return false, ErrShopOrderStateManaged
	}
	now := time.Now()
	result := tx.Model(&models.Order{}).
		Where("order_id = ? AND status = ?", orderID, models.OrderStatusPending).
		Updates(map[string]interface{}{
			"status":       models.OrderStatusCancelled,
			"cancelled_at": now,
			"remark":       reason,
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}
	if order.Source == "shop" {
		if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, order, now); err != nil {
			return false, err
		}
	}
	if err := releaseReservedOrderProductStock(tx, order); err != nil {
		return false, err
	}
	return true, nil
}

func (s *OrderTimeoutService) clearCancellationCaches(order *models.Order) {
	NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	if hasReservedOrderProductStock(order) {
		invalidateScopedProductListCache()
	}
}

// CancelOrderByUser 用户取消订单。
func (s *OrderTimeoutService) CancelOrderByUser(orderID, userID string) error {
	order, err := s.findPendingOrderForUserCancellation(orderID, userID)
	if err != nil {
		return err
	}

	changed, err := s.cancelPendingOrderByUser(order, orderID, userID)
	if err != nil {
		return err
	}
	if !changed {
		return ErrOrderNotFound
	}
	s.clearCancellationCaches(order)
	return nil
}

func (s *OrderTimeoutService) findPendingOrderForUserCancellation(orderID, userID string) (*models.Order, error) {
	var order models.Order
	err := s.db.Model(&models.Order{}).
		Select("order_id", "app_id", "product_id", "quantity", "source", "shop_contract_version").
		Where("order_id = ? AND user_id = ? AND status = ?", orderID, userID, models.OrderStatusPending).
		First(&order).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrOrderNotFound
	}
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func (s *OrderTimeoutService) cancelPendingOrderByUser(order *models.Order, orderID, userID string) (bool, error) {
	changed := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		changed, err = s.cancelPendingOrderByUserInTransaction(tx, order, orderID, userID)
		return err
	})
	return changed, err
}

func (s *OrderTimeoutService) cancelPendingOrderByUserInTransaction(tx *gorm.DB, order *models.Order, orderID, userID string) (bool, error) {
	if isManagedShopOrder(order) {
		return false, ErrShopOrderStateManaged
	}
	now := time.Now()
	result := tx.Model(&models.Order{}).
		Where("order_id = ? AND user_id = ? AND status = ?", orderID, userID, models.OrderStatusPending).
		Updates(map[string]interface{}{
			"status":       models.OrderStatusCancelled,
			"cancelled_at": now,
			"remark":       "用户取消",
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}
	if order.Source == "shop" {
		if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, order, now); err != nil {
			return false, err
		}
	}
	if err := releaseReservedOrderProductStock(tx, order); err != nil {
		return false, err
	}
	return true, nil
}

func hasReservedOrderProductStock(order *models.Order) bool {
	return order.Source == "shop" && order.ProductID != ""
}

func releaseReservedOrderProductStock(tx *gorm.DB, order *models.Order) error {
	if !hasReservedOrderProductStock(order) {
		return nil
	}
	return releaseReservedProductStock(tx, &models.Product{
		ProductID: order.ProductID,
		AppID:     order.AppID,
	}, normalizeOrderQuantity(order.Quantity))
}
