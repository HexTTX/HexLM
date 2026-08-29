/******************************************************************************
 *  File: internal/services/refund_retry.go
 *  Description: Business service for refund, providing RefundRetryScheduler and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/payment"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// refundIDStatusInPredicate 是退款状态集合查询的公共 SQL 谓词。
const refundIDStatusInPredicate = "refund_id = ? AND status IN ?"

const (
	// RefundRetryInterval 退款重试间隔（指数退避）
	RefundRetryInterval = 5 * time.Minute
	// RefundRetryCheckInterval 退款重试检查间隔
	RefundRetryCheckInterval = 1 * time.Minute
	// RefundRetryBatchSize 每批次处理的退款数量
	RefundRetryBatchSize = 50
	// RefundRetryLeaseDuration processing 状态在未刷新前可被重新领取的最长时间。
	RefundRetryLeaseDuration = 5 * time.Minute
)

var (
	ErrRefundNotAllowed         = errors.New("refunds are disabled for this application")
	ErrRefundNotEligible        = errors.New("order is not eligible for refund")
	ErrRefundAlreadyExists      = errors.New("order already has a refund workflow")
	ErrRefundAlreadySettled     = errors.New("refund already settled")
	ErrRefundRecordRequired     = errors.New("refund record is required")
	ErrRefundEvidenceRequired   = errors.New("external reference and reconciliation reason are required")
	ErrRefundAmountInvalid      = errors.New("refund amount is invalid")
	ErrRefundSettlementRequired = errors.New("refund status requires settlement evidence")
)

// RefundRetryScheduler 退款重试调度器
type RefundRetryScheduler struct {
	ticker   *time.Ticker
	stopChan chan struct{}
}

// RefundRetryService 管理退款重试 DB 访问。
type RefundRetryService struct {
	db *gorm.DB
}

const refundIDPredicate = "refund_id = ?"
const refundOrderIDPredicate = "order_id = ?"
const refundOrderStatusPredicate = "order_id = ? AND status = ?"

type refundClaimInput struct {
	RefundID       string
	Token          string
	Now            time.Time
	LeaseExpiredAt time.Time
	ClaimExpiresAt time.Time
}

type refundClaimContext struct {
	Refund      models.Refund
	Order       models.Order
	ManagedShop bool
}

// NewRefundRetryService 创建退款重试服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewRefundRetryService(db ...*gorm.DB) *RefundRetryService {
	return &RefundRetryService{db: selectServiceDB(db...)}
}

// StartRefundRetryScheduler 启动退款重试调度器
func StartRefundRetryScheduler() {
	scheduler := &RefundRetryScheduler{
		ticker:   time.NewTicker(RefundRetryCheckInterval),
		stopChan: make(chan struct{}),
	}
	if !serviceSchedulerWaits.begin("refund_retry", func() { close(scheduler.stopChan) }) {
		kit.SugaredLogger.Warn("refund retry scheduler already running")
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish("refund_retry")
		scheduler.run()
	}()
	kit.SugaredLogger.Info("refund retry scheduler started, interval: %v", RefundRetryCheckInterval)
}

// StopRefundRetryScheduler 停止退款重试调度器
func StopRefundRetryScheduler() {
	serviceSchedulerWaits.stop("refund_retry")
	kit.SugaredLogger.Info("refund retry scheduler stopped")
}

func WaitRefundRetryScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait("refund_retry", ctx)
}

// run 运行调度器
func (s *RefundRetryScheduler) run() {
	defer func() {
		// recover 防止 panic 让退款重试永久停摆且无人察觉
		if r := recover(); r != nil {
			kit.SugaredLogger.Error("refund retry scheduler panicked: %v", r)
			alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
				"scheduler_panic:refund_retry",
				"退款重试调度器崩溃",
				fmt.Sprintf("退款重试调度器 goroutine panic，已停止，需运维介入: %v", r),
			)
		}
		s.ticker.Stop()
	}()

	for {
		select {
		case <-s.ticker.C:
			select {
			case <-s.stopChan:
				return
			default:
			}
			if err := ProcessRefundRetries(); err != nil {
				kit.SugaredLogger.Error("failed to process refund retries: %v", err)
			}
		case <-s.stopChan:
			return
		}
	}
}

// ProcessRefundRetries 处理待重试的退款
func ProcessRefundRetries() error {
	return NewRefundRetryService().ProcessRefundRetries()
}

// ProcessRefundRetries 处理待重试的退款。
func (s *RefundRetryService) ProcessRefundRetries() error {
	now := time.Now()
	leaseExpiredAt := now.Add(-RefundRetryLeaseDuration)

	refunds, err := s.retryableRefunds(now, leaseExpiredAt)
	if err != nil {
		return err
	}

	if len(refunds) == 0 {
		return nil
	}

	kit.SugaredLogger.Info("found %d refunds to retry", len(refunds))

	// 逐个处理退款
	successCount := 0
	for _, refund := range refunds {
		claimed, err := s.claimRefund(refund.RefundID, now)
		if err != nil {
			kit.SugaredLogger.Error("failed to claim refund retry: %s, error: %v", refund.RefundNo, err)
			continue
		}
		if claimed == nil {
			continue
		}

		if err := s.retryRefund(claimed); err != nil {
			kit.SugaredLogger.Error("refund retry failed: %s, error: %v", claimed.RefundNo, err)
		} else {
			successCount++
		}
	}

	if successCount > 0 {
		kit.SugaredLogger.Info("successfully retried %d refunds", successCount)
	}

	return nil
}

func (s *RefundRetryService) retryableRefunds(now, leaseExpiredAt time.Time) ([]models.Refund, error) {
	const ordinaryOrderPredicate = `NOT EXISTS (
		SELECT 1 FROM orders
		WHERE orders.order_id = refunds.order_id
			AND orders.source = ?
	)`
	const shopOrderPredicate = `EXISTS (
		SELECT 1 FROM orders
		WHERE orders.order_id = refunds.order_id
			AND orders.source = 'shop'
			AND (orders.shop_contract_version <= 0 OR EXISTS (
				SELECT 1 FROM order_fulfillments
				WHERE order_fulfillments.order_id = orders.order_id
			))
	)`
	queries := []*gorm.DB{
		s.db.Where("status = ? AND retry_count < max_retry", models.RefundStatusPending).Where(ordinaryOrderPredicate, "shop"),
		s.db.Where("status = ? AND next_retry_at <= ? AND retry_count < max_retry", models.RefundStatusFailed, now).Where(ordinaryOrderPredicate, "shop"),
		s.db.Where("status = ? AND updated_at <= ? AND retry_count < max_retry", models.RefundStatusProcessing, leaseExpiredAt).Where(ordinaryOrderPredicate, "shop"),
	}
	if s.db.Migrator().HasTable(&models.OrderFulfillment{}) {
		queries = append(queries,
			s.db.Where("status = ? AND retry_count < max_retry", models.RefundStatusPending).Where(shopOrderPredicate),
			s.db.Where("status = ? AND next_retry_at <= ? AND retry_count < max_retry", models.RefundStatusFailed, now).Where(shopOrderPredicate),
			s.db.Where("status = ? AND updated_at <= ? AND retry_count < max_retry", models.RefundStatusProcessing, leaseExpiredAt).Where(shopOrderPredicate),
		)
	}

	refundsByID := make(map[string]models.Refund, len(queries)*RefundRetryBatchSize)
	for _, query := range queries {
		var candidates []models.Refund
		if err := query.Order("next_retry_at ASC").Limit(RefundRetryBatchSize).Find(&candidates).Error; err != nil {
			return nil, err
		}
		for _, candidate := range candidates {
			refundsByID[candidate.RefundID] = candidate
		}
	}
	refunds := make([]models.Refund, 0, len(refundsByID))
	for _, refund := range refundsByID {
		refunds = append(refunds, refund)
	}

	sort.Slice(refunds, func(i, j int) bool {
		if refunds[i].NextRetryAt == nil {
			return refunds[j].NextRetryAt != nil
		}
		if refunds[j].NextRetryAt == nil {
			return false
		}
		if refunds[i].NextRetryAt.Equal(*refunds[j].NextRetryAt) {
			return refunds[i].RefundID < refunds[j].RefundID
		}
		return refunds[i].NextRetryAt.Before(*refunds[j].NextRetryAt)
	})
	if len(refunds) > RefundRetryBatchSize {
		refunds = refunds[:RefundRetryBatchSize]
	}
	return refunds, nil
}

// claimRefund atomically transitions an eligible retry into the processing lease.
func (s *RefundRetryService) claimRefund(refundID string, now time.Time) (*models.Refund, error) {
	claimToken, err := newShopClaimToken()
	if err != nil {
		return nil, err
	}
	input := refundClaimInput{
		RefundID:       refundID,
		Token:          claimToken,
		Now:            now,
		LeaseExpiredAt: now.Add(-RefundRetryLeaseDuration),
		ClaimExpiresAt: now.Add(RefundRetryLeaseDuration),
	}
	var claimed models.Refund
	err = s.db.Transaction(func(tx *gorm.DB) error {
		claimContext, err := loadRefundClaimContext(tx, input.RefundID)
		if err != nil {
			return err
		}
		if err := claimRefundAppLifecycle(tx, claimContext, input); err != nil {
			return err
		}
		updated, err := updateRefundClaim(tx, claimContext, input)
		if err != nil {
			releaseRefundAppLifecycle(tx, claimContext, input.Token)
			return err
		}
		if !updated {
			releaseRefundAppLifecycle(tx, claimContext, input.Token)
			return nil
		}
		return tx.Where(refundIDPredicate, input.RefundID).First(&claimed).Error
	})
	if err != nil {
		return nil, err
	}
	if claimed.RefundID == "" {
		return nil, nil
	}
	return &claimed, nil
}

func loadRefundClaimContext(tx *gorm.DB, refundID string) (refundClaimContext, error) {
	var context refundClaimContext
	if err := tx.Where(refundIDPredicate, refundID).First(&context.Refund).Error; err != nil {
		return refundClaimContext{}, err
	}
	if err := tx.Select("order_id", "app_id", "source", "shop_contract_version", "lifecycle_fence").Where(refundOrderIDPredicate, context.Refund.OrderID).First(&context.Order).Error; err != nil {
		return refundClaimContext{}, err
	}
	context.ManagedShop = isManagedShopOrder(&context.Order)
	if context.ManagedShop && context.Refund.ShopOrderKey == nil {
		return refundClaimContext{}, ErrShopOrderStateManaged
	}
	return context, nil
}

func claimRefundAppLifecycle(tx *gorm.DB, context refundClaimContext, input refundClaimInput) error {
	if !context.ManagedShop {
		return nil
	}
	if context.Refund.Status == models.RefundStatusProcessing && context.Refund.ClaimToken != "" && (context.Refund.ClaimExpiresAt == nil || !context.Refund.ClaimExpiresAt.After(input.Now)) {
		if err := releaseShopAppLifecycle(tx, context.Order.AppID, context.Refund.ClaimToken); err != nil {
			return err
		}
	}
	return claimShopAppLifecycle(tx, context.Order.AppID, context.Order.LifecycleFence, input.Token, input.Now, input.ClaimExpiresAt)
}

func updateRefundClaim(tx *gorm.DB, context refundClaimContext, input refundClaimInput) (bool, error) {
	updates := map[string]interface{}{
		"status":           models.RefundStatusProcessing,
		"retry_count":      gorm.Expr("retry_count + ?", 1),
		"refund_order_key": gorm.Expr("order_id"),
		"updated_at":       input.Now,
	}
	if context.ManagedShop {
		updates["claim_token"] = input.Token
		updates["claimed_at"] = input.Now
		updates["claim_expires_at"] = input.ClaimExpiresAt
		updates["lifecycle_fence"] = context.Order.LifecycleFence
	}
	result := tx.Model(&models.Refund{}).
		Where("refund_id = ? AND retry_count < max_retry AND (status = ? OR (status = ? AND next_retry_at <= ?) OR (status = ? AND updated_at <= ?))", input.RefundID, models.RefundStatusPending, models.RefundStatusFailed, input.Now, models.RefundStatusProcessing, input.LeaseExpiredAt).
		Updates(updates)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

func releaseRefundAppLifecycle(tx *gorm.DB, context refundClaimContext, claimToken string) {
	if context.ManagedShop {
		_ = releaseShopAppLifecycle(tx, context.Order.AppID, claimToken)
	}
}

// retryRefund 重试单个退款
func (s *RefundRetryService) retryRefund(refund *models.Refund) error {
	// 获取关联订单
	var order models.Order
	if err := s.db.Where(refundOrderIDPredicate, refund.OrderID).First(&order).Error; err != nil {
		return s.handleRefundFailure(refund, fmt.Errorf("order not found: %w", err))
	}
	if isManagedShopOrder(&order) {
		return NewShopCardRefundService(s.db).retry(refund)
	}

	// 获取支付渠道配置
	channelIDOrCode := order.PaymentMethod
	if order.PaymentChannelID != nil && strings.TrimSpace(*order.PaymentChannelID) != "" {
		channelIDOrCode = *order.PaymentChannelID
	}
	provider, err := s.getPaymentProviderForApp(order.AppID, channelIDOrCode)
	if err != nil {
		return s.handleRefundFailure(refund, fmt.Errorf("provider not found: %w", err))
	}

	// 执行退款
	currency := strings.ToUpper(strings.TrimSpace(refund.Currency))
	if currency == "" {
		currency = strings.ToUpper(strings.TrimSpace(order.Currency))
	}
	if currency == "" {
		currency = "CNY"
	}
	amountMinor := refund.RefundAmountMinor
	if amountMinor == 0 {
		_, amountMinor, err = payment.CanonicalRefundAmount(&payment.RefundRequest{RefundAmount: refund.RefundAmount, Currency: currency})
		if err != nil {
			return s.handleRefundFailure(refund, err)
		}
	}
	totalMinor := order.TotalAmountMinor
	if totalMinor == 0 {
		_, totalMinor, _ = payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: order.TotalAmount, Currency: currency})
	}
	req := &payment.RefundRequest{
		OrderNo:          order.OrderNo,
		TradeNo:          order.PaymentNo,
		RefundNo:         refund.RefundNo,
		RefundAmount:     refund.RefundAmount,
		Currency:         currency,
		AmountMinor:      amountMinor,
		TotalAmountMinor: totalMinor,
		Reason:           refund.RefundReason,
	}

	resp, err := provider.Refund(req)
	if err != nil {
		// 退款失败
		return s.handleRefundFailure(refund, err)
	}

	// 退款成功
	return s.handleRefundSuccess(refund, resp)
}

// handleRefundFailure 处理退款失败
func (s *RefundRetryService) handleRefundFailure(refund *models.Refund, err error) error {
	if refund == nil {
		return gorm.ErrRecordNotFound
	}
	var order models.Order
	if loadErr := s.db.Select("order_id", "source", "shop_contract_version").Where(refundOrderIDPredicate, refund.OrderID).First(&order).Error; loadErr == nil && isManagedShopOrder(&order) {
		if refund.ShopOrderKey == nil {
			return ErrShopOrderStateManaged
		}
		return NewShopCardRefundService(s.db).failure(refund, err)
	}
	if guardErr := rejectManagedShopRefundByOrderID(s.db, refund.OrderID); guardErr != nil {
		return guardErr
	}
	if refund.UpdatedAt.IsZero() {
		return fmt.Errorf("refund claim timestamp is required")
	}
	message := err.Error()
	updates := map[string]interface{}{
		"status":           models.RefundStatusFailed,
		"refund_order_key": nil,
		"last_error":       message,
		"updated_at":       time.Now().UTC(),
		"claim_token":      "",
		"claimed_at":       nil,
		"claim_expires_at": nil,
	}
	var nextRetryAt *time.Time

	// 计算下次重试时间（指数退避）。处理中的 claim 失败后会转为 failed，
	// 因此这里按计数判断，而不是调用依赖当前 status 的 CanRetry。
	if refund.RetryCount < refund.MaxRetry {
		nextRetry := time.Now().UTC().Add(RefundRetryInterval * time.Duration(1<<refund.RetryCount))
		nextRetryAt = &nextRetry
		updates["next_retry_at"] = nextRetry
	} else {
		// 已达最大重试次数，不再重试 —— 这是资金类静默故障，必须告警运维
		updates["next_retry_at"] = nil
		kit.SugaredLogger.Warn("refund reached max retry count: %s", refund.RefundNo)
		alert.SendEvent("refund.exhausted", alert.LevelCritical,
			"refund_exhausted:"+refund.RefundNo,
			"退款重试耗尽，用户资金未退回",
			fmt.Sprintf("退款单 %s 已达最大重试次数（%d 次），不再自动重试，需运维介入处理", refund.RefundNo, refund.RetryCount),
			alert.Field{Key: "refund_no", Value: refund.RefundNo},
			alert.Field{Key: "order_no", Value: refund.OrderNo},
			alert.Field{Key: "amount", Value: fmt.Sprintf("%.2f", refund.RefundAmount)},
			alert.Field{Key: "last_error", Value: err.Error()},
		)
	}

	result := s.db.Model(&models.Refund{}).
		Where("refund_id = ? AND status = ? AND updated_at = ?", refund.RefundID, models.RefundStatusProcessing, refund.UpdatedAt).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("refund claim changed before failure settlement")
	}
	refund.Status = models.RefundStatusFailed
	refund.RefundOrderKey = nil
	refund.LastError = message
	refund.NextRetryAt = nextRetryAt
	refund.ClaimToken = ""
	refund.ClaimedAt = nil
	refund.ClaimExpiresAt = nil
	refund.UpdatedAt = updates["updated_at"].(time.Time)
	return nil
}

// handleRefundSuccess 处理退款成功
func (s *RefundRetryService) handleRefundSuccess(refund *models.Refund, resp *payment.RefundResponse) error {
	if refund == nil {
		return gorm.ErrRecordNotFound
	}
	var order models.Order
	if loadErr := s.db.Select("order_id", "source", "shop_contract_version").Where(refundOrderIDPredicate, refund.OrderID).First(&order).Error; loadErr == nil && isManagedShopOrder(&order) {
		if refund.ShopOrderKey == nil {
			return ErrShopOrderStateManaged
		}
		return NewShopCardRefundService(s.db).success(refund, resp, "system", "system", "cron")
	}
	if guardErr := rejectManagedShopRefundByOrderID(s.db, refund.OrderID); guardErr != nil {
		return guardErr
	}
	current, err := s.loadRefundForSuccess(refund.RefundID, refund.UpdatedAt)
	if err != nil {
		return err
	}
	if current == nil {
		return nil
	}
	refund = current
	now := time.Now()

	updates := map[string]interface{}{
		"status":           models.RefundStatusSuccess,
		"third_party_no":   resp.RefundTradeNo,
		"completed_at":     now,
		"last_error":       "",
		"next_retry_at":    nil,
		"refund_order_key": refund.OrderID,
	}

	completedOrder, err := s.completeRefundSuccess(refund, updates, now)
	if err != nil {
		return err
	}

	refund.Status = models.RefundStatusSuccess
	refund.ThirdPartyNo = resp.RefundTradeNo
	refund.CompletedAt = &now
	refund.LastError = ""
	refund.NextRetryAt = nil
	NewOrderService(s.db).ClearOrderStatsCache(completedOrder.AppID)

	kit.SugaredLogger.Info("refund completed: %s", refund.RefundNo)
	return nil
}

func (s *RefundRetryService) loadRefundForSuccess(refundID string, expectedUpdatedAt time.Time) (*models.Refund, error) {
	var current models.Refund
	if err := s.db.Where(refundIDPredicate, refundID).First(&current).Error; err != nil {
		return nil, err
	}
	if current.Status == models.RefundStatusSuccess {
		return nil, nil
	}
	if current.Status != models.RefundStatusProcessing {
		return nil, fmt.Errorf("refund is not processing: %s", current.Status)
	}
	if expectedUpdatedAt.IsZero() || !current.UpdatedAt.Equal(expectedUpdatedAt) {
		return nil, fmt.Errorf("refund claim changed before success settlement")
	}
	return &current, nil
}

func (s *RefundRetryService) completeRefundSuccess(refund *models.Refund, updates map[string]interface{}, now time.Time) (*models.Order, error) {
	var order models.Order
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where(refundOrderIDPredicate, refund.OrderID).First(&order).Error; err != nil {
			return err
		}

		beforeStatus := order.Status
		if beforeStatus != models.OrderStatusRefunding {
			return fmt.Errorf("order is not refunding: %s", beforeStatus)
		}
		if err := markRefundSuccess(tx, refund, updates, now); err != nil {
			return err
		}
		if err := markOrderRefunded(tx, order.OrderID, now); err != nil {
			return err
		}

		return models.CreateOrderAuditLogWithStatusChange(models.OrderAuditLogInput{
			DB: tx, Order: &order, Action: models.OrderAuditRefundCompleted,
			Detail: fmt.Sprintf("退款成功，金额: %.2f", refund.RefundAmount), BeforeStatus: beforeStatus,
			AfterStatus: models.OrderStatusRefunded, OperatorID: "system", OperatorName: "系统",
			OperatorType: "system", Source: "cron",
		})
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func markRefundSuccess(tx *gorm.DB, refund *models.Refund, updates map[string]interface{}, now time.Time) error {
	if refund == nil || refund.UpdatedAt.IsZero() {
		return fmt.Errorf("refund claim timestamp is required")
	}
	query := tx.Model(&models.Refund{}).
		Where("refund_id = ? AND status = ? AND updated_at = ?", refund.RefundID, models.RefundStatusProcessing, refund.UpdatedAt)
	if refund.ClaimToken != "" {
		query = query.Where("claim_token = ? AND claim_expires_at > ?", refund.ClaimToken, now)
		updates["claim_token"] = ""
		updates["claimed_at"] = nil
		updates["claim_expires_at"] = nil
	}
	result := query.
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("refund status changed before completion")
	}
	return nil
}

func markOrderRefunded(tx *gorm.DB, orderID string, now time.Time) error {
	result := tx.Model(&models.Order{}).
		Where(refundOrderStatusPredicate, orderID, models.OrderStatusRefunding).
		Updates(map[string]interface{}{
			"status":      models.OrderStatusRefunded,
			"refunded_at": now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("order status changed before refund completion")
	}
	return nil
}

// getPaymentProviderForApp 获取订单应用所属管理员的支付提供商。
func (s *RefundRetryService) getPaymentProviderForApp(appID, channelCode string) (payment.Provider, error) {
	var appOwner struct {
		UserID string `gorm:"column:user_id"`
	}
	if err := s.db.Table((models.App{}).TableName()).Select("user_id").Where("app_id = ?", appID).Take(&appOwner).Error; err != nil {
		return nil, fmt.Errorf("refund application not found: %s", appID)
	}

	var channel models.PaymentChannel
	if err := s.db.Where("id = ? AND user_id = ? AND status = ?", channelCode, appOwner.UserID, models.PaymentChannelStatusActive).First(&channel).Error; err != nil {
		var channels []models.PaymentChannel
		if fallbackErr := s.db.Where("user_id = ? AND code = ? AND status = ?", appOwner.UserID, channelCode, models.PaymentChannelStatusActive).
			Limit(2).Find(&channels).Error; fallbackErr != nil || len(channels) != 1 {
			return nil, fmt.Errorf("payment channel not found: %s", channelCode)
		}
		channel = channels[0]
	}

	providerCode, config, err := paymentProviderConfigFromChannel(&channel)
	if err != nil {
		return nil, err
	}

	return payment.Get(providerCode, config)
}

func paymentProviderConfigFromChannel(channel *models.PaymentChannel) (string, payment.ChannelConfig, error) {
	if channel == nil {
		return "", nil, fmt.Errorf("payment channel missing")
	}

	switch channel.Code {
	case "alipay":
		if strings.TrimSpace(channel.Config) == "" {
			return "", nil, fmt.Errorf("payment channel config missing: %s", channel.Code)
		}
		config := &payment.AlipayConfig{}
		if err := decodePaymentChannelConfig(channel.Config, config); err != nil {
			return "", nil, err
		}
		return "alipay", config, nil
	case "wxpay", "wechat":
		if strings.TrimSpace(channel.Config) == "" {
			return "", nil, fmt.Errorf("payment channel config missing: %s", channel.Code)
		}
		config := &payment.WxpayConfig{}
		if err := decodePaymentChannelConfig(channel.Config, config); err != nil {
			return "", nil, err
		}
		return "wxpay", config, nil
	default:
		return "", nil, fmt.Errorf("unsupported payment channel: %s", channel.Code)
	}
}

func decodePaymentChannelConfig(configJSON string, config payment.ChannelConfig) error {
	if err := json.Unmarshal([]byte(configJSON), config); err != nil {
		return fmt.Errorf("payment channel config parse failed: %w", err)
	}
	if err := config.Validate(); err != nil {
		return fmt.Errorf("payment channel config invalid: %w", err)
	}
	return nil
}

// RequestRefund admits an order into the refund workflow and creates its
// pending refund record atomically. No channel call is made here.
func (s *RefundRetryService) RequestRefund(orderID string, amount float64, reason, applicantID string) (*models.Refund, error) {
	var order models.Order
	if err := s.db.Select("order_id", "source", "shop_contract_version").Where(refundOrderIDPredicate, orderID).First(&order).Error; err == nil && isManagedShopOrder(&order) {
		return NewShopCardRefundService(s.db).request(shopRefundRequestInput{
			orderID:     orderID,
			amount:      RefundRequestAmountInput{Amount: amount, AmountSet: amount != 0},
			reason:      reason,
			applicantID: applicantID,
		})
	}
	return s.requestRefundLegacy(orderID, amount, reason, applicantID)
}

// RequestRefundCanonical is the explicit integer-minor-unit entry point used
// by the public-shop refund API. Legacy callers remain float-compatible.
func (s *RefundRetryService) RequestRefundCanonical(orderID, currency string, amountMinor int64, reason, applicantID string) (*models.Refund, error) {
	return s.RequestRefundCanonicalWithAmount(orderID, RefundRequestAmountInput{
		Currency:       currency,
		AmountMinor:    amountMinor,
		AmountMinorSet: true,
	}, reason, applicantID)
}

// RefundRequestAmountInput preserves whether each amount representation was
// supplied so omitted values cannot be mistaken for an explicit zero.
type RefundRequestAmountInput struct {
	Currency       string
	AmountMinor    int64
	AmountMinorSet bool
	Amount         float64
	AmountSet      bool
}

// RequestRefundCanonicalWithAmount preserves whether each amount representation
// was supplied so omitted values cannot be mistaken for an explicit zero.
func (s *RefundRetryService) RequestRefundCanonicalWithAmount(orderID string, amountInput RefundRequestAmountInput, reason, applicantID string) (*models.Refund, error) {
	var order models.Order
	if err := s.db.Select("order_id", "source", "shop_contract_version").Where(refundOrderIDPredicate, orderID).First(&order).Error; err == nil && isManagedShopOrder(&order) {
		return NewShopCardRefundService(s.db).request(shopRefundRequestInput{
			orderID:     orderID,
			amount:      amountInput,
			reason:      reason,
			applicantID: applicantID,
		})
	}
	if amountInput.AmountSet {
		return s.RequestRefund(orderID, amountInput.Amount, reason, applicantID)
	}
	return s.RequestRefund(orderID, float64(amountInput.AmountMinor)/100, reason, applicantID)
}

func (s *RefundRetryService) requestRefundLegacy(orderID string, amount float64, reason, applicantID string) (*models.Refund, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, fmt.Errorf("refund reason is required")
	}
	var created *models.Refund
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		created, err = s.createRefundRequestInTransaction(tx, orderID, amount, reason, applicantID)
		return err
	})
	if err != nil {
		return nil, err
	}
	NewOrderService(s.db).ClearOrderStatsCache(created.AppID)
	return created, nil
}

func (s *RefundRetryService) createRefundRequestInTransaction(tx *gorm.DB, orderID string, amount float64, reason, applicantID string) (*models.Refund, error) {
	order, err := loadRefundRequestOrder(tx, orderID)
	if err != nil {
		return nil, err
	}
	if isManagedShopOrder(order) {
		return nil, ErrShopOrderStateManaged
	}
	amount, err = validateRefundRequest(tx, order, amount)
	if err != nil {
		return nil, err
	}

	key := order.OrderID
	currency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if currency == "" {
		currency = "CNY"
	}
	_, amountMinor, err := payment.CanonicalRefundAmount(&payment.RefundRequest{RefundAmount: amount, Currency: currency})
	if err != nil {
		return nil, err
	}
	created := &models.Refund{
		OrderID:           order.OrderID,
		OrderNo:           order.OrderNo,
		AppID:             order.AppID,
		RefundNo:          generateRefundNo(),
		RefundAmount:      amount,
		Currency:          currency,
		RefundAmountMinor: amountMinor,
		RefundReason:      reason,
		RefundMethod:      order.PaymentMethod,
		Status:            models.RefundStatusPending,
		MaxRetry:          3,
		ApplicantID:       applicantID,
		RefundOrderKey:    &key,
	}
	if err := tx.Create(created).Error; err != nil {
		return nil, err
	}
	if result := tx.Model(&models.Order{}).
		Where(refundOrderStatusPredicate, order.OrderID, order.Status).
		Updates(map[string]interface{}{"status": models.OrderStatusRefunding}); result.Error != nil {
		return nil, result.Error
	} else if result.RowsAffected == 0 {
		return nil, ErrOrderStatusChanged
	}
	if err := models.CreateOrderAuditLogWithStatusChange(models.OrderAuditLogInput{
		DB: tx, Order: order, Action: models.OrderAuditRefundRequested,
		Detail: fmt.Sprintf("申请退款，金额: %.2f，原因: %s", amount, reason), BeforeStatus: order.Status,
		AfterStatus: models.OrderStatusRefunding, OperatorID: applicantID, OperatorType: "admin", Source: "api",
	}); err != nil {
		return nil, err
	}
	return created, nil
}

func loadRefundRequestOrder(tx *gorm.DB, orderID string) (*models.Order, error) {
	var reference models.Order
	if err := tx.Select("order_id", "app_id").Where(refundOrderIDPredicate, orderID).First(&reference).Error; err != nil {
		return nil, err
	}
	var app models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("app_id = ?", reference.AppID).First(&app).Error; err != nil {
		return nil, err
	}
	if !app.MarketAllowRefund {
		return nil, ErrRefundNotAllowed
	}
	if app.LifecycleState != "active" {
		return nil, ErrRefundNotEligible
	}
	var order models.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(refundOrderIDPredicate, orderID).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

func validateRefundRequest(tx *gorm.DB, order *models.Order, amount float64) (float64, error) {
	var existing models.Refund
	result := tx.Where("order_id = ? AND status <> ?", order.OrderID, models.RefundStatusCancelled).
		Order("created_at DESC").First(&existing)
	if result.Error == nil {
		return 0, fmt.Errorf("%w: %s", ErrRefundAlreadyExists, existing.RefundID)
	}
	if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return 0, result.Error
	}
	if !isRefundRequestEligible(order.Status) {
		return 0, ErrRefundNotEligible
	}
	if amount <= 0 {
		amount = order.TotalAmount
	}
	if amount <= 0 || amount > order.TotalAmount+0.0000001 {
		return 0, fmt.Errorf("%w: must be greater than zero and no more than order total", ErrRefundAmountInvalid)
	}
	return amount, nil
}

func isRefundRequestEligible(status string) bool {
	switch status {
	case models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted:
		return true
	default:
		return false
	}
}

// ManualReconcileRefund closes a refund using explicit external settlement
// evidence. It is intentionally separate from the generic order status API.
func (s *RefundRetryService) ManualReconcileRefund(refundID, externalReference, reason, operatorID string) (*models.Refund, error) {
	return s.manualReconcileRefund("", refundID, externalReference, reason, operatorID)
}

// ManualReconcileOrderRefund is the order-scoped variant used by the admin
// route so a refund ID cannot be replayed against another order URL.
func (s *RefundRetryService) ManualReconcileOrderRefund(orderID, refundID, externalReference, reason, operatorID string) (*models.Refund, error) {
	return s.manualReconcileRefund(orderID, refundID, externalReference, reason, operatorID)
}

func (s *RefundRetryService) manualReconcileRefund(orderID, refundID, externalReference, reason, operatorID string) (*models.Refund, error) {
	externalReference = strings.TrimSpace(externalReference)
	reason = strings.TrimSpace(reason)
	if externalReference == "" || reason == "" {
		return nil, ErrRefundEvidenceRequired
	}
	var completed *models.Refund
	shopRefundCompleted := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var reconcileErr error
		completed, shopRefundCompleted, reconcileErr = s.reconcileManualRefundInTransaction(tx, orderID, refundID, externalReference, reason, operatorID)
		return reconcileErr
	})
	if err != nil {
		return nil, err
	}
	if completed != nil {
		NewOrderService(s.db).ClearOrderStatsCache(completed.AppID)
	}
	if shopRefundCompleted {
		if err := PublishShopOrderEvent(s.db, SystemWebhookEventShopRefunded, &models.Order{AppID: completed.AppID, OrderID: completed.OrderID}, models.OrderStatusRefunded); err != nil {
			return completed, err
		}
	}
	return completed, nil
}

func (s *RefundRetryService) reconcileManualRefundInTransaction(tx *gorm.DB, orderID, refundID, externalReference, reason, operatorID string) (*models.Refund, bool, error) {
	refund, order, err := loadManualReconciliationContext(tx, orderID, refundID)
	if err != nil {
		return nil, false, err
	}
	if isManagedShopOrder(order) {
		if refund.ShopOrderKey == nil {
			return nil, false, ErrShopOrderStateManaged
		}
		wasSuccess := refund.Status == models.RefundStatusSuccess
		completed, reconcileErr := NewShopCardRefundService(tx).reconcile(refund, order, externalReference, reason, operatorID)
		return completed, reconcileErr == nil && !wasSuccess && completed != nil, reconcileErr
	}
	settled, err := resolveSettledManualRefund(refund, externalReference)
	if err != nil || settled != nil {
		return settled, false, err
	}
	if err := validateManualReconciliationEligibility(refund, order); err != nil {
		return nil, false, err
	}
	completed, err := settleManualRefund(tx, refund, order, externalReference, reason, operatorID)
	return completed, false, err
}

func loadManualReconciliationContext(tx *gorm.DB, orderID, refundID string) (*models.Refund, *models.Order, error) {
	var refund models.Refund
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(refundIDPredicate, refundID).First(&refund).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrRefundRecordRequired
		}
		return nil, nil, err
	}
	if orderID != "" && refund.OrderID != orderID {
		return nil, nil, ErrRefundRecordRequired
	}
	var order models.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(refundOrderIDPredicate, refund.OrderID).First(&order).Error; err != nil {
		return nil, nil, err
	}
	return &refund, &order, nil
}

func resolveSettledManualRefund(refund *models.Refund, externalReference string) (*models.Refund, error) {
	if refund.Status != models.RefundStatusSuccess {
		return nil, nil
	}
	if refund.ThirdPartyNo != externalReference {
		return nil, ErrRefundAlreadySettled
	}
	completed := *refund
	return &completed, nil
}

func validateManualReconciliationEligibility(refund *models.Refund, order *models.Order) error {
	if refund.Status == models.RefundStatusCancelled {
		return ErrRefundNotEligible
	}
	if !isManualReconciliationOrderEligible(order.Status) {
		return ErrRefundNotEligible
	}
	return nil
}

func isManualReconciliationOrderEligible(status string) bool {
	switch status {
	case models.OrderStatusRefunding, models.OrderStatusRefunded, models.OrderStatusRefundFailed:
		return true
	default:
		return false
	}
}

func settleManualRefund(tx *gorm.DB, refund *models.Refund, order *models.Order, externalReference, reason, operatorID string) (*models.Refund, error) {
	now := time.Now()
	key := order.OrderID
	updates := manualRefundSettlementUpdates(externalReference, reason, operatorID, key, now)
	if err := markManualRefundSettled(tx, refund.RefundID, updates); err != nil {
		return nil, err
	}
	if err := markManualReconciliationOrder(tx, order, now); err != nil {
		return nil, err
	}
	if err := createManualRefundAudit(tx, order, externalReference, reason, operatorID); err != nil {
		return nil, err
	}
	if err := resolveManualRefundCase(tx, order.OrderID, refund.RefundID, externalReference, reason, operatorID, now); err != nil {
		return nil, err
	}
	return buildSettledManualRefund(refund, externalReference, reason, operatorID, key, now), nil
}

func manualRefundSettlementUpdates(externalReference, reason, operatorID, orderKey string, now time.Time) map[string]interface{} {
	return map[string]interface{}{
		"status":             models.RefundStatusSuccess,
		"third_party_no":     externalReference,
		"third_party_status": "manual_reconciled",
		"completed_at":       now,
		"last_error":         "",
		"next_retry_at":      nil,
		"refund_order_key":   orderKey,
		"approver_id":        operatorID,
		"approved_at":        now,
		"approval_remark":    reason,
	}
}

func markManualRefundSettled(tx *gorm.DB, refundID string, updates map[string]interface{}) error {
	result := tx.Model(&models.Refund{}).
		Where(refundIDStatusInPredicate, refundID, []string{models.RefundStatusPending, models.RefundStatusProcessing, models.RefundStatusFailed}).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrRefundAlreadySettled
	}
	return nil
}

func markManualReconciliationOrder(tx *gorm.DB, order *models.Order, now time.Time) error {
	if order.Status == models.OrderStatusRefunded {
		return nil
	}
	result := tx.Model(&models.Order{}).
		Where("order_id = ? AND status IN ?", order.OrderID, []string{models.OrderStatusRefunding, models.OrderStatusRefundFailed}).
		Updates(map[string]interface{}{"status": models.OrderStatusRefunded, "refunded_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrOrderStatusChanged
	}
	return nil
}

func createManualRefundAudit(tx *gorm.DB, order *models.Order, externalReference, reason, operatorID string) error {
	return models.CreateOrderAuditLogWithStatusChange(models.OrderAuditLogInput{
		DB: tx, Order: order, Action: models.OrderAuditRefundCompleted,
		Detail:       fmt.Sprintf("人工退款对账完成，外部参考: %s，原因: %s", externalReference, reason),
		BeforeStatus: order.Status, AfterStatus: models.OrderStatusRefunded, OperatorID: operatorID,
		OperatorType: "admin", Source: "manual_reconciliation",
	})
}

func resolveManualRefundCase(tx *gorm.DB, orderID, refundID, externalReference, reason, operatorID string, now time.Time) error {
	return tx.Model(&models.RefundReconciliationCase{}).
		Where(refundOrderStatusPredicate, orderID, models.RefundReconciliationStatusPending).
		Updates(map[string]interface{}{
			"status":             models.RefundReconciliationStatusResolved,
			"refund_id":          refundID,
			"external_reference": externalReference,
			"resolution_reason":  reason,
			"resolved_by":        operatorID,
			"resolved_at":        now,
		}).Error
}

func buildSettledManualRefund(refund *models.Refund, externalReference, reason, operatorID, orderKey string, now time.Time) *models.Refund {
	completed := *refund
	completed.Status = models.RefundStatusSuccess
	completed.ThirdPartyNo = externalReference
	completed.ThirdPartyStatus = "manual_reconciled"
	completed.CompletedAt = &now
	completed.ApproverID = operatorID
	completed.ApprovedAt = &now
	completed.ApprovalRemark = reason
	completed.RefundOrderKey = &orderKey
	return &completed
}

// generateRefundNo 生成退款单号
func generateRefundNo() string {
	return "REF" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))
}

// ManualRetryRefund 手动重试退款。
func (s *RefundRetryService) ManualRetryRefund(refundID string) error {
	var refund models.Refund
	if err := s.db.Where(refundIDPredicate, refundID).First(&refund).Error; err != nil {
		return err
	}
	var order models.Order
	if err := s.db.Select("order_id", "source", "shop_contract_version").Where(refundOrderIDPredicate, refund.OrderID).First(&order).Error; err == nil && isManagedShopOrder(&order) {
		return s.retryManagedShopRefund(&refund, &order)
	}
	if err := rejectManagedShopRefundByOrderID(s.db, refund.OrderID); err != nil {
		return err
	}
	return s.retryLegacyRefund(&refund)
}

func (s *RefundRetryService) retryManagedShopRefund(refund *models.Refund, order *models.Order) error {
	if err := validateManagedShopRefundRetry(s.db, refund, order); err != nil {
		return err
	}
	now := time.Now().UTC()
	return s.db.Transaction(func(tx *gorm.DB) error {
		return resetManagedShopRefundRetry(tx, refund, order, now)
	})
}

func validateManagedShopRefundRetry(db *gorm.DB, refund *models.Refund, order *models.Order) error {
	if refund.ShopOrderKey == nil {
		return ErrShopOrderStateManaged
	}
	if refund.Status == models.RefundStatusSuccess {
		return fmt.Errorf("refund already completed")
	}
	if refund.Status == models.RefundStatusCancelled {
		return fmt.Errorf("refund already cancelled")
	}
	if refund.Status == models.RefundStatusProcessing && refund.ClaimToken != "" && refund.ClaimExpiresAt != nil && refund.ClaimExpiresAt.After(time.Now().UTC()) {
		return ErrShopRefundBusy
	}
	return NewShopCardRefundService(db).validateReady(db, order, refund)
}

func resetManagedShopRefundRetry(tx *gorm.DB, refund *models.Refund, order *models.Order, now time.Time) error {
	updates := map[string]interface{}{"status": models.RefundStatusFailed, "retry_count": 0, "next_retry_at": now, "last_error": "", "refund_order_key": order.OrderID, "shop_order_key": order.OrderID, "claim_token": "", "claimed_at": nil, "claim_expires_at": nil}
	result := tx.Model(&models.Refund{}).Where(refundIDStatusInPredicate, refund.RefundID, []string{models.RefundStatusFailed, models.RefundStatusPending, models.RefundStatusProcessing}).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrRefundAlreadySettled
	}
	if err := releaseShopAppLifecycle(tx, order.AppID, refund.ClaimToken); err != nil {
		return err
	}
	if order.Status == models.OrderStatusRefundFailed {
		return tx.Model(&models.Order{}).Where("order_id = ? AND status = ?", order.OrderID, models.OrderStatusRefundFailed).Update("status", models.OrderStatusRefunding).Error
	}
	return nil
}

func (s *RefundRetryService) retryLegacyRefund(refund *models.Refund) error {
	if refund.Status == models.RefundStatusSuccess {
		return fmt.Errorf("refund already completed")
	}

	if refund.Status == models.RefundStatusCancelled {
		return fmt.Errorf("refund already cancelled")
	}

	// 重置重试计数，允许立即重试
	refund.RetryCount = 0
	refund.Status = models.RefundStatusFailed
	refund.RefundOrderKey = nil
	now := time.Now()
	refund.NextRetryAt = &now

	return s.db.Save(refund).Error
}

// CancelRefund 取消退款。
func (s *RefundRetryService) CancelRefund(refundID, reason string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var refund models.Refund
		if err := tx.Where(refundIDPredicate, refundID).First(&refund).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		var order models.Order
		if err := tx.Select("order_id", "source", "shop_contract_version").Where(refundOrderIDPredicate, refund.OrderID).First(&order).Error; err == nil && isManagedShopOrder(&order) {
			if refund.ShopOrderKey == nil {
				return ErrShopOrderStateManaged
			}
			return ErrRefundEvidenceRequired
		}
		if err := rejectManagedShopRefundByRefundID(tx, refundID); err != nil {
			return err
		}
		return tx.Model(&models.Refund{}).
			Where(refundIDStatusInPredicate, refundID, []string{models.RefundStatusPending, models.RefundStatusFailed}).
			Updates(map[string]interface{}{
				"status":           models.RefundStatusCancelled,
				"refund_order_key": nil,
				"last_error":       reason,
				"next_retry_at":    nil,
			}).Error
	})
}

func rejectManagedShopRefundByRefundID(db *gorm.DB, refundID string) error {
	var refund models.Refund
	if err := db.Select("order_id").Where(refundIDPredicate, refundID).First(&refund).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	return rejectManagedShopRefundByOrderID(db, refund.OrderID)
}

func rejectManagedShopRefundByOrderID(db *gorm.DB, orderID string) error {
	var order models.Order
	if err := db.Select("order_id", "source", "shop_contract_version").Where(refundOrderIDPredicate, orderID).First(&order).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if isManagedShopOrder(&order) {
		return ErrShopOrderStateManaged
	}
	return nil
}
