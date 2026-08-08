package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/payment"

	"gorm.io/gorm"
)

const paymentCallbackLoopbackHost = "127.0.0.1"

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
	if err := s.db.Where("id = ? AND status = ?", idOrCode, models.PaymentChannelStatusActive).First(&channel).Error; err == nil {
		return &channel, nil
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

// ResolvePaymentChannel returns the immutable channel identity used by a
// callback route. The caller may then pass the ID into shop confirmation.
func (s *PaymentCallbackService) ResolvePaymentChannel(idOrCode string) (*models.PaymentChannel, error) {
	return s.resolveActivePaymentChannel(idOrCode)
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
	if order.ShopContractVersion <= 0 {
		return s.HandlePaymentSuccess(notification)
	}
	disposition := notification.Disposition
	if disposition == "" {
		disposition = payment.QueryDispositionForStatus(notification.Status)
	}
	_, err = NewShopPaymentConfirmationService(s.db).ConfirmPaid(context.Background(), ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: normalizeShopPaymentProvider(providerCode), PaymentChannelID: channelID,
		ChannelScope: channelID, TradeNo: notification.TradeNo, Currency: notification.Currency,
		AmountMinor: notification.AmountMinor, PaidAt: paymentTimeValue(notification.PaidAt),
		Disposition: disposition,
	})
	return err
}

func paymentTimeValue(value *time.Time) time.Time {
	if value == nil {
		return time.Now().UTC()
	}
	return value.UTC()
}

// HandlePaymentSuccess 处理支付成功通知。
func (s *PaymentCallbackService) HandlePaymentSuccess(notification *payment.PaymentNotification) error {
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

func (s *PaymentCallbackService) executePaymentSuccessTransaction(order *models.Order, notification *payment.PaymentNotification, paidAt *time.Time, autoDeliver bool) (bool, error) {
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	processed, err := s.processPaymentSuccessTransaction(tx, order, notification, order.Status, paidAt, autoDeliver)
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
	if order.Status != models.OrderStatusPending {
		return false, nil
	}
	if order.Source == "shop" && strings.TrimSpace(notification.TradeNo) == "" {
		return false, nil
	}
	if order.Source == "shop" {
		expectedMinor, err := expectedShopOrderMinor(order)
		if err != nil {
			return false, err
		}
		actualMinor := notification.AmountMinor
		if actualMinor == 0 {
			_, actualMinor, err = payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: notification.Amount})
			if err != nil {
				return false, nil
			}
		}
		currency := strings.ToUpper(strings.TrimSpace(notification.Currency))
		if currency == "" {
			currency = "CNY"
		}
		if currency != "CNY" || actualMinor != expectedMinor {
			logPaymentCallbackWarn("shop payment canonical amount mismatch: order=%s expected_minor=%d actual_minor=%d currency=%s", order.OrderNo, expectedMinor, actualMinor, currency)
			return false, nil
		}
	}
	if order.Source != "shop" {
		expectedMinor, err := expectedShopOrderMinor(order)
		if err == nil {
			actualMinor := notification.AmountMinor
			if actualMinor == 0 {
				_, actualMinor, err = payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: notification.Amount})
			}
			if err != nil || actualMinor != expectedMinor {
				logPaymentCallbackWarn("payment amount mismatch: order=%s expected_minor=%d actual_minor=%d", order.OrderNo, expectedMinor, actualMinor)
				return false, nil
			}
		}
	}
	var existingCount int64
	if err := s.db.Model(&models.Order{}).
		Where("payment_no = ? AND order_no <> ? AND status <> ?", notification.TradeNo, order.OrderNo, models.OrderStatusCancelled).
		Count(&existingCount).Error; err != nil {
		return false, err
	}
	if existingCount > 0 {
		logPaymentCallbackWarn("payment trade number already used: order=%s, trade_no=%s",
			order.OrderNo, notification.TradeNo)
		return false, nil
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
	if err := s.rechargeUserFromOrder(tx, order); err != nil {
		logPaymentCallbackError("auto deliver failed: %v", err)
		return true, nil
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
