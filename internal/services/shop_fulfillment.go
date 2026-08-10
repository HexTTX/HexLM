package services

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ShopFulfillmentClaimTTL      = 2 * time.Minute
	ShopFulfillmentBatchSize     = 50
	ShopFulfillmentMaxAttempts   = 5
	ShopFulfillmentCheckInterval = 30 * time.Second
)

var (
	ErrShopFulfillmentClaimLost    = errors.New("shop fulfillment claim is no longer valid")
	ErrShopFulfillmentStateInvalid = errors.New("shop fulfillment state transition is invalid")
)

type ShopFulfillmentService struct {
	db *gorm.DB
}

func NewShopFulfillmentService(db ...*gorm.DB) *ShopFulfillmentService {
	return &ShopFulfillmentService{db: selectServiceDB(db...)}
}

// ClaimNext atomically claims one due task. Pending/failed work and expired
// processing leases are all eligible; two workers cannot receive the same row.
func (s *ShopFulfillmentService) ClaimNext(ctx context.Context, now time.Time, ttl time.Duration) (*models.OrderFulfillment, error) {
	if s == nil || s.db == nil {
		return nil, ErrShopFulfillmentClaimLost
	}
	now, ttl = normalizeShopFulfillmentClaimWindow(now, ttl)
	token, err := newShopClaimToken()
	if err != nil {
		return nil, err
	}
	var claimed *models.OrderFulfillment
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		candidate, err := loadClaimableShopFulfillment(tx, now)
		if err != nil || candidate == nil {
			return err
		}
		wasClaimed, err := claimShopFulfillment(tx, candidate, token, now, ttl)
		if err != nil {
			return err
		}
		if wasClaimed {
			claimed = candidate
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

func normalizeShopFulfillmentClaimWindow(now time.Time, ttl time.Duration) (time.Time, time.Duration) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if ttl <= 0 {
		ttl = ShopFulfillmentClaimTTL
	}
	return now, ttl
}

func loadClaimableShopFulfillment(tx *gorm.DB, now time.Time) (*models.OrderFulfillment, error) {
	var candidate models.OrderFulfillment
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("(status = ? AND (next_attempt_at IS NULL OR next_attempt_at <= ?)) OR (status = ? AND next_attempt_at <= ?) OR (status = ? AND claim_expires_at <= ?)",
			models.OrderFulfillmentStatusPending, now, models.OrderFulfillmentStatusFailed, now, models.OrderFulfillmentStatusProcessing, now).
		Where("EXISTS (SELECT 1 FROM apps WHERE apps.app_id = order_fulfillments.app_id AND apps.market_auto_deliver = ? AND apps.lifecycle_state = ?)", true, "active").
		Order("COALESCE(next_attempt_at, created_at) ASC, fulfillment_id ASC").
		Limit(1).
		First(&candidate).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &candidate, nil
}

func claimShopFulfillment(tx *gorm.DB, candidate *models.OrderFulfillment, token string, now time.Time, ttl time.Duration) (bool, error) {
	expiresAt := now.Add(ttl)
	if candidate.Status == models.OrderFulfillmentStatusProcessing && candidate.ClaimToken != "" {
		if err := releaseShopAppLifecycle(tx, candidate.AppID, candidate.ClaimToken); err != nil {
			return false, err
		}
	}
	if err := claimShopAppLifecycle(tx, candidate.AppID, candidate.LifecycleFence, token, now, expiresAt); err != nil {
		return false, err
	}
	result := tx.Model(&models.OrderFulfillment{}).
		Where("fulfillment_id = ? AND ((status = ? AND (next_attempt_at IS NULL OR next_attempt_at <= ?)) OR (status = ? AND next_attempt_at <= ?) OR (status = ? AND claim_expires_at <= ?))",
			candidate.FulfillmentID, models.OrderFulfillmentStatusPending, now, models.OrderFulfillmentStatusFailed, now, models.OrderFulfillmentStatusProcessing, now).
		Updates(map[string]interface{}{
			"status": models.OrderFulfillmentStatusProcessing, "claim_token": token,
			"claimed_at": now, "claim_expires_at": expiresAt,
			"attempt_count": gorm.Expr("attempt_count + ?", 1), "updated_at": now,
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected != 1 {
		return false, nil
	}
	candidate.Status = models.OrderFulfillmentStatusProcessing
	candidate.ClaimToken = token
	candidate.ClaimedAt = &now
	candidate.ClaimExpiresAt = &expiresAt
	candidate.AttemptCount++
	return true, nil
}

func (s *ShopFulfillmentService) Complete(ctx context.Context, fulfillmentID, claimToken string, now time.Time) error {
	if s == nil || s.db == nil || fulfillmentID == "" || claimToken == "" {
		return ErrShopFulfillmentClaimLost
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var task models.OrderFulfillment
		if err := tx.Where("fulfillment_id = ?", fulfillmentID).First(&task).Error; err != nil {
			return err
		}
		result := tx.Model(&models.OrderFulfillment{}).
			Where("fulfillment_id = ? AND status = ? AND claim_token = ? AND claim_expires_at > ?", fulfillmentID, models.OrderFulfillmentStatusProcessing, claimToken, now).
			Updates(map[string]interface{}{"status": models.OrderFulfillmentStatusDelivered, "delivered_at": now, "claim_token": "", "claim_expires_at": nil, "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrShopFulfillmentClaimLost
		}
		return releaseShopAppLifecycle(tx, task.AppID, claimToken)
	})
}

func (s *ShopFulfillmentService) Fail(ctx context.Context, fulfillmentID, claimToken string, now time.Time, cause error) error {
	if s == nil || s.db == nil || fulfillmentID == "" || claimToken == "" {
		return ErrShopFulfillmentClaimLost
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	message := "shop fulfillment failed"
	if cause != nil {
		message = cause.Error()
	}
	var task models.OrderFulfillment
	if err := s.db.WithContext(ctx).Where("fulfillment_id = ?", fulfillmentID).First(&task).Error; err != nil {
		return err
	}
	updates := map[string]interface{}{"last_error": message, "claim_token": "", "claim_expires_at": nil, "updated_at": now}
	manualReview := task.AttemptCount >= ShopFulfillmentMaxAttempts
	if manualReview {
		updates["status"] = models.OrderFulfillmentStatusManualReview
		updates["review_reason"] = "retry_exhausted"
		updates["next_attempt_at"] = nil
	} else {
		updates["status"] = models.OrderFulfillmentStatusFailed
		due := now.Add(time.Duration(1<<shopMaxInt(0, task.AttemptCount-1)) * time.Minute)
		updates["next_attempt_at"] = due
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.OrderFulfillment{}).
			Where("fulfillment_id = ? AND status = ? AND claim_token = ?", fulfillmentID, models.OrderFulfillmentStatusProcessing, claimToken).
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrShopFulfillmentClaimLost
		}
		return releaseShopAppLifecycle(tx, task.AppID, claimToken)
	})
	if err != nil {
		return err
	}
	if manualReview {
		_ = PublishShopOrderEvent(s.db, SystemWebhookEventShopFulfillmentFailed, &models.Order{AppID: task.AppID, OrderID: task.OrderID}, models.OrderFulfillmentStatusManualReview)
	}
	return nil
}

// RecoverExpiredClaims makes abandoned leases retryable without performing
// fulfillment side effects. The worker that owns the old token can no longer
// complete the task after this CAS succeeds.
func (s *ShopFulfillmentService) RecoverExpiredClaims(ctx context.Context, now time.Time, limit int) (int64, error) {
	if s == nil || s.db == nil || limit <= 0 {
		return 0, nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var tasks []models.OrderFulfillment
	if err := s.db.WithContext(ctx).Where("status = ? AND claim_expires_at IS NOT NULL AND claim_expires_at <= ?", models.OrderFulfillmentStatusProcessing, now).
		Order("claim_expires_at ASC, fulfillment_id ASC").Limit(limit).Find(&tasks).Error; err != nil {
		return 0, err
	}
	var recovered int64
	for _, task := range tasks {
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			result := tx.Model(&models.OrderFulfillment{}).
				Where("fulfillment_id = ? AND status = ? AND claim_expires_at <= ?", task.FulfillmentID, models.OrderFulfillmentStatusProcessing, now).
				Updates(map[string]interface{}{"status": models.OrderFulfillmentStatusFailed, "next_attempt_at": now, "claim_token": "", "claim_expires_at": nil, "last_error": "processing lease expired", "updated_at": now})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 1 {
				recovered++
				return releaseShopAppLifecycle(tx, task.AppID, task.ClaimToken)
			}
			return nil
		})
		if err != nil {
			return recovered, err
		}
	}
	return recovered, nil
}

func newShopClaimToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func shopMaxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}
