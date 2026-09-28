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
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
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

var ErrOrderStatusChanged = errors.New("order status changed")

const (
	orderServiceOrderIDScope     = "order_id = ?"
	orderServiceAppStatusScope   = "app_id IN ? AND status = ?"
	orderServiceOrderStatusScope = serviceOrderIDStatusScope
)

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

// GetOrderByID 根据ID获取订单
func (s *OrderService) GetOrderByID(orderID string) (*models.Order, error) {
	var order models.Order
	if err := s.db.Where(orderServiceOrderIDScope, orderID).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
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
