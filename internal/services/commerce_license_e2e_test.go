/******************************************************************************
 *  File: internal/services/commerce_license_e2e_test.go
 *  Description: Unit tests for commerce_license_e2e module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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
	"hexlm/payment"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func setupCommerceLicenseE2ETestDB(t *testing.T) *gorm.DB {
	t.Helper()

	oldDB := core.DB
	oldCache := core.Cache
	oldLogger := kit.Logger
	t.Cleanup(func() {
		core.DB = oldDB
		core.Cache = oldCache
		kit.Logger = oldLogger
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.Product{},
		&models.PaymentChannel{},
		&models.Order{},
		&models.PaymentLimitBucket{},
		&models.PaymentLimitReservation{},
		&models.PromotionUsage{},
		&models.LicenseUser{},
		&models.BalanceLog{},
		&models.OrderAuditLog{},
		&models.Session{},
	))
	core.DB = db
	core.Cache = nil
	kit.Logger = zap.NewNop()
	return db
}

func TestCommerceLicenseE2EPathAutoDeliversAndSupportsClientDeduct(t *testing.T) {
	db := setupCommerceLicenseE2ETestDB(t)
	shopService := NewShopService(db)
	callbackService := NewPaymentCallbackService(db)
	sessionService := NewSessionService(db)

	app := models.App{
		AppID:             "app-commerce-e2e",
		UserID:            "owner-commerce-e2e",
		Name:              "Commerce E2E",
		Status:            "active",
		MarketEnabled:     true,
		MarketAutoDeliver: true,
		BillingMode:       "points",
		HeartbeatInterval: 60,
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	channel := &models.PaymentChannel{
		ID:           "channel-commerce-e2e",
		UserID:       app.UserID,
		Name:         "Card",
		Code:         "card",
		Type:         "card",
		Status:       models.PaymentChannelStatusActive,
		HealthStatus: "healthy",
	}
	require.NoError(t, db.Create(channel).Error)
	product := models.Product{
		ProductID:   "product-commerce-e2e",
		AppID:       app.AppID,
		Name:        "Point Pack",
		Type:        models.ProductTypeCombo,
		Price:       49.9,
		Status:      models.ProductStatusActive,
		PointsValue: 20,
		TimeValue:   30,
		Stock:       10,
	}
	require.NoError(t, db.Create(&product).Error)
	user := models.LicenseUser{
		UserID:        "user-commerce-e2e",
		AppID:         app.AppID,
		Username:      "commerce_user",
		Status:        models.UserStatusActive,
		BalancePoints: 5,
		BalanceTime:   7,
	}
	require.NoError(t, db.Create(&user).Error)

	visibleProducts, err := shopService.ListActiveProducts(app.AppID)
	require.NoError(t, err)
	require.Len(t, visibleProducts, 1)
	require.Equal(t, product.ProductID, visibleProducts[0].ProductID)

	visibleChannels, err := shopService.ListActivePaymentChannels(app.UserID)
	require.NoError(t, err)
	require.Len(t, visibleChannels, 1)
	require.Equal(t, "channel-commerce-e2e", visibleChannels[0].ID)

	order := &models.Order{
		AppID:         app.AppID,
		UserID:        user.UserID,
		Username:      user.Username,
		ProductID:     product.ProductID,
		ProductName:   product.Name,
		ProductType:   product.Type,
		TimeValue:     product.TimeValue,
		PointsValue:   product.PointsValue,
		Quantity:      1,
		UnitPrice:     product.Price,
		TotalAmount:   product.Price,
		PaymentMethod: "card",
		Status:        models.OrderStatusPending,
		Source:        "shop",
		IP:            "127.0.0.1",
	}
	require.NoError(t, shopService.CreateOrderAndReserveProduct(order, &product, channel))
	require.NotEmpty(t, order.OrderID)
	require.NotEmpty(t, order.OrderNo)

	paidAt := time.Date(2026, 5, 30, 10, 0, 0, 0, time.UTC)
	require.NoError(t, callbackService.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: order.OrderNo,
		TradeNo: "TRADE-COMMERCE-E2E",
		Amount:  order.TotalAmount,
		Status:  payment.PaymentStatusPaid,
		PaidAt:  &paidAt,
	}))

	var deliveredOrder models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&deliveredOrder).Error)
	require.Equal(t, models.OrderStatusDelivered, deliveredOrder.Status)
	require.Equal(t, "TRADE-COMMERCE-E2E", deliveredOrder.PaymentNo)
	require.NotNil(t, deliveredOrder.PaidAt)
	require.NotNil(t, deliveredOrder.DeliveredAt)

	var creditedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&creditedUser).Error)
	require.Equal(t, 37, creditedUser.BalanceTime)
	require.Equal(t, 25, creditedUser.BalancePoints)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_id = ?", order.OrderID).First(&balanceLog).Error)
	require.Equal(t, models.BalanceLogTypeRecharge, balanceLog.Type)
	require.Equal(t, 7, balanceLog.BeforeTime)
	require.Equal(t, 37, balanceLog.AfterTime)
	require.Equal(t, 5, balanceLog.BeforePoints)
	require.Equal(t, 25, balanceLog.AfterPoints)

	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", order.OrderID).Count(&auditCount).Error)
	require.Equal(t, int64(2), auditCount)

	session := models.Session{
		SessionID:       "session-commerce-e2e",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-commerce-e2e",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Create(&session).Error)

	authContext, err := sessionService.BuildSessionAuthContext(session.SessionToken)
	require.NoError(t, err)
	require.Empty(t, authContext.Failure)
	require.Equal(t, app.AppID, authContext.App.AppID)
	require.Equal(t, user.UserID, authContext.User.UserID)

	deductResult, err := sessionService.DeductPoints(authContext.User, 4)
	require.NoError(t, err)
	require.Equal(t, 4, deductResult.Deducted)
	require.Equal(t, 21, deductResult.BalancePoints)

	var deductedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&deductedUser).Error)
	require.Equal(t, 21, deductedUser.BalancePoints)
}

func TestCommerceLicenseE2EPathPaymentCallbackIsIdempotentAndRejectsUnderpayment(t *testing.T) {
	db := setupCommerceLicenseE2ETestDB(t)
	callbackService := NewPaymentCallbackService(db)

	app := models.App{
		AppID:             "app-commerce-e2e-idempotent",
		UserID:            "owner-commerce-e2e",
		Name:              "Commerce E2E Idempotent",
		Status:            "active",
		MarketEnabled:     true,
		MarketAutoDeliver: true,
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:        "user-commerce-e2e-idempotent",
		AppID:         app.AppID,
		Username:      "idempotent_user",
		Status:        models.UserStatusActive,
		BalancePoints: 10,
		BalanceTime:   5,
	}).Error)
	paidOrder := models.Order{
		OrderID:     "order-commerce-e2e-idempotent",
		OrderNo:     "ORD-COMMERCE-E2E-IDEMPOTENT",
		AppID:       app.AppID,
		UserID:      "user-commerce-e2e-idempotent",
		Username:    "idempotent_user",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
		TimeValue:   3,
		PointsValue: 7,
	}
	underpaidOrder := models.Order{
		OrderID:     "order-commerce-e2e-underpaid",
		OrderNo:     "ORD-COMMERCE-E2E-UNDERPAID",
		AppID:       app.AppID,
		UserID:      "user-commerce-e2e-idempotent",
		Username:    "idempotent_user",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
		TimeValue:   30,
		PointsValue: 70,
	}
	require.NoError(t, db.Create(&[]models.Order{paidOrder, underpaidOrder}).Error)

	require.NoError(t, callbackService.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: paidOrder.OrderNo,
		TradeNo: "TRADE-FIRST",
		Amount:  100,
		Status:  payment.PaymentStatusPaid,
	}))
	require.NoError(t, callbackService.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: paidOrder.OrderNo,
		TradeNo: "TRADE-DUPLICATE",
		Amount:  100,
		Status:  payment.PaymentStatusPaid,
	}))
	require.NoError(t, callbackService.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: underpaidOrder.OrderNo,
		TradeNo: "TRADE-UNDERPAID",
		Amount:  99,
		Status:  payment.PaymentStatusPaid,
	}))

	var storedPaid models.Order
	require.NoError(t, db.Where("order_no = ?", paidOrder.OrderNo).First(&storedPaid).Error)
	require.Equal(t, models.OrderStatusDelivered, storedPaid.Status)
	require.Equal(t, "TRADE-FIRST", storedPaid.PaymentNo)

	var storedUnderpaid models.Order
	require.NoError(t, db.Where("order_no = ?", underpaidOrder.OrderNo).First(&storedUnderpaid).Error)
	require.Equal(t, models.OrderStatusPending, storedUnderpaid.Status)
	require.Empty(t, storedUnderpaid.PaymentNo)

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-commerce-e2e-idempotent").First(&user).Error)
	require.Equal(t, 8, user.BalanceTime)
	require.Equal(t, 17, user.BalancePoints)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("license_user_id = ?", user.UserID).Count(&balanceLogCount).Error)
	require.Equal(t, int64(1), balanceLogCount)

	var paidAuditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", paidOrder.OrderID).Count(&paidAuditCount).Error)
	require.Equal(t, int64(2), paidAuditCount)

	var underpaidAuditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", underpaidOrder.OrderID).Count(&underpaidAuditCount).Error)
	require.Equal(t, int64(0), underpaidAuditCount)
}
