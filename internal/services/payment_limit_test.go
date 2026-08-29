/******************************************************************************
 *  File: internal/services/payment_limit_test.go
 *  Description: Unit tests for payment_limit module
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
	"math"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupPaymentLimitTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.Order{},
		&models.PaymentChannel{},
		&models.PaymentLimitBucket{},
		&models.PaymentLimitReservation{},
		&models.PaymentChannelReconciliationCase{},
	))
	return db
}

func TestReviewFUL020RebuildCurrentBusinessDayReservationsBlocksOnlyUnrecoverableOrders(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	require.NoError(t, db.Create(&models.App{
		AppID: "app-ful020-rebuild", UserID: "owner-ful020-rebuild", Name: "Rebuild App",
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID: "channel-ful020-rebuild", UserID: "owner-ful020-rebuild", Name: "Rebuild Channel",
		Code: "rebuild-pay", Type: "online", Status: models.PaymentChannelStatusActive,
		MinAmount: 1, MaxAmount: 100, Config: `{"channel_daily_limit":100}`,
	}).Error)
	orders := []models.Order{
		{OrderID: "order-ful020-rebuild-first", OrderNo: "ORD-FUL020-REBUILD-FIRST", AppID: "app-ful020-rebuild", Username: "buyer-ful020-rebuild", PaymentMethod: "rebuild-pay", Status: models.OrderStatusPending, TotalAmount: 60, Source: "shop", CreatedAt: now},
		{OrderID: "order-ful020-rebuild-over-limit", OrderNo: "ORD-FUL020-REBUILD-OVER", AppID: "app-ful020-rebuild", Username: "buyer-ful020-rebuild", PaymentMethod: "rebuild-pay", Status: models.OrderStatusPending, TotalAmount: 60, Source: "shop", CreatedAt: now.Add(time.Minute)},
		{OrderID: "order-ful020-rebuild-missing", OrderNo: "ORD-FUL020-REBUILD-MISSING", AppID: "app-ful020-rebuild", Username: "buyer-ful020-missing", PaymentMethod: "missing-pay", Status: models.OrderStatusPending, TotalAmount: 20, Source: "shop", CreatedAt: now.Add(2 * time.Minute)},
		{OrderID: "order-ful020-rebuild-paid", OrderNo: "ORD-FUL020-REBUILD-PAID", AppID: "app-ful020-rebuild", Username: "buyer-ful020-paid", PaymentMethod: "rebuild-pay", Status: models.OrderStatusPaid, TotalAmount: 20, Source: "shop", CreatedAt: now.Add(3 * time.Minute)},
	}
	require.NoError(t, db.Create(&orders).Error)

	service := NewPaymentLimitService(PaymentLimitConfig{
		MinAmount:          1,
		MaxAmount:          100,
		UserDailyLimit:     100,
		ChannelDailyLimit:  100,
		PlatformDailyLimit: 100,
	}, db)
	require.NoError(t, service.RebuildCurrentBusinessDayReservations(now))
	require.NoError(t, service.RebuildCurrentBusinessDayReservations(now))

	var reservations []models.PaymentLimitReservation
	require.NoError(t, db.Order("order_id ASC").Find(&reservations).Error)
	require.Len(t, reservations, 4)
	statuses := map[string]string{}
	for _, reservation := range reservations {
		statuses[reservation.OrderID] = reservation.Status
	}
	require.Equal(t, models.PaymentLimitReservationStatusReserved, statuses["order-ful020-rebuild-first"])
	require.Equal(t, models.PaymentLimitReservationStatusBlocked, statuses["order-ful020-rebuild-over-limit"])
	require.Equal(t, models.PaymentLimitReservationStatusBlocked, statuses["order-ful020-rebuild-missing"])
	require.Equal(t, models.PaymentLimitReservationStatusSettled, statuses["order-ful020-rebuild-paid"])

	var buckets []models.PaymentLimitBucket
	require.NoError(t, db.Find(&buckets).Error)
	require.Len(t, buckets, 4)
	for _, bucket := range buckets {
		switch bucket.ScopeType {
		case models.PaymentLimitScopeChannel, models.PaymentLimitScopePlatform:
			require.EqualValues(t, 6000, bucket.ReservedAmount)
			require.EqualValues(t, 2000, bucket.SettledAmount)
		case models.PaymentLimitScopeBuyer:
			if bucket.ScopeKey == "username:buyer-ful020-rebuild" {
				require.EqualValues(t, 6000, bucket.ReservedAmount)
				require.Zero(t, bucket.SettledAmount)
			} else {
				require.Zero(t, bucket.ReservedAmount)
				require.EqualValues(t, 2000, bucket.SettledAmount)
			}
		}
	}
}

func seedPaymentLimitOrder(t *testing.T, db *gorm.DB, orderID, userID, method, status string, amount float64, paidAt *time.Time) { // NOSONAR: test fixture mirrors the complete order shape.
	t.Helper()
	var channel models.PaymentChannel
	_ = db.Where("code = ? AND status = ?", method, models.PaymentChannelStatusActive).First(&channel).Error
	var channelID *string
	if channel.ID != "" {
		channelID = &channel.ID
	}
	var paidAtUnixMS *int64
	if paidAt != nil {
		value := paidAt.UnixMilli()
		paidAtUnixMS = &value
	}

	require.NoError(t, db.Create(&models.Order{
		OrderID:          orderID,
		OrderNo:          orderID,
		AppID:            "app-payment-limit",
		UserID:           userID,
		PaymentMethod:    method,
		PaymentChannelID: channelID,
		Status:           status,
		TotalAmount:      amount,
		PaidAt:           paidAt,
		PaidAtUnixMS:     paidAtUnixMS,
	}).Error)
}

func seedPaymentLimitShopOrder(t *testing.T, db *gorm.DB, orderID, username, method, status string, amount float64, paidAt *time.Time) { // NOSONAR: test fixture mirrors the complete shop-order shape.
	t.Helper()
	var channel models.PaymentChannel
	_ = db.Where("code = ? AND status = ?", method, models.PaymentChannelStatusActive).First(&channel).Error
	var channelID *string
	if channel.ID != "" {
		channelID = &channel.ID
	}
	var paidAtUnixMS *int64
	if paidAt != nil {
		value := paidAt.UnixMilli()
		paidAtUnixMS = &value
	}

	require.NoError(t, db.Create(&models.Order{
		OrderID:          orderID,
		OrderNo:          orderID,
		AppID:            "app-payment-limit",
		Username:         username,
		PaymentMethod:    method,
		PaymentChannelID: channelID,
		Status:           status,
		TotalAmount:      amount,
		PaidAt:           paidAt,
		PaidAtUnixMS:     paidAtUnixMS,
		Source:           "shop",
	}).Error)
}

func seedPaymentLimitChannel(t *testing.T, db *gorm.DB, code string, minAmount, maxAmount float64, config string) {
	t.Helper()

	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:        "channel-" + code,
		Name:      code,
		Code:      code,
		Type:      "online",
		Status:    models.PaymentChannelStatusActive,
		MinAmount: minAmount,
		MaxAmount: maxAmount,
		Config:    config,
		UserID:    "admin-payment-limit",
	}).Error)
}

func TestPaymentLimitServiceCheckLimit(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Now()
	seedPaymentLimitChannel(t, db, "alipay", 10, 100, `{"channel_daily_limit":200}`)
	seedPaymentLimitChannel(t, db, "wechat", 10, 100, `{"channel_daily_limit":200}`)
	yesterday := now.Add(-24 * time.Hour)
	seedPaymentLimitOrder(t, db, "order-user", "user-1", "alipay", models.OrderStatusPaid, 70, &now)
	seedPaymentLimitOrder(t, db, "order-channel", "user-2", "alipay", models.OrderStatusDelivered, 120, &now)
	seedPaymentLimitOrder(t, db, "order-platform", "user-3", "wechat", models.OrderStatusCompleted, 80, &now)
	seedPaymentLimitOrder(t, db, "order-yesterday", "user-1", "alipay", models.OrderStatusPaid, 100, &yesterday)
	seedPaymentLimitOrder(t, db, "order-pending", "user-1", "wechat", models.OrderStatusPending, 999, &now)

	service := NewPaymentLimitService(PaymentLimitConfig{
		MinAmount:          10,
		MaxAmount:          100,
		UserDailyLimit:     100,
		ChannelDailyLimit:  200,
		PlatformDailyLimit: 300,
	}, db)

	require.True(t, errors.Is(service.CheckLimit("user-1", "wechat", 5), ErrAmountTooSmall))
	require.True(t, errors.Is(service.CheckLimit("user-1", "wechat", 101), ErrAmountTooLarge))
	require.True(t, errors.Is(service.CheckLimit("user-1", "wechat", 40), ErrDailyLimitExceeded))
	require.True(t, errors.Is(service.CheckLimit("new-user", "alipay", 20), ErrChannelLimitExceeded))
	require.True(t, errors.Is(service.CheckLimit("new-user", "wechat", 40), ErrPlatformLimitExceeded))
	require.NoError(t, service.CheckLimit("new-user", "wechat", 10))
	require.ErrorIs(t, service.CheckLimit("new-user", "wechat", math.NaN()), ErrPaymentAmountInvalid)
	require.ErrorIs(t, service.CheckLimit("new-user", "wechat", math.Inf(1)), ErrPaymentAmountInvalid)
	require.ErrorIs(t, service.CheckLimit("new-user", "wechat", -1), ErrPaymentAmountInvalid)
}

func TestPaymentLimitServiceCheckLimitUsesChannelSingleLimits(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	seedPaymentLimitChannel(t, db, "alipay", 5, 20, `{"channel_daily_limit":0}`)
	seedPaymentLimitChannel(t, db, "wechat", 0, 0, `{"channel_daily_limit":0}`)

	service := NewPaymentLimitService(PaymentLimitConfig{
		MinAmount:         1,
		MaxAmount:         100,
		ChannelDailyLimit: 0,
	}, db)

	require.True(t, errors.Is(service.CheckLimit("user-1", "alipay", 4), ErrAmountTooSmall))
	require.True(t, errors.Is(service.CheckLimit("user-1", "alipay", 21), ErrAmountTooLarge))
	require.NoError(t, service.CheckLimit("user-1", "wechat", 80))
}

func TestPaymentLimitServiceCheckLimitForChannelAndBuyerUsesUsername(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Now()
	seedPaymentLimitChannel(t, db, "alipay", 1, 100, `{"channel_daily_limit":1000}`)
	seedPaymentLimitShopOrder(t, db, "order-shop-buyer", "buyer-name", "alipay", models.OrderStatusPaid, 70, &now)

	var channel models.PaymentChannel
	require.NoError(t, db.Where("code = ?", "alipay").First(&channel).Error)

	service := NewPaymentLimitService(PaymentLimitConfig{
		MinAmount:      1,
		MaxAmount:      100,
		UserDailyLimit: 100,
	}, db)

	require.ErrorIs(t, service.CheckLimitForChannelAndBuyer("", "buyer-name", &channel, 40), ErrDailyLimitExceeded)
	require.NoError(t, service.CheckLimitForChannelAndBuyer("", "other-buyer", &channel, 40))
}

func TestPaymentLimitServiceCheckLimitForChannelScopesDailyAmountByChannelID(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Now()
	channels := []models.PaymentChannel{
		{ID: "channel-tenant-a-alipay", UserID: "tenant-a", Name: "A Alipay", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, Config: `{"channel_daily_limit":100}`},
		{ID: "channel-tenant-b-alipay", UserID: "tenant-b", Name: "B Alipay", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, Config: `{"channel_daily_limit":100}`},
	}
	require.NoError(t, db.Create(&channels).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-tenant-b-alipay",
		OrderNo:       "order-tenant-b-alipay",
		AppID:         "app-tenant-b",
		PaymentMethod: "alipay",
		Status:        models.OrderStatusPaid,
		TotalAmount:   90,
		PaidAt:        &now,
	}).Error)
	require.NoError(t, db.Exec("UPDATE orders SET payment_channel_id = ? WHERE order_id = ?", "channel-tenant-b-alipay", "order-tenant-b-alipay").Error)

	service := NewPaymentLimitService(PaymentLimitConfig{MinAmount: 1, MaxAmount: 100, ChannelDailyLimit: 100}, db)
	require.NoError(t, service.CheckLimitForChannelAndBuyer("", "buyer-a", &channels[0], 20))
}

func TestPaymentLimitServicePendingReconciliationIsScopedToChannelOwner(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Now()
	require.NoError(t, db.Create(&[]models.App{
		{AppID: "app-reconcile-owner-a", UserID: "owner-reconcile-a", Name: "Owner A"},
		{AppID: "app-reconcile-owner-b", UserID: "owner-reconcile-b", Name: "Owner B"},
	}).Error)
	channels := []models.PaymentChannel{
		{ID: "channel-reconcile-owner-a", UserID: "owner-reconcile-a", Name: "A Alipay", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, Config: `{"channel_daily_limit":100}`},
		{ID: "channel-reconcile-owner-b", UserID: "owner-reconcile-b", Name: "B Alipay", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, Config: `{"channel_daily_limit":100}`},
	}
	require.NoError(t, db.Create(&channels).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-reconcile-owner-b",
		OrderNo:       "order-reconcile-owner-b",
		AppID:         "app-reconcile-owner-b",
		PaymentMethod: "alipay",
		Status:        models.OrderStatusPaid,
		TotalAmount:   90,
		PaidAt:        &now,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannelReconciliationCase{
		CaseID:        "case-reconcile-owner-b",
		OrderID:       "order-reconcile-owner-b",
		OrderNo:       "order-reconcile-owner-b",
		AppID:         "app-reconcile-owner-b",
		PaymentMethod: "alipay",
		Reason:        "ambiguous",
		Status:        models.PaymentChannelReconciliationStatusPending,
	}).Error)

	service := NewPaymentLimitService(PaymentLimitConfig{MinAmount: 1, MaxAmount: 100}, db)
	require.NoError(t, service.CheckLimitForChannelAndBuyer("", "buyer-a", &channels[0], 20))
	require.ErrorIs(t, service.CheckLimitForChannelAndBuyer("", "buyer-b", &channels[1], 20), ErrPaymentChannelReconciliationPending)
}

func TestPaymentLimitServicePendingReconciliationUsesBusinessDayForUTCTimestamp(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	checkedAt := time.Date(2026, 7, 30, 16, 2, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.App{
		AppID:  "app-reconcile-utc",
		UserID: "owner-reconcile-utc",
		Name:   "UTC Reconciliation Owner",
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-reconcile-utc",
		OrderNo:       "order-reconcile-utc",
		AppID:         "app-reconcile-utc",
		PaymentMethod: "alipay",
		Status:        models.OrderStatusPaid,
		TotalAmount:   90,
		PaidAt:        &checkedAt,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannelReconciliationCase{
		CaseID:        "case-reconcile-utc",
		OrderID:       "order-reconcile-utc",
		OrderNo:       "order-reconcile-utc",
		AppID:         "app-reconcile-utc",
		PaymentMethod: "alipay",
		Reason:        "ambiguous",
		Status:        models.PaymentChannelReconciliationStatusPending,
	}).Error)

	service := NewPaymentLimitService(PaymentLimitConfig{}, db)
	require.ErrorIs(t, service.ensureNoPendingChannelReconciliation(db, "owner-reconcile-utc", "alipay", checkedAt), ErrPaymentChannelReconciliationPending)
}

func TestPaymentLimitServiceUsesCanonicalUnixMillisecondsForBusinessDay(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	if !db.Migrator().HasColumn(&models.Order{}, "paid_at_unix_ms") {
		require.NoError(t, db.Exec("ALTER TABLE orders ADD COLUMN paid_at_unix_ms INTEGER").Error)
	}

	legacyPaidAt := time.Now().UTC()
	start := biztime.GetBizDayStart(time.Now())
	inside := start.Add(time.Hour).UnixMilli()
	outside := start.Add(-time.Hour).UnixMilli()
	for _, order := range []models.Order{
		{OrderID: "order-canonical-inside", OrderNo: "order-canonical-inside", AppID: "app-payment-limit", UserID: "canonical-user", Status: models.OrderStatusPaid, TotalAmount: 10, PaidAt: &legacyPaidAt},
		{OrderID: "order-canonical-outside", OrderNo: "order-canonical-outside", AppID: "app-payment-limit", UserID: "canonical-user", Status: models.OrderStatusPaid, TotalAmount: 20, PaidAt: &legacyPaidAt},
	} {
		require.NoError(t, db.Create(&order).Error)
	}
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", "order-canonical-inside").Update("paid_at_unix_ms", inside).Error)
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", "order-canonical-outside").Update("paid_at_unix_ms", outside).Error)

	service := NewPaymentLimitService(PaymentLimitConfig{}, db)
	count, amount, err := service.GetUserDailyStats("canonical-user")
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Equal(t, 10.0, amount)
}

func TestPaymentLimitServiceBlocksUnresolvedPaidAtReconciliation(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	require.NoError(t, db.Exec(`CREATE TABLE order_paid_time_reconciliation_cases (
		case_id TEXT PRIMARY KEY,
		order_id TEXT NOT NULL,
		order_no TEXT NOT NULL,
		app_id TEXT NOT NULL,
		original_paid_at TEXT NOT NULL,
		reason TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		resolution_reason TEXT NOT NULL DEFAULT '',
		resolved_by TEXT NOT NULL DEFAULT '',
		resolved_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	)`).Error)
	require.NoError(t, db.Create(&models.App{
		AppID: "app-paid-time-reconciliation", UserID: "owner-paid-time-reconciliation", Name: "Paid time reconciliation",
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "order-paid-time-reconciliation", OrderNo: "order-paid-time-reconciliation",
		AppID: "app-paid-time-reconciliation", PaymentMethod: "alipay", Status: models.OrderStatusPaid,
		TotalAmount: 10,
	}).Error)
	require.NoError(t, db.Exec(`INSERT INTO order_paid_time_reconciliation_cases (
		case_id, order_id, order_no, app_id, original_paid_at, reason, status, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		"case-paid-time-reconciliation", "order-paid-time-reconciliation", "order-paid-time-reconciliation",
		"app-paid-time-reconciliation", "2026-07-30 10:00:00", "timezone source is unknown", "pending").Error)

	service := NewPaymentLimitService(PaymentLimitConfig{}, db)
	require.ErrorIs(t, service.ensureNoPendingChannelReconciliation(db, "owner-paid-time-reconciliation", "alipay", time.Now()), ErrPaymentChannelReconciliationPending)
}

func TestReviewFUL020PublicShopCheckoutsReserveBuyerChannelAndPlatformDailyLimits(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	seedPaymentLimitChannel(t, db, "ful020-public", 1, 100, `{"channel_daily_limit":100}`)

	var channel models.PaymentChannel
	require.NoError(t, db.Where("code = ?", "ful020-public").First(&channel).Error)
	first := &models.Order{
		OrderID:       "ful020-first-pending",
		OrderNo:       "ORD-FUL020-FIRST",
		AppID:         "app-ful020",
		Username:      "buyer-ful020",
		PaymentMethod: channel.Code,
		Status:        models.OrderStatusPending,
		TotalAmount:   60,
		Source:        "shop",
	}
	second := &models.Order{
		OrderID:       "ful020-second-pending",
		OrderNo:       "ORD-FUL020-SECOND",
		AppID:         "app-ful020",
		Username:      "buyer-ful020",
		PaymentMethod: channel.Code,
		Status:        models.OrderStatusPending,
		TotalAmount:   60,
		Source:        "shop",
	}
	require.NoError(t, db.Create(first).Error)

	service := NewPaymentLimitService(PaymentLimitConfig{
		MinAmount:          1,
		MaxAmount:          100,
		UserDailyLimit:     100,
		ChannelDailyLimit:  100,
		PlatformDailyLimit: 100,
	}, db)

	now := time.Now()
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return service.ReserveCheckout(tx, first, &channel, now)
	}))
	err := db.Transaction(func(tx *gorm.DB) error {
		return service.ReserveCheckout(tx, second, &channel, now)
	})
	require.ErrorIs(t, err, ErrDailyLimitExceeded)

	var reservationCount int64
	require.NoError(t, db.Model(&models.PaymentLimitReservation{}).Count(&reservationCount).Error)
	require.Equal(t, int64(1), reservationCount)
	var buckets []models.PaymentLimitBucket
	require.NoError(t, db.Find(&buckets).Error)
	require.Len(t, buckets, 3)
	for _, bucket := range buckets {
		require.EqualValues(t, 6000, bucket.ReservedAmount)
		require.Zero(t, bucket.SettledAmount)
	}
}

func TestPaymentLimitServiceStatsAndLimitInfo(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Now()
	seedPaymentLimitChannel(t, db, "alipay", 2, 80, `{"channel_daily_limit":200}`)
	seedPaymentLimitChannel(t, db, "wechat", 0, 0, `{"channel_daily_limit":200}`)
	seedPaymentLimitOrder(t, db, "order-user-alipay", "user-1", "alipay", models.OrderStatusPaid, 25, &now)
	seedPaymentLimitOrder(t, db, "order-user-wechat", "user-1", "wechat", models.OrderStatusCompleted, 15, &now)
	seedPaymentLimitOrder(t, db, "order-other-alipay", "user-2", "alipay", models.OrderStatusDelivered, 60, &now)

	service := NewPaymentLimitService(PaymentLimitConfig{
		MinAmount:          1,
		MaxAmount:          1000,
		UserDailyLimit:     100,
		ChannelDailyLimit:  200,
		PlatformDailyLimit: 500,
	}, db)

	count, amount, err := service.GetUserDailyStats("user-1")
	require.NoError(t, err)
	require.Equal(t, 2, count)
	require.Equal(t, 40.0, amount)

	info := service.GetLimitInfo("user-1", "alipay")
	require.Equal(t, 40.0, info["user_daily_used"])
	require.Equal(t, 60.0, info["user_daily_remaining"])
	require.Equal(t, 2.0, info["min_amount"])
	require.Equal(t, 80.0, info["max_amount"])
	require.Equal(t, 85.0, info["channel_daily_used"])
	require.Equal(t, 115.0, info["channel_daily_remaining"])
	require.Equal(t, 100.0, info["platform_daily_used"])
	require.Equal(t, 400.0, info["platform_daily_remaining"])
}

func TestPaymentLimitServiceQueryMethodLimits(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Now()
	seedPaymentLimitChannel(t, db, "alipay", 0, 0, `{"channel_daily_limit":100}`)
	seedPaymentLimitChannel(t, db, "wechat", 0, 0, `{"channel_daily_limit":100}`)
	seedPaymentLimitChannel(t, db, "card", 0, 0, `{"channel_daily_limit":100}`)
	seedPaymentLimitOrder(t, db, "order-alipay-1", "user-1", "alipay", models.OrderStatusPaid, 25, &now)
	seedPaymentLimitOrder(t, db, "order-alipay-2", "user-2", "alipay", models.OrderStatusDelivered, 60, &now)
	seedPaymentLimitOrder(t, db, "order-wechat", "user-1", "wechat", models.OrderStatusCompleted, 15, &now)

	service := NewPaymentLimitService(PaymentLimitConfig{ChannelDailyLimit: 100}, db)

	limits, err := service.QueryMethodLimits([]string{"alipay", "wechat", "card"})
	require.NoError(t, err)
	require.Equal(t, 85.0, limits["alipay"].Used)
	require.Equal(t, 15.0, limits["alipay"].Remaining)
	require.True(t, limits["alipay"].Available)
	require.Equal(t, 15.0, limits["wechat"].Used)
	require.Equal(t, 85.0, limits["wechat"].Remaining)
	require.Equal(t, 0.0, limits["card"].Used)
	require.Equal(t, 100.0, limits["card"].Remaining)
}

func TestPaymentLimitServiceQueryMethodLimitsUsesChannelConfig(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Now()
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:        "channel-alipay",
		Name:      "Alipay",
		Code:      "alipay",
		Type:      "online",
		Status:    models.PaymentChannelStatusActive,
		MaxAmount: 40,
		Config:    `{"channel_daily_limit":40}`,
		UserID:    "admin-payment-limit",
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:        "channel-wechat",
		Name:      "Wechat",
		Code:      "wechat",
		Type:      "online",
		Status:    models.PaymentChannelStatusActive,
		MaxAmount: 90,
		Config:    `{"channel_daily_limit":90}`,
		UserID:    "admin-payment-limit",
	}).Error)
	seedPaymentLimitOrder(t, db, "order-alipay-config", "user-1", "alipay", models.OrderStatusPaid, 30, &now)
	seedPaymentLimitOrder(t, db, "order-wechat-config", "user-2", "wechat", models.OrderStatusPaid, 80, &now)

	service := NewPaymentLimitService(PaymentLimitConfig{ChannelDailyLimit: 100}, db)

	limits, err := service.QueryMethodLimits([]string{"alipay", "wechat"})
	require.NoError(t, err)
	require.Equal(t, 40.0, limits["alipay"].DailyLimit)
	require.Equal(t, 10.0, limits["alipay"].Remaining)
	require.Equal(t, 90.0, limits["wechat"].DailyLimit)
	require.Equal(t, 10.0, limits["wechat"].Remaining)
}

func TestPaymentLimitServiceBatchAggregationsUseCanonicalPaymentTime(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Now()
	start := biztime.GetBizDayStart(now)
	inside := start.Add(time.Hour)
	outside := start.Add(-time.Hour)
	insideMS := inside.UnixMilli()
	outsideMS := outside.UnixMilli()
	seedPaymentLimitChannel(t, db, "alipay", 0, 0, `{"channel_daily_limit":100}`)

	// The display timestamp is inside the business day, but the canonical
	// instant is outside it and must not be counted by either batch path.
	legacyInside := inside
	seedPaymentLimitOrder(t, db, "order-batch-legacy-time", "user-batch-legacy", "alipay", models.OrderStatusPaid, 20, &legacyInside)
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", "order-batch-legacy-time").Update("paid_at_unix_ms", outsideMS).Error)

	// The display timestamp is outside the business day, but the canonical
	// instant is inside it and must be counted by both batch paths.
	canonicalInside := outside
	seedPaymentLimitOrder(t, db, "order-batch-canonical-time", "user-batch-canonical", "alipay", models.OrderStatusPaid, 30, &canonicalInside)
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", "order-batch-canonical-time").Update("paid_at_unix_ms", insideMS).Error)

	service := NewPaymentLimitService(PaymentLimitConfig{ChannelDailyLimit: 40, UserDailyLimit: 25}, db)
	limits, err := service.QueryMethodLimits([]string{"alipay"})
	require.NoError(t, err)
	require.Equal(t, 30.0, limits["alipay"].Used)

	allowed, err := service.BatchCheckLimits([]string{"user-batch-legacy", "user-batch-canonical"}, "alipay")
	require.NoError(t, err)
	require.True(t, allowed["user-batch-legacy"])
	require.False(t, allowed["user-batch-canonical"])
}

func TestPaymentLimitServiceRejectsMissingDisabledAndInvalidChannels(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-disabled",
		Name:   "Disabled",
		Code:   "disabled",
		Type:   "online",
		Status: models.PaymentChannelStatusInactive,
		UserID: "admin-payment-limit",
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-invalid",
		Name:   "Invalid",
		Code:   "invalid",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"channel_daily_limit":-1}`,
		UserID: "admin-payment-limit",
	}).Error)

	service := NewPaymentLimitService(PaymentLimitConfig{MinAmount: 1, ChannelDailyLimit: 100}, db)

	require.True(t, errors.Is(service.CheckLimit("user-1", "missing", 10), ErrPaymentChannelMissing))
	require.True(t, errors.Is(service.CheckLimit("user-1", "disabled", 10), ErrPaymentChannelMissing))
	require.True(t, errors.Is(service.CheckLimit("user-1", "invalid", 10), ErrPaymentChannelInvalid))
}

func TestPaymentLimitServiceBatchCheckLimits(t *testing.T) {
	db := setupPaymentLimitTestDB(t)
	now := time.Now()
	seedPaymentLimitOrder(t, db, "order-user-1", "user-1", "alipay", models.OrderStatusPaid, 40, &now)
	seedPaymentLimitOrder(t, db, "order-user-2", "user-2", "wechat", models.OrderStatusCompleted, 60, &now)

	service := NewPaymentLimitService(PaymentLimitConfig{UserDailyLimit: 50}, db)

	allowed, err := service.BatchCheckLimits([]string{"user-1", "user-2", "user-3"}, "ignored")
	require.NoError(t, err)
	require.True(t, allowed["user-1"])
	require.False(t, allowed["user-2"])
	require.True(t, allowed["user-3"])
}
