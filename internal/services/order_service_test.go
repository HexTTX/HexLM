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
	"context"
	"errors"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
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

func TestOrderServiceCreateOrderLookupAndRemark(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	require.NoError(t, db.Create(&models.Product{
		ProductID:   "product-1",
		AppID:       "app-1",
		Name:        "Month",
		Type:        models.ProductTypeTime,
		TimeValue:   30,
		PointsValue: 7,
		Price:       19.9,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-1", AppID: "app-1", Username: "alice"}).Error)

	product, err := service.FindProduct("product-1")
	require.NoError(t, err)
	require.Equal(t, "Month", product.Name)

	user, err := service.FindLicenseUser("user-1")
	require.NoError(t, err)
	require.Equal(t, "alice", user.Username)

	order := &models.Order{AppID: "app-1", UserID: user.UserID, Username: user.Username, ProductID: product.ProductID, ProductName: product.Name, Status: models.OrderStatusPending, TotalAmount: 19.9}
	require.NoError(t, service.CreateOrder(order))
	require.NotEmpty(t, order.OrderID)

	stored, err := service.GetOrderByID(order.OrderID)
	require.NoError(t, err)
	require.Equal(t, "Month", stored.ProductName)

	require.NoError(t, service.UpdateOrderRemark(stored, "checked"))
	stored, err = service.GetOrderByID(order.OrderID)
	require.NoError(t, err)
	require.Equal(t, "checked", stored.AdminRemark)
}

func TestFUL023OrderServiceCreateOrderEnforcesPendingInitialStatus(t *testing.T) {
	statuses := []string{
		models.OrderStatusPaid,
		models.OrderStatusRecharging,
		models.OrderStatusDelivered,
		models.OrderStatusCompleted,
		models.OrderStatusRefunding,
		models.OrderStatusRefunded,
		models.OrderStatusRefundFailed,
		models.OrderStatusCancelled,
		"unknown",
	}

	for _, status := range statuses {
		t.Run(status, func(t *testing.T) {
			db := setupOrderServiceTestDB(t)
			service := NewOrderService(db)
			order := &models.Order{AppID: "app-1", Status: status}

			err := service.CreateOrder(order)

			require.ErrorIs(t, err, ErrManualOrderStatus)
			var orderCount int64
			require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
			require.Zero(t, orderCount)
		})
	}

	t.Run("empty status defaults to pending", func(t *testing.T) {
		db := setupOrderServiceTestDB(t)
		service := NewOrderService(db)
		order := &models.Order{AppID: "app-1"}

		require.NoError(t, service.CreateOrder(order))
		stored, err := service.GetOrderByID(order.OrderID)
		require.NoError(t, err)
		require.Equal(t, models.OrderStatusPending, stored.Status)
		require.Nil(t, stored.PaidAt)
		require.Nil(t, stored.DeliveredAt)
		require.Nil(t, stored.CompletedAt)
		require.Nil(t, stored.RefundedAt)
	})

	t.Run("rejects lifecycle timestamps", func(t *testing.T) {
		db := setupOrderServiceTestDB(t)
		service := NewOrderService(db)
		now := time.Now()
		order := &models.Order{AppID: "app-1", Status: models.OrderStatusPending, PaidAt: &now}

		require.ErrorIs(t, service.CreateOrder(order), ErrManualOrderTimestamps)
		var orderCount int64
		require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
		require.Zero(t, orderCount)
	})

	t.Run("rejects payment facts and initialization state", func(t *testing.T) {
		db := setupOrderServiceTestDB(t)
		service := NewOrderService(db)
		trade := "manual-trade"
		paidAtUnixMS := time.Now().UnixMilli()
		order := &models.Order{
			AppID: "app-1", Status: models.OrderStatusPending, PaymentNo: trade,
			PaidAtUnixMS: &paidAtUnixMS, PaymentInitStatus: "ready", PaymentInitAttempts: 1,
		}

		require.ErrorIs(t, service.CreateOrder(order), ErrManualOrderTimestamps)
		var orderCount int64
		require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
		require.Zero(t, orderCount)
	})

	t.Run("rejects permanent non-time orders", func(t *testing.T) {
		db := setupOrderServiceTestDB(t)
		service := NewOrderService(db)
		order := &models.Order{
			AppID:       "app-1",
			ProductType: models.ProductTypePoints,
			IsPermanent: true,
		}

		require.ErrorIs(t, service.CreateOrder(order), ErrPermanentEntitlementRequiresTimeProduct)
		var orderCount int64
		require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
		require.Zero(t, orderCount)
	})

	t.Run("allows combo permanent and canonicalizes its time value", func(t *testing.T) {
		db := setupOrderServiceTestDB(t)
		service := NewOrderService(db)
		order := &models.Order{
			AppID:       "app-combo-contract",
			ProductType: models.ProductTypeCombo,
			TimeValue:   120,
			PointsValue: 64,
			IsPermanent: true,
		}

		require.NoError(t, service.CreateOrder(order))
		require.Zero(t, order.TimeValue)
		require.Equal(t, 64, order.PointsValue)
	})

	t.Run("allows combo unlimited points and canonicalizes its points value", func(t *testing.T) {
		db := setupOrderServiceTestDB(t)
		service := NewOrderService(db)
		order := &models.Order{
			AppID:             "app-combo-unlimited-contract",
			ProductType:       models.ProductTypeCombo,
			TimeValue:         120,
			PointsValue:       64,
			IsUnlimitedPoints: true,
		}

		require.NoError(t, service.CreateOrder(order))
		require.Equal(t, 120, order.TimeValue)
		require.Zero(t, order.PointsValue)
	})

	t.Run("rejects an unbind entitlement without a product type", func(t *testing.T) {
		db := setupOrderServiceTestDB(t)
		service := NewOrderService(db)
		order := &models.Order{
			AppID:         "app-empty-product-contract",
			CardUsageType: models.CardUsageUnbind,
			UnbindQuota:   2,
		}

		require.ErrorIs(t, service.CreateOrder(order), ErrInvalidProductCardContract)
		var orderCount int64
		require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
		require.Zero(t, orderCount)
	})
}

func TestOrderServiceUpdateAndDeleteOrder(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	order := &models.Order{OrderID: "order-1", OrderNo: "ORD-1", AppID: "app-1", Status: models.OrderStatusPending}
	require.NoError(t, db.Create(order).Error)

	require.NoError(t, service.UpdateOrder(order, map[string]interface{}{"status": models.OrderStatusPaid}))
	updated, err := service.GetOrderByID("order-1")
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusPaid, updated.Status)

	require.NoError(t, service.UpdateOrderStatus(updated, models.OrderStatusCancelled, "stop"))
	updated, err = service.GetOrderByID("order-1")
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusCancelled, updated.Status)
	require.Equal(t, "stop", updated.AdminRemark)
	require.NotNil(t, updated.CancelledAt)

	require.NoError(t, service.DeleteOrder(updated))
	_, err = service.GetOrderByID("order-1")
	require.Error(t, err)
}

func TestFUL021OrderServiceRejectsRefundStatusMutation(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	order := &models.Order{OrderID: "order-refund-status", OrderNo: "ORD-REFUND-STATUS", AppID: "app-1", Status: models.OrderStatusPaid}
	require.NoError(t, db.Create(order).Error)

	err := service.UpdateOrderStatus(order, models.OrderStatusRefunded, "")
	require.ErrorIs(t, err, ErrRefundSettlementRequired)
	var stored models.Order
	require.NoError(t, db.First(&stored, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusPaid, stored.Status)
}

func TestOrderServiceUpdateOrderWithExpectedStatusRejectsStaleStatus(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	order := &models.Order{OrderID: "order-stale", OrderNo: "ORD-STALE", AppID: "app-1", Status: models.OrderStatusPaid}
	require.NoError(t, db.Create(order).Error)

	loaded, err := service.GetOrderByID("order-stale")
	require.NoError(t, err)
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", "order-stale").Update("status", models.OrderStatusDelivered).Error)

	err = service.UpdateOrderWithExpectedStatus(loaded, models.OrderStatusPaid, map[string]interface{}{"status": models.OrderStatusCancelled})
	require.True(t, errors.Is(err, ErrOrderStatusChanged))

	stored, err := service.GetOrderByID("order-stale")
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusDelivered, stored.Status)
}

func TestOrderServiceDeliverOrderAndRechargeUser(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-1", AppID: "app-1", Username: "alice", BalanceTime: 5, BalancePoints: 2}).Error)
	order := &models.Order{OrderID: "order-1", OrderNo: "ORD-1", AppID: "app-1", UserID: "user-1", Username: "alice", Status: models.OrderStatusPaid, TimeValue: 10, PointsValue: 3}
	require.NoError(t, db.Create(order).Error)

	require.NoError(t, service.DeliverOrder(order))

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user).Error)
	require.Equal(t, 15, user.BalanceTime)
	require.Equal(t, 5, user.BalancePoints)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_id = ?", "order-1").First(&balanceLog).Error)
	require.Equal(t, models.BalanceLogTypeRecharge, balanceLog.Type)
	require.Equal(t, 5, balanceLog.BeforeTime)
	require.Equal(t, 15, balanceLog.AfterTime)
	require.Equal(t, "订单充值", balanceLog.Remark)

	delivered, err := service.GetOrderByID("order-1")
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusDelivered, delivered.Status)
	require.NotNil(t, delivered.DeliveredAt)
}

func TestOrderServiceDeliverOrderGrantsPermanentTimeEntitlement(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	user := &models.LicenseUser{UserID: "user-permanent-order", AppID: "app-permanent-order", Username: "permanent_order", Status: models.UserStatusExpired}
	order := &models.Order{OrderID: "order-permanent", OrderNo: "ORD-PERMANENT", AppID: user.AppID, UserID: user.UserID, Username: user.Username, ProductType: models.ProductTypeTime, IsPermanent: true, Status: models.OrderStatusPaid}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(order).Error)

	require.NoError(t, service.DeliverOrder(order))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.True(t, storedUser.IsPermanent)
	require.Equal(t, models.UserStatusActive, storedUser.Status)
}

func TestOrderServiceDeliverOrderGrantsUnlimitedPointsEntitlement(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	user := &models.LicenseUser{UserID: "user-unlimited-order", AppID: "app-unlimited-order", Username: "unlimited_order", Status: models.UserStatusExpired}
	order := &models.Order{OrderID: "order-unlimited", OrderNo: "ORD-UNLIMITED", AppID: user.AppID, UserID: user.UserID, Username: user.Username, ProductType: models.ProductTypePoints, IsUnlimitedPoints: true, Status: models.OrderStatusPaid}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(order).Error)

	require.NoError(t, service.DeliverOrder(order))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.True(t, storedUser.IsUnlimitedPoints)
	require.Zero(t, storedUser.BalancePoints)
	require.Equal(t, models.UserStatusActive, storedUser.Status)
}

func TestOrderServiceDeliverOrderRollsBackWhenRechargeFails(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	order := &models.Order{OrderID: "order-missing-user", OrderNo: "ORD-MISSING", AppID: "app-1", UserID: "missing-user", Username: "ghost", Status: models.OrderStatusPaid, TimeValue: 10, PointsValue: 3}
	require.NoError(t, db.Create(order).Error)

	err := service.DeliverOrder(order)
	require.Error(t, err)

	stored, err := service.GetOrderByID("order-missing-user")
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusPaid, stored.Status)
	require.Nil(t, stored.DeliveredAt)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", "order-missing-user").Count(&balanceLogCount).Error)
	require.Zero(t, balanceLogCount)
}

func TestOrderServiceDeliverOrderRejectsNonPaidOrder(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	order := &models.Order{OrderID: "order-pending-deliver", OrderNo: "ORD-PENDING-DELIVER", AppID: "app-1", Status: models.OrderStatusPending}
	require.NoError(t, db.Create(order).Error)

	err := service.DeliverOrder(order)
	require.Error(t, err)
	require.Contains(t, err.Error(), "只能发货已支付的订单")

	stored, err := service.GetOrderByID("order-pending-deliver")
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusPending, stored.Status)
	require.Nil(t, stored.DeliveredAt)
}

func TestOrderServiceAutoDeliverPendingOrderCancelledContextLeavesNoState(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.OrderFulfillment{}))
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "auto-cancel-user", AppID: "auto-cancel-app", Username: "cancelled"}).Error)
	order := &models.Order{
		OrderID: "auto-cancel-order", OrderNo: "ORD-AUTO-CANCEL", AppID: "auto-cancel-app", UserID: "auto-cancel-user",
		Status: models.OrderStatusPending, TimeValue: 10, PointsValue: 3,
	}
	require.NoError(t, db.Create(order).Error)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := NewOrderService(db).WithContext(ctx).AutoDeliverPendingOrder(order, "")
	require.ErrorIs(t, err, context.Canceled)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPending, stored.Status)
	require.Nil(t, stored.PaidAt)
	require.Nil(t, stored.DeliveredAt)
	var fulfillmentCount int64
	require.NoError(t, db.Model(&models.OrderFulfillment{}).Where("order_id = ?", order.OrderID).Count(&fulfillmentCount).Error)
	require.Zero(t, fulfillmentCount)
}

func TestOrderServiceAutoDeliverPendingOrderExpiredContextLeavesNoState(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.OrderFulfillment{}))
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "auto-timeout-user", AppID: "auto-timeout-app", Username: "timedout"}).Error)
	order := &models.Order{
		OrderID: "auto-timeout-order", OrderNo: "ORD-AUTO-TIMEOUT", AppID: "auto-timeout-app", UserID: "auto-timeout-user",
		Status: models.OrderStatusPending, TimeValue: 10, PointsValue: 3,
	}
	require.NoError(t, db.Create(order).Error)

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	err := NewOrderService(db).WithContext(ctx).AutoDeliverPendingOrder(order, "")
	require.ErrorIs(t, err, context.DeadlineExceeded)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPending, stored.Status)
	require.Nil(t, stored.PaidAt)
	require.Nil(t, stored.DeliveredAt)
	var fulfillmentCount int64
	require.NoError(t, db.Model(&models.OrderFulfillment{}).Where("order_id = ?", order.OrderID).Count(&fulfillmentCount).Error)
	require.Zero(t, fulfillmentCount)
}

func TestOrderServiceRechargeUserFromOrderManualRemark(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-1", AppID: "app-1", Username: "alice", BalanceTime: 1, BalancePoints: 1}).Error)
	order := &models.Order{OrderID: "order-1", OrderNo: "ORD-1", AppID: "app-1", UserID: "user-1", Username: "alice", TimeValue: 2, PointsValue: 4, Status: models.OrderStatusPaid}
	require.NoError(t, db.Create(order).Error)

	require.NoError(t, service.RechargeUserFromOrder(order, "订单手动充值"))

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_id = ?", "order-1").First(&balanceLog).Error)
	require.Equal(t, "订单手动充值", balanceLog.Remark)
	require.Equal(t, 1, balanceLog.BeforeTime)
	require.Equal(t, 3, balanceLog.AfterTime)
	require.Equal(t, 1, balanceLog.BeforePoints)
	require.Equal(t, 5, balanceLog.AfterPoints)
}

func TestOrderServiceRechargeRejectsNegativeAndOverflowEntitlements(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	maxInt := int(^uint(0) >> 1)
	user := &models.LicenseUser{UserID: "user-invalid-entitlement", AppID: "app-invalid-entitlement", Username: "invalid", BalanceTime: maxInt}
	require.NoError(t, db.Create(user).Error)
	negative := &models.Order{OrderID: "order-negative-entitlement", OrderNo: "ORD-NEGATIVE", AppID: user.AppID, UserID: user.UserID, Status: models.OrderStatusPaid, TimeValue: -1}
	require.NoError(t, db.Create(negative).Error)
	require.Error(t, service.DeliverOrder(negative))
	overflow := &models.Order{OrderID: "order-overflow-entitlement", OrderNo: "ORD-OVERFLOW", AppID: user.AppID, UserID: user.UserID, Status: models.OrderStatusPaid, TimeValue: 1}
	require.NoError(t, db.Create(overflow).Error)
	require.Error(t, service.DeliverOrder(overflow))
	var stored models.LicenseUser
	require.NoError(t, db.First(&stored, "user_id = ?", user.UserID).Error)
	require.Equal(t, maxInt, stored.BalanceTime)
}

func TestFUL005OrderServiceRechargeRejectsCrossAppUser(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	service := NewOrderService(db)
	userB := models.LicenseUser{
		UserID:        "user-ful005-b",
		AppID:         "app-ful005-b",
		Username:      "ful005_user_b",
		BalanceTime:   17,
		BalancePoints: 4,
	}
	require.NoError(t, db.Create(&userB).Error)

	order := &models.Order{
		OrderID:     "order-ful005-cross-app",
		OrderNo:     "ORD-FUL005-CROSS-APP",
		AppID:       "app-ful005-a",
		UserID:      userB.UserID,
		Username:    userB.Username,
		TimeValue:   3,
		PointsValue: 2,
	}

	err := service.RechargeUserFromOrder(order, "FUL005 cross-app recharge")
	assert.Error(t, err)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", userB.UserID, userB.AppID).First(&storedUser).Error)
	assert.Equal(t, userB.BalanceTime, storedUser.BalanceTime)
	assert.Equal(t, userB.BalancePoints, storedUser.BalancePoints)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	assert.Zero(t, balanceLogCount)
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
