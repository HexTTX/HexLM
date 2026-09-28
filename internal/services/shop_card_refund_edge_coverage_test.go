/******************************************************************************
 *  File: internal/services/shop_card_refund_edge_coverage_test.go
 *  Description: Supplementary coverage tests for shop_card_refund_edge
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestShopRefundClaimValidationCoversLifecycleBoundaries(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-claim-boundaries", "active")
	now := time.Now().UTC()
	claim := "refund-claim-token"
	refund := &models.Refund{RefundID: "refund-claim", ClaimToken: claim}

	// A refund without a worker token does not require an application claim.
	require.NoError(t, validateShopRefundClaim(db, order, &models.Refund{}))
	require.NoError(t, validateShopRefundClaim(nil, nil, nil))

	require.NoError(t, db.Model(app).Updates(map[string]interface{}{
		"lifecycle_claim_token":      claim,
		"lifecycle_claim_expires_at": now.Add(time.Minute),
	}).Error)
	require.NoError(t, validateShopRefundClaim(db, order, refund))
	require.NoError(t, verifyShopRefundAppClaim(db, order, refund, now))

	for name, updates := range map[string]interface{}{
		"expired":     map[string]interface{}{"lifecycle_claim_expires_at": now.Add(-time.Minute)},
		"wrong token": map[string]interface{}{"lifecycle_claim_token": "other-token", "lifecycle_claim_expires_at": now.Add(time.Minute)},
		"wrong fence": map[string]interface{}{"lifecycle_claim_token": claim, "lifecycle_fence": order.LifecycleFence + 1, "lifecycle_claim_expires_at": now.Add(time.Minute)},
		"inactive":    map[string]interface{}{"lifecycle_claim_token": claim, "lifecycle_state": "paused", "lifecycle_claim_expires_at": now.Add(time.Minute)},
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(updates).Error)
			require.ErrorIs(t, validateShopRefundClaim(db, order, refund), ErrShopRefundBusy)
			require.ErrorIs(t, verifyShopRefundAppClaim(db, order, refund, now), ErrShopRefundBusy)
			require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(map[string]interface{}{
				"lifecycle_state": "active", "lifecycle_fence": order.LifecycleFence,
				"lifecycle_claim_token": claim, "lifecycle_claim_expires_at": now.Add(time.Minute),
			}).Error)
		})
	}

	require.ErrorIs(t, verifyShopRefundAppClaim(nil, order, refund, now), ErrShopRefundBusy)
	require.ErrorIs(t, verifyShopRefundAppClaim(db, nil, refund, now), ErrShopRefundBusy)
}

func TestShopRefundReadyAmountAndFulfillmentBoundaries(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-ready-boundaries", "active")
	refund := &models.Refund{RefundID: "ready-refund", Currency: "CNY", RefundAmountMinor: 1000}
	require.NoError(t, validateShopRefundReadyAmount(order, refund))

	refund.Currency = "USD"
	require.ErrorIs(t, validateShopRefundReadyAmount(order, refund), ErrRefundAmountInvalid)
	refund.Currency = "CNY"
	refund.RefundAmountMinor = 999
	require.ErrorIs(t, validateShopRefundReadyAmount(order, refund), ErrRefundAmountInvalid)

	cardID := app.AppID + "-card"
	task := &models.OrderFulfillment{FulfillmentID: app.AppID + "-fulfillment", RefundFreezeID: strPtr(refund.RefundID), Status: models.OrderFulfillmentStatusRevoking, RedeemCodeID: strPtr(cardID)}
	require.NoError(t, validateShopRefundFulfillmentReady(db, refund, task))
	var card models.RedeemCode
	require.NoError(t, db.First(&card, "redeem_code_id = ?", cardID).Error)
	require.NotNil(t, card.RevokedAt)

	task.Status = models.OrderFulfillmentStatusCancelled
	task.RedeemCodeID = nil
	require.NoError(t, validateShopRefundFulfillmentReady(db, refund, task))
	task.RedeemCodeID = strPtr(cardID)
	require.ErrorIs(t, validateShopRefundFulfillmentReady(db, refund, task), ErrShopRefundEvidence)
	task.Status = models.OrderFulfillmentStatusRevoking
	task.RefundFreezeID = strPtr("other-refund")
	require.ErrorIs(t, validateShopRefundFulfillmentReady(db, refund, task), ErrShopRefundEvidence)

	require.ErrorIs(t, revokeAndValidateShopRefundCard(db, "missing-card"), gorm.ErrRecordNotFound)
	require.NoError(t, revokeAndValidateShopRefundCard(db, cardID))
	require.NoError(t, db.Model(&models.RedeemCode{}).Where("redeem_code_id = ?", cardID).Update("redeemed_at", time.Now()).Error)
	require.ErrorIs(t, revokeAndValidateShopRefundCard(db, cardID), ErrShopRefundCardConsumed)
}

func TestCanonicalShopOrderTotalMinorRejectsInconsistentPaymentFacts(t *testing.T) {
	require.ErrorIs(t, func() error {
		_, err := canonicalShopOrderTotalMinor(nil, "CNY")
		return err
	}(), ErrShopRefundEvidence)

	invalidCurrency := &models.Order{TotalAmount: 10}
	require.ErrorIs(t, func() error {
		_, err := canonicalShopOrderTotalMinor(invalidCurrency, "C1N")
		return err
	}(), ErrShopRefundEvidence)

	mismatchedMinor := &models.Order{TotalAmount: 10, TotalAmountMinor: 999}
	require.ErrorIs(t, func() error {
		_, err := canonicalShopOrderTotalMinor(mismatchedMinor, "CNY")
		return err
	}(), ErrShopRefundEvidence)

	storedMinor := &models.Order{TotalAmount: 10, TotalAmountMinor: 1000}
	minor, err := canonicalShopOrderTotalMinor(storedMinor, "CNY")
	require.NoError(t, err)
	require.EqualValues(t, 1000, minor)

	derivedMinor := &models.Order{TotalAmount: 10}
	minor, err = canonicalShopOrderTotalMinor(derivedMinor, "CNY")
	require.NoError(t, err)
	require.EqualValues(t, 1000, minor)

	zeroAmount := &models.Order{}
	require.ErrorIs(t, func() error {
		_, err := canonicalShopOrderTotalMinor(zeroAmount, "CNY")
		return err
	}(), ErrRefundAmountInvalid)
}

func TestShopRefundProviderRequiresImmutablePaymentEvidence(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	service := NewShopCardRefundService(db)

	_, err := service.provider(nil)
	require.ErrorIs(t, err, ErrShopRefundEvidence)

	contractOrder := &models.Order{ShopContractVersion: 1, PaymentProvider: "alipay"}
	_, err = service.provider(contractOrder)
	require.ErrorIs(t, err, ErrShopRefundEvidence)

	channelID := "provider-channel"
	contractOrder.PaymentChannelID = &channelID
	_, err = service.provider(contractOrder)
	require.ErrorIs(t, err, ErrShopRefundEvidence)

	legacyOrder := &models.Order{AppID: "missing-provider-app", PaymentMethod: "manual"}
	_, err = service.provider(legacyOrder)
	require.Error(t, err)
}

func TestRevokeShopFulfillmentPreservesIdempotencyAndEvidence(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	now := time.Now().UTC()

	require.NoError(t, revokeShopFulfillment(db, nil, "refund-1", now))
	cancelled := &models.OrderFulfillment{Status: models.OrderFulfillmentStatusCancelled}
	require.NoError(t, revokeShopFulfillment(db, cancelled, "refund-1", now))
	cancelled.RedeemCodeID = strPtr("card-1")
	require.ErrorIs(t, revokeShopFulfillment(db, cancelled, "refund-1", now), ErrShopRefundEvidence)

	revoked := &models.OrderFulfillment{Status: models.OrderFulfillmentStatusRevoked, RefundFreezeID: strPtr("refund-1")}
	require.NoError(t, revokeShopFulfillment(db, revoked, "refund-1", now))
	require.ErrorIs(t, revokeShopFulfillment(db, revoked, "refund-2", now), ErrShopRefundEvidence)

	task := &models.OrderFulfillment{FulfillmentID: "revoke-task", Status: models.OrderFulfillmentStatusRevoking, RefundFreezeID: strPtr("refund-1"), RedeemCodeID: strPtr("card-1")}
	require.NoError(t, db.Create(task).Error)
	require.NoError(t, revokeShopFulfillment(db, task, "refund-1", now))
	var stored models.OrderFulfillment
	require.NoError(t, db.First(&stored, "fulfillment_id = ?", task.FulfillmentID).Error)
	require.Equal(t, models.OrderFulfillmentStatusRevoked, stored.Status)
	require.NotNil(t, stored.RevokedAt)
}

func TestShopRefundNotificationCreationIsIdempotent(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	app, order := seedShopRefundLifecycleOrder(t, db, "refund-notification-idempotency", "active")
	refund := &models.Refund{RefundID: "notification-refund"}
	now := time.Now().UTC()
	require.NoError(t, ensureShopRefundNotificationTx(db, order, refund, ShopRefundedNotificationEvent, ShopRefundedNotificationTemplate, now))
	require.NoError(t, ensureShopRefundNotificationTx(db, order, refund, ShopRefundedNotificationEvent, ShopRefundedNotificationTemplate, now.Add(time.Minute)))
	var deliveries []models.ShopNotificationDelivery
	require.NoError(t, db.Where("order_id = ?", order.OrderID).Find(&deliveries).Error)
	require.Len(t, deliveries, 1)
	require.Equal(t, app.AppID, deliveries[0].AppID)
	require.Equal(t, models.ShopNotificationDeliveryStatusPending, deliveries[0].Status)
	require.ErrorIs(t, ensureShopRefundNotificationTx(db, nil, refund, ShopRefundedNotificationEvent, ShopRefundedNotificationTemplate, now), ErrShopRefundEvidence)
}

func TestResolveManualShopRefundCoversSettledAndClaimStates(t *testing.T) {
	now := time.Now().UTC()
	base := &models.Refund{RefundID: "manual-refund", Status: models.RefundStatusPending}

	settled := *base
	settled.Status = models.RefundStatusSuccess
	settled.ThirdPartyNo = "bank-1"
	copy, err := resolveManualShopRefund(&settled, "bank-1", now)
	require.NoError(t, err)
	require.Equal(t, models.RefundStatusSuccess, copy.Status)
	require.ErrorIs(t, func() error {
		_, err := resolveManualShopRefund(&settled, "bank-2", now)
		return err
	}(), ErrRefundAlreadySettled)

	cancelled := *base
	cancelled.Status = models.RefundStatusCancelled
	require.ErrorIs(t, func() error {
		_, err := resolveManualShopRefund(&cancelled, "bank-1", now)
		return err
	}(), ErrRefundNotEligible)

	for name, expiresAt := range map[string]*time.Time{
		"claim without expiry": nil,
		"active claim":         timePtr(now.Add(time.Minute)),
	} {
		t.Run(name, func(t *testing.T) {
			claimed := *base
			claimed.ClaimToken = "worker-claim"
			claimed.ClaimExpiresAt = expiresAt
			_, err := resolveManualShopRefund(&claimed, "bank-1", now)
			require.ErrorIs(t, err, ErrShopRefundBusy)
		})
	}

	expired := *base
	expired.ClaimToken = "expired-claim"
	expired.ClaimExpiresAt = timePtr(now.Add(-time.Minute))
	resolved, err := resolveManualShopRefund(&expired, "bank-1", now)
	require.NoError(t, err)
	require.Nil(t, resolved)
}

func TestPrepareRefundWithoutCardCoversLeaseAndStatusGuards(t *testing.T) {
	db := setupShopCardRefundTestDB(t)
	_, order := seedShopRefundLifecycleOrder(t, db, "refund-without-card", "active")
	refund := &models.Refund{RefundID: "without-card-refund"}
	var task models.OrderFulfillment
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&task).Error)
	require.NoError(t, db.Model(&task).Updates(map[string]interface{}{
		"status":           models.OrderFulfillmentStatusProcessing,
		"redeem_code_id":   nil,
		"claim_expires_at": timePtr(time.Now().UTC().Add(time.Minute)),
	}).Error)
	require.ErrorIs(t, NewShopCardRefundService(db).prepareRefundWithoutCard(db, order, refund, &task), ErrShopRefundBusy)

	task.Status = models.OrderFulfillmentStatusProcessing
	task.ClaimToken = "expired-claim"
	task.ClaimExpiresAt = timePtr(time.Now().UTC().Add(-time.Minute))
	require.NoError(t, db.Model(&task).Updates(map[string]interface{}{"claim_token": task.ClaimToken, "claim_expires_at": task.ClaimExpiresAt}).Error)
	require.NoError(t, NewShopCardRefundService(db).prepareRefundWithoutCard(db, order, refund, &task))
	var stored models.OrderFulfillment
	require.NoError(t, db.First(&stored, "fulfillment_id = ?", task.FulfillmentID).Error)
	require.Equal(t, models.OrderFulfillmentStatusCancelled, stored.Status)
	require.Equal(t, refund.RefundID, *stored.RefundFreezeID)

	stored.Status = models.OrderFulfillmentStatusDelivered
	require.ErrorIs(t, NewShopCardRefundService(db).prepareRefundWithoutCard(db, order, refund, &stored), ErrShopRefundEvidence)
}

func timePtr(t time.Time) *time.Time {
	return &t
}
