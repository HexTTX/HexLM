/******************************************************************************
 *  File: internal/services/shop_card_refund.go
 *  Description: Business service for shop / card / refund, providing ShopCardRefundService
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
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit/alert"
	"hexlm/payment"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrShopRefundCardConsumed = errors.New("shop card has already been consumed and requires manual compensation")
	ErrShopRefundBusy         = errors.New("shop fulfillment is still being delivered")
	ErrShopRefundEvidence     = errors.New("shop refund lacks immutable payment or card evidence")
)

const (
	shopRefundOrderIDScope     = "order_id = ?"
	shopRefundOrderStatusScope = "order_id = ? AND status IN ?"
)

// ShopCardRefundService is the single write boundary for contract-backed shop
// refunds. It freezes the credential before any provider side effect and
// settles all local facts in one transaction.
type ShopCardRefundService struct {
	db *gorm.DB
}

type shopRefundRequestInput struct {
	orderID     string
	amount      RefundRequestAmountInput
	reason      string
	applicantID string
}

func NewShopCardRefundService(db ...*gorm.DB) *ShopCardRefundService {
	return &ShopCardRefundService{db: selectServiceDB(db...)}
}

func (s *ShopCardRefundService) request(input shopRefundRequestInput) (*models.Refund, error) {
	if s == nil || s.db == nil {
		return nil, ErrShopRefundEvidence
	}
	input.reason = strings.TrimSpace(input.reason)
	if input.reason == "" {
		return nil, errors.New("refund reason is required")
	}
	var created *models.Refund
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		created, err = s.createShopRefundRequest(tx, input)
		return err
	})
	if err != nil {
		return nil, err
	}
	if created != nil {
		NewOrderService(s.db).ClearOrderStatsCache(created.AppID)
	}
	return created, nil
}

func (s *ShopCardRefundService) createShopRefundRequest(tx *gorm.DB, input shopRefundRequestInput) (*models.Refund, error) {
	order, err := loadRefundRequestOrder(tx, input.orderID)
	if err != nil {
		return nil, err
	}
	if !isManagedShopOrder(order) {
		return nil, ErrShopOrderStateManaged
	}
	existing, err := findExistingShopRefund(tx, order.OrderID)
	if err != nil || existing != nil {
		return existing, err
	}
	claimToken, err := claimShopRefundRequestLifecycle(tx, order)
	if err != nil {
		return nil, err
	}
	currency, amountMinor, amount, err := canonicalShopRefundAmount(order, input.amount)
	if err != nil {
		return nil, err
	}
	refund := newShopRefundRequest(order, currency, amountMinor, amount, input.reason, input.applicantID)
	if err := tx.Create(refund).Error; err != nil {
		return nil, err
	}
	if err := s.prepareFreeze(tx, order, refund); err != nil {
		return nil, err
	}
	if err := models.CreateOrderAuditLogWithStatusChange(models.OrderAuditLogInput{DB: tx, Order: order,
		Action: models.OrderAuditRefundRequested, Detail: fmt.Sprintf("申请商城全额退款，金额: %.2f，原因: %s", amount, input.reason),
		BeforeStatus: order.Status, AfterStatus: models.OrderStatusRefunding, OperatorID: input.applicantID,
		OperatorType: "admin", Source: "api"}); err != nil {
		return nil, err
	}
	if err := releaseShopAppLifecycle(tx, order.AppID, claimToken); err != nil {
		return nil, err
	}
	return refund, nil
}

func findExistingShopRefund(tx *gorm.DB, orderID string) (*models.Refund, error) {
	var existing models.Refund
	result := tx.Where("order_id = ? AND status <> ?", orderID, models.RefundStatusCancelled).Order("created_at DESC").First(&existing)
	if result.Error == nil {
		return &existing, nil
	}
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return nil, result.Error
}

func claimShopRefundRequestLifecycle(tx *gorm.DB, order *models.Order) (string, error) {
	claimToken, err := newShopClaimToken()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	if err := claimShopAppLifecycle(tx, order.AppID, order.LifecycleFence, claimToken, now, now.Add(RefundRetryLeaseDuration)); err != nil {
		return "", err
	}
	return claimToken, nil
}

func newShopRefundRequest(order *models.Order, currency string, amountMinor int64, amount float64, reason, applicantID string) *models.Refund {
	key := order.OrderID
	return &models.Refund{
		OrderID: order.OrderID, OrderNo: order.OrderNo, AppID: order.AppID,
		RefundNo: generateRefundNo(), RefundAmount: amount, RefundReason: reason,
		Currency: currency, RefundAmountMinor: amountMinor, RefundMethod: order.PaymentMethod,
		Status: models.RefundStatusPending, MaxRetry: 3, ApplicantID: applicantID, LifecycleFence: order.LifecycleFence,
		RefundOrderKey: &key, ShopOrderKey: &key,
	}
}

func canonicalShopRefundAmount(order *models.Order, input RefundRequestAmountInput) (string, int64, float64, error) {
	currency, err := canonicalShopRefundCurrency(order, input.Currency)
	if err != nil {
		return "", 0, 0, err
	}
	totalMinor, err := canonicalShopOrderTotalMinor(order, currency)
	if err != nil {
		return "", 0, 0, err
	}
	amountMinor, err := canonicalShopRefundAmountMinor(input, currency, totalMinor)
	if err != nil {
		return "", 0, 0, err
	}
	if amountMinor != totalMinor {
		return "", 0, 0, ErrRefundAmountInvalid
	}
	return currency, amountMinor, float64(amountMinor) / 100, nil
}

func canonicalShopRefundCurrency(order *models.Order, requested string) (string, error) {
	if order == nil {
		return "", ErrShopRefundEvidence
	}
	orderCurrency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if orderCurrency == "" {
		orderCurrency = "CNY"
	}
	requestedCurrency := strings.ToUpper(strings.TrimSpace(requested))
	if requestedCurrency == "" {
		return orderCurrency, nil
	}
	if requestedCurrency != orderCurrency {
		return "", ErrRefundAmountInvalid
	}
	return requestedCurrency, nil
}

func canonicalShopRefundAmountMinor(input RefundRequestAmountInput, currency string, totalMinor int64) (int64, error) {
	if !input.AmountMinorSet {
		if !input.AmountSet {
			// Legacy service callers omit both fields to request the full order total.
			return totalMinor, nil
		}
		_, amountMinor, err := payment.CanonicalRefundAmount(&payment.RefundRequest{RefundAmount: input.Amount, Currency: currency})
		if err != nil {
			return 0, ErrRefundAmountInvalid
		}
		return amountMinor, nil
	}
	if input.AmountMinor <= 0 {
		return 0, ErrRefundAmountInvalid
	}
	if !input.AmountSet {
		return input.AmountMinor, nil
	}
	_, canonicalMinor, err := payment.CanonicalRefundAmount(&payment.RefundRequest{RefundAmount: input.Amount, Currency: currency})
	if err != nil || canonicalMinor != input.AmountMinor {
		return 0, ErrRefundAmountInvalid
	}
	return input.AmountMinor, nil
}

func canonicalShopOrderTotalMinor(order *models.Order, currency string) (int64, error) {
	if order == nil {
		return 0, ErrShopRefundEvidence
	}
	_, derivedMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: order.TotalAmount, Currency: currency})
	if err != nil {
		return 0, ErrShopRefundEvidence
	}
	if order.TotalAmountMinor > 0 && order.TotalAmount > 0 && order.TotalAmountMinor != derivedMinor {
		return 0, ErrShopRefundEvidence
	}
	if order.TotalAmountMinor > 0 {
		return order.TotalAmountMinor, nil
	}
	if derivedMinor > 0 {
		return derivedMinor, nil
	}
	return 0, ErrRefundAmountInvalid
}

func (s *ShopCardRefundService) prepareFreeze(tx *gorm.DB, order *models.Order, refund *models.Refund) error {
	if order == nil || refund == nil {
		return ErrShopRefundEvidence
	}
	if !tx.Migrator().HasTable(&models.OrderFulfillment{}) {
		return ErrShopOrderStateManaged
	}
	if order.Status == models.OrderStatusCompleted || order.Status == models.OrderStatusCancelled || order.Status == models.OrderStatusRefunded {
		return ErrRefundNotEligible
	}
	var task models.OrderFulfillment
	if err := tx.Where(shopRefundOrderIDScope, order.OrderID).First(&task).Error; err != nil {
		return prepareRefundWithoutFulfillment(tx, order, refund, err)
	}
	if task.CardID != nil && strings.TrimSpace(*task.CardID) != "" {
		return s.prepareRefundWithCard(tx, order, refund, &task)
	}
	return s.prepareRefundWithoutCard(tx, order, refund, &task)
}

func prepareRefundWithoutFulfillment(tx *gorm.DB, order *models.Order, refund *models.Refund, taskErr error) error {
	if !errors.Is(taskErr, gorm.ErrRecordNotFound) {
		return taskErr
	}
	if order.ShopContractVersion > 0 {
		return ErrShopRefundEvidence
	}
	if err := validateLegacyShopRefundEvidence(tx, order); err != nil {
		return err
	}
	return transitionShopOrderRefunding(tx, order, refund, nil)
}

func (s *ShopCardRefundService) prepareRefundWithCard(tx *gorm.DB, order *models.Order, refund *models.Refund, task *models.OrderFulfillment) error {
	card, lockedTask, err := lockRefundFulfillmentCard(tx, task)
	if err != nil {
		return err
	}
	if err := validateRefundableFulfillmentCard(order, lockedTask, card); err != nil {
		return err
	}
	if err := revokeRefundFulfillmentCard(tx, card); err != nil {
		return err
	}
	if lockedTask.Status != models.OrderFulfillmentStatusDelivered && lockedTask.Status != models.OrderFulfillmentStatusRevoking {
		return ErrShopRefundEvidence
	}
	return transitionShopOrderRefunding(tx, order, refund, lockedTask, models.OrderFulfillmentStatusRevoking)
}

func lockRefundFulfillmentCard(tx *gorm.DB, task *models.OrderFulfillment) (*models.RedeemCode, *models.OrderFulfillment, error) {
	var card models.RedeemCode
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("redeem_code_id = ?", *task.CardID).First(&card).Error; err != nil {
		return nil, nil, ErrShopRefundEvidence
	}
	var lockedTask models.OrderFulfillment
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("fulfillment_id = ?", task.FulfillmentID).First(&lockedTask).Error; err != nil {
		return nil, nil, err
	}
	if lockedTask.CardID == nil || strings.TrimSpace(*lockedTask.CardID) != card.RedeemCodeID {
		return nil, nil, ErrShopRefundEvidence
	}
	return &card, &lockedTask, nil
}

// validateRefundableFulfillmentCard allows a refund while the order's card is unredeemed. A card
// past its redemption deadline is refundable too: it was paid for and can no longer be used.
func validateRefundableFulfillmentCard(order *models.Order, task *models.OrderFulfillment, card *models.RedeemCode) error {
	if card.AppID != order.AppID || card.PurchaseID != order.OrderID {
		return ErrShopRefundEvidence
	}
	if order.Status == models.OrderStatusCompleted || card.RedeemedAt != nil {
		return ErrShopRefundCardConsumed
	}
	if card.RevokedAt != nil {
		return ErrShopRefundEvidence
	}
	return nil
}

// revokeRefundFulfillmentCard revokes the card as the refund is requested, so nobody can redeem
// it while the money is on its way back.
func revokeRefundFulfillmentCard(tx *gorm.DB, card *models.RedeemCode) error {
	result := tx.Model(&models.RedeemCode{}).
		Where("redeem_code_id = ? AND redeemed_at IS NULL AND revoked_at IS NULL", card.RedeemCodeID).
		Update("revoked_at", time.Now())
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrShopRefundCardConsumed
	}
	return nil
}

func (s *ShopCardRefundService) prepareRefundWithoutCard(tx *gorm.DB, order *models.Order, refund *models.Refund, task *models.OrderFulfillment) error {
	if task.Status == models.OrderFulfillmentStatusProcessing && task.ClaimExpiresAt != nil && task.ClaimExpiresAt.After(time.Now()) {
		return ErrShopRefundBusy
	}
	if task.Status == models.OrderFulfillmentStatusProcessing && task.ClaimToken != "" {
		if err := releaseShopAppLifecycle(tx, task.AppID, task.ClaimToken); err != nil {
			return err
		}
	}
	if !isRefundableUnshippedFulfillmentStatus(task.Status) {
		return ErrShopRefundEvidence
	}
	if err := cancelRefundFulfillmentWithoutCard(tx, task, refund.RefundID); err != nil {
		return err
	}
	return transitionShopOrderRefunding(tx, order, refund, task, models.OrderFulfillmentStatusCancelled)
}

func isRefundableUnshippedFulfillmentStatus(status string) bool {
	switch status {
	case models.OrderFulfillmentStatusPending, models.OrderFulfillmentStatusFailed,
		models.OrderFulfillmentStatusManualReview, models.OrderFulfillmentStatusCancelling,
		models.OrderFulfillmentStatusCancelled, models.OrderFulfillmentStatusProcessing:
		return true
	default:
		return false
	}
}

func cancelRefundFulfillmentWithoutCard(tx *gorm.DB, task *models.OrderFulfillment, refundID string) error {
	if task.Status == models.OrderFulfillmentStatusCancelled {
		return nil
	}
	result := tx.Model(&models.OrderFulfillment{}).
		Where("fulfillment_id = ? AND card_id IS NULL AND status IN ?", task.FulfillmentID, []string{
			models.OrderFulfillmentStatusPending, models.OrderFulfillmentStatusFailed,
			models.OrderFulfillmentStatusManualReview, models.OrderFulfillmentStatusCancelling,
			models.OrderFulfillmentStatusProcessing,
		}).
		Updates(map[string]interface{}{
			"status": models.OrderFulfillmentStatusCancelled, "refund_freeze_id": refundID,
			"claim_token": "", "claim_expires_at": nil, "updated_at": time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrShopRefundBusy
	}
	return nil
}

func transitionShopOrderRefunding(tx *gorm.DB, order *models.Order, refund *models.Refund, task *models.OrderFulfillment, fulfillmentStatus ...string) error {
	if order.Status != models.OrderStatusPaid && order.Status != models.OrderStatusDelivered && order.Status != models.OrderStatusRefunding && order.Status != models.OrderStatusRefundFailed {
		return ErrRefundNotEligible
	}
	if result := tx.Model(&models.Order{}).Where(shopRefundOrderStatusScope, order.OrderID, []string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusRefunding, models.OrderStatusRefundFailed}).Updates(map[string]interface{}{"status": models.OrderStatusRefunding, "updated_at": time.Now()}); result.Error != nil {
		return result.Error
	} else if result.RowsAffected != 1 {
		return ErrOrderStatusChanged
	}
	if task != nil && len(fulfillmentStatus) > 0 {
		updates := map[string]interface{}{"status": fulfillmentStatus[0], "refund_freeze_id": refund.RefundID, "updated_at": time.Now()}
		if fulfillmentStatus[0] == models.OrderFulfillmentStatusRevoking {
			updates["revoked_at"] = nil
		}
		if err := tx.Model(&models.OrderFulfillment{}).Where("fulfillment_id = ?", task.FulfillmentID).Updates(updates).Error; err != nil {
			return err
		}
	}
	return nil
}

func validateLegacyShopRefundEvidence(tx *gorm.DB, order *models.Order) error {
	if order == nil || strings.TrimSpace(order.PaymentNo) == "" || strings.TrimSpace(order.PaymentMethod) == "" {
		return ErrShopRefundEvidence
	}
	currency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if currency == "" {
		currency = "CNY"
	}
	if currency != "CNY" {
		return ErrShopRefundEvidence
	}
	if _, err := canonicalShopOrderTotalMinor(order, currency); err != nil {
		return ErrShopRefundEvidence
	}
	provider, err := NewRefundRetryService(tx).getPaymentProviderForApp(order.AppID, order.PaymentMethod)
	if err != nil || provider == nil || !provider.Capabilities().SupportsRefund {
		return ErrShopRefundEvidence
	}
	var cardCount int64
	if err := tx.Model(&models.Card{}).Where("app_id = ? AND (batch_no = ? OR source_fulfillment_id IN (SELECT fulfillment_id FROM order_fulfillments WHERE order_id = ?))", order.AppID, order.OrderNo, order.OrderID).Count(&cardCount).Error; err != nil {
		return err
	}
	if cardCount != 0 {
		return ErrShopRefundEvidence
	}
	if err := tx.Model(&models.RedeemCode{}).Where("app_id = ? AND purchase_id = ?", order.AppID, order.OrderID).Count(&cardCount).Error; err != nil {
		return err
	}
	if cardCount != 0 {
		return ErrShopRefundEvidence
	}
	return nil
}

func (s *ShopCardRefundService) retry(refund *models.Refund) error {
	if refund == nil {
		return gorm.ErrRecordNotFound
	}
	if refund.ShopOrderKey == nil {
		return ErrShopOrderStateManaged
	}
	var order models.Order
	if err := s.db.Where(shopRefundOrderIDScope, refund.OrderID).First(&order).Error; err != nil {
		return s.failure(refund, err)
	}
	if err := validateShopRefundClaim(s.db, &order, refund); err != nil {
		return s.failure(refund, err)
	}
	if err := s.validateReady(s.db, &order, refund); err != nil {
		return s.failure(refund, err)
	}
	provider, err := s.provider(&order)
	if err != nil {
		return s.failure(refund, err)
	}
	totalMinor := order.TotalAmountMinor
	if totalMinor == 0 {
		_, totalMinor, _ = payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: order.TotalAmount, Currency: refund.Currency})
	}
	resp, err := provider.Refund(&payment.RefundRequest{OrderNo: order.OrderNo, TradeNo: order.PaymentNo, RefundNo: refund.RefundNo, RefundAmount: refund.RefundAmount, Currency: refund.Currency, AmountMinor: refund.RefundAmountMinor, TotalAmountMinor: totalMinor, Reason: refund.RefundReason})
	if err != nil {
		return s.failure(refund, err)
	}
	return s.success(refund, resp, "system", "cron", "")
}

func (s *ShopCardRefundService) provider(order *models.Order) (payment.Provider, error) {
	if order == nil {
		return nil, ErrShopRefundEvidence
	}
	if order.ShopContractVersion > 0 {
		if order.PaymentChannelID == nil || strings.TrimSpace(*order.PaymentChannelID) == "" {
			return nil, ErrShopRefundEvidence
		}
		code := normalizeShopPaymentProvider(order.PaymentProvider)
		channel, err := shopPaymentCallbackChannelFromSnapshot(order, code, strings.TrimSpace(*order.PaymentChannelID))
		if err != nil || channel == nil {
			return nil, ErrShopRefundEvidence
		}
		providerCode, config, err := paymentProviderConfigFromChannel(channel)
		if err != nil {
			return nil, err
		}
		return payment.Get(providerCode, config)
	}
	return NewRefundRetryService(s.db).getPaymentProviderForApp(order.AppID, order.PaymentMethod)
}

func (s *ShopCardRefundService) failure(refund *models.Refund, cause error) error {
	if refund == nil {
		return gorm.ErrRecordNotFound
	}
	if refund.ShopOrderKey == nil {
		return ErrShopOrderStateManaged
	}
	message := "shop refund failed"
	if cause != nil {
		message = cause.Error()
	}
	eventOrder, eventType, err := s.persistShopRefundFailure(refund.RefundID, message)
	if err != nil {
		return err
	}
	if eventOrder != nil {
		if err := PublishShopOrderEvent(s.db, eventType, eventOrder, models.OrderStatusRefundFailed); err != nil {
			return err
		}
		alert.SendEvent("refund.exhausted", alert.LevelCritical, "refund_exhausted:"+refund.RefundNo, "退款重试耗尽，用户资金未退回", message, alert.Field{Key: "refund_no", Value: refund.RefundNo}, alert.Field{Key: "order_no", Value: refund.OrderNo})
	}
	return nil
}

func (s *ShopCardRefundService) persistShopRefundFailure(refundID, message string) (*models.Order, string, error) {
	var eventOrder *models.Order
	eventType := ""
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		eventOrder, eventType, err = s.persistShopRefundFailureTx(tx, refundID, message)
		return err
	})
	return eventOrder, eventType, err
}

func (s *ShopCardRefundService) persistShopRefundFailureTx(tx *gorm.DB, refundID, message string) (*models.Order, string, error) {
	current, order, err := loadShopRefundSettlementContext(tx, refundID)
	if err != nil || current.Status == models.RefundStatusSuccess {
		return nil, "", err
	}
	now := time.Now().UTC()
	if err := verifyShopRefundAppClaim(tx, order, current, now); err != nil {
		return nil, "", err
	}
	updates, exhausted := shopRefundFailureUpdates(current, message, now)
	var eventOrder *models.Order
	if exhausted {
		eventOrder, err = markShopRefundRetryExhausted(tx, order, current, now)
		if err != nil {
			return nil, "", err
		}
	}
	if err := persistShopRefundFailureState(tx, current, updates); err != nil {
		return nil, "", err
	}
	if err := releaseShopAppLifecycle(tx, current.AppID, current.ClaimToken); err != nil {
		return nil, "", err
	}
	if eventOrder == nil {
		return nil, "", nil
	}
	return eventOrder, SystemWebhookEventShopRefundFailed, nil
}

func loadShopRefundSettlementContext(tx *gorm.DB, refundID string) (*models.Refund, *models.Order, error) {
	var current models.Refund
	if err := tx.Where("refund_id = ?", refundID).First(&current).Error; err != nil {
		return nil, nil, err
	}
	var order models.Order
	if err := tx.Where(shopRefundOrderIDScope, current.OrderID).First(&order).Error; err != nil {
		return nil, nil, err
	}
	return &current, &order, nil
}

func shopRefundFailureUpdates(refund *models.Refund, message string, now time.Time) (map[string]interface{}, bool) {
	updates := map[string]interface{}{"status": models.RefundStatusFailed, "last_error": message, "updated_at": now}
	if refund.RetryCount < refund.MaxRetry {
		updates["next_retry_at"] = now.Add(RefundRetryInterval * time.Duration(1<<refund.RetryCount))
		return updates, false
	}
	updates["next_retry_at"] = nil
	return updates, true
}

func markShopRefundRetryExhausted(tx *gorm.DB, order *models.Order, refund *models.Refund, now time.Time) (*models.Order, error) {
	if order.Status != models.OrderStatusRefunding {
		return nil, nil
	}
	if result := tx.Model(&models.Order{}).
		Where("order_id = ? AND status = ?", order.OrderID, models.OrderStatusRefunding).
		Updates(map[string]interface{}{"status": models.OrderStatusRefundFailed, "updated_at": now}); result.Error != nil {
		return nil, result.Error
	} else if result.RowsAffected != 1 {
		return nil, ErrOrderStatusChanged
	}
	if err := models.CreateOrderAuditLogWithStatusChange(models.OrderAuditLogInput{DB: tx, Order: order,
		Action: models.OrderAuditRefundCompleted, Detail: "商城退款重试耗尽，转入人工处理",
		BeforeStatus: models.OrderStatusRefunding, AfterStatus: models.OrderStatusRefundFailed,
		OperatorID: "system", OperatorName: "系统", OperatorType: "system", Source: "cron"}); err != nil {
		return nil, err
	}
	if err := ensureShopRefundNotificationTx(tx, order, refund, ShopRefundFailedNotificationEvent, ShopRefundFailedNotificationTemplate, now); err != nil {
		return nil, err
	}
	return order, nil
}

func persistShopRefundFailureState(tx *gorm.DB, refund *models.Refund, updates map[string]interface{}) error {
	query := tx.Model(&models.Refund{}).
		Where("refund_id = ? AND status IN ?", refund.RefundID, []string{models.RefundStatusPending, models.RefundStatusProcessing, models.RefundStatusFailed})
	if refund.ClaimToken != "" {
		query = query.Where("claim_token = ?", refund.ClaimToken)
		updates["claim_token"] = ""
		updates["claimed_at"] = nil
		updates["claim_expires_at"] = nil
	}
	result := query.Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrOrderStatusChanged
	}
	return nil
}

func (s *ShopCardRefundService) success(refund *models.Refund, response *payment.RefundResponse, operatorID, operatorType, source string) error {
	if refund == nil {
		return gorm.ErrRecordNotFound
	}
	tradeNo := ""
	if response != nil {
		tradeNo = strings.TrimSpace(response.RefundTradeNo)
	}
	if tradeNo == "" {
		tradeNo = "provider-confirmed"
	}
	published, err := s.persistShopRefundSuccess(refund.RefundID, tradeNo, operatorID, operatorType, source)
	if err != nil {
		return err
	}
	if published != nil {
		if err := PublishShopOrderEvent(s.db, SystemWebhookEventShopRefunded, published, models.OrderStatusRefunded); err != nil {
			return err
		}
	}
	return nil
}

func (s *ShopCardRefundService) persistShopRefundSuccess(refundID, tradeNo, operatorID, operatorType, source string) (*models.Order, error) {
	var published *models.Order
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		published, err = s.persistShopRefundSuccessTx(tx, refundID, tradeNo, operatorID, operatorType, source)
		return err
	})
	return published, err
}

func (s *ShopCardRefundService) persistShopRefundSuccessTx(tx *gorm.DB, refundID, tradeNo, operatorID, operatorType, source string) (*models.Order, error) {
	current, order, err := loadShopRefundSettlementContext(tx, refundID)
	if err != nil || current.Status == models.RefundStatusSuccess {
		return nil, err
	}
	now := time.Now().UTC()
	if err := verifyShopRefundAppClaim(tx, order, current, now); err != nil {
		return nil, err
	}
	if err := s.validateReady(tx, order, current); err != nil {
		return nil, err
	}
	before := order.Status
	if err := persistShopRefundSuccessState(tx, current, order, tradeNo, operatorID, now); err != nil {
		return nil, err
	}
	if err := markShopRefundedOrder(tx, order, now); err != nil {
		return nil, err
	}
	if err := revokeShopRefundFulfillment(tx, order, current.RefundID, now); err != nil {
		return nil, err
	}
	if err := models.CreateOrderAuditLogWithStatusChange(models.OrderAuditLogInput{DB: tx, Order: order,
		Action: models.OrderAuditRefundCompleted, Detail: "商城退款成功，卡密已撤销", BeforeStatus: before,
		AfterStatus: models.OrderStatusRefunded, OperatorID: operatorID, OperatorName: operatorID,
		OperatorType: operatorType, Source: source}); err != nil {
		return nil, err
	}
	if err := ensureShopRefundNotificationTx(tx, order, current, ShopRefundedNotificationEvent, ShopRefundedNotificationTemplate, now); err != nil {
		return nil, err
	}
	if err := releaseShopAppLifecycle(tx, current.AppID, current.ClaimToken); err != nil {
		return nil, err
	}
	return order, nil
}

func persistShopRefundSuccessState(tx *gorm.DB, refund *models.Refund, order *models.Order, tradeNo, operatorID string, now time.Time) error {
	updates := map[string]interface{}{
		"status": models.RefundStatusSuccess, "third_party_no": tradeNo, "third_party_status": "success",
		"completed_at": now, "last_error": "", "next_retry_at": nil, "refund_order_key": order.OrderID,
		"shop_order_key": order.OrderID, "approver_id": operatorID, "approved_at": now, "approval_remark": "",
	}
	query := tx.Model(&models.Refund{}).
		Where("refund_id = ? AND status IN ?", refund.RefundID, []string{models.RefundStatusPending, models.RefundStatusProcessing, models.RefundStatusFailed})
	if refund.ClaimToken != "" {
		query = query.Where("claim_token = ?", refund.ClaimToken)
		updates["claim_token"] = ""
		updates["claimed_at"] = nil
		updates["claim_expires_at"] = nil
	}
	if result := query.Updates(updates); result.Error != nil {
		return result.Error
	} else if result.RowsAffected != 1 {
		return ErrRefundAlreadySettled
	}
	return nil
}

func markShopRefundedOrder(tx *gorm.DB, order *models.Order, now time.Time) error {
	if result := tx.Model(&models.Order{}).
		Where(shopRefundOrderStatusScope, order.OrderID, []string{models.OrderStatusRefunding, models.OrderStatusRefundFailed}).
		Updates(map[string]interface{}{"status": models.OrderStatusRefunded, "refunded_at": now, "updated_at": now}); result.Error != nil {
		return result.Error
	} else if result.RowsAffected != 1 {
		return ErrOrderStatusChanged
	}
	return nil
}

func revokeShopRefundFulfillment(tx *gorm.DB, order *models.Order, refundID string, now time.Time) error {
	var task models.OrderFulfillment
	if err := tx.Where(shopRefundOrderIDScope, order.OrderID).First(&task).Error; err == nil {
		return revokeShopFulfillment(tx, &task, refundID, now)
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return nil
}

func validateShopRefundClaim(db *gorm.DB, order *models.Order, refund *models.Refund) error {
	if db == nil || order == nil || refund == nil || refund.ClaimToken == "" {
		return nil
	}
	var app models.App
	if err := db.Select("app_id", "lifecycle_state", "lifecycle_fence", "lifecycle_claim_token", "lifecycle_claim_expires_at").Where("app_id = ?", order.AppID).First(&app).Error; err != nil {
		return err
	}
	now := time.Now().UTC()
	if app.LifecycleState != "active" || app.LifecycleFence != order.LifecycleFence || app.LifecycleClaimToken != refund.ClaimToken || app.LifecycleClaimExpiresAt == nil || !app.LifecycleClaimExpiresAt.After(now) {
		return ErrShopRefundBusy
	}
	return nil
}

func verifyShopRefundAppClaim(tx *gorm.DB, order *models.Order, refund *models.Refund, now time.Time) error {
	if tx == nil || order == nil || refund == nil || refund.ClaimToken == "" {
		return ErrShopRefundBusy
	}
	var app models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("app_id = ?", order.AppID).First(&app).Error; err != nil {
		return err
	}
	if app.LifecycleState != "active" || app.LifecycleFence != order.LifecycleFence || app.LifecycleClaimToken != refund.ClaimToken || app.LifecycleClaimExpiresAt == nil || !app.LifecycleClaimExpiresAt.After(now) {
		return ErrShopRefundBusy
	}
	return nil
}

// reconcile settles a shop refund from an administrator-provided external
// reference. The caller owns the surrounding transaction.
func (s *ShopCardRefundService) reconcile(refund *models.Refund, order *models.Order, externalReference, reason, operatorID string) (*models.Refund, error) {
	if refund == nil || order == nil {
		return nil, ErrRefundRecordRequired
	}
	now := time.Now().UTC()
	settled, err := resolveManualShopRefund(refund, externalReference, now)
	if err != nil || settled != nil {
		return settled, err
	}
	claimToken, err := s.claimManualShopRefundReconciliation(order, now)
	if err != nil {
		return nil, err
	}
	if err := s.validateManualShopRefundReconciliation(order, refund); err != nil {
		return nil, err
	}
	return s.persistManualShopRefundReconciliation(refund, order, externalReference, reason, operatorID, claimToken, now)
}

func resolveManualShopRefund(refund *models.Refund, externalReference string, now time.Time) (*models.Refund, error) {
	if refund.Status == models.RefundStatusSuccess {
		if refund.ThirdPartyNo == externalReference {
			copy := *refund
			return &copy, nil
		}
		return nil, ErrRefundAlreadySettled
	}
	if refund.Status == models.RefundStatusCancelled {
		return nil, ErrRefundNotEligible
	}
	if refund.ClaimToken != "" && (refund.ClaimExpiresAt == nil || refund.ClaimExpiresAt.After(now)) {
		return nil, ErrShopRefundBusy
	}
	return nil, nil
}

func (s *ShopCardRefundService) claimManualShopRefundReconciliation(order *models.Order, now time.Time) (string, error) {
	claimToken, err := newShopClaimToken()
	if err != nil {
		return "", err
	}
	if err := claimShopAppLifecycle(s.db, order.AppID, order.LifecycleFence, claimToken, now, now.Add(RefundRetryLeaseDuration)); err != nil {
		if errors.Is(err, ErrShopAppClaimBusy) || errors.Is(err, ErrShopFulfillmentClaimLost) {
			return "", ErrShopRefundBusy
		}
		return "", err
	}
	return claimToken, nil
}

func (s *ShopCardRefundService) validateManualShopRefundReconciliation(order *models.Order, refund *models.Refund) error {
	if err := s.validateReady(s.db, order, refund); err != nil {
		return err
	}
	if order.Status != models.OrderStatusRefunding && order.Status != models.OrderStatusRefundFailed {
		return ErrRefundNotEligible
	}
	return nil
}

func (s *ShopCardRefundService) persistManualShopRefundReconciliation(refund *models.Refund, order *models.Order, externalReference, reason, operatorID, claimToken string, now time.Time) (*models.Refund, error) {
	updates := map[string]interface{}{
		"status": models.RefundStatusSuccess, "third_party_no": externalReference, "third_party_status": "manual_reconciled", "completed_at": now,
		"last_error": "", "next_retry_at": nil, "refund_order_key": order.OrderID, "shop_order_key": order.OrderID,
		"approver_id": operatorID, "approved_at": now, "approval_remark": reason,
	}
	if refund.ClaimToken != "" {
		updates["claim_token"] = ""
		updates["claimed_at"] = nil
		updates["claim_expires_at"] = nil
	}
	if result := s.db.Model(&models.Refund{}).Where("refund_id = ? AND status <> ?", refund.RefundID, models.RefundStatusSuccess).Updates(updates); result.Error != nil {
		return nil, result.Error
	} else if result.RowsAffected != 1 {
		return nil, ErrRefundAlreadySettled
	}
	before := order.Status
	if result := s.db.Model(&models.Order{}).Where(shopRefundOrderStatusScope, order.OrderID, []string{models.OrderStatusRefunding, models.OrderStatusRefundFailed}).Updates(map[string]interface{}{"status": models.OrderStatusRefunded, "refunded_at": now, "updated_at": now}); result.Error != nil {
		return nil, result.Error
	} else if result.RowsAffected != 1 {
		return nil, ErrOrderStatusChanged
	}
	var task models.OrderFulfillment
	if err := s.db.Where(shopRefundOrderIDScope, order.OrderID).First(&task).Error; err == nil {
		if err := revokeShopFulfillment(s.db, &task, refund.RefundID, now); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if err := models.CreateOrderAuditLogWithStatusChange(models.OrderAuditLogInput{DB: s.db, Order: order,
		Action: models.OrderAuditRefundCompleted, Detail: "人工商城退款对账完成，卡密已撤销", BeforeStatus: before,
		AfterStatus: models.OrderStatusRefunded, OperatorID: operatorID, OperatorName: operatorID,
		OperatorType: "admin", Source: "manual_reconciliation"}); err != nil {
		return nil, err
	}
	if err := resolveManualRefundCase(s.db, order.OrderID, refund.RefundID, externalReference, reason, operatorID, now); err != nil {
		return nil, err
	}
	if err := ensureShopRefundNotificationTx(s.db, order, refund, ShopRefundedNotificationEvent, ShopRefundedNotificationTemplate, now); err != nil {
		return nil, err
	}
	if err := releaseShopAppLifecycle(s.db, order.AppID, claimToken); err != nil {
		return nil, err
	}
	return reconciledManualShopRefund(refund, order.OrderID, externalReference, reason, operatorID, now), nil
}

func reconciledManualShopRefund(refund *models.Refund, orderID, externalReference, reason, operatorID string, now time.Time) *models.Refund {
	completed := *refund
	completed.Status = models.RefundStatusSuccess
	completed.ThirdPartyNo = externalReference
	completed.ThirdPartyStatus = "manual_reconciled"
	completed.CompletedAt = &now
	completed.ApproverID = operatorID
	completed.ApprovedAt = &now
	completed.ApprovalRemark = reason
	completed.RefundOrderKey = &orderID
	completed.ShopOrderKey = &orderID
	return &completed
}

// validateReady accepts either a transaction or the service DB. Keeping this
// helper transaction-aware lets the CAS freeze and final settlement share one
// database boundary.
func (s *ShopCardRefundService) validateReady(db *gorm.DB, order *models.Order, refund *models.Refund) error {
	if db == nil || order == nil || refund == nil || refund.ShopOrderKey == nil || *refund.ShopOrderKey != order.OrderID || (order.Status != models.OrderStatusRefunding && order.Status != models.OrderStatusRefundFailed) {
		return ErrShopRefundEvidence
	}
	if err := validateShopRefundReadyAmount(order, refund); err != nil {
		return err
	}
	var task models.OrderFulfillment
	if err := db.Where(shopRefundOrderIDScope, order.OrderID).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return validateLegacyShopRefundEvidence(db, order)
		}
		return err
	}
	return validateShopRefundFulfillmentReady(db, refund, &task)
}

func validateShopRefundReadyAmount(order *models.Order, refund *models.Refund) error {
	currency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if currency == "" {
		currency = "CNY"
	}
	totalMinor, err := canonicalShopOrderTotalMinor(order, currency)
	if err != nil || strings.ToUpper(strings.TrimSpace(refund.Currency)) != currency || refund.RefundAmountMinor != totalMinor {
		return ErrRefundAmountInvalid
	}
	return nil
}

func validateShopRefundFulfillmentReady(db *gorm.DB, refund *models.Refund, task *models.OrderFulfillment) error {
	if task.RefundFreezeID == nil || *task.RefundFreezeID != refund.RefundID {
		return ErrShopRefundEvidence
	}
	if task.Status == models.OrderFulfillmentStatusCancelled {
		if task.CardID != nil {
			return ErrShopRefundEvidence
		}
		return nil
	}
	if task.Status != models.OrderFulfillmentStatusRevoking || task.CardID == nil {
		return ErrShopRefundEvidence
	}
	return revokeAndValidateShopRefundCard(db, *task.CardID)
}

// revokeAndValidateShopRefundCard makes sure the order's card is revoked and unredeemed before the
// refund goes to the payment platform.
func revokeAndValidateShopRefundCard(db *gorm.DB, redeemCodeID string) error {
	var card models.RedeemCode
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("redeem_code_id = ?", redeemCodeID).First(&card).Error; err != nil {
		return err
	}
	if card.RedeemedAt != nil {
		return ErrShopRefundCardConsumed
	}
	if card.RevokedAt == nil {
		return revokeRefundFulfillmentCard(db, &card)
	}
	return nil
}

func revokeShopFulfillment(tx *gorm.DB, task *models.OrderFulfillment, refundID string, now time.Time) error {
	if task == nil {
		return nil
	}
	if task.Status == models.OrderFulfillmentStatusCancelled {
		if task.CardID != nil {
			return ErrShopRefundEvidence
		}
		return nil
	}
	if task.Status == models.OrderFulfillmentStatusRevoked {
		if task.RefundFreezeID == nil || *task.RefundFreezeID != refundID {
			return ErrShopRefundEvidence
		}
		return nil
	}
	result := tx.Model(&models.OrderFulfillment{}).
		Where("fulfillment_id = ? AND status = ? AND refund_freeze_id = ? AND card_id IS NOT NULL", task.FulfillmentID, models.OrderFulfillmentStatusRevoking, refundID).
		Updates(map[string]interface{}{"status": models.OrderFulfillmentStatusRevoked, "revoked_at": now, "updated_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrShopRefundEvidence
	}
	return nil
}

func ensureShopRefundNotificationTx(tx *gorm.DB, order *models.Order, refund *models.Refund, eventType, templateID string, now time.Time) error {
	if order == nil || refund == nil {
		return ErrShopRefundEvidence
	}
	generation := "refund:" + refund.RefundID + ":" + strings.TrimPrefix(eventType, "order.")
	var existing models.ShopNotificationDelivery
	result := tx.Where("order_id = ? AND event_type = ? AND generation_id = ?", order.OrderID, eventType, generation).First(&existing)
	if result.Error == nil {
		return nil
	}
	if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return result.Error
	}
	return tx.Create(&models.ShopNotificationDelivery{AppID: order.AppID, OrderID: order.OrderID, EventType: eventType, GenerationID: generation, MessageID: shopNotificationMessageID(order.OrderID, eventType, generation), TemplateID: templateID, Status: models.ShopNotificationDeliveryStatusPending, LifecycleFence: order.LifecycleFence, CreatedAt: now, UpdatedAt: now}).Error
}
