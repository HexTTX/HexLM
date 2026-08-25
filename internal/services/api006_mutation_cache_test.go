/******************************************************************************
 *  File: internal/services/api006_mutation_cache_test.go
 *  Description: Unit tests for api006_mutation_cache module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/payment"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAPI006MutationCache(t *testing.T) {
	t.Helper()
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldGlobalCache })
	core.InitMemoryCache()
}

func seedAPI006OrderStatsCache(t *testing.T, appID, scopeID string) {
	t.Helper()
	require.NoError(t, core.MemoryCacheSet("order_stats:"+appID, map[string]any{"total": 1}, time.Minute))
	require.NoError(t, core.MemoryCacheSet("order_stats:scope:"+scopeID, map[string]any{"total": 1}, time.Minute))
}

func seedAPI006ProductScopeCache(t *testing.T, scopeID string) {
	t.Helper()
	require.NoError(t, core.MemoryCacheSet("products:scope:"+scopeID, map[string]any{"total": 1}, time.Minute))
}

func requireAPI006CacheMissing(t *testing.T, key string) {
	t.Helper()
	exists, err := core.MemoryCacheExists(key)
	require.NoError(t, err)
	require.False(t, exists)
}

func requireAPI006CachePresent(t *testing.T, key string) {
	t.Helper()
	exists, err := core.MemoryCacheExists(key)
	require.NoError(t, err)
	require.True(t, exists)
}

func TestAPI006PaymentCallbackInvalidatesOrderStatsAfterCommit(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	setupAPI006MutationCache(t)
	service := NewPaymentCallbackService(db)
	const appID = "api006-payment-app"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: appID, UserID: "api006-payment-owner", Name: "Payment App"}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", appID).Update("market_auto_deliver", false).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "api006-payment-order", OrderNo: "API006-PAYMENT", AppID: appID, Status: models.OrderStatusPending, TotalAmount: 10}).Error)
	seedAPI006OrderStatsCache(t, appID, "payment")

	require.NoError(t, service.HandlePaymentSuccess(&payment.PaymentNotification{OrderNo: "API006-PAYMENT", TradeNo: "API006-TRADE", Amount: 10, Status: payment.PaymentStatusPaid}))

	requireAPI006CacheMissing(t, "order_stats:"+appID)
	requireAPI006CacheMissing(t, "order_stats:scope:payment")
}

func TestAPI006OrderTimeoutMutationsInvalidateOrderStatsAfterChange(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	setupAPI006MutationCache(t)
	service := NewOrderTimeoutService(db)

	expired := &models.Order{OrderID: "api006-timeout-expired", OrderNo: "API006-TIMEOUT-EXPIRED", AppID: "api006-timeout-expired-app", Status: models.OrderStatusPending}
	require.NoError(t, db.Create(expired).Error)
	seedAPI006OrderStatsCache(t, expired.AppID, "timeout-expired")
	require.NoError(t, service.expireOrder(expired))
	requireAPI006CacheMissing(t, "order_stats:"+expired.AppID)
	requireAPI006CacheMissing(t, "order_stats:scope:timeout-expired")

	manual := &models.Order{OrderID: "api006-timeout-manual", OrderNo: "API006-TIMEOUT-MANUAL", AppID: "api006-timeout-manual-app", Status: models.OrderStatusPending}
	require.NoError(t, db.Create(manual).Error)
	seedAPI006OrderStatsCache(t, manual.AppID, "timeout-manual")
	require.NoError(t, service.CancelOrder(manual.OrderID, "API006 manual cancel"))
	requireAPI006CacheMissing(t, "order_stats:"+manual.AppID)
	requireAPI006CacheMissing(t, "order_stats:scope:timeout-manual")

	byUser := &models.Order{OrderID: "api006-timeout-user", OrderNo: "API006-TIMEOUT-USER", AppID: "api006-timeout-user-app", UserID: "api006-timeout-user", Status: models.OrderStatusPending}
	require.NoError(t, db.Create(byUser).Error)
	seedAPI006OrderStatsCache(t, byUser.AppID, "timeout-user")
	require.NoError(t, service.CancelOrderByUser(byUser.OrderID, byUser.UserID))
	requireAPI006CacheMissing(t, "order_stats:"+byUser.AppID)
	requireAPI006CacheMissing(t, "order_stats:scope:timeout-user")
}

func TestAPI006OrderTimeoutSkipsCacheInvalidationWhenNoRowChanges(t *testing.T) {
	db := setupOrderTimeoutServiceTestDB(t)
	setupAPI006MutationCache(t)
	service := NewOrderTimeoutService(db)
	order := &models.Order{OrderID: "api006-timeout-paid", OrderNo: "API006-TIMEOUT-PAID", AppID: "api006-timeout-paid-app", Status: models.OrderStatusPaid}
	require.NoError(t, db.Create(order).Error)
	seedAPI006OrderStatsCache(t, order.AppID, "timeout-paid")

	require.NoError(t, service.CancelOrder(order.OrderID, "must not change"))

	requireAPI006CachePresent(t, "order_stats:"+order.AppID)
	requireAPI006CachePresent(t, "order_stats:scope:timeout-paid")
}

func TestAPI006RefundSuccessInvalidatesOrderStatsAfterOrderUpdate(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	setupAPI006MutationCache(t)
	service := NewRefundRetryService(db)
	order := &models.Order{OrderID: "api006-refund-order", OrderNo: "API006-REFUND", AppID: "app-refund", Status: models.OrderStatusRefunding}
	refund := &models.Refund{RefundID: "api006-refund", OrderID: order.OrderID, OrderNo: order.OrderNo, AppID: order.AppID, RefundNo: "API006-REFUND-NO", RefundAmount: 10, Status: models.RefundStatusProcessing}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(refund).Error)
	seedAPI006OrderStatsCache(t, order.AppID, "refund")

	require.NoError(t, service.handleRefundSuccess(refund, &payment.RefundResponse{RefundTradeNo: "API006-REFUND-TRADE"}))

	requireAPI006CacheMissing(t, "order_stats:"+order.AppID)
	requireAPI006CacheMissing(t, "order_stats:scope:refund")
}

func TestAPI006ReconciliationMutationsInvalidateOrderAndProductScopeCaches(t *testing.T) {
	db := setupReconciliationTestDB(t)
	setupAPI006MutationCache(t)
	service := NewReconciliationService(db)

	paidOrder := &models.Order{OrderID: "api006-reconciliation-paid", OrderNo: "API006-RECONCILIATION-PAID", AppID: "api006-reconciliation-paid-app", Status: models.OrderStatusPending}
	require.NoError(t, db.Create(paidOrder).Error)
	seedAPI006OrderStatsCache(t, paidOrder.AppID, "reconciliation-paid")
	require.NoError(t, service.markOrderPaid(paidOrder, &payment.QueryOrderResponse{TradeNo: "API006-RECONCILIATION-TRADE"}))
	requireAPI006CacheMissing(t, "order_stats:"+paidOrder.AppID)
	requireAPI006CacheMissing(t, "order_stats:scope:reconciliation-paid")

	product := &models.Product{ProductID: "api006-reconciliation-product", AppID: "api006-reconciliation-closed-app", Name: "Reconciliation Product", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, Sold: 2}
	closedOrder := &models.Order{OrderID: "api006-reconciliation-closed", OrderNo: "API006-RECONCILIATION-CLOSED", AppID: product.AppID, ProductID: product.ProductID, Quantity: 1, Status: models.OrderStatusPending}
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(closedOrder).Error)
	seedAPI006OrderStatsCache(t, closedOrder.AppID, "reconciliation-closed")
	seedAPI006ProductScopeCache(t, "reconciliation-closed")
	require.NoError(t, service.markOrderClosed(closedOrder, "API006 reconciliation close"))
	requireAPI006CacheMissing(t, "order_stats:"+closedOrder.AppID)
	requireAPI006CacheMissing(t, "order_stats:scope:reconciliation-closed")
	requireAPI006CacheMissing(t, "products:scope:reconciliation-closed")

	var storedProduct models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&storedProduct).Error)
	require.Equal(t, 1, storedProduct.Sold)
}

func TestAPI006ShopMutationsInvalidateOrderAndProductScopeCachesAfterSuccess(t *testing.T) {
	db := setupShopServiceTestDB(t)
	setupAPI006MutationCache(t)
	service := NewShopService(db)

	directOrder := &models.Order{OrderID: "api006-shop-direct", OrderNo: "API006-SHOP-DIRECT", AppID: "api006-shop-direct-app", Status: models.OrderStatusPending}
	seedAPI006OrderStatsCache(t, directOrder.AppID, "shop-direct")
	require.NoError(t, service.CreateOrder(directOrder))
	requireAPI006CacheMissing(t, "order_stats:"+directOrder.AppID)
	requireAPI006CacheMissing(t, "order_stats:scope:shop-direct")

	product := &models.Product{ProductID: "api006-shop-product", AppID: "api006-shop-app", Name: "Shop Product", Type: models.ProductTypeTime, TimeValue: 43200, Price: 10, Stock: 10, Status: models.ProductStatusActive, MaxQuantityPerOrder: 2}
	reservedOrder := &models.Order{OrderID: "api006-shop-reserved", OrderNo: "API006-SHOP-RESERVED", AppID: product.AppID, ProductID: product.ProductID, Quantity: 2, Status: models.OrderStatusPending}
	require.NoError(t, db.Create(product).Error)
	seedAPI006OrderStatsCache(t, reservedOrder.AppID, "shop-reserved")
	seedAPI006ProductScopeCache(t, "shop-reserved")
	require.NoError(t, service.CreateOrderAndReserveProduct(reservedOrder, product))
	requireAPI006CacheMissing(t, "order_stats:"+reservedOrder.AppID)
	requireAPI006CacheMissing(t, "order_stats:scope:shop-reserved")
	requireAPI006CacheMissing(t, "products:scope:shop-reserved")

	seedAPI006ProductScopeCache(t, "shop-increment")
	require.NoError(t, service.IncrementProductSold(product))
	requireAPI006CacheMissing(t, "products:scope:shop-increment")

	seedAPI006ProductScopeCache(t, "shop-release")
	require.NoError(t, service.ReleaseReservedProductStock(product, 1))
	requireAPI006CacheMissing(t, "products:scope:shop-release")

	var storedProduct models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&storedProduct).Error)
	require.Equal(t, 2, storedProduct.Sold)
}

func TestAPI006OrderServiceWritesInvalidateStatsCacheAfterSuccess(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	setupAPI006MutationCache(t)
	service := NewOrderService(db)

	tests := []struct {
		name   string
		order  *models.Order
		mutate func(*models.Order) error
	}{
		{
			name:  "create",
			order: &models.Order{OrderID: "api006-order-service-create", OrderNo: "API006-SERVICE-CREATE", AppID: "api006-order-service-create-app", Status: models.OrderStatusPending},
			mutate: func(order *models.Order) error {
				return service.CreateOrder(order)
			},
		},
		{
			name:  "start recharging",
			order: &models.Order{OrderID: "api006-order-service-start", OrderNo: "API006-SERVICE-START", AppID: "api006-order-service-start-app", Status: models.OrderStatusPaid},
			mutate: func(order *models.Order) error {
				started, err := service.StartRecharging(order.OrderID)
				require.True(t, started)
				return err
			},
		},
		{
			name:  "finish recharging",
			order: &models.Order{OrderID: "api006-order-service-finish", OrderNo: "API006-SERVICE-FINISH", AppID: "api006-order-service-finish-app", Status: models.OrderStatusRecharging},
			mutate: func(order *models.Order) error {
				return service.FinishRecharging(order.OrderID, true)
			},
		},
		{
			name:  "deliver",
			order: &models.Order{OrderID: "api006-order-service-deliver", OrderNo: "API006-SERVICE-DELIVER", AppID: "api006-order-service-deliver-app", Status: models.OrderStatusPaid},
			mutate: func(order *models.Order) error {
				return service.DeliverOrder(order)
			},
		},
		{
			name:  "update status",
			order: &models.Order{OrderID: "api006-order-service-status", OrderNo: "API006-SERVICE-STATUS", AppID: "api006-order-service-status-app", Status: models.OrderStatusPending},
			mutate: func(order *models.Order) error {
				return service.UpdateOrderStatus(order, models.OrderStatusPaid, "api006")
			},
		},
		{
			name:  "update",
			order: &models.Order{OrderID: "api006-order-service-update", OrderNo: "API006-SERVICE-UPDATE", AppID: "api006-order-service-update-app", Status: models.OrderStatusPending},
			mutate: func(order *models.Order) error {
				return service.UpdateOrder(order, map[string]interface{}{"status": models.OrderStatusPaid})
			},
		},
		{
			name:  "compare and set update",
			order: &models.Order{OrderID: "api006-order-service-cas", OrderNo: "API006-SERVICE-CAS", AppID: "api006-order-service-cas-app", Status: models.OrderStatusPaid},
			mutate: func(order *models.Order) error {
				return service.UpdateOrderWithExpectedStatus(order, models.OrderStatusPaid, map[string]interface{}{"status": models.OrderStatusDelivered})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.name != "create" {
				require.NoError(t, db.Create(test.order).Error)
			}
			seedAPI006OrderStatsCache(t, test.order.AppID, "order-service-"+test.name)

			require.NoError(t, test.mutate(test.order))

			requireAPI006CacheMissing(t, "order_stats:"+test.order.AppID)
			requireAPI006CacheMissing(t, "order_stats:scope:order-service-"+test.name)
		})
	}
}

func TestAPI006OrderServiceZeroRowWritesPreserveStatsCache(t *testing.T) {
	db := setupOrderServiceTestDB(t)
	setupAPI006MutationCache(t)
	service := NewOrderService(db)

	tests := []struct {
		name   string
		mutate func() error
	}{
		{
			name: "start recharging",
			mutate: func() error {
				started, err := service.StartRecharging("api006-order-missing-start")
				require.False(t, started)
				return err
			},
		},
		{
			name: "finish recharging",
			mutate: func() error {
				return service.FinishRecharging("api006-order-missing-finish", true)
			},
		},
		{
			name: "update",
			mutate: func() error {
				return service.UpdateOrder(&models.Order{OrderID: "api006-order-missing-update"}, map[string]interface{}{"status": models.OrderStatusPaid})
			},
		},
		{
			name: "compare and set update",
			mutate: func() error {
				err := service.UpdateOrderWithExpectedStatus(&models.Order{OrderID: "api006-order-missing-cas"}, models.OrderStatusPaid, map[string]interface{}{"status": models.OrderStatusDelivered})
				require.ErrorIs(t, err, ErrOrderStatusChanged)
				return nil
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			const appID = "api006-order-zero-row-app"
			scopeID := "order-zero-row-" + test.name
			seedAPI006OrderStatsCache(t, appID, scopeID)

			require.NoError(t, test.mutate())

			requireAPI006CachePresent(t, "order_stats:"+appID)
			requireAPI006CachePresent(t, "order_stats:scope:"+scopeID)
		})
	}
}

func TestAPI006AdminProductServiceZeroRowWritesPreserveListCache(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	setupAPI006MutationCache(t)
	service := NewAdminProductService(db)
	const appID = "api006-product-zero-row-app"
	existing := &models.Product{ProductID: "api006-product-zero-row-existing", AppID: appID, Name: "Existing", Type: models.ProductTypeTime, TimeValue: 43200, Price: 10, Status: models.ProductStatusActive}
	require.NoError(t, db.Create(existing).Error)

	updatedName := "Updated"
	tests := []struct {
		name   string
		mutate func() error
	}{
		{
			name: "empty update",
			mutate: func() error {
				_, err := service.UpdateProduct(existing, AdminProductUpdateInput{})
				return err
			},
		},
		{
			name: "missing update",
			mutate: func() error {
				_, err := service.UpdateProduct(&models.Product{
					ProductID: "api006-product-zero-row-missing-update",
					AppID:     appID,
					Type:      models.ProductTypeTime,
					TimeValue: 43200,
				}, AdminProductUpdateInput{Name: &updatedName})
				require.ErrorIs(t, err, ErrProductMutationNotApplied)
				return nil
			},
		},
		{
			name: "missing status update",
			mutate: func() error {
				err := service.UpdateProductStatus(&models.Product{ProductID: "api006-product-zero-row-missing-status", AppID: appID}, models.ProductStatusInactive)
				require.ErrorIs(t, err, ErrProductMutationNotApplied)
				return nil
			},
		},
		{
			name: "missing delete",
			mutate: func() error {
				err := service.DeleteProduct(&models.Product{ProductID: "api006-product-zero-row-missing-delete", AppID: appID})
				require.ErrorIs(t, err, ErrProductMutationNotApplied)
				return nil
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			scopeID := "product-zero-row-" + test.name
			seedAPI006ProductScopeCache(t, scopeID)

			require.NoError(t, test.mutate())

			requireAPI006CachePresent(t, "products:scope:"+scopeID)
		})
	}
}

func TestAPI006UpdateProductInvalidatesScopedCacheWhenReloadFailsAfterUpdate(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	setupAPI006MutationCache(t)
	service := NewAdminProductService(db)

	product := &models.Product{
		ProductID: "api006-product-reload-failure",
		AppID:     "api006-product-reload-failure-app",
		Name:      "Before reload failure",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     10,
		Status:    models.ProductStatusActive,
	}
	require.NoError(t, db.Create(product).Error)
	seedAPI006ProductScopeCache(t, "reload-failure")

	reloadErr := errors.New("forced product reload failure")
	const callbackName = "test:api006-update-product-reload-failure"
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "products" {
			_ = tx.AddError(reloadErr)
		}
	}))
	callbackRegistered := true
	t.Cleanup(func() {
		if callbackRegistered {
			_ = db.Callback().Query().Remove(callbackName)
		}
	})

	updatedName := "After reload failure"
	updated, err := service.UpdateProduct(product, AdminProductUpdateInput{Name: &updatedName})
	require.ErrorIs(t, err, reloadErr)
	require.Nil(t, updated)

	removeErr := db.Callback().Query().Remove(callbackName)
	callbackRegistered = false
	require.NoError(t, removeErr)
	var stored models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&stored).Error)
	require.Equal(t, updatedName, stored.Name)
	requireAPI006CacheMissing(t, "products:scope:reload-failure")
}
