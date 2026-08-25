/******************************************************************************
 *  File: api/order_fulfillment_test.go
 *  Description: Unit tests for order_fulfillment module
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

package api

import (
	"errors"
	"net/http"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestFUL011OrderStatusEndpointDeliversPaidOrderWithEntitlement(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)

	const (
		ownerID = "ful011-owner"
		appID   = "ful011-app"
		userID  = "ful011-user"
		orderID = "ful011-order"
	)
	require.NoError(t, db.AutoMigrate(&models.BalanceLog{}))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  appID,
		UserID: ownerID,
		Name:   "FUL011 App",
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:        userID,
		AppID:         appID,
		Username:      "ful011_user",
		Status:        models.UserStatusActive,
		BalanceTime:   10,
		BalancePoints: 3,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     orderID,
		OrderNo:     "FUL011-ORDER",
		AppID:       appID,
		UserID:      userID,
		Username:    "ful011_user",
		Status:      models.OrderStatusPaid,
		TimeValue:   7,
		PointsValue: 5,
	}).Error)

	response := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/"+orderID+"/status", map[string]any{
		"status":       models.OrderStatusDelivered,
		"admin_remark": "FUL011 manual delivery",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, response.Code)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
	require.NotNil(t, storedOrder.DeliveredAt)
	require.Equal(t, "FUL011 manual delivery", storedOrder.AdminRemark)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", userID, appID).First(&storedUser).Error)
	require.Equal(t, 17, storedUser.BalanceTime)
	require.Equal(t, 8, storedUser.BalancePoints)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_type = ? AND related_id = ?", "order", orderID).First(&balanceLog).Error)
	require.Equal(t, models.BalanceLogTypeRecharge, balanceLog.Type)
	require.Equal(t, 7, balanceLog.TimeChange)
	require.Equal(t, 5, balanceLog.PointsChange)
}

func TestOrderStatusAutoDeliveryPreservesRecoverableFailure(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	const (
		ownerID = "recoverable-owner"
		appID   = "recoverable-app"
		orderID = "recoverable-order"
	)
	require.NoError(t, db.AutoMigrate(&models.BalanceLog{}, &models.OrderAuditLog{}, &models.OrderFulfillment{}))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Recoverable App", MarketAutoDeliver: true,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID, OrderNo: "RECOVERABLE-ORDER", AppID: appID, UserID: "recoverable-user",
		Status: models.OrderStatusPending, TimeValue: 7, PointsValue: 5,
	}).Error)

	response := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/"+orderID+"/status", map[string]any{
		"status": models.OrderStatusPaid,
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusInternalServerError, response.Code)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusPaid, storedOrder.Status)
	require.NotNil(t, storedOrder.PaidAt)
	require.Nil(t, storedOrder.DeliveredAt)

	var task models.OrderFulfillment
	require.NoError(t, db.Where("order_id = ?", orderID).First(&task).Error)
	require.Equal(t, models.OrderFulfillmentStatusFailed, task.Status)
	require.Equal(t, 1, task.AttemptCount)
	require.NotNil(t, task.NextAttemptAt)

	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "recoverable-user", AppID: appID, Username: "recoverable", Status: models.UserStatusActive,
	}).Error)
	callbackService := services.NewPaymentCallbackService(db)
	require.NoError(t, callbackService.RetryPaymentOrderFulfillment(storedOrder.OrderNo))
	require.NoError(t, callbackService.RetryPaymentOrderFulfillment(storedOrder.OrderNo))

	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
	require.NoError(t, db.Where("order_id = ?", orderID).First(&task).Error)
	require.Equal(t, models.OrderFulfillmentStatusDelivered, task.Status)
	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", orderID).Count(&balanceLogCount).Error)
	require.EqualValues(t, 1, balanceLogCount)
}

func TestOrderStatusAutoDeliveryDeliversOrderAndFulfillmentTogether(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	const (
		ownerID = "auto-deliver-owner"
		appID   = "auto-deliver-app"
		userID  = "auto-deliver-user"
		orderID = "auto-deliver-order"
	)
	require.NoError(t, db.AutoMigrate(&models.BalanceLog{}, &models.OrderFulfillment{}))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Automatic Delivery App", MarketAutoDeliver: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: userID, AppID: appID, Username: "automatic", Status: models.UserStatusActive,
		BalanceTime: 3, BalancePoints: 2,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID, OrderNo: "AUTO-DELIVER-ORDER", AppID: appID, UserID: userID,
		Status: models.OrderStatusPending, TimeValue: 7, PointsValue: 5,
	}).Error)

	response := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/"+orderID+"/status", map[string]any{
		"status": models.OrderStatusPaid,
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, response.Code)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
	require.NotNil(t, storedOrder.PaidAt)
	require.NotNil(t, storedOrder.DeliveredAt)

	var task models.OrderFulfillment
	require.NoError(t, db.Where("order_id = ?", orderID).First(&task).Error)
	require.Equal(t, models.OrderFulfillmentStatusDelivered, task.Status)
	require.NotNil(t, task.DeliveredAt)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", userID, appID).First(&storedUser).Error)
	require.Equal(t, 10, storedUser.BalanceTime)
	require.Equal(t, 7, storedUser.BalancePoints)
	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", orderID).Count(&balanceLogCount).Error)
	require.EqualValues(t, 1, balanceLogCount)
}

func TestShouldAutoDeliverOrderReturnsAppLookupError(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	order := &models.Order{OrderID: "missing-app-order", AppID: "missing-app", Status: models.OrderStatusPending}

	autoDeliver, err := shouldAutoDeliverOrder(services.NewOrderService(db), order, models.OrderStatusPaid)
	require.False(t, autoDeliver)
	require.True(t, errors.Is(err, gorm.ErrRecordNotFound))
}

func TestFUL023PendingManualOrderStillUsesControlledFulfillmentPath(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)

	const (
		ownerID = "ful023-owner"
		appID   = "ful023-app"
		userID  = "ful023-user"
	)
	require.NoError(t, db.AutoMigrate(&models.BalanceLog{}))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             appID,
		UserID:            ownerID,
		Name:              "FUL023 App",
		MarketAutoDeliver: false,
	}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", appID).Update("market_auto_deliver", false).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:        userID,
		AppID:         appID,
		Username:      "ful023_user",
		Status:        models.UserStatusActive,
		BalanceTime:   1,
		BalancePoints: 2,
	}).Error)

	response := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/orders", map[string]any{
		"app_id":       appID,
		"user_id":      userID,
		"product_name": "FUL023 Manual Product",
		"product_type": models.ProductTypeCombo,
		"time_value":   7,
		"points_value": 3,
	}, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, response.Code)

	var order models.Order
	require.NoError(t, db.Where("app_id = ?", appID).First(&order).Error)
	require.Equal(t, models.OrderStatusPending, order.Status)
	require.Nil(t, order.PaidAt)
	require.Nil(t, order.DeliveredAt)
	require.Nil(t, order.CompletedAt)

	paidResponse := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/"+order.OrderID+"/status", map[string]any{
		"status": models.OrderStatusPaid,
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: order.OrderID}))
	require.Equal(t, http.StatusOK, paidResponse.Code)

	deliveredResponse := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/"+order.OrderID+"/status", map[string]any{
		"status": models.OrderStatusDelivered,
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: order.OrderID}))
	require.Equal(t, http.StatusOK, deliveredResponse.Code)

	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
	require.NotNil(t, storedOrder.PaidAt)
	require.NotNil(t, storedOrder.DeliveredAt)
	var paidAtUnixMS int64
	require.NoError(t, db.Raw("SELECT paid_at_unix_ms FROM orders WHERE order_id = ?", order.OrderID).Scan(&paidAtUnixMS).Error)
	require.Equal(t, storedOrder.PaidAt.UnixMilli(), paidAtUnixMS)

	var storedUser models.LicenseUser
	require.NoError(t, db.First(&storedUser, "user_id = ? AND app_id = ?", userID, appID).Error)
	require.Equal(t, 8, storedUser.BalanceTime)
	require.Equal(t, 5, storedUser.BalancePoints)
	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_type = ? AND related_id = ?", "order", order.OrderID).Count(&balanceLogCount).Error)
	require.EqualValues(t, 1, balanceLogCount)
}
