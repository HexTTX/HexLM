package services

import (
	"errors"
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
	))
	return db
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
	require.NoError(t, err)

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
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_no = ?", "ORD-PAYMENT-DELIVER-FAIL").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)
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
