/******************************************************************************
 *  File: internal/services/shop_card_fulfillment.go
 *  Description: Business service for shop / card / fulfillment, providing ShopCardFulfillmentService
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
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrShopCardFulfillmentNotFound         = errors.New("shop fulfillment task not found")
	ErrShopCardFulfillmentDisabled         = errors.New("shop automatic delivery is disabled")
	ErrShopCardFulfillmentAlreadyDelivered = errors.New("shop order has already been delivered")
)

const (
	shopFulfillmentOrderIDCondition = "order_id = ?"
	shopFulfillmentIDCondition      = "fulfillment_id = ?"
	shopFulfillmentAuditPrefix      = "fulfillment:"
)

// ShopCardFulfillmentService is the only service allowed to issue cards for
// contract-backed shop orders. Card creation and the paid->delivered transition
// are committed together, so a retry can never leave an untracked card.
type ShopCardFulfillmentService struct {
	db *gorm.DB
}

func NewShopCardFulfillmentService(db ...*gorm.DB) *ShopCardFulfillmentService {
	return &ShopCardFulfillmentService{db: selectServiceDB(db...)}
}

// ProcessDueTasks claims and delivers a bounded number of automatically
// deliverable tasks. Applications with MarketAutoDeliver disabled are not
// claimed by ShopFulfillmentService.
func (s *ShopCardFulfillmentService) ProcessDueTasks(ctx context.Context, now time.Time, limit int) (int, error) {
	if s == nil || s.db == nil || limit <= 0 {
		return 0, nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	processed := 0
	for processed < limit {
		task, err := NewShopFulfillmentService(s.db).ClaimNext(ctx, now, ShopFulfillmentClaimTTL)
		if err != nil {
			return processed, err
		}
		if task == nil {
			break
		}
		if err := s.issueClaimed(ctx, task.FulfillmentID, task.ClaimToken, now); err != nil {
			if cleanupErr := NewShopFulfillmentService(s.db).Fail(ctx, task.FulfillmentID, task.ClaimToken, now, err); cleanupErr != nil {
				return processed, errors.Join(err, fmt.Errorf("cleanup failed fulfillment claim: %w", cleanupErr))
			}
			processed++
			continue
		}
		processed++
	}
	return processed, nil
}

// DeliverOrder is used by authorized administrators for manual delivery and
// retry. It reuses the same issuance transaction as automatic delivery.
func (s *ShopCardFulfillmentService) DeliverOrder(ctx context.Context, orderID, adminRemark string) error {
	if s == nil || s.db == nil || strings.TrimSpace(orderID) == "" {
		return ErrShopCardFulfillmentNotFound
	}
	now := time.Now().UTC()
	if err := s.requireDeliverableShopOrder(ctx, orderID); err != nil {
		if errors.Is(err, errShopFulfillmentAlreadyCompleted) {
			return nil
		}
		return err
	}
	var task models.OrderFulfillment
	if err := s.db.WithContext(ctx).Where(shopFulfillmentOrderIDCondition, orderID).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrShopCardFulfillmentNotFound
		}
		return err
	}
	if shopFulfillmentWasDelivered(&task) {
		return nil
	}
	claimed, err := s.claimByID(ctx, task.FulfillmentID, now, ShopFulfillmentClaimTTL)
	if err != nil {
		return err
	}
	if claimed == nil {
		return ErrShopFulfillmentClaimLost
	}
	if err := s.issueClaimedWithRemark(ctx, claimed.FulfillmentID, claimed.ClaimToken, now, adminRemark); err != nil {
		return s.failClaimedFulfillment(ctx, claimed, now, err)
	}
	return nil
}

var errShopFulfillmentAlreadyCompleted = errors.New("shop fulfillment already completed")

// requireDeliverableShopOrder 校验订单存在、受商城履约管理且处于可交付状态。
func (s *ShopCardFulfillmentService) requireDeliverableShopOrder(ctx context.Context, orderID string) error {
	var order models.Order
	if err := s.db.WithContext(ctx).Where(shopFulfillmentOrderIDCondition, orderID).First(&order).Error; err != nil {
		return err
	}
	if !isManagedShopOrder(&order) {
		return ErrShopOrderFulfillmentRequired
	}
	if order.Status == models.OrderStatusDelivered || order.Status == models.OrderStatusCompleted {
		return errShopFulfillmentAlreadyCompleted
	}
	if order.Status != models.OrderStatusPaid {
		return ErrShopFulfillmentStateInvalid
	}
	return nil
}

// failClaimedFulfillment 领取后发行失败时回滚履约任务。
func (s *ShopCardFulfillmentService) failClaimedFulfillment(ctx context.Context, claimed *models.OrderFulfillment, now time.Time, cause error) error {
	if cleanupErr := NewShopFulfillmentService(s.db).Fail(ctx, claimed.FulfillmentID, claimed.ClaimToken, now, cause); cleanupErr != nil {
		return errors.Join(cause, fmt.Errorf("cleanup failed fulfillment claim: %w", cleanupErr))
	}
	return cause
}

func (s *ShopCardFulfillmentService) claimByID(ctx context.Context, fulfillmentID string, now time.Time, ttl time.Duration) (*models.OrderFulfillment, error) {
	token, err := newShopClaimToken()
	if err != nil {
		return nil, err
	}
	var claimed *models.OrderFulfillment
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var task models.OrderFulfillment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(shopFulfillmentIDCondition, fulfillmentID).First(&task).Error; err != nil {
			return err
		}
		if shopFulfillmentWasDelivered(&task) {
			return nil
		}
		if !shopFulfillmentCanClaim(&task, now) {
			return ErrShopAppClaimBusy
		}
		if err := claimShopFulfillmentByID(tx, &task, token, now, ttl); err != nil {
			return err
		}
		claimed = &task
		return nil
	})
	return claimed, err
}

func shopFulfillmentWasDelivered(task *models.OrderFulfillment) bool {
	return task.Status == models.OrderFulfillmentStatusDelivered && task.CardID != nil
}

func shopFulfillmentCanClaim(task *models.OrderFulfillment, now time.Time) bool {
	switch task.Status {
	case models.OrderFulfillmentStatusPending, models.OrderFulfillmentStatusFailed, models.OrderFulfillmentStatusManualReview:
		return true
	case models.OrderFulfillmentStatusProcessing:
		return task.ClaimExpiresAt != nil && !task.ClaimExpiresAt.After(now)
	default:
		return false
	}
}

func claimShopFulfillmentByID(tx *gorm.DB, task *models.OrderFulfillment, token string, now time.Time, ttl time.Duration) error {
	expiresAt := now.Add(ttl)
	if err := claimShopAppLifecycle(tx, task.AppID, task.LifecycleFence, token, now, expiresAt); err != nil {
		return err
	}
	result := tx.Model(&models.OrderFulfillment{}).
		Where("fulfillment_id = ? AND status IN ?", task.FulfillmentID, []string{models.OrderFulfillmentStatusPending, models.OrderFulfillmentStatusFailed, models.OrderFulfillmentStatusManualReview, models.OrderFulfillmentStatusProcessing}).
		Updates(map[string]interface{}{
			"status": models.OrderFulfillmentStatusProcessing, "claim_token": token, "claimed_at": now, "claim_expires_at": expiresAt,
			"attempt_count": gorm.Expr("attempt_count + ?", 1), "updated_at": now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrShopFulfillmentClaimLost
	}
	task.Status = models.OrderFulfillmentStatusProcessing
	task.ClaimToken = token
	task.ClaimExpiresAt = shopPtrTimeValue(expiresAt)
	task.AttemptCount++
	return nil
}

func (s *ShopCardFulfillmentService) issueClaimed(ctx context.Context, fulfillmentID, claimToken string, now time.Time) error {
	return s.issueClaimedWithRemark(ctx, fulfillmentID, claimToken, now, "")
}

func (s *ShopCardFulfillmentService) issueClaimedWithRemark(ctx context.Context, fulfillmentID, claimToken string, now time.Time, adminRemark string) error {
	if claimToken == "" {
		return ErrShopFulfillmentClaimLost
	}
	publishedOrder, err := s.issueClaimedShopOrderTx(ctx, fulfillmentID, claimToken, now, adminRemark)
	if err != nil {
		return err
	}
	if publishedOrder != nil {
		if err := PublishShopOrderEvent(s.db, SystemWebhookEventShopDelivered, publishedOrder, models.OrderStatusDelivered); err != nil {
			return err
		}
	}
	return nil
}

// issueClaimedShopOrderTx 兑现已领取的履约任务：校验状态、发行卡密并释放 app 生命周期锁。
func (s *ShopCardFulfillmentService) issueClaimedShopOrderTx(ctx context.Context, fulfillmentID, claimToken string, now time.Time, adminRemark string) (*models.Order, error) {
	var publishedOrder *models.Order
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		task, order, err := loadClaimedShopFulfillment(tx, fulfillmentID, claimToken, now)
		if err != nil {
			return err
		}
		if order.Status == models.OrderStatusDelivered || order.Status == models.OrderStatusCompleted {
			return releaseShopClaimAndMarkDelivered(tx, task, now)
		}
		if order.Status != models.OrderStatusPaid || order.ShopContractVersion <= 0 {
			return ErrShopFulfillmentStateInvalid
		}
		createdNotification, err := s.deliverClaimedShopOrder(tx, order, task, claimToken, now, adminRemark)
		if err != nil {
			return err
		}
		if createdNotification {
			published := *order
			publishedOrder = &published
		}
		return releaseShopAppLifecycle(tx, task.AppID, claimToken)
	})
	if err != nil {
		return nil, err
	}
	return publishedOrder, nil
}

func loadClaimedShopFulfillment(tx *gorm.DB, fulfillmentID, claimToken string, now time.Time) (*models.OrderFulfillment, *models.Order, error) {
	var task models.OrderFulfillment
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(shopFulfillmentIDCondition, fulfillmentID).First(&task).Error; err != nil {
		return nil, nil, err
	}
	var order models.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(shopFulfillmentOrderIDCondition, task.OrderID).First(&order).Error; err != nil {
		return nil, nil, err
	}
	if err := verifyShopAppClaim(tx, task.AppID, task.LifecycleFence, claimToken); err != nil {
		return nil, nil, err
	}
	if task.Status != models.OrderFulfillmentStatusProcessing || task.ClaimToken != claimToken || task.ClaimExpiresAt == nil || !task.ClaimExpiresAt.After(now) {
		return nil, nil, ErrShopFulfillmentClaimLost
	}
	return &task, &order, nil
}

func (s *ShopCardFulfillmentService) deliverClaimedShopOrder(tx *gorm.DB, order *models.Order, task *models.OrderFulfillment, claimToken string, now time.Time, adminRemark string) (bool, error) {
	if err := PrepareOrderCardContract(order); err != nil {
		return false, err
	}
	card, err := s.findOrCreateShopCard(tx, order, task, now)
	if err != nil {
		return false, err
	}
	if err := markShopOrderDelivered(tx, order, now, adminRemark); err != nil {
		return false, err
	}
	if err := markShopFulfillmentDelivered(tx, task, card.CardID, claimToken, now); err != nil {
		return false, err
	}
	if err := createShopFulfillmentAudit(tx, order); err != nil {
		return false, err
	}
	return ensureShopDeliveryNotificationTx(tx, order, task.LifecycleFence, now)
}

func markShopOrderDelivered(tx *gorm.DB, order *models.Order, now time.Time, adminRemark string) error {
	updates := map[string]interface{}{"status": models.OrderStatusDelivered, "delivered_at": now, "updated_at": now}
	if adminRemark != "" {
		updates["admin_remark"] = adminRemark
	}
	result := tx.Model(&models.Order{}).Where("order_id = ? AND status = ?", order.OrderID, models.OrderStatusPaid).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrShopFulfillmentClaimLost
	}
	return nil
}

func markShopFulfillmentDelivered(tx *gorm.DB, task *models.OrderFulfillment, cardID, claimToken string, now time.Time) error {
	result := tx.Model(&models.OrderFulfillment{}).
		Where("fulfillment_id = ? AND status = ? AND claim_token = ?", task.FulfillmentID, models.OrderFulfillmentStatusProcessing, claimToken).
		Updates(map[string]interface{}{"status": models.OrderFulfillmentStatusDelivered, "card_id": cardID, "delivered_at": now, "claim_token": "", "claim_expires_at": nil, "updated_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrShopFulfillmentClaimLost
	}
	return nil
}

func createShopFulfillmentAudit(tx *gorm.DB, order *models.Order) error {
	return tx.Create(&models.OrderAuditLog{OrderID: order.OrderID, OrderNo: order.OrderNo, Action: models.OrderAuditDelivered, Detail: "商城履约发卡成功", BeforeStatus: models.OrderStatusPaid, AfterStatus: models.OrderStatusDelivered, OperatorID: "system", OperatorName: "商城履约", OperatorType: "system", Source: "shop_fulfillment", IP: paymentCallbackLoopbackHost, AppID: order.AppID}).Error
}

func (s *ShopCardFulfillmentService) findOrCreateShopCard(tx *gorm.DB, order *models.Order, task *models.OrderFulfillment, now time.Time) (*models.Card, error) {
	var existing models.Card
	if err := tx.Where("source_fulfillment_id = ?", task.FulfillmentID).First(&existing).Error; err == nil {
		return &existing, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	for attempt := 0; attempt < 5; attempt++ {
		code, err := NewCardService(s.db).GenerateCardCode("")
		if err != nil {
			return nil, err
		}
		fulfillmentID := task.FulfillmentID
		card := &models.Card{AppID: order.AppID, Code: code, Type: order.ProductType, UsageType: order.CardUsageType, TimeValue: order.TimeValue, PointsValue: order.PointsValue, IsPermanent: order.IsPermanent, IsUnlimitedPoints: order.IsUnlimitedPoints, UnbindQuota: order.UnbindQuota, Status: models.CardStatusUnused, BatchNo: order.OrderNo, SourceFulfillmentID: &fulfillmentID, Source: "shop", Remark: "商城订单自动发卡"}
		if err := tx.Create(card).Error; err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				continue
			}
			return nil, err
		}
		return card, nil
	}
	return nil, fmt.Errorf("shop card code collision after retries")
}

func verifyShopAppClaim(tx *gorm.DB, appID string, expectedFence int64, token string) error {
	var app models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("app_id = ?", appID).First(&app).Error; err != nil {
		return err
	}
	if app.LifecycleState != "active" || app.LifecycleFence != expectedFence || app.LifecycleClaimToken != token {
		return ErrShopFulfillmentClaimLost
	}
	return nil
}

func releaseShopClaimAndMarkDelivered(tx *gorm.DB, task *models.OrderFulfillment, now time.Time) error {
	if task.CardID == nil {
		return ErrShopFulfillmentStateInvalid
	}
	if err := tx.Model(&models.OrderFulfillment{}).Where("fulfillment_id = ? AND claim_token = ?", task.FulfillmentID, task.ClaimToken).Updates(map[string]interface{}{"status": models.OrderFulfillmentStatusDelivered, "claim_token": "", "claim_expires_at": nil, "updated_at": now}).Error; err != nil {
		return err
	}
	return releaseShopAppLifecycle(tx, task.AppID, task.ClaimToken)
}

func shopPtrTimeValue(value time.Time) *time.Time { return &value }

func ensureShopDeliveryNotificationTx(tx *gorm.DB, order *models.Order, lifecycleFence int64, now time.Time) (bool, error) {
	var existing models.ShopNotificationDelivery
	if err := tx.Where("order_id = ? AND event_type = ? AND generation_id = ?", order.OrderID, "order.delivered", shopFulfillmentAuditPrefix+order.OrderID).First(&existing).Error; err == nil {
		return false, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, err
	}
	delivery := &models.ShopNotificationDelivery{AppID: order.AppID, OrderID: order.OrderID, EventType: ShopDeliveryNotificationEvent, GenerationID: shopFulfillmentAuditPrefix + order.OrderID, MessageID: shopNotificationMessageID(order.OrderID, ShopDeliveryNotificationEvent, shopFulfillmentAuditPrefix+order.OrderID), TemplateID: ShopDeliveryNotificationTemplate, Status: models.ShopNotificationDeliveryStatusPending, LifecycleFence: lifecycleFence, CreatedAt: now, UpdatedAt: now}
	if err := tx.Create(delivery).Error; err != nil {
		return false, err
	}
	return true, nil
}

func completeShopOrderForCardTx(tx *gorm.DB, cardID string, now time.Time) error {
	if cardID == "" {
		return nil
	}
	var card models.Card
	if err := tx.Select("card_id", "source_fulfillment_id").Where("card_id = ?", cardID).First(&card).Error; err != nil {
		return err
	}
	if card.SourceFulfillmentID == nil || *card.SourceFulfillmentID == "" {
		return nil
	}
	var task models.OrderFulfillment
	if err := tx.Where("fulfillment_id = ?", *card.SourceFulfillmentID).First(&task).Error; err != nil {
		return err
	}
	completedAt := now
	return tx.Model(&models.Order{}).Where("order_id = ? AND status = ?", task.OrderID, models.OrderStatusDelivered).Updates(map[string]interface{}{"status": models.OrderStatusCompleted, "completed_at": completedAt, "updated_at": now}).Error
}
