/******************************************************************************
 *  File: internal/services/shop_payment_foundations_test.go
 *  Description: Unit tests for shop_payment_foundations module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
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
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/payment"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopPaymentFoundationsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.Order{}, &models.Refund{}, &models.Card{},
		&models.ShopOrderAccess{}, &models.ShopOrderPasswordFailure{}, &models.ShopOrderSession{}, &models.ShopPaymentReceipt{},
		&models.OrderFulfillment{}, &models.ShopNotificationDelivery{}, &models.ShopNotificationDeliverySequence{},
		&models.SystemConfig{}, &models.SenderConfig{},
		&models.PaymentLimitBucket{}, &models.PaymentLimitReservation{},
		&models.PromotionUsage{}, &models.OrderAuditLog{},
	))
	return db
}

func TestShopPaymentConfirmationRequiresCanonicalProviderFacts(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	channelID := "channel-shop-foundations"
	order := &models.Order{
		OrderID: "shop-foundations-order-1", OrderNo: "ORD-SHOP-FOUNDATIONS-1", AppID: "shop-foundations-app",
		Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPending,
		TotalAmount: 12.30, TotalAmountMinor: 1230, Currency: "CNY", PaymentProvider: "alipay",
		PaymentChannelID: &channelID, PaymentChannelSnapshotEncrypted: "snapshot", PaymentInitStatus: "ready",
		CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, db.Create(order).Error)

	service := NewShopPaymentConfirmationService(db)
	_, err := service.ConfirmPaid(context.Background(), ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: "alipay", PaymentChannelID: channelID,
		ChannelScope: "channel-scope", TradeNo: "trade-1", Currency: "CNY", AmountMinor: 1230, PaidAt: now,
	})
	require.ErrorIs(t, err, ErrPaymentLimitReservationUnavailable)

	var persisted models.Order
	require.NoError(t, db.First(&persisted, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusPending, persisted.Status)
}

func TestPrepareShopPaymentOrderPersistsCanonicalSnapshotAndInitPayload(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "channel-contract", Code: "wechat", Name: "微信", Type: "online", Config: `{"mch_id":"mch-1"}`}
	order := &models.Order{OrderID: "order-contract", OrderNo: "ORD-CONTRACT", AppID: "app-contract", Source: "shop", TotalAmount: 12.30, Status: models.OrderStatusPending}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	require.Equal(t, ShopPaymentContractVersion, order.ShopContractVersion)
	require.Equal(t, "wxpay", order.PaymentProvider)
	require.Equal(t, int64(1230), order.TotalAmountMinor)
	require.NotEmpty(t, order.PaymentChannelSnapshotEncrypted)
	require.NotEmpty(t, order.PaymentChannelSnapshotFingerprint)
	require.NoError(t, db.Create(order).Error)
	response := &payment.CreatePaymentResponse{TradeNo: "provider-trade", QRCode: "qr", PaymentType: payment.PaymentTypeNative, ExpireAt: shopPtrTime(now.Add(15 * time.Minute))}
	require.NoError(t, MarkShopPaymentInitialized(db, order.OrderID, response, now))
	var stored models.Order
	require.NoError(t, db.First(&stored, "order_id = ?", order.OrderID).Error)
	require.Equal(t, "ready", stored.PaymentInitStatus)
	require.NotEmpty(t, stored.PaymentPayloadEncrypted)
}

func TestPrepareShopPaymentOrderPrefersCanonicalMinorAmount(t *testing.T) {
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "channel-canonical", Code: "alipay", Name: "支付宝", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "order-canonical", OrderNo: "ORD-CANONICAL", AppID: "app-canonical", Source: "shop",
		TotalAmount: 12.34, TotalAmountMinor: 1235, Currency: "cny", Status: models.OrderStatusPending,
	}

	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	require.Equal(t, int64(1235), order.TotalAmountMinor)
	require.Equal(t, "CNY", order.Currency)
}

func shopPtrTime(value time.Time) *time.Time { return &value }

func TestShopFulfillmentClaimsAreSingleUseAndRecoverExpiredLeases(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.App{AppID: "shop-foundations-app", UserID: "owner", LifecycleState: "active"}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{
		AppID: "shop-foundations-app", OrderID: "shop-foundations-order-2", OrderNo: "ORD-SHOP-FOUNDATIONS-2",
		Status: models.OrderFulfillmentStatusPending, NextAttemptAt: nil, CreatedAt: now, UpdatedAt: now,
	}).Error)

	service := NewShopFulfillmentService(db)
	first, err := service.ClaimNext(context.Background(), now, time.Minute)
	require.NoError(t, err)
	require.NotNil(t, first)
	second, err := service.ClaimNext(context.Background(), now, time.Minute)
	require.NoError(t, err)
	require.Nil(t, second)

	require.NoError(t, db.Model(&models.OrderFulfillment{}).Where("fulfillment_id = ?", first.FulfillmentID).Updates(map[string]interface{}{
		"status": models.OrderFulfillmentStatusProcessing, "claim_expires_at": now.Add(-time.Second), "updated_at": now,
	}).Error)
	recovered, err := service.ClaimNext(context.Background(), now, time.Minute)
	require.NoError(t, err)
	require.NotNil(t, recovered)
	require.NotEqual(t, first.ClaimToken, recovered.ClaimToken)
}

func TestShopNotificationDeliveryEnsureAndExpiredRecoveryPreserveMessageID(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.App{AppID: "shop-notification-app", UserID: "owner", LifecycleState: "active"}).Error)
	service := NewShopNotificationDeliveryService(db)
	input := ShopNotificationDeliveryInput{AppID: "shop-notification-app", OrderID: "order-1", EventType: ShopDeliveryNotificationEvent, GenerationID: "generation-1", TemplateID: ShopDeliveryNotificationTemplate, LifecycleFence: 0}
	first, err := service.Ensure(context.Background(), input)
	require.NoError(t, err)
	second, err := service.Ensure(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, first.DeliveryID, second.DeliveryID)
	require.Equal(t, first.MessageID, second.MessageID)
	claimed, err := service.ClaimNext(context.Background(), now, time.Minute)
	require.NoError(t, err)
	require.NotNil(t, claimed)
	require.NoError(t, db.Model(&models.ShopNotificationDelivery{}).Where("delivery_id = ?", claimed.DeliveryID).Updates(map[string]interface{}{"claim_expires_at": now.Add(-time.Second)}).Error)
	recovered, err := service.RecoverExpiredClaims(context.Background(), now, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), recovered)
	var stored models.ShopNotificationDelivery
	require.NoError(t, db.First(&stored, "delivery_id = ?", claimed.DeliveryID).Error)
	require.Equal(t, models.ShopNotificationDeliveryStatusFailed, stored.Status)
	require.Equal(t, "", stored.ClaimToken)
}

func TestShopRecoveryNotificationProcessRetriesTheSameGenerationAndMessageID(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.App{AppID: "shop-recovery-worker-app", UserID: "owner", LifecycleState: "active"}).Error)
	service := NewShopNotificationDeliveryService(db)
	delivery, err := service.Ensure(context.Background(), ShopNotificationDeliveryInput{
		AppID: "shop-recovery-worker-app", OrderID: "recovery-order", EventType: ShopRecoveryNotificationEvent,
		GenerationID: "recovery-generation", TemplateID: ShopRecoveryNotificationTemplate, LifecycleFence: 0,
	})
	require.NoError(t, err)
	messageID := delivery.MessageID
	sendErr := errors.New("smtp unavailable")
	processed, err := service.ProcessNextByEvent(context.Background(), now, ShopRecoveryNotificationEvent, func(context.Context, *models.ShopNotificationDelivery) error {
		return sendErr
	})
	require.True(t, processed)
	require.NoError(t, err)
	var failed models.ShopNotificationDelivery
	require.NoError(t, db.First(&failed, "delivery_id = ?", delivery.DeliveryID).Error)
	require.Equal(t, models.ShopNotificationDeliveryStatusFailed, failed.Status)
	require.Equal(t, messageID, failed.MessageID)
	require.Equal(t, 1, failed.AttemptCount)
	require.NoError(t, db.Model(&failed).Updates(map[string]interface{}{"next_attempt_at": now.Add(-time.Second)}).Error)
	processed, err = service.ProcessNextByEvent(context.Background(), now.Add(time.Minute), ShopRecoveryNotificationEvent, func(context.Context, *models.ShopNotificationDelivery) error {
		return nil
	})
	require.True(t, processed)
	require.NoError(t, err)
	var sent models.ShopNotificationDelivery
	require.NoError(t, db.First(&sent, "delivery_id = ?", delivery.DeliveryID).Error)
	require.Equal(t, models.ShopNotificationDeliveryStatusSent, sent.Status)
	require.Equal(t, messageID, sent.MessageID)
}

func TestShopRecoveryMailerDecryptsRecipientOnlyAtSendBoundary(t *testing.T) {
	t.Setenv("HEXLM_MASTER_SALT", base64.StdEncoding.EncodeToString([]byte("shop-recovery-mailer-test-salt")))
	db := setupShopPaymentFoundationsDB(t)
	security := NewShopOrderSecurityService(db)
	access, err := security.CreateOrderAccess(ShopOrderAccessInput{OrderID: "recovery-mail-order", AppID: "recovery-mail-app", BuyerEmail: "buyer@example.test", QueryPassword: "strong-pass-1"})
	require.NoError(t, err)
	// Store mail goes out through the email service of the app's owner.
	// Only the owner matters here, so the app's key-generating hook is skipped.
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: "recovery-mail-app", UserID: "recovery-mail-owner", Name: "Recovery"}).Error)
	secret := "smtp-secret"
	_, err = NewSenderConfigService(db).SaveSenderConfig("recovery-mail-owner", "", SenderConfigInput{
		Channel: models.SenderChannelEmail, Provider: models.SenderProviderSMTP, Name: "主邮箱",
		Endpoint: "smtp.example.test", Port: "587", Account: "sender@example.test", Secret: &secret, Enabled: true,
	})
	require.NoError(t, err)
	recovery, err := security.BeginRecovery("recovery-mail-order", "buyer@example.test", time.Now().UTC())
	require.NoError(t, err)
	require.NotNil(t, recovery)
	delivery, err := NewShopNotificationDeliveryService(db).Ensure(context.Background(), ShopNotificationDeliveryInput{
		AppID: "recovery-mail-app", OrderID: "recovery-mail-order", EventType: ShopRecoveryNotificationEvent,
		GenerationID: recovery.RecoveryGenerationID, TemplateID: ShopRecoveryNotificationTemplate,
	})
	require.NoError(t, err)
	mailer := NewShopRecoveryMailer(db)
	var recipient, body string
	mailer.sendMail = func(_ context.Context, _ string, _ string, _ string, _ string, to string, message []byte) error {
		recipient = to
		body = string(message)
		return nil
	}
	require.NoError(t, mailer.Send(context.Background(), delivery))
	require.Equal(t, "buyer@example.test", recipient)
	require.Contains(t, body, delivery.MessageID)
	require.Contains(t, body, "验证码")
	require.NotContains(t, body, access.EmailCiphertext)
	require.True(t, strings.Contains(body, "To: buyer@example.test"))
}

func TestOrderServiceBlocksShopStateAndDeleteBypasses(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	order := &models.Order{
		OrderID: "shop-foundations-order-3", OrderNo: "ORD-SHOP-FOUNDATIONS-3", AppID: "shop-foundations-app",
		Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPaid, TotalAmount: 1,
	}
	require.NoError(t, db.Create(order).Error)
	service := NewOrderService(db)
	require.ErrorIs(t, service.UpdateOrderStatus(order, models.OrderStatusDelivered, ""), ErrShopOrderStateManaged)
	require.ErrorIs(t, service.DeliverOrder(order), ErrShopOrderFulfillmentRequired)
	require.ErrorIs(t, service.DeleteOrder(order), ErrShopOrderDeletionForbidden)
}
