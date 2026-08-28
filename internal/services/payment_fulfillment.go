/******************************************************************************
 *  File: internal/services/payment_fulfillment.go
 *  Description: Business service for payment / fulfillment, with helper functions
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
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
	"regexp"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	paymentFulfillmentMaxAttempts  = 5
	paymentFulfillmentClaimTTL     = 10 * time.Minute
	paymentFulfillmentOrderIDScope = "order_id = ?"
)

var (
	ErrPaymentFulfillmentNotFound     = errors.New("payment fulfillment not found")
	ErrPaymentFulfillmentNotDue       = errors.New("payment fulfillment is not due")
	ErrPaymentFulfillmentManualReview = errors.New("payment fulfillment requires manual review")
	ErrPaymentFulfillmentClaimLost    = errors.New("payment fulfillment claim lost")
)

var paymentFulfillmentSensitivePattern = regexp.MustCompile(`(?i)(password|secret|token|api[_-]?key|trade[_-]?no|mch[_-]?id|private[_-]?key)\s*[:=]\s*[^\s,;]+`)

type directRechargeFulfillmentFailureAudit struct {
	OperatorName string
	OperatorType string
	Source       string
}

// recordPaymentFulfillmentFailure persists a failed direct recharge while the
// payment transaction is still open. Balance changes have already been rolled
// back by the failed recharge transaction, so the paid fact and failure task
// can commit together without claiming delivery.
func (s *PaymentCallbackService) recordPaymentFulfillmentFailure(tx *gorm.DB, order *models.Order, cause error) error {
	return recordDirectRechargeFulfillmentFailure(tx, order, cause, directRechargeFulfillmentFailureAudit{
		OperatorName: "支付回调",
		OperatorType: "callback",
		Source:       "payment_callback",
	})
}

// createDirectRechargeFulfillmentIntent records a durable delivery intent
// before a direct-recharge attempt. A unique order ID makes duplicate
// requests converge on the same task instead of issuing entitlement twice.
func createDirectRechargeFulfillmentIntent(tx *gorm.DB, order *models.Order) error {
	var task models.OrderFulfillment
	err := tx.Where(paymentFulfillmentOrderIDScope, order.OrderID).First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(&models.OrderFulfillment{
			AppID:        order.AppID,
			OrderID:      order.OrderID,
			OrderNo:      order.OrderNo,
			Status:       models.OrderFulfillmentStatusPending,
			ReviewReason: "direct_recharge_auto_deliver",
		}).Error
	}
	if err != nil {
		return err
	}
	if task.Status == models.OrderFulfillmentStatusDelivered {
		return ErrPaymentFulfillmentClaimLost
	}
	return nil
}

func markDirectRechargeFulfillmentDelivered(tx *gorm.DB, order *models.Order, deliveredAt time.Time) error {
	result := tx.Model(&models.OrderFulfillment{}).
		Where("order_id = ? AND status = ?", order.OrderID, models.OrderFulfillmentStatusPending).
		Updates(map[string]interface{}{
			"status":           models.OrderFulfillmentStatusDelivered,
			"delivered_at":     deliveredAt,
			"next_attempt_at":  nil,
			"claim_token":      "",
			"claimed_at":       nil,
			"claim_expires_at": nil,
			"last_error":       "",
			"updated_at":       deliveredAt,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrPaymentFulfillmentClaimLost
	}
	return nil
}

func recordDirectRechargeFulfillmentFailure(tx *gorm.DB, order *models.Order, cause error, audit directRechargeFulfillmentFailureAudit) error {
	now := time.Now().UTC()
	lastError := sanitizePaymentFulfillmentError(cause)
	var task models.OrderFulfillment
	err := tx.Where(paymentFulfillmentOrderIDScope, order.OrderID).First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		task = models.OrderFulfillment{
			AppID:         order.AppID,
			OrderID:       order.OrderID,
			OrderNo:       order.OrderNo,
			Status:        models.OrderFulfillmentStatusFailed,
			ReviewReason:  "payment_auto_deliver",
			AttemptCount:  1,
			NextAttemptAt: &now,
			LastError:     lastError,
		}
		if err := tx.Create(&task).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if task.Status != models.OrderFulfillmentStatusDelivered {
		attempts := task.AttemptCount
		if attempts < 1 {
			attempts = 1
		}
		if err := tx.Model(&models.OrderFulfillment{}).
			Where("fulfillment_id = ?", task.FulfillmentID).
			Updates(map[string]interface{}{
				"status":           models.OrderFulfillmentStatusFailed,
				"review_reason":    "payment_auto_deliver",
				"attempt_count":    attempts,
				"next_attempt_at":  now,
				"claim_token":      "",
				"claimed_at":       nil,
				"claim_expires_at": nil,
				"last_error":       lastError,
				"updated_at":       now,
			}).Error; err != nil {
			return err
		}
	}

	var auditCount int64
	if err := tx.Model(&models.OrderAuditLog{}).
		Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditFulfillmentFailed).
		Count(&auditCount).Error; err != nil {
		return err
	}
	if auditCount == 0 {
		if err := tx.Create(&models.OrderAuditLog{
			OrderID:      order.OrderID,
			OrderNo:      order.OrderNo,
			Action:       models.OrderAuditFulfillmentFailed,
			Detail:       "自动充值失败，订单已支付，等待履约重试",
			BeforeStatus: models.OrderStatusPaid,
			AfterStatus:  models.OrderStatusPaid,
			OperatorID:   "system",
			OperatorName: audit.OperatorName,
			OperatorType: audit.OperatorType,
			Source:       audit.Source,
			IP:           paymentCallbackLoopbackHost,
			AppID:        order.AppID,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *PaymentCallbackService) clearPaymentFulfillmentFailure(tx *gorm.DB, order *models.Order) error {
	// Some lightweight application/test schemas predate the durable
	// fulfillment table. A successful direct recharge does not need to create
	// a task, so keep that path compatible while failure recording remains
	// strict and returns an error when persistence is unavailable.
	if !tx.Migrator().HasTable(&models.OrderFulfillment{}) {
		return nil
	}
	now := time.Now().UTC()
	result := tx.Model(&models.OrderFulfillment{}).
		Where("order_id = ? AND status <> ?", order.OrderID, models.OrderFulfillmentStatusDelivered).
		Updates(map[string]interface{}{
			"status":           models.OrderFulfillmentStatusDelivered,
			"delivered_at":     now,
			"next_attempt_at":  nil,
			"claim_token":      "",
			"claimed_at":       nil,
			"claim_expires_at": nil,
			"last_error":       "",
			"updated_at":       now,
		})
	return result.Error
}

// RetryPaymentOrderFulfillment retries one paid direct-recharge order. The
// claim is a conditional update, so concurrent workers can only recharge once.
func (s *PaymentCallbackService) RetryPaymentOrderFulfillment(orderNo string) error {
	var order models.Order
	if err := s.db.Where("order_no = ?", strings.TrimSpace(orderNo)).First(&order).Error; err != nil {
		return err
	}
	task, err := s.loadRetryablePaymentFulfillmentTask(order)
	if err != nil {
		return err
	}
	if err := validatePaymentOrderFulfillmentRetry(order, task); err != nil {
		return err
	}
	if order.Status == models.OrderStatusDelivered || order.Status == models.OrderStatusCompleted || task.Status == models.OrderFulfillmentStatusDelivered {
		return nil
	}

	token, err := s.claimPaymentOrderFulfillment(task)
	if err != nil {
		return err
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		return s.deliverRetriedPaymentOrder(tx, &order, task, token)
	})
	if err == nil {
		return nil
	}
	if markErr := s.markPaymentFulfillmentRetryFailure(task.FulfillmentID, token, err); markErr != nil {
		logPaymentCallbackError("payment fulfillment failure state update failed: %v", markErr)
	}
	return err
}

// deliverRetriedPaymentOrder 在重试事务内完成充值、置为已发货并释放履约任务。
func (s *PaymentCallbackService) deliverRetriedPaymentOrder(tx *gorm.DB, order *models.Order, task models.OrderFulfillment, token string) error {
	if err := s.rechargeUserFromOrder(tx, order); err != nil {
		return err
	}
	deliveredAt := time.Now().UTC()
	result := tx.Model(&models.Order{}).
		Where("order_id = ? AND status = ?", order.OrderID, models.OrderStatusPaid).
		Updates(map[string]interface{}{"status": models.OrderStatusDelivered, "delivered_at": deliveredAt})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrPaymentFulfillmentClaimLost
	}
	result = tx.Model(&models.OrderFulfillment{}).
		Where("fulfillment_id = ? AND status = ? AND claim_token = ?", task.FulfillmentID, models.OrderFulfillmentStatusProcessing, token).
		Updates(map[string]interface{}{
			"status":           models.OrderFulfillmentStatusDelivered,
			"delivered_at":     deliveredAt,
			"next_attempt_at":  nil,
			"claim_token":      "",
			"claimed_at":       nil,
			"claim_expires_at": nil,
			"last_error":       "",
			"updated_at":       deliveredAt,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrPaymentFulfillmentClaimLost
	}
	return s.persistRetryAuditLog(tx, order, deliveredAt)
}

// loadRetryablePaymentFulfillmentTask 加载订单对应的履约任务。
func (s *PaymentCallbackService) loadRetryablePaymentFulfillmentTask(order models.Order) (models.OrderFulfillment, error) {
	var task models.OrderFulfillment
	if err := s.db.Where(paymentFulfillmentOrderIDScope, order.OrderID).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return task, ErrPaymentFulfillmentNotFound
		}
		return task, err
	}
	return task, nil
}

// validatePaymentOrderFulfillmentRetry 校验订单与任务当前能否重试。
func validatePaymentOrderFulfillmentRetry(order models.Order, task models.OrderFulfillment) error {
	if order.Status == models.OrderStatusDelivered || order.Status == models.OrderStatusCompleted {
		return nil
	}
	if order.Status != models.OrderStatusPaid {
		return fmt.Errorf("payment order status %q cannot be retried", order.Status)
	}
	if task.Status == models.OrderFulfillmentStatusDelivered {
		return nil
	}
	if task.Status == models.OrderFulfillmentStatusManualReview {
		return ErrPaymentFulfillmentManualReview
	}
	now := time.Now().UTC()
	if task.NextAttemptAt != nil && task.NextAttemptAt.After(now) {
		return ErrPaymentFulfillmentNotDue
	}
	return nil
}

// claimPaymentOrderFulfillment 抢占履约任务的执行权并返回新 claim token。
func (s *PaymentCallbackService) claimPaymentOrderFulfillment(task models.OrderFulfillment) (string, error) {
	now := time.Now().UTC()
	token := uuid.NewString()
	expiresAt := now.Add(paymentFulfillmentClaimTTL)
	claim := s.db.Model(&models.OrderFulfillment{}).
		Where("fulfillment_id = ? AND status IN ? AND (next_attempt_at IS NULL OR next_attempt_at <= ?)",
			task.FulfillmentID, []string{models.OrderFulfillmentStatusPending, models.OrderFulfillmentStatusFailed}, now).
		Updates(map[string]interface{}{
			"status":           models.OrderFulfillmentStatusProcessing,
			"claim_token":      token,
			"claimed_at":       now,
			"claim_expires_at": expiresAt,
			"attempt_count":    gorm.Expr("attempt_count + ?", 1),
			"updated_at":       now,
		})
	if claim.Error != nil {
		return "", claim.Error
	}
	if claim.RowsAffected != 1 {
		return "", ErrPaymentFulfillmentClaimLost
	}
	return token, nil
}

// persistRetryAuditLog 写入订单发货审计日志。
func (s *PaymentCallbackService) persistRetryAuditLog(tx *gorm.DB, order *models.Order, deliveredAt time.Time) error {
	return tx.Create(&models.OrderAuditLog{
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		Action:       models.OrderAuditDelivered,
		Detail:       fmt.Sprintf("支付履约重试成功：时长 +%d 天，点数 +%d", order.TimeValue, order.PointsValue),
		BeforeStatus: models.OrderStatusPaid,
		AfterStatus:  models.OrderStatusDelivered,
		OperatorID:   "system",
		OperatorName: "支付履约重试",
		OperatorType: "system",
		Source:       "payment_fulfillment_retry",
		IP:           paymentCallbackLoopbackHost,
		AppID:        order.AppID,
	}).Error
}

// RetryPaymentFulfillment is kept as a concise alias for callers that use the
// fulfillment terminology rather than the order terminology.
func (s *PaymentCallbackService) RetryPaymentFulfillment(orderNo string) error {
	return s.RetryPaymentOrderFulfillment(orderNo)
}

func (s *PaymentCallbackService) markPaymentFulfillmentRetryFailure(fulfillmentID, token string, cause error) error {
	now := time.Now().UTC()
	var task models.OrderFulfillment
	if err := s.db.Where("fulfillment_id = ?", fulfillmentID).First(&task).Error; err != nil {
		return err
	}
	manualReview := task.AttemptCount >= paymentFulfillmentMaxAttempts
	updates := map[string]interface{}{
		"status":           models.OrderFulfillmentStatusFailed,
		"last_error":       sanitizePaymentFulfillmentError(cause),
		"claim_token":      "",
		"claimed_at":       nil,
		"claim_expires_at": nil,
		"updated_at":       now,
	}
	if manualReview {
		updates["status"] = models.OrderFulfillmentStatusManualReview
		updates["review_reason"] = "retry_exhausted"
		updates["next_attempt_at"] = nil
	} else {
		updates["next_attempt_at"] = now.Add(paymentFulfillmentRetryDelay(task.AttemptCount))
	}
	result := s.db.Model(&models.OrderFulfillment{}).
		Where("fulfillment_id = ? AND status = ? AND claim_token = ?", fulfillmentID, models.OrderFulfillmentStatusProcessing, token).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrPaymentFulfillmentClaimLost
	}
	if manualReview {
		alert.SendEvent("payment.fulfillment_exhausted", alert.LevelCritical,
			"payment_fulfillment_exhausted:"+task.OrderNo, "支付订单履约重试耗尽",
			"自动充值多次失败，订单需要人工复核",
			alert.Field{Key: "order_no", Value: task.OrderNo}, alert.Field{Key: "app_id", Value: task.AppID})
	}
	return nil
}

func paymentFulfillmentRetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 6 {
		attempt = 6
	}
	return time.Duration(1<<uint(attempt-1)) * time.Minute
}

func sanitizePaymentFulfillmentError(cause error) string {
	if cause == nil {
		return "payment fulfillment failed"
	}
	message := strings.TrimSpace(cause.Error())
	message = strings.NewReplacer("\r", " ", "\n", " ").Replace(message)
	message = paymentFulfillmentSensitivePattern.ReplaceAllString(message, "$1=[redacted]")
	if runes := []rune(message); len(runes) > 255 {
		message = string(runes[:255])
	}
	if message == "" {
		return "payment fulfillment failed"
	}
	return message
}

// ProcessDuePaymentFulfillments gives deployments a small worker-friendly
// entry point without coupling legacy direct recharge to the shop card worker.
func (s *PaymentCallbackService) ProcessDuePaymentFulfillments(ctx context.Context, now time.Time, limit int) (int, error) {
	if s == nil || s.db == nil || limit <= 0 {
		return 0, nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if err := s.recoverExpiredPaymentFulfillmentClaims(now); err != nil {
		return 0, err
	}
	processed := 0
	for processed < limit {
		var task models.OrderFulfillment
		err := s.db.WithContext(ctx).
			Where("status = ? AND (next_attempt_at IS NULL OR next_attempt_at <= ?)", models.OrderFulfillmentStatusFailed, now).
			Where("EXISTS (SELECT 1 FROM orders WHERE orders.order_id = order_fulfillments.order_id AND orders.source <> ? AND orders.shop_contract_version <= ?)", "shop", 0).
			Order("COALESCE(next_attempt_at, created_at) ASC, fulfillment_id ASC").First(&task).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return processed, nil
		}
		if err != nil {
			return processed, err
		}
		if err := s.RetryPaymentOrderFulfillment(task.OrderNo); err != nil && !errors.Is(err, ErrPaymentFulfillmentNotDue) && !errors.Is(err, ErrPaymentFulfillmentClaimLost) {
			// A failed attempt is durably recorded; continue draining other tasks.
			kit.Logger.Warn("payment fulfillment retry failed; continuing with next task",
				zap.String("order_no", task.OrderNo), zap.Error(err))
		}
		processed++
	}
	return processed, nil
}

func (s *PaymentCallbackService) recoverExpiredPaymentFulfillmentClaims(now time.Time) error {
	return s.db.Model(&models.OrderFulfillment{}).
		Where("status = ? AND claim_expires_at IS NOT NULL AND claim_expires_at <= ?", models.OrderFulfillmentStatusProcessing, now).
		Where("EXISTS (SELECT 1 FROM orders WHERE orders.order_id = order_fulfillments.order_id AND orders.source <> ? AND orders.shop_contract_version <= ?)", "shop", 0).
		Updates(map[string]interface{}{
			"status":           models.OrderFulfillmentStatusFailed,
			"next_attempt_at":  now,
			"claim_token":      "",
			"claimed_at":       nil,
			"claim_expires_at": nil,
			"last_error":       "processing lease expired",
			"updated_at":       now,
		}).Error
}
