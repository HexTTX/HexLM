/******************************************************************************
 *  File: internal/services/order_timeout_test.go
 *  Description: Unit tests for order_timeout module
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
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func setupOrderTimeoutServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	previousLogger := kit.SugaredLogger
	kit.SugaredLogger = zap.NewNop().Sugar()
	t.Cleanup(func() {
		kit.SugaredLogger = previousLogger
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.Order{},
		&models.Product{},
		&models.PaymentLimitBucket{},
		&models.PaymentLimitReservation{},
	))
	return db
}

func TestOrderTimeoutServiceExpirePendingOrders(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	service := NewOrderTimeoutService(db)
	expiredAt := time.Now().Add(-DefaultOrderExpireDuration - time.Minute)
	activeAt := time.Now().Add(-DefaultOrderExpireDuration + time.Minute)
	orders := []models.Order{
		{OrderID: "order-expired-1", OrderNo: "ORDER-EXPIRED-1", AppID: "app-order-timeout", Status: models.OrderStatusPending, CreatedAt: expiredAt},
		{OrderID: "order-expired-2", OrderNo: "ORDER-EXPIRED-2", AppID: "app-order-timeout", Status: models.OrderStatusPending, CreatedAt: expiredAt.Add(-time.Minute)},
		{OrderID: "order-active", OrderNo: "ORDER-ACTIVE", AppID: "app-order-timeout", Status: models.OrderStatusPending, CreatedAt: activeAt},
		{OrderID: "order-paid", OrderNo: "ORDER-PAID", AppID: "app-order-timeout", Status: models.OrderStatusPaid, CreatedAt: expiredAt},
	}
	require.NoError(t, db.Create(&orders).Error)

	require.NoError(t, service.ExpirePendingOrders())

	var expired1 models.Order
	require.NoError(t, db.Where("order_id = ?", "order-expired-1").First(&expired1).Error)
	require.Equal(t, models.OrderStatusCancelled, expired1.Status)
	require.Equal(t, "订单超时自动取消", expired1.Remark)
	require.NotNil(t, expired1.CancelledAt)

	var expired2 models.Order
	require.NoError(t, db.Where("order_id = ?", "order-expired-2").First(&expired2).Error)
	require.Equal(t, models.OrderStatusCancelled, expired2.Status)
	require.NotNil(t, expired2.CancelledAt)

	var active models.Order
	require.NoError(t, db.Where("order_id = ?", "order-active").First(&active).Error)
	require.Equal(t, models.OrderStatusPending, active.Status)
	require.Nil(t, active.CancelledAt)

	var paid models.Order
	require.NoError(t, db.Where("order_id = ?", "order-paid").First(&paid).Error)
	require.Equal(t, models.OrderStatusPaid, paid.Status)
	require.Nil(t, paid.CancelledAt)
}

func TestOrderTimeoutServiceReturnsPerOrderFailuresAfterProcessingBatch(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	service := NewOrderTimeoutService(db)
	expiredAt := time.Now().UTC().Add(-time.Minute)
	failed := models.Order{
		OrderID: "order-timeout-failed", OrderNo: "ORDER-TIMEOUT-FAILED", AppID: "missing-app",
		Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPending, ExpiresAt: &expiredAt,
	}
	regular := models.Order{
		OrderID: "order-timeout-regular", OrderNo: "ORDER-TIMEOUT-REGULAR", AppID: "app-timeout-regular",
		Status: models.OrderStatusPending, CreatedAt: time.Now().Add(-DefaultOrderExpireDuration - time.Minute),
	}
	require.NoError(t, db.Create(&failed).Error)
	require.NoError(t, db.Create(&regular).Error)

	err := service.ExpirePendingOrders()
	require.Error(t, err)
	require.Contains(t, err.Error(), failed.OrderNo)

	var storedRegular models.Order
	require.NoError(t, db.Where("order_id = ?", regular.OrderID).First(&storedRegular).Error)
	require.Equal(t, models.OrderStatusCancelled, storedRegular.Status)
	var storedFailed models.Order
	require.NoError(t, db.Where("order_id = ?", failed.OrderID).First(&storedFailed).Error)
	require.Equal(t, models.OrderStatusPending, storedFailed.Status)
}

func TestOrderTimeoutServiceRejectsIgnoredManagedShopReconciliation(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewOrderTimeoutService(db)
	now := time.Now().UTC()
	claimExpiresAt := now.Add(time.Minute)
	app := &models.App{
		AppID: "managed-timeout-busy-app", UserID: "managed-timeout-busy-owner",
		Status: "active", LifecycleState: "active", LifecycleFence: 5,
		LifecycleClaimToken: "other-worker", LifecycleClaimExpiresAt: &claimExpiresAt,
	}
	require.NoError(t, db.Create(app).Error)
	channel := &models.PaymentChannel{ID: "managed-timeout-busy-channel", Code: "alipay", Name: "Managed Timeout Busy", Type: "online", Config: `{}`}
	expiredAt := now.Add(-time.Minute)
	order := &models.Order{
		OrderID: "managed-timeout-busy-order", OrderNo: "ORD-MANAGED-TIMEOUT-BUSY", AppID: app.AppID,
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now, ExpiresAt: &expiredAt, LifecycleFence: app.LifecycleFence,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	order.ExpiresAt = &expiredAt
	order.LifecycleFence = app.LifecycleFence
	require.NoError(t, db.Create(order).Error)

	err := service.reconcileExpiredManagedShopOrder(order)
	require.Error(t, err)
	require.Contains(t, err.Error(), `action="ignored"`)
	require.Contains(t, err.Error(), "not claimable")

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPending, stored.Status)
}

func TestOrderTimeoutServiceUsesPersistedShopExpiryInsteadOfCreatedAtThreshold(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	service := NewOrderTimeoutService(db)
	now := time.Now().UTC()
	futureExpiry := now.Add(10 * time.Minute)
	order := models.Order{
		OrderID: "order-shop-expiry-authoritative", OrderNo: "ORD-SHOP-EXPIRY-AUTHORITATIVE",
		AppID: "app-shop-expiry-authoritative", Source: "shop", ShopContractVersion: 1,
		Status: models.OrderStatusPending, PaymentInitStatus: "ready",
		CreatedAt: now.Add(-DefaultOrderExpireDuration - time.Minute), ExpiresAt: &futureExpiry,
	}
	require.NoError(t, db.Create(&order).Error)

	require.NoError(t, service.ExpirePendingOrders())

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPending, stored.Status)
	require.Nil(t, stored.CancelledAt)
}

func TestAuthoritativeShopExpiryReconciliationExcludesLegacyShopOrders(t *testing.T) {
	legacyOrder := &models.Order{Source: "shop"}
	managedOrder := &models.Order{Source: "shop", ShopContractVersion: 1}
	nonShopContractOrder := &models.Order{Source: "admin", ShopContractVersion: 1}

	require.False(t, requiresAuthoritativeShopExpiryReconciliation(nil))
	require.False(t, requiresAuthoritativeShopExpiryReconciliation(legacyOrder))
	require.True(t, requiresAuthoritativeShopExpiryReconciliation(managedOrder))
	require.False(t, requiresAuthoritativeShopExpiryReconciliation(nonShopContractOrder))
}

func TestScheduledOrderAndCloudPushQueriesUseCompositeIndexes(t *testing.T) {
	orderDB := setupOrderTimeoutServiceTestDB(t)
	var orderPlan []struct{ Detail string }
	require.NoError(t, orderDB.Raw(
		"EXPLAIN QUERY PLAN SELECT * FROM orders WHERE status = ? AND created_at < ? AND deleted_at IS NULL ORDER BY created_at ASC LIMIT 100",
		models.OrderStatusPending,
		time.Now(),
	).Scan(&orderPlan).Error)
	require.Contains(t, queryPlanDetails(orderPlan), "idx_orders_status_created_at")
	require.NotContains(t, queryPlanDetails(orderPlan), "USE TEMP B-TREE FOR ORDER BY")

	pushDB := setupCloudPushTestDB(t)
	var pushPlan []struct{ Detail string }
	require.NoError(t, pushDB.Raw(
		"EXPLAIN QUERY PLAN SELECT * FROM cloud_pushes WHERE status = ? AND scheduled_at IS NOT NULL AND scheduled_at <= ? AND deleted_at IS NULL ORDER BY scheduled_at ASC LIMIT 100",
		models.CloudPushStatusPending,
		time.Now(),
	).Scan(&pushPlan).Error)
	require.Contains(t, queryPlanDetails(pushPlan), "idx_cloud_pushes_status_scheduled_at")
	require.NotContains(t, queryPlanDetails(pushPlan), "USE TEMP B-TREE FOR ORDER BY")
}

func queryPlanDetails(plan []struct{ Detail string }) string {
	details := make([]string, 0, len(plan))
	for _, row := range plan {
		details = append(details, row.Detail)
	}
	return strings.Join(details, " ")
}

func TestFUL006LegacyShopTimeoutAndCancellationKeepUnverifiedReservations(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	service := NewOrderTimeoutService(db)
	expiredAt := time.Now().Add(-DefaultOrderExpireDuration - time.Minute)
	product := models.Product{
		ProductID: "product-ful006",
		AppID:     "app-ful006",
		Name:      "Reserved Stock",
		Type:      models.ProductTypeTime,
		Status:    models.ProductStatusActive,
		Stock:     3,
		Sold:      3,
	}
	orders := []models.Order{
		{OrderID: "order-ful006-expired", OrderNo: "ORD-FUL006-EXPIRED", AppID: product.AppID, ProductID: product.ProductID, Quantity: 1, Status: models.OrderStatusPending, Source: "shop", PaymentInitStatus: "ready", CreatedAt: expiredAt},
		{OrderID: "order-ful006-cancelled", OrderNo: "ORD-FUL006-CANCELLED", AppID: product.AppID, ProductID: product.ProductID, Quantity: 1, Status: models.OrderStatusPending, Source: "shop"},
		{OrderID: "order-ful006-user-cancelled", OrderNo: "ORD-FUL006-USER-CANCELLED", AppID: product.AppID, ProductID: product.ProductID, Quantity: 1, UserID: "user-ful006", Status: models.OrderStatusPending, Source: "shop"},
	}
	require.NoError(t, db.Create(&product).Error)
	require.NoError(t, db.Create(&orders).Error)

	require.NoError(t, service.ExpirePendingOrders())
	require.ErrorIs(t, service.CancelOrder("order-ful006-cancelled", "cancelled"), ErrShopOrderStateManaged)
	require.ErrorIs(t, service.CancelOrderByUser("order-ful006-user-cancelled", "user-ful006"), ErrShopOrderStateManaged)

	var stored models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&stored).Error)
	require.Equal(t, 3, stored.Sold)
	var legacyOrders []models.Order
	require.NoError(t, db.Where("order_id IN ?", []string{orders[0].OrderID, orders[1].OrderID, orders[2].OrderID}).Find(&legacyOrders).Error)
	require.Len(t, legacyOrders, 3)
	for _, order := range legacyOrders {
		require.Equal(t, models.OrderStatusPending, order.Status)
		require.Nil(t, order.CancelledAt)
	}

	require.NoError(t, service.ExpirePendingOrders())
	require.ErrorIs(t, service.CancelOrder("order-ful006-cancelled", "repeat cancel"), ErrShopOrderStateManaged)
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&stored).Error)
	require.Equal(t, 3, stored.Sold)
}

func TestOrderTimeoutServiceCancelOrder(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	service := NewOrderTimeoutService(db)
	pending := models.Order{OrderID: "order-cancel", OrderNo: "ORDER-CANCEL", AppID: "app-cancel", Status: models.OrderStatusPending}
	paid := models.Order{OrderID: "order-cancel-paid", OrderNo: "ORDER-CANCEL-PAID", AppID: "app-cancel", Status: models.OrderStatusPaid}
	require.NoError(t, db.Create(&pending).Error)
	require.NoError(t, db.Create(&paid).Error)

	require.NoError(t, service.CancelOrder(pending.OrderID, "手动取消"))
	require.NoError(t, service.CancelOrder(paid.OrderID, "不应改变"))

	var storedPending models.Order
	require.NoError(t, db.Where("order_id = ?", pending.OrderID).First(&storedPending).Error)
	require.Equal(t, models.OrderStatusCancelled, storedPending.Status)
	require.Equal(t, "手动取消", storedPending.Remark)
	require.NotNil(t, storedPending.CancelledAt)

	var storedPaid models.Order
	require.NoError(t, db.Where("order_id = ?", paid.OrderID).First(&storedPaid).Error)
	require.Equal(t, models.OrderStatusPaid, storedPaid.Status)
	require.Empty(t, storedPaid.Remark)
	require.Nil(t, storedPaid.CancelledAt)
}

func TestOrderTimeoutServiceManualCancellationRejectsShopOrders(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	service := NewOrderTimeoutService(db)
	product := models.Product{
		ProductID: "managed-timeout-cancel-product", AppID: "managed-timeout-cancel-app", Name: "Managed Reserved Stock",
		Type: models.ProductTypeTime, TimeValue: 30, CardUsageType: models.CardUsageLogin,
		Status: models.ProductStatusActive, Stock: 2, Sold: 2,
	}
	orders := []models.Order{
		{
			OrderID: "managed-timeout-cancel-admin", OrderNo: "ORD-MANAGED-TIMEOUT-ADMIN",
			AppID: product.AppID, ProductID: product.ProductID, Quantity: 1,
			Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPending,
		},
		{
			OrderID: "managed-timeout-cancel-user", OrderNo: "ORD-MANAGED-TIMEOUT-USER",
			AppID: product.AppID, ProductID: product.ProductID, Quantity: 1, UserID: "managed-timeout-user",
			Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPending,
		},
		{
			OrderID: "legacy-timeout-cancel-admin", OrderNo: "ORD-LEGACY-TIMEOUT-ADMIN",
			AppID: product.AppID, ProductID: product.ProductID, Quantity: 1,
			Source: "shop", Status: models.OrderStatusPending,
		},
		{
			OrderID: "legacy-timeout-cancel-user", OrderNo: "ORD-LEGACY-TIMEOUT-USER",
			AppID: product.AppID, ProductID: product.ProductID, Quantity: 1, UserID: "legacy-timeout-user",
			Source: "shop", Status: models.OrderStatusPending,
		},
	}
	require.NoError(t, db.Create(&product).Error)
	require.NoError(t, db.Create(&orders).Error)
	reservations := []models.PaymentLimitReservation{
		{
			OrderID: orders[0].OrderID, OrderNo: orders[0].OrderNo, BusinessDate: "2026-08-09",
			BuyerScopeKey: "buyer:managed-timeout-admin", ChannelScopeKey: "channel:managed-timeout",
			PlatformScopeKey: "platform", AmountFen: 1000, Status: models.PaymentLimitReservationStatusReserved,
		},
		{
			OrderID: orders[1].OrderID, OrderNo: orders[1].OrderNo, BusinessDate: "2026-08-09",
			BuyerScopeKey: "buyer:managed-timeout-user", ChannelScopeKey: "channel:managed-timeout",
			PlatformScopeKey: "platform", AmountFen: 1000, Status: models.PaymentLimitReservationStatusReserved,
		},
	}
	require.NoError(t, db.Create(&reservations).Error)

	require.ErrorIs(t, service.CancelOrder(orders[0].OrderID, "must use reconciliation"), ErrShopOrderStateManaged)
	require.ErrorIs(t, service.CancelOrderByUser(orders[1].OrderID, orders[1].UserID), ErrShopOrderStateManaged)
	require.ErrorIs(t, service.CancelOrder(orders[2].OrderID, "legacy must use reconciliation"), ErrShopOrderStateManaged)
	require.ErrorIs(t, service.CancelOrderByUser(orders[3].OrderID, orders[3].UserID), ErrShopOrderStateManaged)

	var storedOrders []models.Order
	require.NoError(t, db.Where("order_id IN ?", []string{orders[0].OrderID, orders[1].OrderID, orders[2].OrderID, orders[3].OrderID}).Order("order_id ASC").Find(&storedOrders).Error)
	require.Len(t, storedOrders, 4)
	for _, order := range storedOrders {
		require.Equal(t, models.OrderStatusPending, order.Status)
		require.Nil(t, order.CancelledAt)
	}
	var storedProduct models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&storedProduct).Error)
	require.Equal(t, 2, storedProduct.Sold)
	var storedReservations []models.PaymentLimitReservation
	require.NoError(t, db.Where("order_id IN ?", []string{orders[0].OrderID, orders[1].OrderID}).Order("order_id ASC").Find(&storedReservations).Error)
	require.Len(t, storedReservations, 2)
	for _, reservation := range storedReservations {
		require.Equal(t, models.PaymentLimitReservationStatusReserved, reservation.Status)
		require.EqualValues(t, 1000, reservation.AmountFen)
		require.Empty(t, reservation.FailureReason)
	}
}

func TestOrderTimeoutServiceCancelOrderByUser(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	service := NewOrderTimeoutService(db)
	order := models.Order{
		OrderID: "order-user-cancel",
		OrderNo: "ORDER-USER-CANCEL",
		AppID:   "app-user-cancel",
		UserID:  "user-cancel",
		Status:  models.OrderStatusPending,
	}
	require.NoError(t, db.Create(&order).Error)

	require.NoError(t, service.CancelOrderByUser(order.OrderID, order.UserID))

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCancelled, stored.Status)
	require.Equal(t, "用户取消", stored.Remark)
	require.NotNil(t, stored.CancelledAt)
}

func TestOrderTimeoutServiceCancelOrderByUserNotFound(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	service := NewOrderTimeoutService(db)
	order := models.Order{
		OrderID: "order-user-cancel-other",
		OrderNo: "ORDER-USER-CANCEL-OTHER",
		AppID:   "app-user-cancel",
		UserID:  "user-owner",
		Status:  models.OrderStatusPending,
	}
	paidOrder := models.Order{
		OrderID: "order-user-cancel-paid",
		OrderNo: "ORDER-USER-CANCEL-PAID",
		AppID:   "app-user-cancel",
		UserID:  "user-owner",
		Status:  models.OrderStatusPaid,
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&paidOrder).Error)

	err := service.CancelOrderByUser(order.OrderID, "other-user")
	require.True(t, errors.Is(err, ErrOrderNotFound))

	err = service.CancelOrderByUser(paidOrder.OrderID, paidOrder.UserID)
	require.True(t, errors.Is(err, ErrOrderNotFound))
}
