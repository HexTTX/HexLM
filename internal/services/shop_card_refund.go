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

func NewShopCardRefundService(db ...*gorm.DB) *ShopCardRefundService {
	return &ShopCardRefundService{db: selectServiceDB(db...)}
}

func (s *ShopCardRefundService) request(orderID, currency string, amountMinor int64, amount float64, reason, applicantID string) (*models.Refund, error) {
	if s == nil || s.db == nil {
		return nil, ErrShopRefundEvidence
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errors.New("refund reason is required")
	}
	var created *models.Refund
	err := s.db.Transaction(func(tx *gorm.DB) error {
		order, err := loadRefundRequestOrder(tx, orderID)
		if err != nil {
			return err
		}
		if !isManagedShopOrder(order) {
			return ErrShopOrderStateManaged
		}
		var existing models.Refund
		if result := tx.Where("order_id = ? AND status <> ?", order.OrderID, models.RefundStatusCancelled).Order("created_at DESC").First(&existing); result.Error == nil {
			created = &existing
			return nil
		} else if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return result.Error
		}
		claimToken, err := newShopClaimToken()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := claimShopAppLifecycle(tx, order.AppID, order.LifecycleFence, claimToken, now, now.Add(RefundRetryLeaseDuration)); err != nil {
			return err
		}
		currency, amountMinor, amount, err = canonicalShopRefundAmount(order, currency, amountMinor, amount)
		if err != nil {
			return err
		}
		key := order.OrderID
		created = &models.Refund{
			OrderID: order.OrderID, OrderNo: order.OrderNo, AppID: order.AppID,
			RefundNo: generateRefundNo(), RefundAmount: amount, RefundReason: reason,
			Currency: currency, RefundAmountMinor: amountMinor, RefundMethod: order.PaymentMethod,
			Status: models.RefundStatusPending, MaxRetry: 3, ApplicantID: applicantID, LifecycleFence: order.LifecycleFence,
			RefundOrderKey: &key, ShopOrderKey: &key,
		}
		if err := tx.Create(created).Error; err != nil {
			return err
		}
		if err := s.prepareFreeze(tx, order, created); err != nil {
			return err
		}
		if err := models.CreateOrderAuditLogWithStatusChange(tx, order, models.OrderAuditRefundRequested,
			fmt.Sprintf("申请商城全额退款，金额: %.2f，原因: %s", amount, reason), order.Status,
			models.OrderStatusRefunding, applicantID, "", "admin", "api", ""); err != nil {
			return err
		}
		return releaseShopAppLifecycle(tx, order.AppID, claimToken)
	})
	if err != nil {
		return nil, err
	}
	if created != nil {
		NewOrderService(s.db).ClearOrderStatsCache(created.AppID)
	}
	return created, nil
}

func canonicalShopRefundAmount(order *models.Order, currency string, amountMinor int64, amount float64) (string, int64, float64, error) {
	if order == nil {
		return "", 0, 0, ErrShopRefundEvidence
	}
	orderCurrency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if orderCurrency == "" {
		orderCurrency = "CNY"
	}
	requestedCurrency := strings.ToUpper(strings.TrimSpace(currency))
	if requestedCurrency == "" {
		requestedCurrency = orderCurrency
	}
	if requestedCurrency != orderCurrency {
		return "", 0, 0, ErrRefundAmountInvalid
	}
	totalMinor, err := canonicalShopOrderTotalMinor(order, orderCurrency)
	if err != nil {
		return "", 0, 0, err
	}
	if amountMinor == 0 {
		if amount <= 0 {
			amountMinor = totalMinor
		} else {
			_, amountMinor, _ = payment.CanonicalRefundAmount(&payment.RefundRequest{RefundAmount: amount, Currency: requestedCurrency})
		}
	}
	if amountMinor != totalMinor {
		return "", 0, 0, ErrRefundAmountInvalid
	}
	return requestedCurrency, amountMinor, float64(amountMinor) / 100, nil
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
	taskErr := tx.Where(shopRefundOrderIDScope, order.OrderID).First(&task).Error
	if errors.Is(taskErr, gorm.ErrRecordNotFound) {
		if order.ShopContractVersion > 0 {
			return ErrShopRefundEvidence
		}
		if err := validateLegacyShopRefundEvidence(tx, order); err != nil {
			return err
		}
		return transitionShopOrderRefunding(tx, order, refund, nil)
	}
	if taskErr != nil {
		return taskErr
	}
	if task.CardID != nil && strings.TrimSpace(*task.CardID) != "" {
		var card models.Card
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("card_id = ?", *task.CardID).First(&card).Error; err != nil {
			return ErrShopRefundEvidence
		}
		var lockedTask models.OrderFulfillment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("fulfillment_id = ?", task.FulfillmentID).First(&lockedTask).Error; err != nil {
			return err
		}
		if lockedTask.CardID == nil || strings.TrimSpace(*lockedTask.CardID) != card.CardID {
			return ErrShopRefundEvidence
		}
		task = lockedTask
		if card.AppID != order.AppID || card.SourceFulfillmentID == nil || *card.SourceFulfillmentID != task.FulfillmentID {
			return ErrShopRefundEvidence
		}
		if order.Status == models.OrderStatusCompleted || card.Status == models.CardStatusBound || card.Status == models.CardStatusRecharged {
			return ErrShopRefundCardConsumed
		}
		if card.Status == models.CardStatusExpired {
			return ErrRefundNotEligible
		}
		if card.Status != models.CardStatusUnused {
			return ErrShopRefundEvidence
		}
		result := tx.Model(&models.Card{}).Where("card_id = ? AND status = ?", card.CardID, models.CardStatusUnused).Update("status", models.CardStatusDisabled)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrShopRefundCardConsumed
		}
		if task.Status != models.OrderFulfillmentStatusDelivered && task.Status != models.OrderFulfillmentStatusRevoking {
			return ErrShopRefundEvidence
		}
		return transitionShopOrderRefunding(tx, order, refund, &task, models.OrderFulfillmentStatusRevoking)
	}
	if task.Status == models.OrderFulfillmentStatusProcessing && task.ClaimExpiresAt != nil && task.ClaimExpiresAt.After(time.Now()) {
		return ErrShopRefundBusy
	}
	if task.Status == models.OrderFulfillmentStatusProcessing && task.ClaimToken != "" {
		if err := releaseShopAppLifecycle(tx, task.AppID, task.ClaimToken); err != nil {
			return err
		}
	}
	if task.Status != models.OrderFulfillmentStatusPending && task.Status != models.OrderFulfillmentStatusFailed && task.Status != models.OrderFulfillmentStatusManualReview && task.Status != models.OrderFulfillmentStatusCancelling && task.Status != models.OrderFulfillmentStatusCancelled && task.Status != models.OrderFulfillmentStatusProcessing {
		return ErrShopRefundEvidence
	}
	if task.Status != models.OrderFulfillmentStatusCancelled {
		result := tx.Model(&models.OrderFulfillment{}).Where("fulfillment_id = ? AND card_id IS NULL AND status IN ?", task.FulfillmentID, []string{models.OrderFulfillmentStatusPending, models.OrderFulfillmentStatusFailed, models.OrderFulfillmentStatusManualReview, models.OrderFulfillmentStatusCancelling, models.OrderFulfillmentStatusProcessing}).Updates(map[string]interface{}{
			"status": models.OrderFulfillmentStatusCancelled, "refund_freeze_id": refund.RefundID, "claim_token": "", "claim_expires_at": nil, "updated_at": time.Now(),
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrShopRefundBusy
		}
	}
	return transitionShopOrderRefunding(tx, order, refund, &task, models.OrderFulfillmentStatusCancelled)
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
	var eventOrder *models.Order
	eventType := ""
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var current models.Refund
		if err := tx.Where("refund_id = ?", refund.RefundID).First(&current).Error; err != nil {
			return err
		}
		if current.Status == models.RefundStatusSuccess {
			return nil
		}
		var order models.Order
		if err := tx.Where(shopRefundOrderIDScope, current.OrderID).First(&order).Error; err != nil {
			return err
		}
		if err := verifyShopRefundAppClaim(tx, &order, &current, time.Now().UTC()); err != nil {
			return err
		}
		now := time.Now().UTC()
		updates := map[string]interface{}{"status": models.RefundStatusFailed, "last_error": message, "updated_at": now}
		if current.RetryCount < current.MaxRetry {
			due := now.Add(RefundRetryInterval * time.Duration(1<<current.RetryCount))
			updates["next_retry_at"] = due
		} else {
			updates["next_retry_at"] = nil
			if order.Status == models.OrderStatusRefunding {
				updatesOrder := map[string]interface{}{"status": models.OrderStatusRefundFailed, "updated_at": now}
				if result := tx.Model(&models.Order{}).Where("order_id = ? AND status = ?", order.OrderID, models.OrderStatusRefunding).Updates(updatesOrder); result.Error != nil {
					return result.Error
				} else if result.RowsAffected != 1 {
					return ErrOrderStatusChanged
				}
				if err := models.CreateOrderAuditLogWithStatusChange(tx, &order, models.OrderAuditRefundCompleted, "商城退款重试耗尽，转入人工处理", models.OrderStatusRefunding, models.OrderStatusRefundFailed, "system", "系统", "system", "cron", ""); err != nil {
					return err
				}
				eventOrder = &order
				eventType = SystemWebhookEventShopRefundFailed
				if err := ensureShopRefundNotificationTx(tx, &order, &current, ShopRefundFailedNotificationEvent, ShopRefundFailedNotificationTemplate, now); err != nil {
					return err
				}
			}
		}
		query := tx.Model(&models.Refund{}).Where("refund_id = ? AND status IN ?", current.RefundID, []string{models.RefundStatusPending, models.RefundStatusProcessing, models.RefundStatusFailed})
		if current.ClaimToken != "" {
			query = query.Where("claim_token = ?", current.ClaimToken)
			updates["claim_token"] = ""
			updates["claimed_at"] = nil
			updates["claim_expires_at"] = nil
		}
		if err := query.Updates(updates).Error; err != nil {
			return err
		}
		return releaseShopAppLifecycle(tx, current.AppID, current.ClaimToken)
	})
	if err != nil {
		return err
	}
	if eventOrder != nil {
		_ = PublishShopOrderEvent(s.db, eventType, eventOrder, models.OrderStatusRefundFailed)
		alert.SendEvent("refund.exhausted", alert.LevelCritical, "refund_exhausted:"+refund.RefundNo, "退款重试耗尽，用户资金未退回", message, alert.Field{Key: "refund_no", Value: refund.RefundNo}, alert.Field{Key: "order_no", Value: refund.OrderNo})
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
	var published *models.Order
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var current models.Refund
		if err := tx.Where("refund_id = ?", refund.RefundID).First(&current).Error; err != nil {
			return err
		}
		if current.Status == models.RefundStatusSuccess {
			return nil
		}
		var order models.Order
		if err := tx.Where(shopRefundOrderIDScope, current.OrderID).First(&order).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := verifyShopRefundAppClaim(tx, &order, &current, now); err != nil {
			return err
		}
		if err := s.validateReady(tx, &order, &current); err != nil {
			return err
		}
		before := order.Status
		updates := map[string]interface{}{"status": models.RefundStatusSuccess, "third_party_no": tradeNo, "third_party_status": "success", "completed_at": now, "last_error": "", "next_retry_at": nil, "refund_order_key": order.OrderID, "shop_order_key": order.OrderID, "approver_id": operatorID, "approved_at": now, "approval_remark": ""}
		query := tx.Model(&models.Refund{}).Where("refund_id = ? AND status IN ?", current.RefundID, []string{models.RefundStatusPending, models.RefundStatusProcessing, models.RefundStatusFailed})
		if current.ClaimToken != "" {
			query = query.Where("claim_token = ?", current.ClaimToken)
			updates["claim_token"] = ""
			updates["claimed_at"] = nil
			updates["claim_expires_at"] = nil
		}
		if result := query.Updates(updates); result.Error != nil {
			return result.Error
		} else if result.RowsAffected != 1 {
			return ErrRefundAlreadySettled
		}
		if result := tx.Model(&models.Order{}).Where(shopRefundOrderStatusScope, order.OrderID, []string{models.OrderStatusRefunding, models.OrderStatusRefundFailed}).Updates(map[string]interface{}{"status": models.OrderStatusRefunded, "refunded_at": now, "updated_at": now}); result.Error != nil {
			return result.Error
		} else if result.RowsAffected != 1 {
			return ErrOrderStatusChanged
		}
		var task models.OrderFulfillment
		if err := tx.Where(shopRefundOrderIDScope, order.OrderID).First(&task).Error; err == nil {
			if err := revokeShopFulfillment(tx, &task, current.RefundID, now); err != nil {
				return err
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := models.CreateOrderAuditLogWithStatusChange(tx, &order, models.OrderAuditRefundCompleted, "商城退款成功，卡密已撤销", before, models.OrderStatusRefunded, operatorID, operatorID, operatorType, source, ""); err != nil {
			return err
		}
		if err := ensureShopRefundNotificationTx(tx, &order, &current, ShopRefundedNotificationEvent, ShopRefundedNotificationTemplate, now); err != nil {
			return err
		}
		if err := releaseShopAppLifecycle(tx, current.AppID, current.ClaimToken); err != nil {
			return err
		}
		published = &order
		return nil
	})
	if err != nil {
		return err
	}
	if published != nil {
		_ = PublishShopOrderEvent(s.db, SystemWebhookEventShopRefunded, published, models.OrderStatusRefunded)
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
	now := time.Now().UTC()
	if refund.ClaimToken != "" && (refund.ClaimExpiresAt == nil || refund.ClaimExpiresAt.After(now)) {
		return nil, ErrShopRefundBusy
	}
	claimToken, err := newShopClaimToken()
	if err != nil {
		return nil, err
	}
	if err := claimShopAppLifecycle(s.db, order.AppID, order.LifecycleFence, claimToken, now, now.Add(RefundRetryLeaseDuration)); err != nil {
		if errors.Is(err, ErrShopAppClaimBusy) || errors.Is(err, ErrShopFulfillmentClaimLost) {
			return nil, ErrShopRefundBusy
		}
		return nil, err
	}
	if err := s.validateReady(s.db, order, refund); err != nil {
		return nil, err
	}
	if order.Status != models.OrderStatusRefunding && order.Status != models.OrderStatusRefundFailed {
		return nil, ErrRefundNotEligible
	}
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
	if err := models.CreateOrderAuditLogWithStatusChange(s.db, order, models.OrderAuditRefundCompleted, "人工商城退款对账完成，卡密已撤销", before, models.OrderStatusRefunded, operatorID, operatorID, "admin", "manual_reconciliation", ""); err != nil {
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
	completed := *refund
	completed.Status = models.RefundStatusSuccess
	completed.ThirdPartyNo = externalReference
	completed.ThirdPartyStatus = "manual_reconciled"
	completed.CompletedAt = &now
	completed.ApproverID = operatorID
	completed.ApprovedAt = &now
	completed.ApprovalRemark = reason
	completed.RefundOrderKey = &order.OrderID
	completed.ShopOrderKey = &order.OrderID
	return &completed, nil
}

// validateReady accepts either a transaction or the service DB. Keeping this
// helper transaction-aware lets the CAS freeze and final settlement share one
// database boundary.
func (s *ShopCardRefundService) validateReady(db *gorm.DB, order *models.Order, refund *models.Refund) error {
	if db == nil || order == nil || refund == nil || refund.ShopOrderKey == nil || *refund.ShopOrderKey != order.OrderID || (order.Status != models.OrderStatusRefunding && order.Status != models.OrderStatusRefundFailed) {
		return ErrShopRefundEvidence
	}
	currency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if currency == "" {
		currency = "CNY"
	}
	totalMinor, err := canonicalShopOrderTotalMinor(order, currency)
	if err != nil || strings.ToUpper(strings.TrimSpace(refund.Currency)) != currency || refund.RefundAmountMinor != totalMinor {
		return ErrRefundAmountInvalid
	}
	var task models.OrderFulfillment
	err = db.Where(shopRefundOrderIDScope, order.OrderID).First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return validateLegacyShopRefundEvidence(db, order)
	}
	if err != nil {
		return err
	}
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
	var card models.Card
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("card_id = ?", *task.CardID).First(&card).Error; err != nil {
		return err
	}
	if card.Status == models.CardStatusUnused {
		result := db.Model(&models.Card{}).Where("card_id = ? AND status = ?", card.CardID, models.CardStatusUnused).Update("status", models.CardStatusDisabled)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrShopRefundCardConsumed
		}
		card.Status = models.CardStatusDisabled
	}
	if card.Status != models.CardStatusDisabled {
		return ErrShopRefundCardConsumed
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
