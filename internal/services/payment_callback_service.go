/******************************************************************************
 *  File: internal/services/payment_callback_service.go
 *  Description: Business service for payment / service, providing PaymentCallbackService and related types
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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/payment"

	"gorm.io/gorm"
)

const paymentCallbackLoopbackHost = "127.0.0.1"

var ErrPaymentTradeNumberConflict = errors.New("payment trade number already belongs to another order")

// PaymentCallbackService 管理支付回调相关 DB 访问。
type PaymentCallbackService struct {
	db *gorm.DB
}

// NewPaymentCallbackService 创建支付回调服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewPaymentCallbackService(db ...*gorm.DB) *PaymentCallbackService {
	selectedDB := selectServiceDB(db...)
	return &PaymentCallbackService{db: selectedDB}
}

// GetAlipayChannelConfig 获取支付宝渠道配置。支持 ID 或 code 查询。
func (s *PaymentCallbackService) GetAlipayChannelConfig(idOrCode string) (*payment.AlipayConfig, error) {
	channel, err := s.resolveActivePaymentChannel(idOrCode)
	if err != nil {
		return nil, err
	}

	config := &payment.AlipayConfig{}
	if channel.Config != "" {
		if err := json.Unmarshal([]byte(channel.Config), config); err != nil {
			logPaymentCallbackError("failed to parse alipay config: %v", err)
			return nil, err
		}
	}

	return config, nil
}

// GetWxpayChannelConfig 获取微信支付渠道配置。支持 ID 或 code 查询。
func (s *PaymentCallbackService) GetWxpayChannelConfig(idOrCode string) (*payment.WxpayConfig, error) {
	channel, err := s.resolveActivePaymentChannel(idOrCode)
	if err != nil {
		return nil, err
	}

	config := &payment.WxpayConfig{}
	if channel.Config != "" {
		if err := json.Unmarshal([]byte(channel.Config), config); err != nil {
			logPaymentCallbackError("failed to parse wxpay config: %v", err)
			return nil, err
		}
	}

	return config, nil
}

func (s *PaymentCallbackService) resolveActivePaymentChannel(idOrCode string) (*models.PaymentChannel, error) {
	var channel models.PaymentChannel
	idErr := s.db.Where("id = ? AND status = ?", idOrCode, models.PaymentChannelStatusActive).First(&channel).Error
	if idErr == nil {
		return &channel, nil
	}
	if !errors.Is(idErr, gorm.ErrRecordNotFound) {
		return nil, idErr
	}
	var channels []models.PaymentChannel
	if err := s.db.Where("code = ? AND status = ?", idOrCode, models.PaymentChannelStatusActive).
		Order("sort_order ASC, created_at DESC").Limit(2).Find(&channels).Error; err != nil || len(channels) != 1 {
		if err != nil {
			return nil, err
		}
		return nil, gorm.ErrRecordNotFound
	}
	return &channels[0], nil
}

// ResolvePaymentCallbackChannels returns the provider configurations that may
// verify a callback. Contract shop orders are resolved from their immutable
// encrypted channel snapshot; historical orders retain the active-channel
// compatibility path. When the provider cannot reveal an order number before
// verification (for example, encrypted WeChat notifications), snapshots
// matching the callback route are returned as bounded candidates.
func (s *PaymentCallbackService) ResolvePaymentCallbackChannels(orderNo, idOrCode, providerCode string) ([]models.PaymentChannel, error) {
	route := strings.TrimSpace(idOrCode)
	providerCode = normalizeShopPaymentProvider(providerCode)
	if route == "" || providerCode == "" {
		return nil, gorm.ErrRecordNotFound
	}
	// Normalize a public channel code to its persisted channel ID before
	// looking up immutable order snapshots. Snapshots store the ID, while
	// callback routes may legally use either form.
	if active, err := s.resolveActivePaymentChannel(route); err == nil && active != nil {
		route = active.ID
	}

	if orderNo = strings.TrimSpace(orderNo); orderNo != "" {
		return s.resolvePaymentCallbackOrderChannel(orderNo, route, providerCode)
	}
	return s.resolvePaymentCallbackWithoutOrder(route, providerCode)
}

func (s *PaymentCallbackService) resolvePaymentCallbackOrderChannel(orderNo, route, providerCode string) ([]models.PaymentChannel, error) {
	order, err := s.findPaymentOrder(orderNo)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Providers that expose the merchant order number must not fan out over
		// unrelated shop snapshots when that untrusted number is unknown.
		return s.resolveActivePaymentCallbackChannel(route)
	}
	if err != nil {
		return nil, err
	}
	if order.ShopContractVersion > 0 {
		channel, snapshotErr := shopPaymentCallbackChannelFromSnapshot(order, providerCode, route)
		if snapshotErr != nil {
			return nil, snapshotErr
		}
		return []models.PaymentChannel{*channel}, nil
	}
	return s.resolveActivePaymentCallbackChannel(route)
}

func (s *PaymentCallbackService) resolvePaymentCallbackWithoutOrder(route, providerCode string) ([]models.PaymentChannel, error) {
	if providerCode != "wxpay" {
		return s.resolveActivePaymentCallbackChannel(route)
	}

	// Some providers encrypt the merchant order number in the notification.
	// Try persisted snapshots first so a disabled/deleted live channel does not
	// prevent verification of an already-created shop order.
	active, activeErr := s.resolveActivePaymentChannel(route)
	snapshotLimit := paymentCallbackProviderCandidateLimit
	if activeErr == nil {
		// Keep the live compatibility candidate inside the same hard limit.
		snapshotLimit--
	}
	candidates, err := s.shopPaymentCallbackSnapshotCandidates(route, providerCode, snapshotLimit)
	if err != nil {
		return nil, err
	}
	if activeErr == nil {
		candidates = appendUniquePaymentCallbackChannel(candidates, *active)
	}
	if len(candidates) > 0 {
		return candidates, nil
	}
	if activeErr != nil {
		return nil, activeErr
	}
	return nil, gorm.ErrRecordNotFound
}

func (s *PaymentCallbackService) resolveActivePaymentCallbackChannel(route string) ([]models.PaymentChannel, error) {
	channel, err := s.resolveActivePaymentChannel(route)
	if err != nil {
		return nil, err
	}
	return []models.PaymentChannel{*channel}, nil
}

// BindVerifiedPaymentCallbackChannel verifies that the provider configuration
// which authenticated an encrypted callback is the exact configuration bound
// to the now-trusted merchant order number.
func (s *PaymentCallbackService) BindVerifiedPaymentCallbackChannel(orderNo, route, providerCode string, verified *models.PaymentChannel) (*models.PaymentChannel, error) {
	orderNo = strings.TrimSpace(orderNo)
	route = strings.TrimSpace(route)
	providerCode = normalizeShopPaymentProvider(providerCode)
	if orderNo == "" || route == "" || providerCode == "" || verified == nil {
		return nil, ErrShopPaymentEvidenceInvalid
	}

	order, err := s.findPaymentOrder(orderNo)
	if err != nil {
		return nil, err
	}
	var expected *models.PaymentChannel
	if order.ShopContractVersion > 0 {
		expected, err = shopPaymentCallbackChannelFromSnapshot(order, providerCode, route)
	} else {
		expected, err = s.resolveActivePaymentChannel(route)
	}
	if err != nil {
		return nil, err
	}
	if expected.ID != verified.ID || normalizeShopPaymentProvider(expected.Code) != normalizeShopPaymentProvider(verified.Code) ||
		expected.Config != verified.Config {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	if order.Source == "shop" && order.ShopContractVersion <= 0 {
		if normalizeShopPaymentProvider(order.PaymentMethod) != providerCode ||
			order.PaymentChannelID == nil || strings.TrimSpace(*order.PaymentChannelID) != expected.ID {
			return nil, ErrShopPaymentEvidenceInvalid
		}
	}
	return expected, nil
}

const paymentCallbackProviderCandidateLimit = 32

type paymentCallbackSnapshotOrder struct {
	models.Order
	CallbackSnapshotRank int `gorm:"column:callback_snapshot_rank"`
}

func (s *PaymentCallbackService) shopPaymentCallbackSnapshotCandidates(route, providerCode string, limit int) ([]models.PaymentChannel, error) {
	if limit <= 0 {
		return nil, nil
	}

	// Rank one representative order per immutable fingerprint before applying
	// the cap. Limiting raw orders would let a busy new key version evict every
	// older version even though an old encrypted WeChat callback still needs it.
	ranked := s.db.Model(&models.Order{}).
		Select("orders.*, ROW_NUMBER() OVER (PARTITION BY payment_channel_snapshot_fingerprint ORDER BY created_at DESC, order_id DESC) AS callback_snapshot_rank").
		Where(
			"source = ? AND shop_contract_version > 0 AND payment_channel_snapshot_encrypted <> '' AND payment_channel_snapshot_fingerprint <> '' AND payment_channel_id = ? AND payment_provider = ?",
			"shop", route, providerCode,
		)
	var orders []paymentCallbackSnapshotOrder
	if err := s.db.Table("(?) AS ranked_payment_callback_orders", ranked).
		Where("callback_snapshot_rank = ?", 1).
		Order("created_at DESC, order_id DESC").
		Limit(limit).
		Scan(&orders).Error; err != nil {
		return nil, err
	}

	channels := make([]models.PaymentChannel, 0, len(orders))
	for index := range orders {
		channel, err := shopPaymentCallbackChannelFromSnapshot(&orders[index].Order, providerCode, route)
		if err != nil || channel == nil {
			continue
		}
		channels = appendUniquePaymentCallbackChannel(channels, *channel)
	}
	return channels, nil
}

func appendUniquePaymentCallbackChannel(channels []models.PaymentChannel, candidate models.PaymentChannel) []models.PaymentChannel {
	for _, existing := range channels {
		if existing.ID == candidate.ID && normalizeShopPaymentProvider(existing.Code) == normalizeShopPaymentProvider(candidate.Code) &&
			existing.Config == candidate.Config {
			return channels
		}
	}
	return append(channels, candidate)
}

func shopPaymentCallbackChannelFromSnapshot(order *models.Order, providerCode, route string) (*models.PaymentChannel, error) {
	if order == nil || order.Source != "shop" || order.ShopContractVersion <= 0 || strings.TrimSpace(order.PaymentChannelSnapshotEncrypted) == "" ||
		strings.TrimSpace(order.PaymentChannelSnapshotFingerprint) == "" || order.PaymentChannelID == nil {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	plaintext, err := kit.DecryptShopSecret(order.PaymentChannelSnapshotEncrypted, shopPaymentSnapshotDomain)
	if err != nil {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	var snapshot shopPaymentChannelSnapshot
	if err := json.Unmarshal([]byte(plaintext), &snapshot); err != nil {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	canonicalSnapshot, err := json.Marshal(snapshot)
	if err != nil {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	fingerprint := sha256.Sum256(canonicalSnapshot)
	if !kit.ConstantTimeStringEqual(strings.ToLower(strings.TrimSpace(order.PaymentChannelSnapshotFingerprint)), hex.EncodeToString(fingerprint[:])) {
		return nil, ErrShopPaymentEvidenceInvalid
	}

	snapshot.ID = strings.TrimSpace(snapshot.ID)
	snapshot.Code = strings.TrimSpace(snapshot.Code)
	if snapshot.ID == "" || snapshot.Code == "" || strings.TrimSpace(*order.PaymentChannelID) != snapshot.ID ||
		normalizeShopPaymentProvider(snapshot.Code) != providerCode || strings.TrimSpace(order.PaymentProvider) == "" ||
		normalizeShopPaymentProvider(order.PaymentProvider) != providerCode {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	if route != snapshot.ID && route != snapshot.Code {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	return &models.PaymentChannel{
		ID: snapshot.ID, Code: snapshot.Code, Name: snapshot.Name, Type: snapshot.Type,
		Config: snapshot.Config, Status: models.PaymentChannelStatusActive,
	}, nil
}

// HandlePaymentSuccessWithProvider preserves provider and channel evidence for
// the guarded shop confirmation path. Historical non-contract orders retain
// the existing compatibility handler.
func (s *PaymentCallbackService) HandlePaymentSuccessWithProvider(notification *payment.PaymentNotification, providerCode, channelID string) error {
	if notification == nil {
		return ErrShopPaymentEvidenceInvalid
	}
	order, err := s.findPaymentOrder(notification.OrderNo)
	if err != nil {
		return err
	}
	if order.ShopContractVersion <= 0 && order.Source != "shop" {
		return s.HandlePaymentSuccess(notification)
	}
	providerCode = normalizeShopPaymentProvider(providerCode)
	channelID = strings.TrimSpace(channelID)
	if providerCode == "" || channelID == "" {
		return ErrShopPaymentEvidenceInvalid
	}
	if order.ShopContractVersion <= 0 {
		if normalizeShopPaymentProvider(order.PaymentMethod) != providerCode ||
			order.PaymentChannelID == nil || strings.TrimSpace(*order.PaymentChannelID) != channelID ||
			(strings.TrimSpace(order.PaymentProvider) != "" && normalizeShopPaymentProvider(order.PaymentProvider) != providerCode) {
			return ErrShopPaymentEvidenceInvalid
		}
	}
	disposition := notification.Disposition
	if disposition == "" {
		disposition = payment.QueryDispositionForStatus(notification.Status)
	}
	receivedAt := time.Now().UTC()
	_, err = NewShopPaymentConfirmationService(s.db).ConfirmPaid(context.Background(), ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: providerCode, PaymentChannelID: channelID,
		ChannelScope: channelID, TradeNo: notification.TradeNo, Currency: notification.Currency,
		AmountMinor: notification.AmountMinor, PaidAt: paymentTimeValue(notification.PaidAt),
		ReceivedAt: receivedAt, Disposition: disposition,
		AllowLatePayment:        order.ShopContractVersion > 0 && notification.PaidAt != nil,
		AllowReceivedAtFallback: notification.PaidAt == nil,
		VerifiedBy:              "payment_callback",
	})
	return err
}

func paymentTimeValue(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return value.UTC()
}

// HandlePaymentSuccess 处理支付成功通知。
func (s *PaymentCallbackService) HandlePaymentSuccess(notification *payment.PaymentNotification) error {
	if notification == nil {
		return ErrShopPaymentEvidenceInvalid
	}
	order, err := s.findPaymentOrder(notification.OrderNo)
	if err != nil {
		return err
	}
	if order.ShopContractVersion > 0 {
		return ErrShopPaymentEvidenceInvalid
	}

	shouldProcess, err := s.shouldProcessPaymentSuccess(notification, order)
	if err != nil || !shouldProcess {
		return s.handleRejectedPaymentSuccess(order, err)
	}

	paidAt := paymentCallbackPaidAt(notification)
	autoDeliver := s.shouldAutoDeliverPaymentOrder(order)
	processed, err := s.executePaymentSuccessTransaction(order, notification, paidAt, autoDeliver)
	if err != nil {
		return err
	}
	if !processed {
		return nil
	}

	s.finalizePaymentSuccess(order, notification, autoDeliver)
	return nil
}

func (s *PaymentCallbackService) findPaymentOrder(orderNo string) (*models.Order, error) {
	var order models.Order
	if err := s.db.Where("order_no = ?", orderNo).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

func (s *PaymentCallbackService) handleRejectedPaymentSuccess(order *models.Order, processingErr error) error {
	if processingErr != nil || order.Source != "shop" || order.Status == models.OrderStatusPending {
		return processingErr
	}
	released, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).HasReleasedReservation(order.OrderID)
	if err != nil {
		return err
	}
	if !released {
		return nil
	}
	return s.writeRejectedPaymentCallbackAudit(order, "支付成功回调已拒绝：订单不再持有有效的支付限额预占")
}

func paymentCallbackPaidAt(notification *payment.PaymentNotification) *time.Time {
	if notification.PaidAt != nil {
		return notification.PaidAt
	}
	now := time.Now()
	return &now
}

func (s *PaymentCallbackService) executePaymentSuccessTransaction(order *models.Order, notification *payment.PaymentNotification, paidAt *time.Time, autoDeliver bool) (processed bool, err error) {
	tx := s.db.Begin()
	if tx.Error != nil {
		return false, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			processed = false
			err = fmt.Errorf("payment success transaction panicked: %v", r)
		}
	}()

	processed, err = s.processPaymentSuccessTransaction(tx, order, notification, order.Status, paidAt, autoDeliver)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, ErrPaymentLimitReservationUnavailable) && order.Source == "shop" {
			return false, s.writeRejectedPaymentCallbackAudit(order, "支付成功回调已拒绝：支付限额预占不存在或已失效")
		}
		return false, err
	}
	if !processed {
		tx.Rollback()
		return false, nil
	}
	if err := tx.Commit().Error; err != nil {
		return false, err
	}
	return true, nil
}

func (s *PaymentCallbackService) finalizePaymentSuccess(order *models.Order, notification *payment.PaymentNotification, autoDeliver bool) {
	NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	if autoDeliver && order.Status == models.OrderStatusDelivered && order.UserID != "" {
		refreshSessionAuthUserCache(s.db, order.AppID, order.UserID)
	}
	if autoDeliver && order.Source != "shop" && order.Status == models.OrderStatusPaid {
		var fulfillment models.OrderFulfillment
		if err := s.db.Where("order_id = ?", order.OrderID).First(&fulfillment).Error; err == nil &&
			(fulfillment.Status == models.OrderFulfillmentStatusFailed || fulfillment.Status == models.OrderFulfillmentStatusManualReview) {
			alert.SendEvent("payment.fulfillment_failed", alert.LevelCritical,
				"payment_fulfillment_failed:"+order.OrderNo, "支付订单履约失败",
				"自动充值失败，订单已支付但权益尚未发放",
				alert.Field{Key: "order_no", Value: order.OrderNo}, alert.Field{Key: "app_id", Value: order.AppID})
		}
	}

	logPaymentCallbackInfo("payment success: order_no=%s, trade_no=%s, amount=%.2f, auto_deliver=%v",
		order.OrderNo, notification.TradeNo, notification.Amount, autoDeliver)
	_ = NewSystemWebhookService(s.db).PublishBusinessEvent(NewSystemWebhookBusinessEvent(
		SystemWebhookEventPaymentSucceeded, order.OrderID, "支付成功", "订单支付已确认",
		map[string]string{"app_id": order.AppID, "order_id": order.OrderID, "order_no": order.OrderNo, "amount": fmt.Sprintf("%.2f", notification.Amount), "status": order.Status},
	))
}

func (s *PaymentCallbackService) processPaymentSuccessTransaction(tx *gorm.DB, order *models.Order, notification *payment.PaymentNotification, beforeStatus string, paidAt *time.Time, autoDeliver bool) (bool, error) {
	if order.Source == "shop" {
		settled, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).SettleReservation(tx, order, *paidAt)
		if err != nil || !settled {
			return false, err
		}
	}

	updated, err := s.markPaymentOrderPaid(tx, order, notification.TradeNo, paidAt)
	if err != nil || !updated {
		return updated, err
	}

	if err := s.writePaymentAuditLog(tx, order, beforeStatus, notification); err != nil {
		return false, err
	}
	if !autoDeliver || order.UserID == "" {
		return true, nil
	}
	return s.autoDeliverPaymentOrder(tx, order)
}

func (s *PaymentCallbackService) writeRejectedPaymentCallbackAudit(order *models.Order, detail string) error {
	var existingCount int64
	if err := s.db.Model(&models.OrderAuditLog{}).
		Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditPaymentRejected).
		Count(&existingCount).Error; err != nil {
		return err
	}
	if existingCount > 0 {
		return nil
	}
	return s.db.Create(&models.OrderAuditLog{
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		Action:       models.OrderAuditPaymentRejected,
		Detail:       detail,
		BeforeStatus: order.Status,
		AfterStatus:  order.Status,
		OperatorID:   "system",
		OperatorName: "支付回调",
		OperatorType: "callback",
		Source:       "payment_callback",
		IP:           paymentCallbackLoopbackHost,
		AppID:        order.AppID,
	}).Error
}

func (s *PaymentCallbackService) shouldProcessPaymentSuccess(notification *payment.PaymentNotification, order *models.Order) (bool, error) {
	if !canProcessPaymentNotification(order, notification) {
		return false, nil
	}
	amountMatches, err := paymentCallbackAmountMatches(order, notification)
	if err != nil || !amountMatches {
		return amountMatches, err
	}
	return s.paymentTradeNumberAvailable(order, notification)
}

func canProcessPaymentNotification(order *models.Order, notification *payment.PaymentNotification) bool {
	return order.Status == models.OrderStatusPending &&
		(order.Source != "shop" || strings.TrimSpace(notification.TradeNo) != "")
}

func paymentCallbackAmountMatches(order *models.Order, notification *payment.PaymentNotification) (bool, error) {
	if order.Source == "shop" {
		return shopPaymentCallbackAmountMatches(order, notification)
	}
	return legacyPaymentCallbackAmountMatches(order, notification)
}

func shopPaymentCallbackAmountMatches(order *models.Order, notification *payment.PaymentNotification) (bool, error) {
	expectedMinor, err := expectedShopOrderMinor(order)
	if err != nil {
		return false, err
	}
	actualMinor, err := paymentCallbackMinorAmount(notification)
	if err != nil {
		return false, nil
	}
	currency := strings.ToUpper(strings.TrimSpace(notification.Currency))
	if currency == "" {
		currency = "CNY"
	}
	if currency != "CNY" || actualMinor != expectedMinor {
		logPaymentCallbackWarn("shop payment canonical amount mismatch: order=%s expected_minor=%d actual_minor=%d currency=%s", order.OrderNo, expectedMinor, actualMinor, currency)
		return false, nil
	}
	return true, nil
}

func legacyPaymentCallbackAmountMatches(order *models.Order, notification *payment.PaymentNotification) (bool, error) {
	expectedMinor, err := expectedShopOrderMinor(order)
	if err != nil {
		return true, nil
	}
	actualMinor, err := paymentCallbackMinorAmount(notification)
	if err != nil || actualMinor != expectedMinor {
		logPaymentCallbackWarn("payment amount mismatch: order=%s expected_minor=%d actual_minor=%d", order.OrderNo, expectedMinor, actualMinor)
		return false, nil
	}
	return true, nil
}

func paymentCallbackMinorAmount(notification *payment.PaymentNotification) (int64, error) {
	if notification.AmountMinor != 0 {
		return notification.AmountMinor, nil
	}
	_, amountMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: notification.Amount})
	return amountMinor, err
}

func (s *PaymentCallbackService) paymentTradeNumberAvailable(order *models.Order, notification *payment.PaymentNotification) (bool, error) {
	var existingCount int64
	if err := s.db.Model(&models.Order{}).
		Where("payment_no = ? AND order_no <> ? AND status <> ?", notification.TradeNo, order.OrderNo, models.OrderStatusCancelled).
		Count(&existingCount).Error; err != nil {
		return false, err
	}
	if existingCount > 0 {
		logPaymentCallbackWarn("payment trade number already used: order=%s, trade_no=%s",
			order.OrderNo, notification.TradeNo)
		return false, ErrPaymentTradeNumberConflict
	}
	return true, nil
}

func (s *PaymentCallbackService) shouldAutoDeliverPaymentOrder(order *models.Order) bool {
	var app models.App
	return s.db.Where("app_id = ?", order.AppID).First(&app).Error == nil && app.MarketAutoDeliver
}

func (s *PaymentCallbackService) markPaymentOrderPaid(tx *gorm.DB, order *models.Order, tradeNo string, paidAt *time.Time) (bool, error) {
	if paidAt == nil {
		now := time.Now().UTC()
		paidAt = &now
	}
	paidAt = paymentTimePointer(*paidAt)
	updates := models.PaymentTimeFields(*paidAt)
	updates["status"] = models.OrderStatusPaid
	updates["payment_no"] = tradeNo
	result := tx.Model(&models.Order{}).
		Where("order_no = ? AND status = ?", order.OrderNo, models.OrderStatusPending).
		Updates(updates)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}

	order.Status = models.OrderStatusPaid
	order.PaymentNo = tradeNo
	order.PaidAt = paidAt
	paidAtUnixMS := paidAt.UTC().UnixMilli()
	order.PaidAtUnixMS = &paidAtUnixMS
	if err := consumePromotionUsageReservation(tx, order, *paidAt); err != nil {
		return false, err
	}
	return true, nil
}

func paymentTimePointer(paidAt time.Time) *time.Time {
	normalized := models.NormalizePaymentTime(paidAt)
	return &normalized
}

func (s *PaymentCallbackService) writePaymentAuditLog(tx *gorm.DB, order *models.Order, beforeStatus string, notification *payment.PaymentNotification) error {
	auditLog := &models.OrderAuditLog{
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		Action:       models.OrderAuditPaid,
		Detail:       fmt.Sprintf("支付成功，交易号: %s，金额: %.2f", notification.TradeNo, notification.Amount),
		BeforeStatus: beforeStatus,
		AfterStatus:  models.OrderStatusPaid,
		OperatorID:   "system",
		OperatorName: "支付回调",
		OperatorType: "callback",
		Source:       "payment_callback",
		IP:           paymentCallbackLoopbackHost,
		AppID:        order.AppID,
	}
	return tx.Create(auditLog).Error
}

func (s *PaymentCallbackService) autoDeliverPaymentOrder(tx *gorm.DB, order *models.Order) (bool, error) {
	// Isolate balance mutation from the payment fact transaction. If the
	// ledger insert fails after the user update, the nested transaction/savepoint
	// rolls the partial balance change back while leaving room to persist the
	// paid order's durable fulfillment failure below.
	if err := tx.Transaction(func(rechargeTx *gorm.DB) error {
		return s.rechargeUserFromOrder(rechargeTx, order)
	}); err != nil {
		logPaymentCallbackError("auto deliver failed: %v", err)
		if order.Source == "shop" {
			return false, err
		}
		if recordErr := s.recordPaymentFulfillmentFailure(tx, order, err); recordErr != nil {
			return false, recordErr
		}
		return true, nil
	}
	if order.Source != "shop" {
		if err := s.clearPaymentFulfillmentFailure(tx, order); err != nil {
			return false, err
		}
	}

	deliveredAt := time.Now()
	result := tx.Model(&models.Order{}).
		Where("order_no = ? AND status = ?", order.OrderNo, models.OrderStatusPaid).
		Updates(map[string]interface{}{
			"status":       models.OrderStatusDelivered,
			"delivered_at": deliveredAt,
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}
	order.Status = models.OrderStatusDelivered
	order.DeliveredAt = &deliveredAt

	deliverLog := &models.OrderAuditLog{
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		Action:       models.OrderAuditDelivered,
		Detail:       fmt.Sprintf("自动发货：时长 +%d 天，点数 +%d", order.TimeValue, order.PointsValue),
		BeforeStatus: models.OrderStatusPaid,
		AfterStatus:  models.OrderStatusDelivered,
		OperatorID:   "system",
		OperatorName: "自动发货",
		OperatorType: "system",
		Source:       "auto_deliver",
		IP:           paymentCallbackLoopbackHost,
		AppID:        order.AppID,
	}
	if err := tx.Create(deliverLog).Error; err != nil {
		return false, err
	}

	logPaymentCallbackInfo("order auto delivered: order_no=%s, user_id=%s, time=%d, points=%d",
		order.OrderNo, order.UserID, order.TimeValue, order.PointsValue)
	return true, nil
}

func (s *PaymentCallbackService) rechargeUserFromOrder(tx *gorm.DB, order *models.Order) error {
	var user models.LicenseUser
	if err := tx.Where("user_id = ?", order.UserID).First(&user).Error; err != nil {
		return err
	}

	beforeTime := user.BalanceTime
	beforePoints := user.BalancePoints
	afterTime := beforeTime + order.TimeValue
	afterPoints := beforePoints + order.PointsValue
	if _, _, err := NormalizeProductEntitlements(order.ProductType, order.IsPermanent, order.IsUnlimitedPoints, order.TimeValue, order.PointsValue); err != nil {
		return err
	}

	updates := map[string]interface{}{
		"balance_time":   gorm.Expr("balance_time + ?", order.TimeValue),
		"balance_points": gorm.Expr("balance_points + ?", order.PointsValue),
	}
	if order.IsPermanent {
		updates["is_permanent"] = true
		if user.Status == models.UserStatusExpired {
			updates["status"] = models.UserStatusActive
		}
	}
	if order.IsUnlimitedPoints {
		updates["is_unlimited_points"] = true
		if user.Status == models.UserStatusExpired {
			updates["status"] = models.UserStatusActive
		}
	}
	if err := tx.Model(&user).Updates(updates).Error; err != nil {
		return err
	}

	balanceLog := models.BalanceLog{
		UserID:        user.UserID,
		AppID:         order.AppID,
		LicenseUserID: user.UserID,
		Username:      user.Username,
		Type:          models.BalanceLogTypeRecharge,
		TimeChange:    order.TimeValue,
		PointsChange:  order.PointsValue,
		BeforeTime:    beforeTime,
		BeforePoints:  beforePoints,
		AfterTime:     afterTime,
		AfterPoints:   afterPoints,
		RelatedType:   "order",
		RelatedID:     order.OrderID,
		Remark:        "订单自动充值",
	}
	return tx.Create(&balanceLog).Error
}

func logPaymentCallbackError(template string, args ...interface{}) {
	if kit.SugaredLogger != nil {
		kit.SugaredLogger.Errorf(template, args...)
	}
}

func logPaymentCallbackWarn(template string, args ...interface{}) {
	if kit.SugaredLogger != nil {
		kit.SugaredLogger.Warnf(template, args...)
	}
}

func logPaymentCallbackInfo(template string, args ...interface{}) {
	if kit.SugaredLogger != nil {
		kit.SugaredLogger.Infof(template, args...)
	}
}
