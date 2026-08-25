/******************************************************************************
 *  File: internal/services/shop_notification_delivery.go
 *  Description: Business service for shop / notification / delivery, providing ShopNotificationDeliveryInput and related types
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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ShopNotificationClaimTTL      = 2 * time.Minute
	ShopNotificationMaxAttempts   = 5
	ShopNotificationCheckInterval = 30 * time.Second
	ShopNotificationBatchSize     = 50

	ShopRecoveryNotificationEvent        = "order.recovery"
	ShopRecoveryNotificationTemplate     = "shop-order-recovery"
	ShopDeliveryNotificationEvent        = "order.delivered"
	ShopDeliveryNotificationTemplate     = "shop.order.delivered"
	ShopRefundedNotificationEvent        = "order.refunded"
	ShopRefundedNotificationTemplate     = "shop.order.refunded"
	ShopRefundFailedNotificationEvent    = "order.refund_failed"
	ShopRefundFailedNotificationTemplate = "shop.order.refund_failed"
)

var (
	ErrShopNotificationClaimLost       = errors.New("shop notification claim is no longer valid")
	ErrShopNotificationResendForbidden = errors.New("shop notification event cannot be resent")
	ErrShopNotificationStateInvalid    = errors.New("shop notification event is not valid for the order state")
)

type ShopNotificationDeliveryInput struct {
	AppID            string
	OrderID          string
	EventType        string
	GenerationID     string
	TemplateID       string
	RecipientPreview string
	LifecycleFence   int64
}

type shopNotificationClaimInput struct {
	EventType string
	Token     string
	Now       time.Time
	ExpiresAt time.Time
}

type ShopNotificationDeliveryService struct {
	db *gorm.DB
}

func IsShopOrderMailNotificationEvent(eventType string) bool {
	switch eventType {
	case ShopRecoveryNotificationEvent, ShopDeliveryNotificationEvent, ShopRefundedNotificationEvent, ShopRefundFailedNotificationEvent:
		return true
	default:
		return false
	}
}

func shopNotificationTemplate(eventType string) (string, bool) {
	switch eventType {
	case ShopRecoveryNotificationEvent:
		return ShopRecoveryNotificationTemplate, true
	case ShopDeliveryNotificationEvent:
		return ShopDeliveryNotificationTemplate, true
	case ShopRefundedNotificationEvent:
		return ShopRefundedNotificationTemplate, true
	case ShopRefundFailedNotificationEvent:
		return ShopRefundFailedNotificationTemplate, true
	default:
		return "", false
	}
}

func isShopNotificationResendable(eventType string) bool {
	return eventType == ShopDeliveryNotificationEvent || eventType == ShopRefundedNotificationEvent || eventType == ShopRefundFailedNotificationEvent
}

// ShopNotificationSender delivers one claimed notification. Callers must not
// retain plaintext recipient data after this function returns.
type ShopNotificationSender func(context.Context, *models.ShopNotificationDelivery) error

func NewShopNotificationDeliveryService(db ...*gorm.DB) *ShopNotificationDeliveryService {
	return &ShopNotificationDeliveryService{db: selectServiceDB(db...)}
}

// Resend starts a distinct, auditable delivery generation for a terminal
// customer event. Recovery messages are intentionally excluded because their
// current generation carries a security code.
func (s *ShopNotificationDeliveryService) Resend(ctx context.Context, appID, orderID, eventType string, now time.Time) (*models.ShopNotificationDelivery, error) {
	if s == nil || s.db == nil || !isShopNotificationResendable(eventType) {
		return nil, ErrShopNotificationResendForbidden
	}
	var order models.Order
	if err := s.db.WithContext(ctx).Where("order_id = ? AND app_id = ?", orderID, appID).First(&order).Error; err != nil {
		return nil, err
	}
	switch eventType {
	case ShopDeliveryNotificationEvent:
		if order.Status != models.OrderStatusDelivered && order.Status != models.OrderStatusCompleted {
			return nil, ErrShopNotificationStateInvalid
		}
	case ShopRefundedNotificationEvent:
		if order.Status != models.OrderStatusRefunded {
			return nil, ErrShopNotificationStateInvalid
		}
	case ShopRefundFailedNotificationEvent:
		if order.Status != models.OrderStatusRefundFailed {
			return nil, ErrShopNotificationStateInvalid
		}
	}
	generation, err := newShopClaimToken()
	if err != nil {
		return nil, err
	}
	templateID, ok := shopNotificationTemplate(eventType)
	if !ok {
		return nil, ErrShopNotificationResendForbidden
	}
	return s.Ensure(ctx, ShopNotificationDeliveryInput{
		AppID: order.AppID, OrderID: order.OrderID, EventType: eventType,
		GenerationID: "admin-resend:" + generation, TemplateID: templateID,
		LifecycleFence: order.LifecycleFence,
	})
}

// Ensure creates one event generation. Repeated calls return the existing
// task, preserving Message-ID for at-least-once delivery after a crash.
func (s *ShopNotificationDeliveryService) Ensure(ctx context.Context, input ShopNotificationDeliveryInput) (*models.ShopNotificationDelivery, error) {
	if s == nil || s.db == nil || strings.TrimSpace(input.AppID) == "" || strings.TrimSpace(input.OrderID) == "" || strings.TrimSpace(input.EventType) == "" || strings.TrimSpace(input.GenerationID) == "" {
		return nil, ErrShopNotificationClaimLost
	}
	if !IsShopOrderMailNotificationEvent(input.EventType) {
		return nil, ErrShopNotificationStateInvalid
	}
	var delivery models.ShopNotificationDelivery
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		delivery, err = ensureShopNotificationDelivery(tx, input)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &delivery, nil
}

// ensureShopNotificationDelivery 在事务内确保投递记录存在：先按业务键查找，
// 不存在则创建，冲突时重新读取并校验归属。
func ensureShopNotificationDelivery(tx *gorm.DB, input ShopNotificationDeliveryInput) (models.ShopNotificationDelivery, error) {
	var delivery models.ShopNotificationDelivery
	result := tx.Where("order_id = ? AND event_type = ? AND generation_id = ?", input.OrderID, input.EventType, input.GenerationID).First(&delivery)
	if result.Error == nil {
		if delivery.AppID != input.AppID {
			return delivery, ErrShopNotificationClaimLost
		}
		return delivery, nil
	}
	if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return delivery, result.Error
	}
	sequence, err := allocateShopNotificationGenerationSequence(tx, input.OrderID, input.EventType)
	if err != nil {
		return delivery, err
	}
	delivery = models.ShopNotificationDelivery{
		AppID: input.AppID, OrderID: input.OrderID, EventType: input.EventType,
		GenerationID: input.GenerationID, MessageID: shopNotificationMessageID(input.OrderID, input.EventType, input.GenerationID),
		TemplateID: input.TemplateID, RecipientPreview: input.RecipientPreview,
		GenerationSequence: sequence, Status: models.ShopNotificationDeliveryStatusPending, LifecycleFence: input.LifecycleFence,
	}
	result = tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "order_id"}, {Name: "event_type"}, {Name: "generation_id"}},
		DoNothing: true,
	}).Create(&delivery)
	if result.Error != nil {
		return delivery, result.Error
	}
	if result.RowsAffected == 0 {
		if err := tx.Where("order_id = ? AND event_type = ? AND generation_id = ?", input.OrderID, input.EventType, input.GenerationID).First(&delivery).Error; err != nil {
			return delivery, err
		}
		if delivery.AppID != input.AppID {
			return delivery, ErrShopNotificationClaimLost
		}
	}
	return delivery, nil
}

func allocateShopNotificationGenerationSequence(tx *gorm.DB, orderID, eventType string) (int64, error) {
	seed := models.ShopNotificationDeliverySequence{OrderID: orderID, EventType: eventType, NextSequence: 1}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "order_id"}, {Name: "event_type"}},
		DoNothing: true,
	}).Create(&seed).Error; err != nil {
		return 0, err
	}

	var sequence models.ShopNotificationDeliverySequence
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_id = ? AND event_type = ?", orderID, eventType).
		First(&sequence).Error; err != nil {
		return 0, err
	}
	assigned := sequence.NextSequence
	if assigned <= 0 {
		assigned = 1
	}
	result := tx.Model(&models.ShopNotificationDeliverySequence{}).
		Where("order_id = ? AND event_type = ? AND next_sequence = ?", orderID, eventType, sequence.NextSequence).
		Update("next_sequence", assigned+1)
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected != 1 {
		return 0, gorm.ErrRecordNotFound
	}
	return assigned, nil
}

func (s *ShopNotificationDeliveryService) ClaimNext(ctx context.Context, now time.Time, ttl time.Duration) (*models.ShopNotificationDelivery, error) {
	return s.claimNext(ctx, now, ttl, "")
}

// ClaimNextByEvent limits a worker to one event family. This prevents a
// partially released worker from claiming notification types it cannot send.
func (s *ShopNotificationDeliveryService) ClaimNextByEvent(ctx context.Context, now time.Time, ttl time.Duration, eventType string) (*models.ShopNotificationDelivery, error) {
	return s.claimNext(ctx, now, ttl, strings.TrimSpace(eventType))
}

func (s *ShopNotificationDeliveryService) claimNext(ctx context.Context, now time.Time, ttl time.Duration, eventType string) (*models.ShopNotificationDelivery, error) {
	if s == nil || s.db == nil {
		return nil, ErrShopNotificationClaimLost
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if ttl <= 0 {
		ttl = ShopNotificationClaimTTL
	}
	if eventType != "" && !IsShopOrderMailNotificationEvent(eventType) {
		return nil, ErrShopNotificationStateInvalid
	}
	token, err := newShopClaimToken()
	if err != nil {
		return nil, err
	}
	input := shopNotificationClaimInput{
		EventType: eventType,
		Token:     token,
		Now:       now,
		ExpiresAt: now.Add(ttl),
	}
	var claimed *models.ShopNotificationDelivery
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var claimErr error
		claimed, claimErr = s.claimNextInTransaction(tx, input)
		return claimErr
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

func (s *ShopNotificationDeliveryService) claimNextInTransaction(tx *gorm.DB, input shopNotificationClaimInput) (*models.ShopNotificationDelivery, error) {
	candidate, err := findClaimableShopNotification(tx, input)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if candidate.Status == models.ShopNotificationDeliveryStatusSending && candidate.ClaimToken != "" {
		if err := releaseShopAppLifecycle(tx, candidate.AppID, candidate.ClaimToken); err != nil {
			return nil, err
		}
	}
	if err := claimShopAppLifecycle(tx, candidate.AppID, candidate.LifecycleFence, input.Token, input.Now, input.ExpiresAt); err != nil {
		return nil, err
	}
	claimed, err := claimShopNotificationDelivery(tx, candidate, input)
	if err != nil || !claimed {
		return nil, err
	}
	return candidate, nil
}

func findClaimableShopNotification(tx *gorm.DB, input shopNotificationClaimInput) (*models.ShopNotificationDelivery, error) {
	var candidate models.ShopNotificationDelivery
	query := tx.Clauses(clause.Locking{Strength: "UPDATE"})
	if input.EventType != "" {
		query = query.Where("event_type = ?", input.EventType)
	}
	err := query.
		Where("(status = ? AND (next_attempt_at IS NULL OR next_attempt_at <= ?)) OR (status = ? AND next_attempt_at <= ?) OR (status = ? AND claim_expires_at <= ?)", models.ShopNotificationDeliveryStatusPending, input.Now, models.ShopNotificationDeliveryStatusFailed, input.Now, models.ShopNotificationDeliveryStatusSending, input.Now).
		Order("COALESCE(next_attempt_at, created_at) ASC, delivery_id ASC").Limit(1).First(&candidate).Error
	if err != nil {
		return nil, err
	}
	return &candidate, nil
}

func claimShopNotificationDelivery(tx *gorm.DB, candidate *models.ShopNotificationDelivery, input shopNotificationClaimInput) (bool, error) {
	result := tx.Model(&models.ShopNotificationDelivery{}).
		Where("delivery_id = ? AND ((status = ? AND (next_attempt_at IS NULL OR next_attempt_at <= ?)) OR (status = ? AND next_attempt_at <= ?) OR (status = ? AND claim_expires_at <= ?))", candidate.DeliveryID, models.ShopNotificationDeliveryStatusPending, input.Now, models.ShopNotificationDeliveryStatusFailed, input.Now, models.ShopNotificationDeliveryStatusSending, input.Now).
		Updates(map[string]interface{}{"status": models.ShopNotificationDeliveryStatusSending, "claim_token": input.Token, "claimed_at": input.Now, "claim_expires_at": input.ExpiresAt, "attempt_count": gorm.Expr("attempt_count + ?", 1), "updated_at": input.Now})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected != 1 {
		return false, nil
	}
	candidate.Status = models.ShopNotificationDeliveryStatusSending
	candidate.ClaimToken = input.Token
	candidate.AttemptCount++
	candidate.ClaimedAt = &input.Now
	candidate.ClaimExpiresAt = &input.ExpiresAt
	return true, nil
}

// ProcessNextByEvent claims, dispatches, and finalizes one delivery. A sender
// failure is persisted with its retry schedule before the worker continues.
func (s *ShopNotificationDeliveryService) ProcessNextByEvent(ctx context.Context, now time.Time, eventType string, sender ShopNotificationSender) (bool, error) {
	if sender == nil {
		return false, ErrShopNotificationClaimLost
	}
	delivery, err := s.ClaimNextByEvent(ctx, now, ShopNotificationClaimTTL, eventType)
	if err != nil || delivery == nil {
		return false, err
	}
	if err := sender(ctx, delivery); err != nil {
		return true, s.MarkFailed(ctx, delivery.DeliveryID, delivery.ClaimToken, now, err)
	}
	return true, s.MarkSent(ctx, delivery.DeliveryID, delivery.ClaimToken, now)
}

func (s *ShopNotificationDeliveryService) MarkSent(ctx context.Context, deliveryID, claimToken string, now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var delivery models.ShopNotificationDelivery
		if err := tx.Where("delivery_id = ?", deliveryID).First(&delivery).Error; err != nil {
			return err
		}
		result := tx.Model(&models.ShopNotificationDelivery{}).
			Where("delivery_id = ? AND status = ? AND claim_token = ? AND claim_expires_at > ?", deliveryID, models.ShopNotificationDeliveryStatusSending, claimToken, now).
			Updates(map[string]interface{}{"status": models.ShopNotificationDeliveryStatusSent, "sent_at": now, "claim_token": "", "claim_expires_at": nil, "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrShopNotificationClaimLost
		}
		return releaseShopAppLifecycle(tx, delivery.AppID, claimToken)
	})
}

func (s *ShopNotificationDeliveryService) MarkFailed(ctx context.Context, deliveryID, claimToken string, now time.Time, cause error) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var current models.ShopNotificationDelivery
	if err := s.db.WithContext(ctx).Where("delivery_id = ?", deliveryID).First(&current).Error; err != nil {
		return err
	}
	message := "shop notification delivery failed"
	if cause != nil {
		message = cause.Error()
	}
	updates := map[string]interface{}{"error_message": message, "claim_token": "", "claim_expires_at": nil, "updated_at": now}
	manualReview := current.AttemptCount >= ShopNotificationMaxAttempts
	if manualReview {
		updates["status"] = models.ShopNotificationDeliveryStatusManualReview
		updates["next_attempt_at"] = nil
	} else {
		updates["status"] = models.ShopNotificationDeliveryStatusFailed
		due := now.Add(time.Duration(1<<shopMaxInt(0, current.AttemptCount-1)) * time.Minute)
		updates["next_attempt_at"] = due
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.ShopNotificationDelivery{}).
			Where("delivery_id = ? AND status = ? AND claim_token = ? AND claim_expires_at > ?", deliveryID, models.ShopNotificationDeliveryStatusSending, claimToken, now).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrShopNotificationClaimLost
		}
		return releaseShopAppLifecycle(tx, current.AppID, claimToken)
	})
	if err != nil {
		return err
	}
	if manualReview {
		if err := PublishShopOrderEvent(s.db, SystemWebhookEventShopNotificationFailed, &models.Order{AppID: current.AppID, OrderID: current.OrderID}, current.EventType); err != nil {
			return err
		}
	}
	return nil
}

// RecoverExpiredClaims returns abandoned sends to the retry queue. It never
// sends mail itself, so recovery is safe to run from every application node.
func (s *ShopNotificationDeliveryService) RecoverExpiredClaims(ctx context.Context, now time.Time, limit int) (int64, error) {
	if s == nil || s.db == nil || limit <= 0 {
		return 0, nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var deliveries []models.ShopNotificationDelivery
	if err := s.db.WithContext(ctx).Where("status = ? AND claim_expires_at IS NOT NULL AND claim_expires_at <= ?", models.ShopNotificationDeliveryStatusSending, now).
		Order("claim_expires_at ASC, delivery_id ASC").Limit(limit).Find(&deliveries).Error; err != nil {
		return 0, err
	}
	var recovered int64
	for _, delivery := range deliveries {
		manualReview, err := s.recoverExpiredClaim(ctx, delivery, now)
		if err != nil {
			return recovered, err
		}
		if manualReview {
			recovered++
		}
	}
	return recovered, nil
}

// recoverExpiredClaim 恢复单个超期 claim：标记失败或人工审核，并释放应用生命周期。
// 返回值表示该 claim 是否被计入恢复数量。
func (s *ShopNotificationDeliveryService) recoverExpiredClaim(ctx context.Context, delivery models.ShopNotificationDelivery, now time.Time) (bool, error) {
	var recovered bool
	manualReviewRecovered := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updates := map[string]interface{}{"status": models.ShopNotificationDeliveryStatusFailed, "next_attempt_at": now, "claim_token": "", "claim_expires_at": nil, "error_message": "sending lease expired", "updated_at": now}
		manualReview := delivery.AttemptCount >= ShopNotificationMaxAttempts
		if manualReview {
			updates["status"] = models.ShopNotificationDeliveryStatusManualReview
			updates["next_attempt_at"] = nil
		}
		result := tx.Model(&models.ShopNotificationDelivery{}).
			Where("delivery_id = ? AND status = ? AND claim_expires_at <= ?", delivery.DeliveryID, models.ShopNotificationDeliveryStatusSending, now).
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			recovered = true
			manualReviewRecovered = manualReview
			if err := releaseShopAppLifecycle(tx, delivery.AppID, delivery.ClaimToken); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if manualReviewRecovered {
		if err := PublishShopOrderEvent(s.db, SystemWebhookEventShopNotificationFailed, &models.Order{AppID: delivery.AppID, OrderID: delivery.OrderID}, delivery.EventType); err != nil {
			return false, err
		}
	}
	return recovered, nil
}

func shopNotificationMessageID(orderID, eventType, generationID string) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{orderID, eventType, generationID}, "|")))
	return "<hexlm-shop-" + hex.EncodeToString(digest[:]) + "@localhost>"
}
