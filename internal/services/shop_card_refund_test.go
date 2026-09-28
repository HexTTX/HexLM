/******************************************************************************
 *  File: internal/services/shop_card_refund_test.go
 *  Description: Unit tests for shop_card_refund module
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
	"errors"
	"testing"
	"time"

	"hexlm/database/models"

	"hexlm/payment"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopCardRefundTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.Order{}, &models.Refund{}, &models.OrderFulfillment{}, &models.RedeemCode{},
		&models.OrderAuditLog{}, &models.ShopNotificationDelivery{}, &models.ShopNotificationDeliverySequence{}, &models.RefundReconciliationCase{}, &models.PaymentChannel{},
		&models.WebhookChannel{}, &models.WebhookDelivery{},
	))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func TestShopCardRefundSuccessSettlesFrozenFactsAndNotification(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app := models.App{AppID: "refund-success-app", UserID: "refund-success-owner", Name: "Refund shop", MarketAllowRefund: true}
	require.NoError(t, db.Create(&app).Error)
	order := models.Order{OrderID: "refund-success-order", OrderNo: "ORD-REFUND-SUCCESS", AppID: app.AppID, Source: "shop", ShopContractVersion: 1, Currency: "CNY", TotalAmount: 10, TotalAmountMinor: 1000, Status: models.OrderStatusDelivered}
	require.NoError(t, db.Create(&order).Error)
	fulfillment := models.OrderFulfillment{FulfillmentID: "refund-success-fulfillment", AppID: app.AppID, OrderID: order.OrderID, OrderNo: order.OrderNo, Status: models.OrderFulfillmentStatusDelivered, RedeemCodeID: strPtr("refund-success-card")}
	require.NoError(t, db.Create(&fulfillment).Error)
	seedShopOrderCard(t, db, "refund-success-card", app.AppID, order.OrderID, RedeemCodeStateUnused)
	service := NewRefundRetryService(db)
	refund, err := service.RequestRefund(order.OrderID, 10, "customer request", "admin")
	require.NoError(t, err)
	claimExpires := time.Now().UTC().Add(time.Minute)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(map[string]interface{}{
		"lifecycle_claim_token": "refund-success-claim", "lifecycle_claim_expires_at": claimExpires,
	}).Error)
	require.NoError(t, db.Model(&models.Refund{}).Where("refund_id = ?", refund.RefundID).Updates(map[string]interface{}{
		"status": models.RefundStatusProcessing, "retry_count": 1, "claim_token": "refund-success-claim", "claim_expires_at": claimExpires,
	}).Error)
	require.NoError(t, service.handleRefundSuccess(refund, &payment.RefundResponse{RefundTradeNo: "provider-refund-1"}))
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefunded, storedOrder.Status)
	var storedTask models.OrderFulfillment
	require.NoError(t, db.First(&storedTask, "fulfillment_id = ?", fulfillment.FulfillmentID).Error)
	require.Equal(t, models.OrderFulfillmentStatusRevoked, storedTask.Status)
	var notificationCount int64
	require.NoError(t, db.Model(&models.ShopNotificationDelivery{}).Where("order_id = ? AND event_type = ?", order.OrderID, ShopRefundedNotificationEvent).Count(&notificationCount).Error)
	require.EqualValues(t, 1, notificationCount)
	var storedApp models.App
	require.NoError(t, db.Select("lifecycle_claim_token").First(&storedApp, "app_id = ?", app.AppID).Error)
	require.Empty(t, storedApp.LifecycleClaimToken)
}

func TestShopCardRefundRequestFreezesUnusedCardAndIsIdempotent(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app := models.App{AppID: "refund-shop-app", UserID: "refund-shop-owner", Name: "Refund shop", MarketAllowRefund: true}
	require.NoError(t, db.Create(&app).Error)
	order := models.Order{OrderID: "refund-shop-order", OrderNo: "ORD-REFUND-SHOP", AppID: app.AppID, Source: "shop", ShopContractVersion: 1, Currency: "CNY", TotalAmount: 12.34, TotalAmountMinor: 1234, Status: models.OrderStatusDelivered, PaymentNo: "trade-1"}
	require.NoError(t, db.Create(&order).Error)
	fulfillment := models.OrderFulfillment{FulfillmentID: "refund-shop-fulfillment", AppID: app.AppID, OrderID: order.OrderID, OrderNo: order.OrderNo, Status: models.OrderFulfillmentStatusDelivered}
	require.NoError(t, db.Create(&fulfillment).Error)
	card := seedShopOrderCard(t, db, "refund-shop-card", app.AppID, order.OrderID, RedeemCodeStateUnused)
	require.NoError(t, db.Model(&models.OrderFulfillment{}).Where("fulfillment_id = ?", fulfillment.FulfillmentID).Update("redeem_code_id", card.RedeemCodeID).Error)

	service := NewRefundRetryService(db)
	refund, err := service.RequestRefund(order.OrderID, 12.34, "customer request", "admin")
	require.NoError(t, err)
	require.Equal(t, models.RefundStatusPending, refund.Status)
	require.NotNil(t, refund.ShopOrderKey)
	require.Equal(t, order.OrderID, *refund.ShopOrderKey)

	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefunding, storedOrder.Status)
	var storedCard models.RedeemCode
	require.NoError(t, db.First(&storedCard, "redeem_code_id = ?", card.RedeemCodeID).Error)
	require.NotNil(t, storedCard.RevokedAt, "nobody can redeem the card while the money goes back")
	var storedTask models.OrderFulfillment
	require.NoError(t, db.First(&storedTask, "fulfillment_id = ?", fulfillment.FulfillmentID).Error)
	require.Equal(t, models.OrderFulfillmentStatusRevoking, storedTask.Status)
	require.Equal(t, refund.RefundID, *storedTask.RefundFreezeID)

	repeated, err := service.RequestRefund(order.OrderID, 12.34, "duplicate", "admin")
	require.NoError(t, err)
	require.Equal(t, refund.RefundID, repeated.RefundID)
	var count int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", order.OrderID).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestShopCardRefundRejectsPartialAmountAndConsumedCardWithoutMutation(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app := models.App{AppID: "refund-shop-partial-app", UserID: "refund-shop-partial-owner", Name: "Refund shop", MarketAllowRefund: true}
	require.NoError(t, db.Create(&app).Error)
	order := models.Order{OrderID: "refund-shop-partial-order", OrderNo: "ORD-REFUND-SHOP-PARTIAL", AppID: app.AppID, Source: "shop", ShopContractVersion: 1, Currency: "CNY", TotalAmount: 10, TotalAmountMinor: 1000, Status: models.OrderStatusDelivered}
	require.NoError(t, db.Create(&order).Error)
	fulfillment := models.OrderFulfillment{FulfillmentID: "refund-shop-partial-fulfillment", AppID: app.AppID, OrderID: order.OrderID, OrderNo: order.OrderNo, Status: models.OrderFulfillmentStatusDelivered, RedeemCodeID: strPtr("refund-shop-partial-card")}
	require.NoError(t, db.Create(&fulfillment).Error)
	seedShopOrderCard(t, db, "refund-shop-partial-card", app.AppID, order.OrderID, RedeemCodeStateRedeemed)

	service := NewRefundRetryService(db)
	_, err := service.RequestRefund(order.OrderID, 9.99, "partial", "admin")
	require.ErrorIs(t, err, ErrRefundAmountInvalid)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", order.OrderID).Count(&refundCount).Error)
	require.Zero(t, refundCount)

	_, err = service.RequestRefund(order.OrderID, 10, "used", "admin")
	require.ErrorIs(t, err, ErrShopRefundCardConsumed)
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
}

func TestShopCardRefundRequestValidatesInputAndCanonicalAmount(t *testing.T) {
	tests := []struct {
		name        string
		currency    string
		amountMinor int64
		amount      float64
		reason      string
		status      string
		wantErr     error
	}{
		{name: "rejects blank reason", amount: 10, reason: "   ", status: models.OrderStatusDelivered, wantErr: errors.New("refund reason is required")},
		{name: "rejects currency mismatch", currency: "USD", amount: 10, reason: "currency mismatch", status: models.OrderStatusDelivered, wantErr: ErrRefundAmountInvalid},
		{name: "rejects completed order", amount: 10, reason: "completed order", status: models.OrderStatusCompleted, wantErr: ErrRefundNotEligible},
		{name: "defaults omitted amount to full order total", reason: "full refund", status: models.OrderStatusDelivered},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupShopCardRefundTestDB(t)
			_, order := seedShopRefundLifecycleOrder(t, db, "refund-request-"+tt.name, "active")
			require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", order.OrderID).Update("status", tt.status).Error)

			refund, err := NewShopCardRefundService(db).request(shopRefundRequestInput{
				orderID: order.OrderID,
				amount: RefundRequestAmountInput{
					Currency:       tt.currency,
					AmountMinor:    tt.amountMinor,
					AmountMinorSet: tt.amountMinor != 0,
					Amount:         tt.amount,
					AmountSet:      tt.amount != 0,
				},
				reason:      tt.reason,
				applicantID: "admin",
			})
			if tt.wantErr != nil {
				if tt.wantErr.Error() == "refund reason is required" {
					require.EqualError(t, err, tt.wantErr.Error())
				} else {
					require.ErrorIs(t, err, tt.wantErr)
				}
				require.Nil(t, refund)
				var storedOrder models.Order
				require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
				require.Equal(t, tt.status, storedOrder.Status)
				var refundCount int64
				require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", order.OrderID).Count(&refundCount).Error)
				require.Zero(t, refundCount)
				return
			}

			require.NoError(t, err)
			require.Equal(t, "CNY", refund.Currency)
			require.Equal(t, int64(1000), refund.RefundAmountMinor)
			require.Equal(t, 10.0, refund.RefundAmount)
			var storedOrder models.Order
			require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
			require.Equal(t, models.OrderStatusRefunding, storedOrder.Status)
		})
	}
}

func TestCanonicalShopRefundAmountPreservesMissingAndExplicitZero(t *testing.T) {
	order := &models.Order{Currency: "CNY", TotalAmount: 10, TotalAmountMinor: 1000}

	currency, amountMinor, amount, err := canonicalShopRefundAmount(order, RefundRequestAmountInput{Currency: "CNY", Amount: 10, AmountSet: true})
	require.NoError(t, err)
	require.Equal(t, "CNY", currency)
	require.Equal(t, int64(1000), amountMinor)
	require.Equal(t, 10.0, amount)

	_, amountMinor, _, err = canonicalShopRefundAmount(order, RefundRequestAmountInput{Currency: "CNY", AmountMinor: 1000, AmountMinorSet: true})
	require.NoError(t, err)
	require.Equal(t, int64(1000), amountMinor)

	currency, amountMinor, amount, err = canonicalShopRefundAmount(
		&models.Order{Currency: " cny ", TotalAmount: 10, TotalAmountMinor: 1000},
		RefundRequestAmountInput{Currency: " ", AmountMinor: 1000, AmountMinorSet: true},
	)
	require.NoError(t, err)
	require.Equal(t, "CNY", currency)
	require.Equal(t, int64(1000), amountMinor)
	require.Equal(t, 10.0, amount)

	_, _, _, err = canonicalShopRefundAmount(order, RefundRequestAmountInput{Currency: "CNY", Amount: 5, AmountSet: true})
	require.ErrorIs(t, err, ErrRefundAmountInvalid)
	_, _, _, err = canonicalShopRefundAmount(order, RefundRequestAmountInput{Currency: "CNY", AmountMinorSet: true})
	require.ErrorIs(t, err, ErrRefundAmountInvalid)
	_, _, _, err = canonicalShopRefundAmount(order, RefundRequestAmountInput{Currency: "CNY", AmountMinor: 1000, AmountMinorSet: true, Amount: 9.99, AmountSet: true})
	require.ErrorIs(t, err, ErrRefundAmountInvalid)
}

func TestShopCardRefundCancelsExpiredUnshippedFulfillment(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app := models.App{AppID: "refund-expired-app", UserID: "refund-expired-owner", Name: "Refund shop", MarketAllowRefund: true}
	require.NoError(t, db.Create(&app).Error)
	order := models.Order{OrderID: "refund-expired-order", OrderNo: "ORD-REFUND-EXPIRED", AppID: app.AppID, Source: "shop", ShopContractVersion: 1, Currency: "CNY", TotalAmount: 8, TotalAmountMinor: 800, Status: models.OrderStatusPaid}
	require.NoError(t, db.Create(&order).Error)
	expiredAt := time.Now().UTC().Add(-time.Minute)
	task := models.OrderFulfillment{FulfillmentID: "refund-expired-fulfillment", AppID: app.AppID, OrderID: order.OrderID, OrderNo: order.OrderNo, Status: models.OrderFulfillmentStatusProcessing, ClaimToken: "expired-claim", ClaimExpiresAt: &expiredAt}
	require.NoError(t, db.Create(&task).Error)

	refund, err := NewRefundRetryService(db).RequestRefund(order.OrderID, 8, "expired delivery", "admin")
	require.NoError(t, err)
	require.Equal(t, models.RefundStatusPending, refund.Status)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefunding, storedOrder.Status)
	var storedTask models.OrderFulfillment
	require.NoError(t, db.First(&storedTask, "fulfillment_id = ?", task.FulfillmentID).Error)
	require.Equal(t, models.OrderFulfillmentStatusCancelled, storedTask.Status)
	require.Equal(t, refund.RefundID, *storedTask.RefundFreezeID)
	require.Empty(t, storedTask.ClaimToken)
}

func TestShopCardRefundRequestRejectsActiveApplicationClaimWithoutMutation(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-active-claim-app", "active")
	claimExpiresAt := time.Now().UTC().Add(time.Minute)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(map[string]interface{}{
		"lifecycle_claim_token": "active-application-claim", "lifecycle_claim_expires_at": claimExpiresAt,
	}).Error)

	_, err := NewShopCardRefundService(db).request(shopRefundRequestInput{
		orderID:     order.OrderID,
		amount:      RefundRequestAmountInput{Amount: 10, AmountSet: true},
		reason:      "customer request",
		applicantID: "admin",
	})
	require.ErrorIs(t, err, ErrShopAppClaimBusy)

	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("app_id = ?", app.AppID).Count(&refundCount).Error)
	require.Zero(t, refundCount)
	var storedCard models.RedeemCode
	require.NoError(t, db.First(&storedCard, "redeem_code_id = ?", app.AppID+"-card").Error)
	require.Nil(t, storedCard.RevokedAt)
}

func TestShopCardRefundRequestRejectsApplicationClaimWithoutExpiry(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-nil-expiry-claim-app", "active")
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(map[string]interface{}{
		"lifecycle_claim_token": "claim-without-expiry", "lifecycle_claim_expires_at": nil,
	}).Error)

	_, err := NewShopCardRefundService(db).request(shopRefundRequestInput{
		orderID:     order.OrderID,
		amount:      RefundRequestAmountInput{Amount: 10, AmountSet: true},
		reason:      "customer request",
		applicantID: "admin",
	})
	require.ErrorIs(t, err, ErrShopAppClaimBusy)
}

func TestShopCardRefundManualReconcileRejectsActiveWorkerClaim(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-reconcile-claim-app", "active")
	service := NewRefundRetryService(db)
	refund, err := service.RequestRefund(order.OrderID, 10, "customer request", "admin")
	require.NoError(t, err)

	claimExpiresAt := time.Now().UTC().Add(time.Minute)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(map[string]interface{}{
		"lifecycle_claim_token": "active-refund-claim", "lifecycle_claim_expires_at": claimExpiresAt,
	}).Error)
	require.NoError(t, db.Model(&models.Refund{}).Where("refund_id = ?", refund.RefundID).Updates(map[string]interface{}{
		"status": models.RefundStatusProcessing, "claim_token": "active-refund-claim", "claim_expires_at": claimExpiresAt,
	}).Error)

	_, err = service.ManualReconcileOrderRefund(order.OrderID, refund.RefundID, "manual-provider-refund", "operator evidence", "admin")
	require.ErrorIs(t, err, ErrShopRefundBusy)

	var storedRefund models.Refund
	require.NoError(t, db.First(&storedRefund, "refund_id = ?", refund.RefundID).Error)
	require.Equal(t, models.RefundStatusProcessing, storedRefund.Status)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefunding, storedOrder.Status)
}

func TestShopCardRefundSuccessRejectsExpiredWorkerClaim(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-expired-claim-app", "active")
	service := NewRefundRetryService(db)
	refund, err := service.RequestRefund(order.OrderID, 10, "customer request", "admin")
	require.NoError(t, err)

	claimExpiredAt := time.Now().UTC().Add(-time.Minute)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(map[string]interface{}{
		"lifecycle_claim_token": "expired-refund-claim", "lifecycle_claim_expires_at": claimExpiredAt,
	}).Error)
	require.NoError(t, db.Model(&models.Refund{}).Where("refund_id = ?", refund.RefundID).Updates(map[string]interface{}{
		"status": models.RefundStatusProcessing, "claim_token": "expired-refund-claim", "claim_expires_at": claimExpiredAt,
	}).Error)

	err = service.handleRefundSuccess(refund, &payment.RefundResponse{RefundTradeNo: "late-provider-refund"})
	require.ErrorIs(t, err, ErrShopRefundBusy)

	var storedRefund models.Refund
	require.NoError(t, db.First(&storedRefund, "refund_id = ?", refund.RefundID).Error)
	require.Equal(t, models.RefundStatusProcessing, storedRefund.Status)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefunding, storedOrder.Status)
}

func TestShopCardRefundFailureSchedulesRetryAndReleasesClaim(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-failure-schedule-app", "active")
	service := NewRefundRetryService(db)
	refund, err := service.RequestRefund(order.OrderID, 10, "provider unavailable", "admin")
	require.NoError(t, err)

	claimExpiresAt := time.Now().UTC().Add(time.Minute)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(map[string]interface{}{
		"lifecycle_claim_token": "refund-failure-claim", "lifecycle_claim_expires_at": claimExpiresAt,
	}).Error)
	require.NoError(t, db.Model(&models.Refund{}).Where("refund_id = ?", refund.RefundID).Updates(map[string]interface{}{
		"status": models.RefundStatusProcessing, "retry_count": 1, "claim_token": "refund-failure-claim", "claim_expires_at": claimExpiresAt,
	}).Error)

	require.NoError(t, service.handleRefundFailure(refund, errors.New("provider unavailable")))

	var storedRefund models.Refund
	require.NoError(t, db.First(&storedRefund, "refund_id = ?", refund.RefundID).Error)
	require.Equal(t, models.RefundStatusFailed, storedRefund.Status)
	require.Equal(t, "provider unavailable", storedRefund.LastError)
	require.NotNil(t, storedRefund.NextRetryAt)
	require.Empty(t, storedRefund.ClaimToken)
	var storedApp models.App
	require.NoError(t, db.Select("lifecycle_claim_token").First(&storedApp, "app_id = ?", app.AppID).Error)
	require.Empty(t, storedApp.LifecycleClaimToken)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefunding, storedOrder.Status)
}

func TestShopCardRefundFailureReportsClaimConflict(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	_, order := seedShopRefundLifecycleOrder(t, db, "refund-failure-conflict-app", "active")
	service := NewRefundRetryService(db)
	refund, err := service.RequestRefund(order.OrderID, 10, "provider unavailable", "admin")
	require.NoError(t, err)

	claimExpiresAt := time.Now().UTC().Add(time.Minute)
	require.NoError(t, db.Model(&models.Refund{}).Where("refund_id = ?", refund.RefundID).Updates(map[string]interface{}{
		"status": models.RefundStatusProcessing, "retry_count": 1, "claim_token": "replacement-claim", "claim_expires_at": claimExpiresAt,
	}).Error)

	current := &models.Refund{RefundID: refund.RefundID, ClaimToken: "original-claim"}
	err = db.Transaction(func(tx *gorm.DB) error {
		return persistShopRefundFailureState(tx, current, map[string]interface{}{
			"status": models.RefundStatusFailed, "last_error": "provider unavailable",
		})
	})
	require.ErrorIs(t, err, ErrOrderStatusChanged)

	var storedRefund models.Refund
	require.NoError(t, db.First(&storedRefund, "refund_id = ?", refund.RefundID).Error)
	require.Equal(t, models.RefundStatusProcessing, storedRefund.Status)
	require.Equal(t, "replacement-claim", storedRefund.ClaimToken)
}

func TestShopCardRefundFailureExhaustionCreatesManualReviewState(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-failure-exhausted-app", "active")
	service := NewRefundRetryService(db)
	refund, err := service.RequestRefund(order.OrderID, 10, "provider unavailable", "admin")
	require.NoError(t, err)

	claimExpiresAt := time.Now().UTC().Add(time.Minute)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(map[string]interface{}{
		"lifecycle_claim_token": "refund-exhausted-claim", "lifecycle_claim_expires_at": claimExpiresAt,
	}).Error)
	require.NoError(t, db.Model(&models.Refund{}).Where("refund_id = ?", refund.RefundID).Updates(map[string]interface{}{
		"status": models.RefundStatusProcessing, "retry_count": 3, "max_retry": 3, "claim_token": "refund-exhausted-claim", "claim_expires_at": claimExpiresAt,
	}).Error)

	require.NoError(t, service.handleRefundFailure(refund, errors.New("permanent provider failure")))

	var storedRefund models.Refund
	require.NoError(t, db.First(&storedRefund, "refund_id = ?", refund.RefundID).Error)
	require.Equal(t, models.RefundStatusFailed, storedRefund.Status)
	require.Equal(t, "permanent provider failure", storedRefund.LastError)
	require.Nil(t, storedRefund.NextRetryAt)
	require.Empty(t, storedRefund.ClaimToken)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefundFailed, storedOrder.Status)
	var notificationCount int64
	require.NoError(t, db.Model(&models.ShopNotificationDelivery{}).Where("order_id = ? AND event_type = ?", order.OrderID, ShopRefundFailedNotificationEvent).Count(&notificationCount).Error)
	require.EqualValues(t, 1, notificationCount)
}

func TestShopCardRefundManualReconcileSettlesOrderAndFulfillment(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-manual-reconcile-app", "active")
	service := NewRefundRetryService(db)
	refund, err := service.RequestRefund(order.OrderID, 10, "manual settlement", "admin")
	require.NoError(t, err)

	completed, err := service.ManualReconcileOrderRefund(order.OrderID, refund.RefundID, "bank-refund-1", "bank settlement confirmed", "operator")
	require.NoError(t, err)
	require.Equal(t, models.RefundStatusSuccess, completed.Status)
	require.Equal(t, "bank-refund-1", completed.ThirdPartyNo)
	require.Equal(t, "manual_reconciled", completed.ThirdPartyStatus)

	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefunded, storedOrder.Status)
	var storedTask models.OrderFulfillment
	require.NoError(t, db.First(&storedTask, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderFulfillmentStatusRevoked, storedTask.Status)
	var storedRefund models.Refund
	require.NoError(t, db.First(&storedRefund, "refund_id = ?", refund.RefundID).Error)
	require.Equal(t, models.RefundStatusSuccess, storedRefund.Status)
	require.Equal(t, "operator", storedRefund.ApproverID)
	var notificationCount int64
	require.NoError(t, db.Model(&models.ShopNotificationDelivery{}).Where("order_id = ? AND event_type = ?", order.OrderID, ShopRefundedNotificationEvent).Count(&notificationCount).Error)
	require.EqualValues(t, 1, notificationCount)
	var storedApp models.App
	require.NoError(t, db.Select("lifecycle_claim_token").First(&storedApp, "app_id = ?", app.AppID).Error)
	require.Empty(t, storedApp.LifecycleClaimToken)
}

func TestShopCardRefundLegacyOrderRequiresRefundablePaymentEvidence(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app := models.App{AppID: "refund-legacy-evidence-app", UserID: "refund-legacy-evidence-owner", Name: "Legacy refund shop", MarketAllowRefund: true}
	require.NoError(t, db.Create(&app).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "legacy-manual-channel", UserID: app.UserID, Name: "Manual", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive}).Error)
	order := models.Order{OrderID: "refund-legacy-evidence-order", OrderNo: "ORD-REFUND-LEGACY-EVIDENCE", AppID: app.AppID, Source: "shop", Currency: "CNY", TotalAmount: 10, TotalAmountMinor: 1000, PaymentNo: "legacy-trade", PaymentMethod: "manual", Status: models.OrderStatusPaid}
	require.NoError(t, db.Create(&order).Error)

	_, err := NewRefundRetryService(db).RequestRefund(order.OrderID, 10, "legacy evidence", "admin")
	require.ErrorIs(t, err, ErrShopRefundEvidence)

	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusPaid, storedOrder.Status)
	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", order.OrderID).Count(&refundCount).Error)
	require.Zero(t, refundCount)
}

func seedShopRefundLifecycleOrder(t *testing.T, db *gorm.DB, appID, lifecycleState string) (*models.App, *models.Order) {
	t.Helper()
	app := &models.App{AppID: appID, UserID: appID + "-owner", Name: "Refund shop", MarketAllowRefund: true, LifecycleState: lifecycleState}
	require.NoError(t, db.Create(app).Error)
	order := &models.Order{OrderID: appID + "-order", OrderNo: appID + "-order-no", AppID: app.AppID, Source: "shop", ShopContractVersion: 1, Currency: "CNY", TotalAmount: 10, TotalAmountMinor: 1000, Status: models.OrderStatusDelivered}
	require.NoError(t, db.Create(order).Error)
	fulfillment := &models.OrderFulfillment{FulfillmentID: appID + "-fulfillment", AppID: app.AppID, OrderID: order.OrderID, OrderNo: order.OrderNo, Status: models.OrderFulfillmentStatusDelivered, RedeemCodeID: strPtr(appID + "-card")}
	require.NoError(t, db.Create(fulfillment).Error)
	seedShopOrderCard(t, db, appID+"-card", app.AppID, order.OrderID, RedeemCodeStateUnused)
	return app, order
}

// seedShopOrderCard stands in for the card fulfillment issued to an order; state says whether it
// has been redeemed, revoked or run past its deadline since.
func seedShopOrderCard(t *testing.T, db *gorm.DB, redeemCodeID, appID, orderID, state string) models.RedeemCode {
	t.Helper()
	now := time.Now()
	card := models.RedeemCode{
		RedeemCodeID: redeemCodeID, PurchaseID: orderID, AppID: appID, CodeHash: "hash-" + redeemCodeID,
		Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour),
	}
	switch state {
	case RedeemCodeStateRedeemed:
		redeemer := "end-user"
		card.RedeemedByEndUserID, card.RedeemedAt = &redeemer, &now
	case RedeemCodeStateRevoked:
		card.RevokedAt = &now
	case RedeemCodeStateExpired:
		card.ExpiresAt = now.Add(-time.Hour)
	}
	require.NoError(t, db.Create(&card).Error)
	return card
}
