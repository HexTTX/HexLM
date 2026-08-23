/******************************************************************************
 *  File: internal/services/shop_payment_evidence_test.go
 *  Description: Unit tests for shop_payment_evidence module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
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
	"encoding/base64"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/payment"

	"github.com/stretchr/testify/require"
)

func TestShopPaymentEvidenceIsBoundToImmutableChannelSnapshot(t *testing.T) {
	t.Setenv("HEXLM_MASTER_SALT", base64.StdEncoding.EncodeToString([]byte("shop-payment-evidence-test-salt")))
	kit.ClearMasterKeyCache()
	t.Cleanup(kit.ClearMasterKeyCache)
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "snapshot-channel", Code: "wechat", Name: "Snapshot WeChat", Type: "online", Config: `{"mch_id":"snapshot-merchant"}`}
	order := &models.Order{OrderID: "snapshot-order", OrderNo: "ORD-SNAPSHOT", AppID: "snapshot-app", Source: "shop", Status: models.OrderStatusPending, TotalAmount: 12.30}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	order.PaymentChannelID = &channel.ID

	valid := ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: "wxpay", PaymentChannelID: channel.ID,
		ChannelScope: channel.ID, TradeNo: "snapshot-trade", Currency: "CNY", AmountMinor: 1230,
	}
	require.NoError(t, validateShopPaymentOrderEvidence(nil, order, valid))

	for name, mutate := range map[string]func(*models.Order, *ShopPaymentConfirmationInput){
		"provider": func(_ *models.Order, input *ShopPaymentConfirmationInput) { input.Provider = "alipay" },
		"channel":  func(_ *models.Order, input *ShopPaymentConfirmationInput) { input.PaymentChannelID = "other-channel" },
		"scope":    func(_ *models.Order, input *ShopPaymentConfirmationInput) { input.ChannelScope = "other-scope" },
		"fingerprint": func(candidate *models.Order, _ *ShopPaymentConfirmationInput) {
			candidate.PaymentChannelSnapshotFingerprint = "invalid"
		},
		"persisted provider": func(candidate *models.Order, _ *ShopPaymentConfirmationInput) { candidate.PaymentProvider = "alipay" },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := *order
			input := valid
			mutate(&candidate, &input)
			require.ErrorIs(t, validateShopPaymentOrderEvidence(nil, &candidate, input), ErrShopPaymentEvidenceInvalid)
		})
	}
}

func TestMarkShopPaymentInitializedRejectsExpiredProviderEntry(t *testing.T) {
	t.Setenv("HEXLM_MASTER_SALT", base64.StdEncoding.EncodeToString([]byte("shop-payment-expiry-test-salt")))
	kit.ClearMasterKeyCache()
	t.Cleanup(kit.ClearMasterKeyCache)
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "expired-entry-channel", Code: "alipay", Name: "Expired Entry", Type: "online", Config: `{}`}
	order := &models.Order{OrderID: "expired-entry-order", OrderNo: "ORD-EXPIRED-ENTRY", AppID: "expired-entry-app", Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	order.PaymentChannelID = &channel.ID
	require.NoError(t, db.Create(order).Error)
	expired := now.Add(-time.Second)
	require.ErrorIs(t, MarkShopPaymentInitialized(db, order.OrderID, &payment.CreatePaymentResponse{QRCode: "expired-qr", ExpireAt: &expired}, now), ErrShopPaymentEvidenceInvalid)
	var stored models.Order
	require.NoError(t, db.First(&stored, "order_id = ?", order.OrderID).Error)
	require.Equal(t, "initializing", stored.PaymentInitStatus)
	require.Empty(t, stored.PaymentPayloadEncrypted)
}

func TestShopPaymentConfirmationKeepsLatePaymentReceiptAfterReservationRelease(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	expiresAt := now.Add(-time.Minute)
	paidAt := expiresAt.Add(-time.Minute)
	channel := &models.PaymentChannel{ID: "late-payment-channel", Code: "alipay", Name: "Late Payment", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "late-payment-order", OrderNo: "ORD-LATE-PAYMENT", AppID: "late-payment-app",
		Source: "shop", Status: models.OrderStatusCancelled, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CancelReason: "payment_timeout_unknown",
		PaymentInitStatus: "manual_review", ExpiresAt: &expiresAt,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now.Add(-time.Hour)))
	order.ExpiresAt = &expiresAt
	order.Status = models.OrderStatusCancelled
	order.CancelReason = "payment_timeout_unknown"
	order.PaymentInitStatus = "manual_review"
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID}).Error)
	require.NoError(t, db.Create(&models.PaymentLimitReservation{
		OrderID: order.OrderID, OrderNo: order.OrderNo, AmountFen: 1000,
		Status: models.PaymentLimitReservationStatusReleased,
	}).Error)

	confirmed, err := NewShopPaymentConfirmationService(db).ConfirmPaid(t.Context(), ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: "alipay", PaymentChannelID: channel.ID,
		ChannelScope: channel.ID, TradeNo: "late-payment-trade", Currency: "CNY", AmountMinor: 1000,
		PaidAt: paidAt, Disposition: payment.QueryDispositionPaid, AllowLatePayment: true, VerifiedBy: "payment_callback",
	})
	require.NoError(t, err)
	require.NotNil(t, confirmed)
	require.Equal(t, models.OrderStatusPaid, confirmed.Status)

	var receipt models.ShopPaymentReceipt
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&receipt).Error)
	require.Equal(t, models.ShopPaymentReceiptStatusVerified, receipt.Status)
	require.Equal(t, "late-payment-trade", receipt.TradeNo)

	var fulfillment models.OrderFulfillment
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&fulfillment).Error)
	require.Equal(t, models.OrderFulfillmentStatusManualReview, fulfillment.Status)
	require.Equal(t, "late_payment", fulfillment.ReviewReason)
}

func TestShopPaymentConfirmationPersistsManualReviewReceiptWhenLatePaidAtIsMissing(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	expiresAt := now.Add(-time.Minute)
	channel := &models.PaymentChannel{ID: "missing-paid-at-channel", Code: "alipay", Name: "Missing Paid At", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "missing-paid-at-order", OrderNo: "ORD-MISSING-PAID-AT", AppID: "missing-paid-at-app",
		Source: "shop", Status: models.OrderStatusCancelled, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CancelReason: "payment_timeout_unknown",
		PaymentInitStatus: "manual_review", ExpiresAt: &expiresAt,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now.Add(-time.Hour)))
	order.ExpiresAt = &expiresAt
	order.Status = models.OrderStatusCancelled
	order.CancelReason = "payment_timeout_unknown"
	order.PaymentInitStatus = "manual_review"
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID}).Error)

	confirmed, err := NewShopPaymentConfirmationService(db).ConfirmPaid(t.Context(), ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: "alipay", PaymentChannelID: channel.ID,
		ChannelScope: channel.ID, TradeNo: "missing-paid-at-trade", Currency: "CNY", AmountMinor: 1000,
		Disposition: payment.QueryDispositionPaid, AllowLatePayment: true, VerifiedBy: "payment_callback",
	})
	require.NoError(t, err)
	require.NotNil(t, confirmed)
	require.Equal(t, models.OrderStatusCancelled, confirmed.Status)

	var receipt models.ShopPaymentReceipt
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&receipt).Error)
	require.Equal(t, models.ShopPaymentReceiptStatusManualReview, receipt.Status)
	require.Nil(t, receipt.PaidAt)
	require.Equal(t, "payment_time_unverified", receipt.FailureReason)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCancelled, stored.Status)
	require.Empty(t, stored.PaymentNo)
}

func TestShopPaymentConfirmationTreatsVerifiedReceiptAsIdempotentAfterDelivery(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "delivered-idempotent-channel", Code: "alipay", Name: "Delivered Idempotent", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "delivered-idempotent-order", OrderNo: "ORD-DELIVERED-IDEMPOTENT", AppID: "delivered-idempotent-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10, PaymentChannelID: &channel.ID,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID}).Error)
	seedReviewFUL020Reservation(t, db, now.Format("2006-01-02"), "delivered-idempotent-buyer", channel.ID, order, 1000)
	input := ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: "alipay", PaymentChannelID: channel.ID,
		ChannelScope: channel.ID, TradeNo: "delivered-idempotent-trade", Currency: "CNY", AmountMinor: 1000,
		PaidAt: now, Disposition: payment.QueryDispositionPaid, VerifiedBy: "payment_callback",
	}

	confirmed, err := NewShopPaymentConfirmationService(db).ConfirmPaid(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusPaid, confirmed.Status)
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", order.OrderID).Update("status", models.OrderStatusDelivered).Error)

	confirmed, err = NewShopPaymentConfirmationService(db).ConfirmPaid(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusDelivered, confirmed.Status)

	var receipts int64
	require.NoError(t, db.Model(&models.ShopPaymentReceipt{}).Where("order_id = ?", order.OrderID).Count(&receipts).Error)
	require.EqualValues(t, 1, receipts)
}
