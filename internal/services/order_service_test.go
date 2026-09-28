/******************************************************************************
 *  File: internal/services/order_service_test.go
 *  Description: Unit tests for order_service module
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
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupOrderServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Order{}, &models.Product{}, &models.LicenseUser{}, &models.BalanceLog{}))
	return db
}

func TestOrderServiceListOwnedAppIDs(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	require.NoError(t, db.Create(&models.App{AppID: "app-1", UserID: "owner-1", Name: "A"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-2", UserID: "owner-1", Name: "B"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-3", UserID: "owner-2", Name: "C"}).Error)

	appIDs, err := service.ListOwnedAppIDs("owner-1")
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"app-1", "app-2"}, appIDs)
}

func TestOrderServiceListOrdersFiltersAndPaginates(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	orders := []models.Order{
		{OrderID: "order-1", OrderNo: "ORD-ALPHA-1", AppID: "app-1", Username: "alpha", Status: models.OrderStatusPaid, PaymentMethod: models.PaymentMethodAlipay, CreatedAt: now.Add(-time.Hour)},
		{OrderID: "order-2", OrderNo: "ORD-ALPHA-2", AppID: "app-1", Username: "alpha-new", Status: models.OrderStatusPaid, PaymentMethod: models.PaymentMethodAlipay, CreatedAt: now},
		{OrderID: "order-3", OrderNo: "ORD-BETA-1", AppID: "app-1", Username: "beta", Status: models.OrderStatusPaid, PaymentMethod: models.PaymentMethodAlipay, CreatedAt: now.Add(time.Hour)},
		{OrderID: "order-4", OrderNo: "ORD-OTHER-STATUS", AppID: "app-1", Username: "alpha", Status: models.OrderStatusPending, PaymentMethod: models.PaymentMethodAlipay, CreatedAt: now.Add(2 * time.Hour)},
		{OrderID: "order-5", OrderNo: "ORD-OTHER-PAY", AppID: "app-1", Username: "alpha", Status: models.OrderStatusPaid, PaymentMethod: models.PaymentMethodWechat, CreatedAt: now.Add(3 * time.Hour)},
		{OrderID: "order-6", OrderNo: "ORD-OTHER-APP", AppID: "app-2", Username: "alpha", Status: models.OrderStatusPaid, PaymentMethod: models.PaymentMethodAlipay, CreatedAt: now.Add(4 * time.Hour)},
		{OrderID: "order-end-fraction", OrderNo: "ORD-END-FRACTION", AppID: "app-1", Username: "alpha-fraction", Status: models.OrderStatusPaid, PaymentMethod: models.PaymentMethodAlipay, CreatedAt: time.Date(2026, 5, 15, 23, 59, 59, 500000000, time.UTC)},
	}
	for _, order := range orders {
		require.NoError(t, db.Create(&order).Error)
	}

	result, total, err := service.ListOrders(AdminOrderListParams{
		AppIDs:        []string{"app-1"},
		Status:        models.OrderStatusPaid,
		PaymentMethod: models.PaymentMethodAlipay,
		Keyword:       "ALPHA",
		StartDate:     "2026-05-15",
		EndDate:       "2026-05-15",
		Page:          1,
		PageSize:      1,
	})
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, result, 1)
	require.Equal(t, "order-end-fraction", result[0].OrderID)

	empty, total, err := service.ListOrders(AdminOrderListParams{AppIDs: nil, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Empty(t, empty)
}

func TestOrderServiceGetOrderStats(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	today := time.Date(2026, 5, 15, 0, 0, 0, 0, time.UTC)
	orders := []models.Order{
		{OrderID: "order-pending", OrderNo: "ORD-PENDING", AppID: "app-1", Status: models.OrderStatusPending, TotalAmount: 10, CreatedAt: today},
		{OrderID: "order-paid", OrderNo: "ORD-PAID", AppID: "app-1", Status: models.OrderStatusPaid, TotalAmount: 20, CreatedAt: today},
		{OrderID: "order-completed-today", OrderNo: "ORD-COMP-TODAY", AppID: "app-1", Status: models.OrderStatusCompleted, TotalAmount: 30, CreatedAt: today.Add(time.Hour)},
		{OrderID: "order-completed-old", OrderNo: "ORD-COMP-OLD", AppID: "app-1", Status: models.OrderStatusCompleted, TotalAmount: 40, CreatedAt: today.Add(-time.Hour)},
		{OrderID: "order-refunded", OrderNo: "ORD-REFUNDED", AppID: "app-1", Status: models.OrderStatusRefunded, TotalAmount: 50, CreatedAt: today},
		{OrderID: "order-cancelled", OrderNo: "ORD-CANCELLED", AppID: "app-1", Status: models.OrderStatusCancelled, TotalAmount: 60, CreatedAt: today},
		{OrderID: "order-other-app", OrderNo: "ORD-OTHER", AppID: "app-2", Status: models.OrderStatusCompleted, TotalAmount: 70, CreatedAt: today},
	}
	for _, order := range orders {
		require.NoError(t, db.Create(&order).Error)
	}

	stats, err := service.GetOrderStats([]string{"app-1"}, today)
	require.NoError(t, err)
	require.Equal(t, int64(6), stats.Total)
	require.Equal(t, int64(1), stats.Pending)
	require.Equal(t, int64(1), stats.Paid)
	require.Equal(t, int64(2), stats.Completed)
	require.Equal(t, int64(1), stats.Refunded)
	require.Equal(t, int64(1), stats.Cancelled)
	require.Equal(t, 70.0, stats.TotalAmount)
	require.Equal(t, int64(1), stats.TodayCount)
	require.Equal(t, 30.0, stats.TodayAmount)
}

func TestOrderServiceLookupAndRemark(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	order := &models.Order{OrderID: "order-remark", OrderNo: "ORD-REMARK", AppID: "app-1", ProductName: "Month", Status: models.OrderStatusPending, TotalAmount: 19.9}
	require.NoError(t, db.Create(order).Error)

	stored, err := service.GetOrderByID(order.OrderID)
	require.NoError(t, err)
	require.Equal(t, "Month", stored.ProductName)

	require.NoError(t, service.UpdateOrderRemark(stored, "checked"))
	stored, err = service.GetOrderByID(order.OrderID)
	require.NoError(t, err)
	require.Equal(t, "checked", stored.AdminRemark)
}

func TestOrderServiceDeleteOrder(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	order := &models.Order{OrderID: "order-1", OrderNo: "ORD-1", AppID: "app-1", Status: models.OrderStatusCancelled}
	require.NoError(t, db.Create(order).Error)

	require.NoError(t, service.DeleteOrder(order))
	_, err := service.GetOrderByID("order-1")
	require.Error(t, err)
}

func TestAPI006ClearOrderStatsCacheInvalidatesScopedStatsCache(t *testing.T) {
	service := NewOrderService(setupOrderServiceTestDB(t))
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldGlobalCache })
	core.InitMemoryCache()

	require.NoError(t, core.MemoryCacheSet("order_stats:api006-order-app", map[string]any{"total": 1}, time.Minute))
	require.NoError(t, core.MemoryCacheSet("order_stats:scope:api006-owner-scope", map[string]any{"total": 2}, time.Minute))

	service.ClearOrderStatsCache("api006-order-app")

	legacyExists, err := core.MemoryCacheExists("order_stats:api006-order-app")
	require.NoError(t, err)
	require.False(t, legacyExists)
	scopedExists, err := core.MemoryCacheExists("order_stats:scope:api006-owner-scope")
	require.NoError(t, err)
	require.False(t, scopedExists)
}

func TestAPI006DeleteOrderSkipsCacheInvalidationWhenNoRowChanges(t *testing.T) {
	service := NewOrderService(setupOrderServiceTestDB(t))
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldGlobalCache })
	core.InitMemoryCache()

	const appID = "api006-order-delete-missing-app"
	require.NoError(t, core.MemoryCacheSet("order_stats:"+appID, map[string]any{"total": 1}, time.Minute))
	require.NoError(t, core.MemoryCacheSet("order_stats:scope:api006-order-delete-missing", map[string]any{"total": 1}, time.Minute))

	require.NoError(t, service.DeleteOrder(&models.Order{OrderID: "api006-order-delete-missing", AppID: appID}))

	legacyExists, err := core.MemoryCacheExists("order_stats:" + appID)
	require.NoError(t, err)
	require.True(t, legacyExists)
	scopedExists, err := core.MemoryCacheExists("order_stats:scope:api006-order-delete-missing")
	require.NoError(t, err)
	require.True(t, scopedExists)
}
