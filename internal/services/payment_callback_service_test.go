/******************************************************************************
 *  File: internal/services/payment_callback_service_test.go
 *  Description: Unit tests for payment_callback_service module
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
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/payment"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupPaymentCallbackServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(
		&models.PaymentChannel{},
		&models.Order{},
		&models.PaymentLimitBucket{},
		&models.PaymentLimitReservation{},
		&models.App{},
		&models.LicenseUser{},
		&models.BalanceLog{},
		&models.OrderAuditLog{},
		&models.PromotionUsage{},
		&models.ShopPaymentReceipt{},
		&models.ShopOrderAccess{},
		&models.OrderFulfillment{},
	))
	return db
}

func TestPaymentCallbackServiceRejectsLegacyShopCallbackFromWrongChannel(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	expectedChannelID := "legacy-expected-channel"
	order := &models.Order{
		OrderID: "legacy-wrong-channel-order", OrderNo: "ORD-LEGACY-WRONG-CHANNEL", AppID: "legacy-wrong-channel-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10, PaymentMethod: "alipay",
		PaymentProvider: "alipay", PaymentChannelID: &expectedChannelID,
	}
	require.NoError(t, db.Create(order).Error)
	seedReviewFUL020Reservation(t, db, "2026-08-09", "legacy-buyer", expectedChannelID, order, 1000)

	err := service.HandlePaymentSuccessWithProvider(&payment.PaymentNotification{
		OrderNo: order.OrderNo, TradeNo: "legacy-wrong-channel-trade", Status: payment.PaymentStatusPaid,
		Disposition: payment.QueryDispositionPaid, Currency: "CNY", AmountMinor: 1000,
	}, "alipay", "legacy-other-channel")
	require.ErrorIs(t, err, ErrShopPaymentEvidenceInvalid)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPending, stored.Status)
	require.Empty(t, stored.PaymentNo)
	var receiptCount int64
	require.NoError(t, db.Model(&models.ShopPaymentReceipt{}).Where("order_id = ?", order.OrderID).Count(&receiptCount).Error)
	require.Zero(t, receiptCount)
}

func TestPaymentCallbackServiceRoutesLegacyShopPaymentThroughReceiptManualReview(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	channelID := "legacy-valid-channel"
	paidAt := time.Now().UTC()
	order := &models.Order{
		OrderID: "legacy-valid-order", OrderNo: "ORD-LEGACY-VALID", AppID: "legacy-valid-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10, PaymentMethod: "alipay",
		PaymentProvider: "alipay", PaymentChannelID: &channelID,
	}
	require.NoError(t, db.Create(order).Error)
	seedReviewFUL020Reservation(t, db, "2026-08-09", "legacy-buyer", channelID, order, 1000)

	require.NoError(t, service.HandlePaymentSuccessWithProvider(&payment.PaymentNotification{
		OrderNo: order.OrderNo, TradeNo: "legacy-valid-trade", Status: payment.PaymentStatusPaid,
		Disposition: payment.QueryDispositionPaid, Currency: "CNY", AmountMinor: 1000, PaidAt: &paidAt,
	}, "alipay", channelID))

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPaid, stored.Status)
	require.Equal(t, "legacy-valid-trade", stored.PaymentNo)

	var receipt models.ShopPaymentReceipt
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&receipt).Error)
	require.Equal(t, models.ShopPaymentReceiptStatusVerified, receipt.Status)
	var fulfillment models.OrderFulfillment
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&fulfillment).Error)
	require.Equal(t, models.OrderFulfillmentStatusManualReview, fulfillment.Status)
	require.Equal(t, "legacy_order", fulfillment.ReviewReason)
	requireReviewFUL020ReservationStatus(t, db, order.OrderID, models.PaymentLimitReservationStatusSettled)
}

func TestPaymentCallbackServiceUsesReceiveTimeOnlyBeforeManagedShopExpiry(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "managed-receive-time-channel", Code: "alipay", Name: "Managed Receive Time", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "managed-receive-time-order", OrderNo: "ORD-MANAGED-RECEIVE-TIME", AppID: "managed-receive-time-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10, PaymentChannelID: &channel.ID,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID}).Error)
	seedReviewFUL020Reservation(t, db, "2026-08-09", "managed-receive-time-buyer", channel.ID, order, 1000)

	require.NoError(t, service.HandlePaymentSuccessWithProvider(&payment.PaymentNotification{
		OrderNo: order.OrderNo, TradeNo: "managed-receive-time-trade", Status: payment.PaymentStatusPaid,
		Disposition: payment.QueryDispositionPaid, Currency: "CNY", AmountMinor: 1000,
	}, "alipay", channel.ID))

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPaid, stored.Status)
	require.NotNil(t, stored.PaidAt)
	require.False(t, stored.PaidAt.Before(now))
	var fulfillment models.OrderFulfillment
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&fulfillment).Error)
	require.Equal(t, models.OrderFulfillmentStatusPending, fulfillment.Status)
}

func seedReviewFUL020Reservation(t *testing.T, db *gorm.DB, businessDate, buyerKey, channelKey string, order *models.Order, amount int64) {
	t.Helper()
	require.NoError(t, db.Create([]models.PaymentLimitBucket{
		{BusinessDate: businessDate, ScopeType: models.PaymentLimitScopeBuyer, ScopeKey: buyerKey, ReservedAmount: amount},
		{BusinessDate: businessDate, ScopeType: models.PaymentLimitScopeChannel, ScopeKey: channelKey, ReservedAmount: amount},
		{BusinessDate: businessDate, ScopeType: models.PaymentLimitScopePlatform, ScopeKey: models.PaymentLimitPlatformScopeKey, ReservedAmount: amount},
	}).Error)
	require.NoError(t, db.Create(&models.PaymentLimitReservation{
		OrderID:          order.OrderID,
		OrderNo:          order.OrderNo,
		BusinessDate:     businessDate,
		BuyerScopeKey:    buyerKey,
		ChannelScopeKey:  channelKey,
		PlatformScopeKey: models.PaymentLimitPlatformScopeKey,
		AmountFen:        amount,
		Status:           models.PaymentLimitReservationStatusReserved,
	}).Error)
}

func requireReviewFUL020BucketAmounts(t *testing.T, db *gorm.DB, businessDate, buyerKey, channelKey string, reserved, settled int64) {
	t.Helper()
	for _, scope := range []struct {
		scopeType string
		scopeKey  string
	}{
		{scopeType: models.PaymentLimitScopeBuyer, scopeKey: buyerKey},
		{scopeType: models.PaymentLimitScopeChannel, scopeKey: channelKey},
		{scopeType: models.PaymentLimitScopePlatform, scopeKey: models.PaymentLimitPlatformScopeKey},
	} {
		var bucket models.PaymentLimitBucket
		require.NoError(t, db.Where("business_date = ? AND scope_type = ? AND scope_key = ?", businessDate, scope.scopeType, scope.scopeKey).First(&bucket).Error)
		require.Equal(t, reserved, bucket.ReservedAmount, scope.scopeType)
		require.Equal(t, settled, bucket.SettledAmount, scope.scopeType)
	}
}

func requireReviewFUL020ReservationStatus(t *testing.T, db *gorm.DB, orderID, want string) {
	t.Helper()
	var reservation models.PaymentLimitReservation
	require.NoError(t, db.Where("order_id = ?", orderID).First(&reservation).Error)
	require.Equal(t, want, reservation.Status)
}

func TestPaymentCallbackServiceGetChannelConfig(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)

	channels := []models.PaymentChannel{
		{ID: "channel-alipay", Code: "alipay-main", Name: "Alipay", Type: "online", Status: models.PaymentChannelStatusActive, UserID: "owner", Config: `{"app_id":"ali-app","private_key":"ali-private","public_key":"ali-public","sandbox":true}`},
		{ID: "channel-wxpay", Code: "wxpay-main", Name: "Wxpay", Type: "online", Status: models.PaymentChannelStatusActive, UserID: "owner", Config: `{"app_id":"wx-app","mch_id":"mch-1","api_v3_key":"v3","private_key":"wx-private","serial_no":"serial"}`},
	}
	require.NoError(t, db.Create(&channels).Error)

	alipayConfig, err := service.GetAlipayChannelConfig("alipay-main")
	require.NoError(t, err)
	require.Equal(t, "ali-app", alipayConfig.AppID)
	require.Equal(t, "ali-private", alipayConfig.PrivateKey)
	require.True(t, alipayConfig.Sandbox)

	wxpayConfig, err := service.GetWxpayChannelConfig("channel-wxpay")
	require.NoError(t, err)
	require.Equal(t, "wx-app", wxpayConfig.AppID)
	require.Equal(t, "mch-1", wxpayConfig.MchID)
}

func TestPaymentCallbackServiceGetChannelConfigInvalidJSON(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-invalid",
		Code:   "invalid",
		Name:   "Invalid",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		UserID: "owner",
		Config: `{bad-json`,
	}).Error)

	_, err := service.GetAlipayChannelConfig("invalid")
	require.Error(t, err)
}

func TestPaymentCallbackServiceUsesShopOrderSnapshotAfterChannelDisabled(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	channelID := "channel-callback-snapshot"
	channel := &models.PaymentChannel{
		ID: channelID, Code: "alipay", Name: "Snapshot Alipay", Type: "online", UserID: "owner",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"snapshot-app","private_key":"snapshot-private","public_key":"snapshot-public"}`,
	}
	require.NoError(t, db.Create(channel).Error)
	order := &models.Order{
		OrderID: "order-callback-snapshot", OrderNo: "ORD-CALLBACK-SNAPSHOT", AppID: "app-callback-snapshot",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 12.34,
		PaymentChannelID: &channelID, PaymentMethod: channel.Code,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, time.Now().UTC()))
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Model(&models.PaymentChannel{}).Where("id = ?", channelID).Update("status", models.PaymentChannelStatusInactive).Error)

	candidates, err := service.ResolvePaymentCallbackChannels(order.OrderNo, channelID, "alipay")
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, channelID, candidates[0].ID)
	require.Equal(t, channel.Config, candidates[0].Config)
	require.Equal(t, models.PaymentChannelStatusActive, candidates[0].Status)
}

func TestPaymentCallbackServiceRejectsTamperedShopOrderSnapshot(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	channelID := "channel-callback-tampered"
	channel := &models.PaymentChannel{ID: channelID, Code: "alipay", Name: "Tampered", Type: "online", UserID: "owner", Status: models.PaymentChannelStatusActive, Config: `{"app_id":"app","private_key":"private","public_key":"public"}`}
	require.NoError(t, db.Create(channel).Error)
	order := &models.Order{OrderID: "order-callback-tampered", OrderNo: "ORD-CALLBACK-TAMPERED", AppID: "app-callback-tampered", Source: "shop", Status: models.OrderStatusPending, TotalAmount: 1, PaymentChannelID: &channelID, PaymentMethod: channel.Code}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, time.Now().UTC()))
	order.PaymentChannelSnapshotFingerprint = "00"
	require.NoError(t, db.Create(order).Error)

	_, err := service.ResolvePaymentCallbackChannels(order.OrderNo, channelID, "alipay")
	require.ErrorIs(t, err, ErrShopPaymentEvidenceInvalid)
}

func TestPaymentCallbackServiceBindsVerifiedWxpayCandidateToExactOrderSnapshot(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	channelID := "channel-wxpay-binding"
	oldChannel := &models.PaymentChannel{
		ID: channelID, Code: "wxpay", Name: "Wxpay Binding", Type: "online", UserID: "owner",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"wx-old","mch_id":"mch","api_v3_key":"old-key","private_key":"old-private"}`,
	}
	require.NoError(t, db.Create(oldChannel).Error)
	order := &models.Order{
		OrderID: "order-wxpay-binding", OrderNo: "ORD-WXPAY-BINDING", AppID: "app-wxpay-binding",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 1,
		PaymentMethod: oldChannel.Code, PaymentChannelID: &channelID,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, oldChannel, time.Now().UTC()))
	require.NoError(t, db.Create(order).Error)

	newChannel := *oldChannel
	newChannel.Config = `{"app_id":"wx-new","mch_id":"mch","api_v3_key":"new-key","private_key":"new-private"}`
	require.NoError(t, db.Model(&models.PaymentChannel{}).Where("id = ?", channelID).Update("config", newChannel.Config).Error)

	_, err := service.BindVerifiedPaymentCallbackChannel(order.OrderNo, channelID, "wxpay", &newChannel)
	require.ErrorIs(t, err, ErrShopPaymentEvidenceInvalid)
	metadataOnlyChannel := *oldChannel
	metadataOnlyChannel.Code = "wechat"
	metadataOnlyChannel.Name = "Renamed Wxpay Binding"
	metadataOnlyChannel.Type = "renamed-online"
	bound, err := service.BindVerifiedPaymentCallbackChannel(order.OrderNo, channelID, "wxpay", &metadataOnlyChannel)
	require.NoError(t, err)
	require.Equal(t, oldChannel.Config, bound.Config)
	bound, err = service.BindVerifiedPaymentCallbackChannel(order.OrderNo, channelID, "wxpay", oldChannel)
	require.NoError(t, err)
	require.Equal(t, oldChannel.Config, bound.Config)
}

func TestPaymentCallbackServiceKeepsOlderWxpaySnapshotVersionAfterBusyRotation(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	channelID := "channel-wxpay-rotation"
	oldConfig := `{"app_id":"wx-old","mch_id":"mch-old","api_v3_key":"old-key","private_key":"old-private"}`
	currentConfig := `{"app_id":"wx-current","mch_id":"mch-current","api_v3_key":"current-key","private_key":"current-private"}`
	channel := &models.PaymentChannel{
		ID: channelID, Code: "wxpay", Name: "Wxpay Rotation", Type: "online", UserID: "owner",
		Status: models.PaymentChannelStatusActive, Config: currentConfig,
	}
	require.NoError(t, db.Create(channel).Error)

	baseTime := time.Date(2026, 8, 9, 8, 0, 0, 0, time.UTC)
	oldChannel := *channel
	oldChannel.Config = oldConfig
	oldOrder := &models.Order{
		OrderID: "order-wxpay-old", OrderNo: "ORD-WXPAY-OLD", AppID: "app-wxpay-rotation",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 1,
		PaymentMethod: channel.Code, PaymentChannelID: &channelID, CreatedAt: baseTime,
	}
	require.NoError(t, PrepareShopPaymentOrder(oldOrder, &oldChannel, baseTime))
	require.NoError(t, db.Create(oldOrder).Error)

	for index := 0; index < paymentCallbackProviderCandidateLimit+4; index++ {
		createdAt := baseTime.Add(time.Duration(index+1) * time.Minute)
		order := &models.Order{
			OrderID: fmt.Sprintf("order-wxpay-current-%02d", index), OrderNo: fmt.Sprintf("ORD-WXPAY-CURRENT-%02d", index),
			AppID: "app-wxpay-rotation", Source: "shop", Status: models.OrderStatusPending, TotalAmount: 1,
			PaymentMethod: channel.Code, PaymentChannelID: &channelID, CreatedAt: createdAt,
		}
		require.NoError(t, PrepareShopPaymentOrder(order, channel, createdAt))
		require.NoError(t, db.Create(order).Error)
	}

	candidates, err := service.ResolvePaymentCallbackChannels("", channelID, "wxpay")
	require.NoError(t, err)
	require.Len(t, candidates, 2)
	require.Contains(t, []string{candidates[0].Config, candidates[1].Config}, oldConfig)
	require.Contains(t, []string{candidates[0].Config, candidates[1].Config}, currentConfig)
}

func TestPaymentCallbackServiceBoundsWxpaySnapshotVersionsIncludingActiveFallback(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	channelID := "channel-wxpay-bounded"
	activeConfig := `{"app_id":"wx-active","mch_id":"mch-active","api_v3_key":"active-key","private_key":"active-private"}`
	channel := &models.PaymentChannel{
		ID: channelID, Code: "wxpay", Name: "Wxpay Bounded", Type: "online", UserID: "owner",
		Status: models.PaymentChannelStatusActive, Config: activeConfig,
	}
	require.NoError(t, db.Create(channel).Error)

	baseTime := time.Date(2026, 8, 9, 9, 0, 0, 0, time.UTC)
	for index := 0; index < paymentCallbackProviderCandidateLimit+4; index++ {
		snapshotChannel := *channel
		snapshotChannel.Config = fmt.Sprintf(`{"app_id":"wx-%02d","mch_id":"mch-%02d","api_v3_key":"key-%02d","private_key":"private-%02d"}`, index, index, index, index)
		createdAt := baseTime.Add(time.Duration(index) * time.Minute)
		order := &models.Order{
			OrderID: fmt.Sprintf("order-wxpay-bounded-%02d", index), OrderNo: fmt.Sprintf("ORD-WXPAY-BOUNDED-%02d", index),
			AppID: "app-wxpay-bounded", Source: "shop", Status: models.OrderStatusPending, TotalAmount: 1,
			PaymentMethod: channel.Code, PaymentChannelID: &channelID, CreatedAt: createdAt,
		}
		require.NoError(t, PrepareShopPaymentOrder(order, &snapshotChannel, createdAt))
		require.NoError(t, db.Create(order).Error)
	}

	candidates, err := service.ResolvePaymentCallbackChannels("", channelID, "wxpay")
	require.NoError(t, err)
	require.Len(t, candidates, paymentCallbackProviderCandidateLimit)
	configs := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		configs = append(configs, candidate.Config)
	}
	require.Contains(t, configs, activeConfig)
}

func TestPaymentCallbackServiceHandlePaymentSuccessMarksPaid(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	paidAt := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-payment-paid",
		UserID:            "owner-payment",
		Name:              "Payment App",
		MarketAutoDeliver: false,
	}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "app-payment-paid").Update("market_auto_deliver", false).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-paid",
		OrderNo:     "ORD-PAYMENT-PAID",
		AppID:       "app-payment-paid",
		UserID:      "user-payment-paid",
		Username:    "paid_user",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
	}).Error)

	err := service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-PAYMENT-PAID",
		TradeNo: "TRADE-PAID",
		Amount:  100,
		Status:  payment.PaymentStatusPaid,
		PaidAt:  &paidAt,
	})
	require.NoError(t, err)

	var order models.Order
	require.NoError(t, db.Where("order_no = ?", "ORD-PAYMENT-PAID").First(&order).Error)
	require.Equal(t, models.OrderStatusPaid, order.Status)
	require.Equal(t, "TRADE-PAID", order.PaymentNo)
	require.NotNil(t, order.PaidAt)
	var paidAtUnixMS int64
	require.NoError(t, db.Raw("SELECT paid_at_unix_ms FROM orders WHERE order_no = ?", "ORD-PAYMENT-PAID").Scan(&paidAtUnixMS).Error)
	require.Equal(t, paidAt.UnixMilli(), paidAtUnixMS)
	require.Nil(t, order.DeliveredAt)

	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_no = ?", "ORD-PAYMENT-PAID").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)
}

func TestReviewFUL020TwoPublicShopOrdersCannotBothSettlePastDailyLimits(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	previousConfig := DefaultPaymentLimitConfig
	DefaultPaymentLimitConfig = PaymentLimitConfig{
		MinAmount:          1,
		MaxAmount:          100,
		UserDailyLimit:     100,
		ChannelDailyLimit:  100,
		PlatformDailyLimit: 100,
	}
	t.Cleanup(func() {
		DefaultPaymentLimitConfig = previousConfig
	})
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-ful020-daily-limit",
		UserID:            "owner-ful020-daily-limit",
		Name:              "Daily Limit App",
		MarketAutoDeliver: false,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:        "channel-ful020-daily-limit",
		Code:      "ful020-daily-limit",
		Name:      "FUL020 Daily Limit",
		Type:      "online",
		Status:    models.PaymentChannelStatusActive,
		MinAmount: 1,
		MaxAmount: 100,
		Config:    `{"channel_daily_limit":100}`,
	}).Error)
	first := &models.Order{
		OrderID:       "order-ful020-daily-limit-first",
		OrderNo:       "ORD-FUL020-DAILY-LIMIT-FIRST",
		AppID:         "app-ful020-daily-limit",
		Username:      "buyer-ful020-daily-limit",
		PaymentMethod: "ful020-daily-limit",
		Status:        models.OrderStatusPending,
		TotalAmount:   60,
		Source:        "shop",
	}
	second := &models.Order{
		OrderID:       "order-ful020-daily-limit-second",
		OrderNo:       "ORD-FUL020-DAILY-LIMIT-SECOND",
		AppID:         "app-ful020-daily-limit",
		Username:      "buyer-ful020-daily-limit",
		PaymentMethod: "ful020-daily-limit",
		Status:        models.OrderStatusPending,
		TotalAmount:   60,
		Source:        "shop",
	}
	require.NoError(t, db.Create([]*models.Order{first, second}).Error)
	seedReviewFUL020Reservation(t, db, "2026-07-30", first.Username, "channel-ful020-daily-limit", first, 6000)

	for _, order := range []*models.Order{first, second} {
		require.NoError(t, service.HandlePaymentSuccess(&payment.PaymentNotification{
			OrderNo: order.OrderNo,
			TradeNo: "TRADE-" + order.OrderNo,
			Amount:  60,
			Status:  payment.PaymentStatusPaid,
		}))
	}

	var settledTotal float64
	require.NoError(t, db.Model(&models.Order{}).
		Where("source = ? AND username = ? AND payment_method = ? AND status = ?", "shop", first.Username, first.PaymentMethod, models.OrderStatusPaid).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&settledTotal).Error)
	require.Equal(t, 60.0, settledTotal)
}

func TestReviewFUL020PaymentCallbackSettlesReservationOnlyOnce(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	const businessDate = "2026-07-30"
	const buyerKey = "buyer-ful020"
	const channelKey = "channel-ful020"
	order := &models.Order{
		OrderID:       "order-ful020-settlement",
		OrderNo:       "ORD-FUL020-SETTLEMENT",
		AppID:         "app-ful020-settlement",
		Username:      buyerKey,
		PaymentMethod: channelKey,
		Status:        models.OrderStatusPending,
		TotalAmount:   60,
		Source:        "shop",
	}
	require.NoError(t, db.Create(order).Error)
	seedReviewFUL020Reservation(t, db, businessDate, buyerKey, channelKey, order, 6000)

	notification := &payment.PaymentNotification{
		OrderNo: "ORD-FUL020-SETTLEMENT",
		TradeNo: "TRADE-FUL020-SETTLEMENT",
		Amount:  60,
		Status:  payment.PaymentStatusPaid,
	}
	require.NoError(t, service.HandlePaymentSuccess(notification))
	requireReviewFUL020BucketAmounts(t, db, businessDate, buyerKey, channelKey, 0, 6000)
	requireReviewFUL020ReservationStatus(t, db, order.OrderID, "settled")

	require.NoError(t, service.HandlePaymentSuccess(notification))
	requireReviewFUL020BucketAmounts(t, db, businessDate, buyerKey, channelKey, 0, 6000)
	requireReviewFUL020ReservationStatus(t, db, order.OrderID, "settled")

	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_no = ?", notification.OrderNo).Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)
}

func TestReviewFUL020LateCallbackAfterReleasedReservationIsAuditedWithoutFulfillment(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-ful020-released",
		UserID:            "owner-ful020-released",
		Name:              "Released Reservation App",
		MarketAutoDeliver: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:   "user-ful020-released",
		AppID:    "app-ful020-released",
		Username: "buyer-ful020-released",
	}).Error)
	order := &models.Order{
		OrderID:     "order-ful020-released",
		OrderNo:     "ORD-FUL020-RELEASED",
		AppID:       "app-ful020-released",
		UserID:      "user-ful020-released",
		Username:    "buyer-ful020-released",
		Status:      models.OrderStatusCancelled,
		TotalAmount: 60,
		TimeValue:   30,
		PointsValue: 40,
		Source:      "shop",
	}
	require.NoError(t, db.Create(order).Error)
	seedReviewFUL020Reservation(t, db, "2026-07-30", order.Username, "channel-ful020-released", order, 6000)
	require.NoError(t, db.Model(&models.PaymentLimitReservation{}).Where("order_id = ?", order.OrderID).Update("status", models.PaymentLimitReservationStatusReleased).Error)
	require.NoError(t, db.Model(&models.PaymentLimitBucket{}).Where("business_date = ?", "2026-07-30").Update("reserved_amount", 0).Error)

	require.NoError(t, service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-FUL020-RELEASED",
		TradeNo: "TRADE-FUL020-RELEASED",
		Amount:  60,
		Status:  payment.PaymentStatusPaid,
	}))

	var storedOrder models.Order
	require.NoError(t, db.Where("order_no = ?", "ORD-FUL020-RELEASED").First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusCancelled, storedOrder.Status)
	require.Nil(t, storedOrder.DeliveredAt)
	requireReviewFUL020ReservationStatus(t, db, storedOrder.OrderID, "released")
	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-ful020-released").First(&user).Error)
	require.Zero(t, user.BalanceTime)
	require.Zero(t, user.BalancePoints)
	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_no = ?", "ORD-FUL020-RELEASED").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)
}

func TestFUL010PaymentCallbackConsumesPromotionUsage(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	paidAt := time.Date(2026, 7, 22, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-ful010-payment",
		UserID:            "owner-ful010-payment",
		Name:              "Promotion Payment App",
		MarketAutoDeliver: false,
	}).Error)
	order := &models.Order{
		OrderID:     "order-ful010-payment",
		OrderNo:     "ORD-FUL010-PAYMENT",
		AppID:       "app-ful010-payment",
		Username:    "promotion-buyer",
		Status:      models.OrderStatusPending,
		TotalAmount: 15,
		Source:      "shop",
	}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.PromotionUsage{
		UsageID:        "usage-ful010-payment",
		PromotionID:    "promotion-ful010-payment",
		AppID:          "app-ful010-payment",
		OrderID:        "order-ful010-payment",
		DiscountAmount: 5,
		Status:         models.PromotionUsageStatusReserved,
	}).Error)
	seedReviewFUL020Reservation(t, db, "2026-07-22", "username:promotion-buyer", "channel-ful010-payment", order, 1500)

	require.NoError(t, service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-FUL010-PAYMENT",
		TradeNo: "TRADE-FUL010-PAYMENT",
		Amount:  15,
		Status:  payment.PaymentStatusPaid,
		PaidAt:  &paidAt,
	}))

	var usage models.PromotionUsage
	require.NoError(t, db.Where("usage_id = ?", "usage-ful010-payment").First(&usage).Error)
	require.Equal(t, models.PromotionUsageStatusConsumed, usage.Status)
	require.NotNil(t, usage.ConsumedAt)
	consumedAt := *usage.ConsumedAt

	require.NoError(t, service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-FUL010-PAYMENT",
		TradeNo: "TRADE-FUL010-PAYMENT",
		Amount:  15,
		Status:  payment.PaymentStatusPaid,
		PaidAt:  &paidAt,
	}))
	require.NoError(t, db.Where("usage_id = ?", "usage-ful010-payment").First(&usage).Error)
	require.Equal(t, models.PromotionUsageStatusConsumed, usage.Status)
	require.Equal(t, consumedAt, *usage.ConsumedAt)

	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", "order-ful010-payment").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)
}

func TestPaymentCallbackServiceHandlePaymentSuccessIdempotentForNonPendingOrder(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-idempotent",
		OrderNo:     "ORD-PAYMENT-IDEMPOTENT",
		AppID:       "app-payment-idempotent",
		Status:      models.OrderStatusPaid,
		PaymentNo:   "TRADE-OLD",
		TotalAmount: 100,
	}).Error)

	err := service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-PAYMENT-IDEMPOTENT",
		TradeNo: "TRADE-NEW",
		Amount:  100,
		Status:  payment.PaymentStatusPaid,
	})
	require.NoError(t, err)

	var order models.Order
	require.NoError(t, db.Where("order_no = ?", "ORD-PAYMENT-IDEMPOTENT").First(&order).Error)
	require.Equal(t, models.OrderStatusPaid, order.Status)
	require.Equal(t, "TRADE-OLD", order.PaymentNo)
}

func TestPaymentCallbackServiceHandlePaymentSuccessAmountMismatchDoesNotUpdate(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-mismatch",
		OrderNo:     "ORD-PAYMENT-MISMATCH",
		AppID:       "app-payment-mismatch",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
	}).Error)

	err := service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-PAYMENT-MISMATCH",
		TradeNo: "TRADE-MISMATCH",
		Amount:  99,
		Status:  payment.PaymentStatusPaid,
	})
	require.NoError(t, err)

	var order models.Order
	require.NoError(t, db.Where("order_no = ?", "ORD-PAYMENT-MISMATCH").First(&order).Error)
	require.Equal(t, models.OrderStatusPending, order.Status)
	require.Empty(t, order.PaymentNo)
}

func TestPaymentCallbackServiceRejectsTradeNoAlreadyUsedByAnotherOrder(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-existing-trade",
		OrderNo:     "ORD-PAYMENT-EXISTING-TRADE",
		AppID:       "app-payment-trade",
		Status:      models.OrderStatusPaid,
		PaymentNo:   "TRADE-REUSED",
		TotalAmount: 100,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-reused-trade",
		OrderNo:     "ORD-PAYMENT-REUSED-TRADE",
		AppID:       "app-payment-trade",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
	}).Error)

	err := service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-PAYMENT-REUSED-TRADE",
		TradeNo: "TRADE-REUSED",
		Amount:  100,
		Status:  payment.PaymentStatusPaid,
	})
	require.ErrorIs(t, err, ErrPaymentTradeNumberConflict)

	var order models.Order
	require.NoError(t, db.Where("order_no = ?", "ORD-PAYMENT-REUSED-TRADE").First(&order).Error)
	require.Equal(t, models.OrderStatusPending, order.Status)
	require.Empty(t, order.PaymentNo)
}

func TestPaymentCallbackServiceHandlePaymentSuccessAutoDeliver(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-payment-deliver",
		UserID:            "owner-payment",
		Name:              "Deliver App",
		MarketAutoDeliver: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:        "user-payment-deliver",
		AppID:         "app-payment-deliver",
		Username:      "deliver_user",
		BalanceTime:   10,
		BalancePoints: 20,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-deliver",
		OrderNo:     "ORD-PAYMENT-DELIVER",
		AppID:       "app-payment-deliver",
		UserID:      "user-payment-deliver",
		Username:    "deliver_user",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
		TimeValue:   30,
		PointsValue: 40,
	}).Error)

	err := service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-PAYMENT-DELIVER",
		TradeNo: "TRADE-DELIVER",
		Amount:  100,
		Status:  payment.PaymentStatusPaid,
	})
	require.NoError(t, err)

	var order models.Order
	require.NoError(t, db.Where("order_no = ?", "ORD-PAYMENT-DELIVER").First(&order).Error)
	require.Equal(t, models.OrderStatusDelivered, order.Status)
	require.NotNil(t, order.DeliveredAt)

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-payment-deliver").First(&user).Error)
	require.Equal(t, 40, user.BalanceTime)
	require.Equal(t, 60, user.BalancePoints)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_id = ?", "order-payment-deliver").First(&balanceLog).Error)
	require.Equal(t, 10, balanceLog.BeforeTime)
	require.Equal(t, 40, balanceLog.AfterTime)
	require.Equal(t, 20, balanceLog.BeforePoints)
	require.Equal(t, 60, balanceLog.AfterPoints)

	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_no = ?", "ORD-PAYMENT-DELIVER").Count(&auditCount).Error)
	require.Equal(t, int64(2), auditCount)
}

func TestPaymentCallbackServiceConcurrentSuccessOnlyDeliversOnce(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-payment-concurrent",
		UserID:            "owner-payment",
		Name:              "Concurrent Deliver App",
		MarketAutoDeliver: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:        "user-payment-concurrent",
		AppID:         "app-payment-concurrent",
		Username:      "concurrent_user",
		BalanceTime:   10,
		BalancePoints: 20,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-concurrent",
		OrderNo:     "ORD-PAYMENT-CONCURRENT",
		AppID:       "app-payment-concurrent",
		UserID:      "user-payment-concurrent",
		Username:    "concurrent_user",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
		TimeValue:   30,
		PointsValue: 40,
	}).Error)

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- service.HandlePaymentSuccess(&payment.PaymentNotification{
				OrderNo: "ORD-PAYMENT-CONCURRENT",
				TradeNo: "TRADE-CONCURRENT",
				Amount:  100,
				Status:  payment.PaymentStatusPaid,
			})
		}()
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-payment-concurrent").First(&user).Error)
	require.Equal(t, 40, user.BalanceTime)
	require.Equal(t, 60, user.BalancePoints)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", "order-payment-concurrent").Count(&balanceLogCount).Error)
	require.Equal(t, int64(1), balanceLogCount)

	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_no = ?", "ORD-PAYMENT-CONCURRENT").Count(&auditCount).Error)
	require.Equal(t, int64(2), auditCount)
}

func TestPaymentCallbackServiceHandlePaymentSuccessAutoDeliverFailureRollsBackToPaid(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-payment-deliver-fail",
		UserID:            "owner-payment",
		Name:              "Deliver Fail App",
		MarketAutoDeliver: true,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-deliver-fail",
		OrderNo:     "ORD-PAYMENT-DELIVER-FAIL",
		AppID:       "app-payment-deliver-fail",
		UserID:      "missing-user",
		Username:    "missing_user",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
		TimeValue:   30,
		PointsValue: 40,
	}).Error)

	err := service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-PAYMENT-DELIVER-FAIL",
		TradeNo: "TRADE-DELIVER-FAIL",
		Amount:  100,
		Status:  payment.PaymentStatusPaid,
	})
	require.NoError(t, err)

	var order models.Order
	require.NoError(t, db.Where("order_no = ?", "ORD-PAYMENT-DELIVER-FAIL").First(&order).Error)
	require.Equal(t, models.OrderStatusPaid, order.Status)
	require.Nil(t, order.DeliveredAt)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", "order-payment-deliver-fail").Count(&balanceLogCount).Error)
	require.Equal(t, int64(0), balanceLogCount)

	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_no = ? AND action IN ?", "ORD-PAYMENT-DELIVER-FAIL", []string{models.OrderAuditPaid, models.OrderAuditFulfillmentFailed}).Count(&auditCount).Error)
	require.Equal(t, int64(2), auditCount)

	var fulfillment models.OrderFulfillment
	require.NoError(t, db.Where("order_id = ?", "order-payment-deliver-fail").First(&fulfillment).Error)
	require.Equal(t, models.OrderFulfillmentStatusFailed, fulfillment.Status)
	require.Equal(t, 1, fulfillment.AttemptCount)
}

func TestPaymentCallbackServiceRollsBackWhenPaymentAuditWriteFails(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-audit-failure",
		OrderNo:     "ORD-PAYMENT-AUDIT-FAILURE",
		AppID:       "app-payment-audit-failure",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
	}).Error)
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("fail_payment_audit", func(tx *gorm.DB) {
		if auditLog, ok := tx.Statement.Dest.(*models.OrderAuditLog); ok && auditLog.Action == models.OrderAuditPaid {
			_ = tx.AddError(errors.New("payment audit insert failed"))
		}
	}))

	err := service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-PAYMENT-AUDIT-FAILURE",
		TradeNo: "TRADE-PAYMENT-AUDIT-FAILURE",
		Amount:  100,
		Status:  payment.PaymentStatusPaid,
	})
	require.Error(t, err)

	var order models.Order
	require.NoError(t, db.Where("order_id = ?", "order-payment-audit-failure").First(&order).Error)
	require.Equal(t, models.OrderStatusPending, order.Status)
	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", order.OrderID).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestPaymentCallbackServiceRollsBackWhenDeliveryAuditWriteFails(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-delivery-audit-failure",
		UserID:            "owner-delivery-audit-failure",
		Name:              "Delivery Audit Failure",
		MarketAutoDeliver: true,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:        "user-delivery-audit-failure",
		AppID:         "app-delivery-audit-failure",
		Username:      "delivery_audit_failure",
		BalanceTime:   5,
		BalancePoints: 7,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-delivery-audit-failure",
		OrderNo:     "ORD-DELIVERY-AUDIT-FAILURE",
		AppID:       "app-delivery-audit-failure",
		UserID:      "user-delivery-audit-failure",
		Username:    "delivery_audit_failure",
		Status:      models.OrderStatusPending,
		TotalAmount: 100,
		TimeValue:   30,
		PointsValue: 40,
	}).Error)
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("fail_delivery_audit", func(tx *gorm.DB) {
		if auditLog, ok := tx.Statement.Dest.(*models.OrderAuditLog); ok && auditLog.Action == models.OrderAuditDelivered {
			_ = tx.AddError(errors.New("delivery audit insert failed"))
		}
	}))

	err := service.HandlePaymentSuccess(&payment.PaymentNotification{
		OrderNo: "ORD-DELIVERY-AUDIT-FAILURE",
		TradeNo: "TRADE-DELIVERY-AUDIT-FAILURE",
		Amount:  100,
		Status:  payment.PaymentStatusPaid,
	})
	require.Error(t, err)

	var order models.Order
	require.NoError(t, db.Where("order_id = ?", "order-delivery-audit-failure").First(&order).Error)
	require.Equal(t, models.OrderStatusPending, order.Status)
	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-delivery-audit-failure").First(&user).Error)
	require.Equal(t, 5, user.BalanceTime)
	require.Equal(t, 7, user.BalancePoints)
	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", order.OrderID).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestPaymentCallbackServiceRetriesFailedFulfillmentExactlyOnce(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "retry-user", AppID: "retry-app", Username: "retry", BalanceTime: 2, BalancePoints: 3}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "retry-order", OrderNo: "ORD-RETRY", AppID: "retry-app", UserID: "retry-user", Status: models.OrderStatusPaid, TimeValue: 30, PointsValue: 40}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{AppID: "retry-app", OrderID: "retry-order", OrderNo: "ORD-RETRY", Status: models.OrderFulfillmentStatusFailed, AttemptCount: 1, NextAttemptAt: &now, LastError: "missing user"}).Error)

	require.NoError(t, service.RetryPaymentOrderFulfillment("ORD-RETRY"))

	var order models.Order
	require.NoError(t, db.First(&order, "order_id = ?", "retry-order").Error)
	require.Equal(t, models.OrderStatusDelivered, order.Status)
	var fulfillment models.OrderFulfillment
	require.NoError(t, db.First(&fulfillment, "order_id = ?", "retry-order").Error)
	require.Equal(t, models.OrderFulfillmentStatusDelivered, fulfillment.Status)
	var user models.LicenseUser
	require.NoError(t, db.First(&user, "user_id = ?", "retry-user").Error)
	require.Equal(t, 32, user.BalanceTime)
	require.Equal(t, 43, user.BalancePoints)
	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", "retry-order").Count(&balanceLogCount).Error)
	require.Equal(t, int64(1), balanceLogCount)
}

func TestPaymentCallbackServiceConcurrentFulfillmentRetryCreditsOnce(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "concurrent-retry-user", AppID: "concurrent-retry-app", Username: "retry", BalanceTime: 1, BalancePoints: 1}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "concurrent-retry-order", OrderNo: "ORD-CONCURRENT-RETRY", AppID: "concurrent-retry-app", UserID: "concurrent-retry-user", Status: models.OrderStatusPaid, TimeValue: 10, PointsValue: 20}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{AppID: "concurrent-retry-app", OrderID: "concurrent-retry-order", OrderNo: "ORD-CONCURRENT-RETRY", Status: models.OrderFulfillmentStatusFailed, AttemptCount: 1, NextAttemptAt: &now}).Error)

	results := make(chan error, 2)
	go func() { results <- service.RetryPaymentOrderFulfillment("ORD-CONCURRENT-RETRY") }()
	go func() { results <- service.RetryPaymentOrderFulfillment("ORD-CONCURRENT-RETRY") }()
	<-results
	<-results
	var user models.LicenseUser
	require.NoError(t, db.First(&user, "user_id = ?", "concurrent-retry-user").Error)
	require.Equal(t, 11, user.BalanceTime)
	require.Equal(t, 21, user.BalancePoints)
	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", "concurrent-retry-order").Count(&balanceLogCount).Error)
	require.Equal(t, int64(1), balanceLogCount)
}

func TestPaymentCallbackServiceRetryFulfillmentExhaustionRequiresManualReview(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.Order{OrderID: "exhausted-order", OrderNo: "ORD-EXHAUSTED", AppID: "exhausted-app", UserID: "missing-retry-user", Status: models.OrderStatusPaid, TimeValue: 10}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{AppID: "exhausted-app", OrderID: "exhausted-order", OrderNo: "ORD-EXHAUSTED", Status: models.OrderFulfillmentStatusFailed, AttemptCount: paymentFulfillmentMaxAttempts - 1, NextAttemptAt: &now}).Error)

	require.Error(t, service.RetryPaymentOrderFulfillment("ORD-EXHAUSTED"))
	var fulfillment models.OrderFulfillment
	require.NoError(t, db.First(&fulfillment, "order_id = ?", "exhausted-order").Error)
	require.Equal(t, models.OrderFulfillmentStatusManualReview, fulfillment.Status)
	require.Equal(t, paymentFulfillmentMaxAttempts, fulfillment.AttemptCount)
	require.Nil(t, fulfillment.NextAttemptAt)
}

func TestPaymentCallbackServiceBalanceLogFailurePersistsFulfillmentFailure(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: "balance-log-failure-app", UserID: "owner", Name: "Balance Log Failure", MarketAutoDeliver: true}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "balance-log-failure-user", AppID: "balance-log-failure-app", Username: "balance-failure", BalanceTime: 4, BalancePoints: 5}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "balance-log-failure-order", OrderNo: "ORD-BALANCE-LOG-FAILURE", AppID: "balance-log-failure-app", UserID: "balance-log-failure-user", Status: models.OrderStatusPending, TotalAmount: 100, TimeValue: 30, PointsValue: 40}).Error)
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("fail_payment_balance_log", func(tx *gorm.DB) {
		if balanceLog, ok := tx.Statement.Dest.(*models.BalanceLog); ok && balanceLog.RelatedID == "balance-log-failure-order" {
			_ = tx.AddError(errors.New("balance log insert failed"))
		}
	}))

	require.NoError(t, service.HandlePaymentSuccess(&payment.PaymentNotification{OrderNo: "ORD-BALANCE-LOG-FAILURE", TradeNo: "TRADE-BALANCE-LOG-FAILURE", Amount: 100, Status: payment.PaymentStatusPaid}))
	var user models.LicenseUser
	require.NoError(t, db.First(&user, "user_id = ?", "balance-log-failure-user").Error)
	require.Equal(t, 4, user.BalanceTime)
	require.Equal(t, 5, user.BalancePoints)
	var fulfillment models.OrderFulfillment
	require.NoError(t, db.First(&fulfillment, "order_id = ?", "balance-log-failure-order").Error)
	require.Equal(t, models.OrderFulfillmentStatusFailed, fulfillment.Status)
}

func TestPaymentCallbackServiceProcessDueFulfillmentsDrainsOneTask(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "due-user", AppID: "due-app", Username: "due", BalanceTime: 2, BalancePoints: 3}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "due-order", OrderNo: "ORD-DUE", AppID: "due-app", UserID: "due-user", Status: models.OrderStatusPaid, TimeValue: 30, PointsValue: 40}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{AppID: "due-app", OrderID: "due-order", OrderNo: "ORD-DUE", Status: models.OrderFulfillmentStatusFailed, AttemptCount: 1, NextAttemptAt: &now, LastError: "missing user"}).Error)

	processed, err := service.ProcessDuePaymentFulfillments(context.Background(), now, 1)
	require.NoError(t, err)
	require.Equal(t, 1, processed)

	var fulfillment models.OrderFulfillment
	require.NoError(t, db.First(&fulfillment, "order_id = ?", "due-order").Error)
	require.Equal(t, models.OrderFulfillmentStatusDelivered, fulfillment.Status)
}

func TestPaymentCallbackServiceProcessDueFulfillmentsReturnsZeroWhenEmpty(t *testing.T) {
	db := setupPaymentCallbackServiceTestDB(t)
	service := NewPaymentCallbackService(db)
	now := time.Now().UTC()

	processed, err := service.ProcessDuePaymentFulfillments(context.Background(), now, 5)
	require.NoError(t, err)
	require.Zero(t, processed)

	// 零时间戳回退到当前时刻，不影响空结果。
	processed, err = service.ProcessDuePaymentFulfillments(context.Background(), time.Time{}, 0)
	require.NoError(t, err)
	require.Zero(t, processed)
}
