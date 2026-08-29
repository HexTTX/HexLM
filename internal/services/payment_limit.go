/******************************************************************************
 *  File: internal/services/payment_limit.go
 *  Description: Business service for payment / rate limit, providing PaymentLimitConfig and related types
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
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 支付限额相关错误
var (
	ErrAmountTooSmall                      = errors.New("支付金额低于最小限额")
	ErrAmountTooLarge                      = errors.New("支付金额超过单笔限额")
	ErrDailyLimitExceeded                  = errors.New("已超过每日支付限额")
	ErrChannelLimitExceeded                = errors.New("支付渠道已达每日限额")
	ErrPlatformLimitExceeded               = errors.New("平台已达每日限额")
	ErrPaymentChannelMissing               = errors.New("支付渠道不存在或未启用")
	ErrPaymentChannelReconciliationPending = errors.New("支付渠道历史归属待对账")
	ErrPaymentChannelInvalid               = errors.New("支付渠道限额配置无效")
	ErrPaymentAmountInvalid                = errors.New("支付金额必须精确到分")
	ErrPaymentLimitReservationUnavailable  = errors.New("支付限额预占不存在或已失效")
)

// PaymentLimitConfig 限额配置
type PaymentLimitConfig struct {
	// 单笔限额
	MinAmount float64 `json:"min_amount"` // 最小金额
	MaxAmount float64 `json:"max_amount"` // 最大金额 (0 表示不限)

	// 用户每日限额
	UserDailyLimit float64 `json:"user_daily_limit"` // 用户每日限额 (0 表示不限)

	// 渠道每日限额
	ChannelDailyLimit float64 `json:"channel_daily_limit"` // 渠道每日限额 (0 表示不限)

	// 平台每日限额
	PlatformDailyLimit float64 `json:"platform_daily_limit"` // 平台每日限额 (0 表示不限)
}

// DefaultPaymentLimitConfig 默认限额配置
var DefaultPaymentLimitConfig = PaymentLimitConfig{
	MinAmount:          1,      // 最小 1 元
	MaxAmount:          50000,  // 最大 50000 元
	UserDailyLimit:     100000, // 用户每日 10 万元
	ChannelDailyLimit:  500000, // 渠道每日 50 万元
	PlatformDailyLimit: 0,      // 平台不限
}

// PaymentLimitService 支付限额服务
type PaymentLimitService struct {
	config PaymentLimitConfig
	db     *gorm.DB
}

type paymentLimitScope struct {
	scopeType string
	scopeKey  string
	limit     Amount
}

const paymentLimitOrderIDPredicate = "order_id = ?"

// NewPaymentLimitService 创建限额服务
func NewPaymentLimitService(config PaymentLimitConfig, db ...*gorm.DB) *PaymentLimitService {
	return &PaymentLimitService{config: config, db: selectServiceDB(db...)}
}

// ReserveCheckout records every enabled daily-limit commitment in the caller's
// transaction. The order must be created in that same transaction so a failed
// condition update rolls back stock, promotion, order, and buckets together.
func (s *PaymentLimitService) ReserveCheckout(tx *gorm.DB, order *models.Order, channel *models.PaymentChannel, now time.Time) error {
	if err := validateCheckoutReservationInputs(tx, order, channel); err != nil {
		return err
	}
	if order.PaymentChannelID == nil {
		channelID := channel.ID
		order.PaymentChannelID = &channelID
	}
	if err := s.ensureNoPendingChannelReconciliation(tx, channel.UserID, channel.Code, now); err != nil {
		return err
	}

	amount, err := paymentLimitAmountFromYuan(order.TotalAmount)
	if err != nil {
		return err
	}
	if err := s.validateCheckoutAmount(channel, amount); err != nil {
		return err
	}

	businessDate := biztime.ToBizDateStr(now)
	scopes, err := s.checkoutReservationScopes(order, channel)
	if err != nil {
		return err
	}
	return s.persistCheckoutReservation(tx, order, businessDate, scopes, amount, now)
}

func validateCheckoutReservationInputs(tx *gorm.DB, order *models.Order, channel *models.PaymentChannel) error {
	if tx == nil {
		return errors.New("payment limit reservation requires a transaction")
	}
	if order == nil || order.OrderID == "" || order.OrderNo == "" {
		return errors.New("payment limit reservation requires a persisted order identity")
	}
	if channel == nil || channel.Status != models.PaymentChannelStatusActive {
		return ErrPaymentChannelMissing
	}
	if strings.TrimSpace(channel.ID) == "" {
		return ErrPaymentChannelMissing
	}
	if order.PaymentChannelID != nil && strings.TrimSpace(*order.PaymentChannelID) != channel.ID {
		return ErrPaymentChannelMissing
	}
	return nil
}

func (s *PaymentLimitService) persistCheckoutReservation(tx *gorm.DB, order *models.Order, businessDate string, scopes []paymentLimitScope, amount Amount, now time.Time) error {
	for _, scope := range scopes {
		if err := s.reserveScope(tx, businessDate, scope, amount, now); err != nil {
			return err
		}
	}

	reservation := models.PaymentLimitReservation{
		OrderID:          order.OrderID,
		OrderNo:          order.OrderNo,
		BusinessDate:     businessDate,
		BuyerScopeKey:    paymentLimitScopeKey(scopes, models.PaymentLimitScopeBuyer),
		ChannelScopeKey:  paymentLimitScopeKey(scopes, models.PaymentLimitScopeChannel),
		PlatformScopeKey: paymentLimitScopeKey(scopes, models.PaymentLimitScopePlatform),
		AmountFen:        amount.Fen(),
		Status:           models.PaymentLimitReservationStatusReserved,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	return tx.Create(&reservation).Error
}

// SettleReservation transfers a specific order's commitment into settled
// totals. A bucket cannot authorize a callback unless its own reservation is
// still reserved.
func (s *PaymentLimitService) SettleReservation(tx *gorm.DB, order *models.Order, now time.Time) (bool, error) {
	if tx == nil {
		return false, errors.New("payment limit settlement requires a transaction")
	}
	if order == nil || order.OrderID == "" {
		return false, ErrPaymentLimitReservationUnavailable
	}

	var reservation models.PaymentLimitReservation
	result := tx.Model(&models.PaymentLimitReservation{}).
		Where(serviceOrderIDStatusScope, order.OrderID, models.PaymentLimitReservationStatusReserved).
		Updates(map[string]interface{}{
			"status":     models.PaymentLimitReservationStatusSettled,
			"updated_at": now,
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, ErrPaymentLimitReservationUnavailable
	}
	if err := tx.Where(paymentLimitOrderIDPredicate, order.OrderID).First(&reservation).Error; err != nil {
		return false, err
	}
	if reservation.AmountFen <= 0 {
		return false, ErrPaymentLimitReservationUnavailable
	}
	for _, scope := range reservationScopes(reservation) {
		result = tx.Model(&models.PaymentLimitBucket{}).
			Where("business_date = ? AND scope_type = ? AND scope_key = ? AND reserved_amount >= ?",
				reservation.BusinessDate, scope.scopeType, scope.scopeKey, reservation.AmountFen).
			Updates(map[string]interface{}{
				"reserved_amount": gorm.Expr("reserved_amount - ?", reservation.AmountFen),
				"settled_amount":  gorm.Expr("settled_amount + ?", reservation.AmountFen),
				"updated_at":      now,
			})
		if result.Error != nil {
			return false, result.Error
		}
		if result.RowsAffected != 1 {
			return false, ErrPaymentLimitReservationUnavailable
		}
	}
	return true, nil
}

// ReleaseReservation returns an unsettled order's commitment exactly once.
// Calling it after settlement or after a previous release is intentionally a
// no-op so close and timeout paths can safely share the operation.
func (s *PaymentLimitService) ReleaseReservation(tx *gorm.DB, order *models.Order, now time.Time) (bool, error) {
	if tx == nil {
		return false, errors.New("payment limit release requires a transaction")
	}
	if order == nil || order.OrderID == "" {
		return false, nil
	}

	var reservation models.PaymentLimitReservation
	result := tx.Model(&models.PaymentLimitReservation{}).
		Where(serviceOrderIDStatusScope, order.OrderID, models.PaymentLimitReservationStatusReserved).
		Updates(map[string]interface{}{
			"status":     models.PaymentLimitReservationStatusReleased,
			"updated_at": now,
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}
	if err := tx.Where(paymentLimitOrderIDPredicate, order.OrderID).First(&reservation).Error; err != nil {
		return false, err
	}
	for _, scope := range reservationScopes(reservation) {
		result = tx.Model(&models.PaymentLimitBucket{}).
			Where("business_date = ? AND scope_type = ? AND scope_key = ? AND reserved_amount >= ?",
				reservation.BusinessDate, scope.scopeType, scope.scopeKey, reservation.AmountFen).
			Updates(map[string]interface{}{
				"reserved_amount": gorm.Expr("reserved_amount - ?", reservation.AmountFen),
				"updated_at":      now,
			})
		if result.Error != nil {
			return false, result.Error
		}
		if result.RowsAffected != 1 {
			return false, ErrPaymentLimitReservationUnavailable
		}
	}
	return true, nil
}

func (s *PaymentLimitService) HasReleasedReservation(orderID string) (bool, error) {
	var count int64
	err := s.db.Model(&models.PaymentLimitReservation{}).
		Where("order_id = ? AND status IN ?", orderID, []string{
			models.PaymentLimitReservationStatusReleased,
			models.PaymentLimitReservationStatusBlocked,
		}).
		Count(&count).Error
	return count > 0, err
}

// RebuildCurrentBusinessDayReservations restores the durable commitment facts
// for public-shop orders that existed before the reservation migration. Orders
// that cannot be assigned safely remain blocked instead of being guessed into
// an arbitrary channel or allowing an automatic payment settlement.
func (s *PaymentLimitService) RebuildCurrentBusinessDayReservations(now time.Time) error {
	businessDate := biztime.ToBizDateStr(now)
	var orders []models.Order
	if err := s.db.Where("source = ? AND status IN ?", "shop", []string{
		models.OrderStatusPending,
		models.OrderStatusPaid,
		models.OrderStatusDelivered,
		models.OrderStatusCompleted,
	}).Order("created_at ASC, order_id ASC").Find(&orders).Error; err != nil {
		return err
	}

	for index := range orders {
		order := &orders[index]
		if biztime.ToBizDateStr(order.CreatedAt) != businessDate {
			continue
		}
		if err := s.rebuildOrderReservation(order, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *PaymentLimitService) rebuildOrderReservation(order *models.Order, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var existingCount int64
		if err := tx.Model(&models.PaymentLimitReservation{}).Where(paymentLimitOrderIDPredicate, order.OrderID).Count(&existingCount).Error; err != nil {
			return err
		}
		if existingCount > 0 {
			return nil
		}

		channel, err := s.rebuildPaymentChannel(tx, order)
		if err != nil {
			return s.blockRebuiltReservation(tx, order, now, "unresolved_payment_channel")
		}
		if order.Status == models.OrderStatusPending {
			reserveErr := tx.Transaction(func(nested *gorm.DB) error {
				return s.ReserveCheckout(nested, order, channel, now)
			})
			if reserveErr == nil {
				return nil
			}
			if isPaymentLimitRecoveryConflict(reserveErr) {
				return s.blockRebuiltReservation(tx, order, now, paymentLimitRecoveryReason(reserveErr))
			}
			return reserveErr
		}
		return s.rebuildSettledReservation(tx, order, channel, now)
	})
}

func (s *PaymentLimitService) rebuildPaymentChannel(tx *gorm.DB, order *models.Order) (*models.PaymentChannel, error) {
	var app models.App
	if err := tx.Select("user_id").Where(serviceAppIDScope, order.AppID).First(&app).Error; err != nil {
		return nil, err
	}

	if order.PaymentChannelID != nil && strings.TrimSpace(*order.PaymentChannelID) != "" {
		var channel models.PaymentChannel
		if err := tx.Where("id = ? AND user_id = ? AND status = ?", *order.PaymentChannelID, app.UserID, models.PaymentChannelStatusActive).
			First(&channel).Error; err != nil {
			return nil, err
		}
		return &channel, nil
	}

	var channels []models.PaymentChannel
	if err := tx.Where("code = ? AND user_id = ? AND status = ?", order.PaymentMethod, app.UserID, models.PaymentChannelStatusActive).
		Limit(2).
		Find(&channels).Error; err != nil {
		return nil, err
	}
	if len(channels) != 1 {
		return nil, ErrPaymentChannelMissing
	}
	return &channels[0], nil
}

func (s *PaymentLimitService) rebuildSettledReservation(tx *gorm.DB, order *models.Order, channel *models.PaymentChannel, now time.Time) error {
	amount, err := paymentLimitAmountFromYuan(order.TotalAmount)
	if err != nil {
		return s.blockRebuiltReservation(tx, order, now, "invalid_payment_amount")
	}
	if err := s.validateCheckoutAmount(channel, amount); err != nil {
		return s.blockRebuiltReservation(tx, order, now, paymentLimitRecoveryReason(err))
	}
	scopes, err := s.checkoutReservationScopes(order, channel)
	if err != nil {
		return s.blockRebuiltReservation(tx, order, now, paymentLimitRecoveryReason(err))
	}
	businessDate := biztime.ToBizDateStr(now)
	for _, scope := range scopes {
		if err := s.ensureReservationBucket(tx, businessDate, scope, now); err != nil {
			return err
		}
		result := tx.Model(&models.PaymentLimitBucket{}).
			Where("business_date = ? AND scope_type = ? AND scope_key = ?", businessDate, scope.scopeType, scope.scopeKey).
			Updates(map[string]interface{}{
				"settled_amount": gorm.Expr("settled_amount + ?", amount.Fen()),
				"updated_at":     now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("payment limit recovery did not update a settled bucket")
		}
	}
	return tx.Create(&models.PaymentLimitReservation{
		OrderID:          order.OrderID,
		OrderNo:          order.OrderNo,
		BusinessDate:     businessDate,
		BuyerScopeKey:    paymentLimitScopeKey(scopes, models.PaymentLimitScopeBuyer),
		ChannelScopeKey:  paymentLimitScopeKey(scopes, models.PaymentLimitScopeChannel),
		PlatformScopeKey: paymentLimitScopeKey(scopes, models.PaymentLimitScopePlatform),
		AmountFen:        amount.Fen(),
		Status:           models.PaymentLimitReservationStatusSettled,
		CreatedAt:        now,
		UpdatedAt:        now,
	}).Error
}

func (s *PaymentLimitService) blockRebuiltReservation(tx *gorm.DB, order *models.Order, now time.Time, reason string) error {
	amount, _ := paymentLimitAmountFromYuan(order.TotalAmount)
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "order_id"}},
		DoNothing: true,
	}).Create(&models.PaymentLimitReservation{
		OrderID:       order.OrderID,
		OrderNo:       order.OrderNo,
		BusinessDate:  biztime.ToBizDateStr(now),
		AmountFen:     amount.Fen(),
		Status:        models.PaymentLimitReservationStatusBlocked,
		FailureReason: reason,
		CreatedAt:     now,
		UpdatedAt:     now,
	}).Error
}

func (s *PaymentLimitService) ensureReservationBucket(tx *gorm.DB, businessDate string, scope paymentLimitScope, now time.Time) error {
	bucket := models.PaymentLimitBucket{
		BusinessDate: businessDate,
		ScopeType:    scope.scopeType,
		ScopeKey:     scope.scopeKey,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "business_date"}, {Name: "scope_type"}, {Name: "scope_key"}},
		DoNothing: true,
	}).Create(&bucket).Error
}

func isPaymentLimitRecoveryConflict(err error) bool {
	return errors.Is(err, ErrAmountTooSmall) ||
		errors.Is(err, ErrAmountTooLarge) ||
		errors.Is(err, ErrDailyLimitExceeded) ||
		errors.Is(err, ErrChannelLimitExceeded) ||
		errors.Is(err, ErrPlatformLimitExceeded) ||
		errors.Is(err, ErrPaymentChannelMissing) ||
		errors.Is(err, ErrPaymentChannelReconciliationPending) ||
		errors.Is(err, ErrPaymentChannelInvalid) ||
		errors.Is(err, ErrPaymentAmountInvalid)
}

func paymentLimitRecoveryReason(err error) string {
	switch {
	case errors.Is(err, ErrDailyLimitExceeded):
		return "buyer_daily_limit_exceeded"
	case errors.Is(err, ErrChannelLimitExceeded):
		return "channel_daily_limit_exceeded"
	case errors.Is(err, ErrPlatformLimitExceeded):
		return "platform_daily_limit_exceeded"
	case errors.Is(err, ErrPaymentChannelMissing):
		return "unresolved_payment_channel"
	case errors.Is(err, ErrPaymentChannelReconciliationPending):
		return "payment_channel_reconciliation_pending"
	case errors.Is(err, ErrPaymentAmountInvalid):
		return "invalid_payment_amount"
	default:
		return "invalid_payment_limit_configuration"
	}
}

func (s *PaymentLimitService) validateCheckoutAmount(channel *models.PaymentChannel, amount Amount) error {
	minAmount, err := paymentLimitAmountFromYuan(s.channelMinAmount(channel))
	if err != nil {
		return ErrPaymentChannelInvalid
	}
	if amount < minAmount {
		return ErrAmountTooSmall
	}
	maxAmount, err := paymentLimitAmountFromYuan(s.channelMaxAmount(channel))
	if err != nil {
		return ErrPaymentChannelInvalid
	}
	if maxAmount > 0 && amount > maxAmount {
		return ErrAmountTooLarge
	}
	return nil
}

// checkCheckoutAvailability is the read-only counterpart to ReserveCheckout.
// It lets the public channel list omit options that cannot accept the current
// server quote; ReserveCheckout remains the authoritative concurrent guard.
func (s *PaymentLimitService) checkCheckoutAvailability(channel *models.PaymentChannel, amount Amount, now time.Time) error {
	if s == nil || s.db == nil || channel == nil || channel.Status != models.PaymentChannelStatusActive || strings.TrimSpace(channel.ID) == "" {
		return ErrPaymentChannelMissing
	}
	if err := s.ensureNoPendingChannelReconciliation(s.db, channel.UserID, channel.Code, now); err != nil {
		return err
	}
	if err := s.validateCheckoutAmount(channel, amount); err != nil {
		return err
	}
	businessDate := biztime.ToBizDateStr(now)
	channelLimit, err := s.parseChannelDailyLimit(channel)
	if err != nil {
		return err
	}
	if channelLimit > 0 {
		limit, err := paymentLimitScopeLimit(channelLimit)
		if err != nil {
			return err
		}
		if err := s.checkScopeAvailability(businessDate, paymentLimitScope{models.PaymentLimitScopeChannel, channel.ID, limit}, amount); err != nil {
			return err
		}
	}
	if s.config.PlatformDailyLimit > 0 {
		limit, err := paymentLimitScopeLimit(s.config.PlatformDailyLimit)
		if err != nil {
			return err
		}
		if err := s.checkScopeAvailability(businessDate, paymentLimitScope{models.PaymentLimitScopePlatform, models.PaymentLimitPlatformScopeKey, limit}, amount); err != nil {
			return err
		}
	}
	return nil
}

func (s *PaymentLimitService) checkScopeAvailability(businessDate string, scope paymentLimitScope, amount Amount) error {
	var bucket models.PaymentLimitBucket
	err := s.db.Where("business_date = ? AND scope_type = ? AND scope_key = ?", businessDate, scope.scopeType, scope.scopeKey).First(&bucket).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	used := bucket.ReservedAmount + bucket.SettledAmount
	if used < 0 || scope.limit.Fen() < used || amount.Fen() > scope.limit.Fen()-used {
		return paymentLimitScopeExceededError(scope.scopeType)
	}
	return nil
}

func (s *PaymentLimitService) checkoutReservationScopes(order *models.Order, channel *models.PaymentChannel) ([]paymentLimitScope, error) {
	scopes := make([]paymentLimitScope, 0, 3)
	if s.config.UserDailyLimit > 0 {
		if buyerKey := paymentLimitBuyerScopeKey(order.UserID, order.Username); buyerKey != "" {
			limit, err := paymentLimitScopeLimit(s.config.UserDailyLimit)
			if err != nil {
				return nil, err
			}
			scopes = append(scopes, paymentLimitScope{models.PaymentLimitScopeBuyer, buyerKey, limit})
		}
	}

	channelLimit, err := s.parseChannelDailyLimit(channel)
	if err != nil {
		return nil, err
	}
	if channelLimit > 0 {
		limit, err := paymentLimitScopeLimit(channelLimit)
		if err != nil {
			return nil, err
		}
		scopes = append(scopes, paymentLimitScope{models.PaymentLimitScopeChannel, channel.ID, limit})
	}
	if s.config.PlatformDailyLimit > 0 {
		limit, err := paymentLimitScopeLimit(s.config.PlatformDailyLimit)
		if err != nil {
			return nil, err
		}
		scopes = append(scopes, paymentLimitScope{models.PaymentLimitScopePlatform, models.PaymentLimitPlatformScopeKey, limit})
	}
	return scopes, nil
}

func (s *PaymentLimitService) reserveScope(tx *gorm.DB, businessDate string, scope paymentLimitScope, amount Amount, now time.Time) error {
	bucket := models.PaymentLimitBucket{
		BusinessDate: businessDate,
		ScopeType:    scope.scopeType,
		ScopeKey:     scope.scopeKey,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "business_date"}, {Name: "scope_type"}, {Name: "scope_key"}},
		DoNothing: true,
	}).Create(&bucket).Error; err != nil {
		return err
	}
	result := tx.Model(&models.PaymentLimitBucket{}).
		Where("business_date = ? AND scope_type = ? AND scope_key = ? AND reserved_amount + settled_amount + ? <= ?",
			businessDate, scope.scopeType, scope.scopeKey, amount.Fen(), scope.limit.Fen()).
		Updates(map[string]interface{}{
			"reserved_amount": gorm.Expr("reserved_amount + ?", amount.Fen()),
			"updated_at":      now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return paymentLimitScopeExceededError(scope.scopeType)
	}
	return nil
}

func paymentLimitScopeLimit(yuan float64) (Amount, error) {
	amount, err := paymentLimitAmountFromYuan(yuan)
	if err != nil {
		return 0, ErrPaymentChannelInvalid
	}
	return amount, nil
}

func paymentLimitScopeExceededError(scopeType string) error {
	switch scopeType {
	case models.PaymentLimitScopeBuyer:
		return ErrDailyLimitExceeded
	case models.PaymentLimitScopeChannel:
		return ErrChannelLimitExceeded
	default:
		return ErrPlatformLimitExceeded
	}
}

func paymentLimitAmountFromYuan(yuan float64) (Amount, error) {
	if math.IsNaN(yuan) || math.IsInf(yuan, 0) || yuan < 0 {
		return 0, ErrPaymentAmountInvalid
	}
	amount := NewAmountFromYuan(yuan)
	if math.Abs(amount.Yuan()-yuan) > 0.0000001 {
		return 0, ErrPaymentAmountInvalid
	}
	return amount, nil
}

func paymentLimitBuyerScopeKey(userID, username string) string {
	if key := strings.TrimSpace(userID); key != "" {
		return "user:" + key
	}
	if key := strings.ToLower(strings.TrimSpace(username)); key != "" {
		return "username:" + key
	}
	return ""
}

func paymentLimitScopeKey(scopes []paymentLimitScope, scopeType string) string {
	for _, scope := range scopes {
		if scope.scopeType == scopeType {
			return scope.scopeKey
		}
	}
	return ""
}

func reservationScopes(reservation models.PaymentLimitReservation) []paymentLimitScope {
	scopes := make([]paymentLimitScope, 0, 3)
	if reservation.BuyerScopeKey != "" {
		scopes = append(scopes, paymentLimitScope{scopeType: models.PaymentLimitScopeBuyer, scopeKey: reservation.BuyerScopeKey})
	}
	if reservation.ChannelScopeKey != "" {
		scopes = append(scopes, paymentLimitScope{scopeType: models.PaymentLimitScopeChannel, scopeKey: reservation.ChannelScopeKey})
	}
	if reservation.PlatformScopeKey != "" {
		scopes = append(scopes, paymentLimitScope{scopeType: models.PaymentLimitScopePlatform, scopeKey: reservation.PlatformScopeKey})
	}
	return scopes
}

// CheckLimit 检查支付限额
// 返回 nil 表示通过，否则返回具体错误
func (s *PaymentLimitService) CheckLimit(userID, channelCode string, amount float64) error {
	channel, err := s.getActivePaymentChannelByCode(channelCode)
	if err != nil {
		return err
	}
	return s.CheckLimitForChannel(userID, channel, amount)
}

// CheckLimitForChannel 按指定渠道检查支付限额。
func (s *PaymentLimitService) CheckLimitForChannel(userID string, channel *models.PaymentChannel, amount float64) error {
	return s.CheckLimitForChannelAndBuyer(userID, "", channel, amount)
}

// CheckLimitForChannelAndBuyer 按指定渠道检查支付限额，buyerUsername 用于公开商城无 user_id 的订单。
func (s *PaymentLimitService) CheckLimitForChannelAndBuyer(userID, buyerUsername string, channel *models.PaymentChannel, amount float64) error { // NOSONAR: limit checks remain ordered to preserve payment admission semantics.
	if channel == nil || channel.Status != models.PaymentChannelStatusActive {
		return ErrPaymentChannelMissing
	}
	canonicalAmount, err := paymentLimitAmountFromYuan(amount)
	if err != nil {
		return err
	}
	amount = canonicalAmount.Yuan()
	if err := s.ensureNoPendingChannelReconciliation(s.db, channel.UserID, channel.Code, time.Now()); err != nil {
		return err
	}

	// 1. 检查单笔限额
	minAmount := s.channelMinAmount(channel)
	if amount < minAmount {
		return ErrAmountTooSmall
	}
	maxAmount := s.channelMaxAmount(channel)
	if maxAmount > 0 && amount > maxAmount {
		return ErrAmountTooLarge
	}

	// 2. 检查用户每日限额
	if (userID != "" || buyerUsername != "") && s.config.UserDailyLimit > 0 {
		userDaily, err := s.getBuyerDailyAmount(userID, buyerUsername)
		if err != nil {
			return err
		}
		if userDaily+amount > s.config.UserDailyLimit {
			return ErrDailyLimitExceeded
		}
	}

	// 3. 检查渠道每日限额
	channelDailyLimit, err := s.parseChannelDailyLimit(channel)
	if err != nil {
		return err
	}
	if channelDailyLimit > 0 {
		channelDaily, err := s.getChannelDailyAmount(channel.ID, channel.UserID, channel.Code)
		if err != nil {
			return err
		}
		if channelDaily+amount > channelDailyLimit {
			return ErrChannelLimitExceeded
		}
	}

	// 4. 检查平台每日限额
	if s.config.PlatformDailyLimit > 0 {
		platformDaily, err := s.getPlatformDailyAmount()
		if err != nil {
			return err
		}
		if platformDaily+amount > s.config.PlatformDailyLimit {
			return ErrPlatformLimitExceeded
		}
	}

	return nil
}

func (s *PaymentLimitService) channelMinAmount(channel *models.PaymentChannel) float64 {
	if channel.MinAmount > 0 {
		return channel.MinAmount
	}
	return s.config.MinAmount
}

func (s *PaymentLimitService) channelMaxAmount(channel *models.PaymentChannel) float64 {
	if channel.MaxAmount > 0 {
		return channel.MaxAmount
	}
	return s.config.MaxAmount
}

func (s *PaymentLimitService) getActivePaymentChannelByCode(channelCode string) (*models.PaymentChannel, error) {
	var channels []models.PaymentChannel
	if err := s.db.Where("code = ? AND status = ?", channelCode, models.PaymentChannelStatusActive).
		Order("sort_order ASC, created_at DESC").Limit(2).Find(&channels).Error; err != nil {
		return nil, ErrPaymentChannelMissing
	}
	if len(channels) != 1 {
		return nil, ErrPaymentChannelMissing
	}
	return &channels[0], nil
}

func (s *PaymentLimitService) parseChannelDailyLimit(channel *models.PaymentChannel) (float64, error) {
	if channel.Config == "" {
		return s.config.ChannelDailyLimit, nil
	}

	var config map[string]interface{}
	if err := json.Unmarshal([]byte(channel.Config), &config); err != nil {
		return 0, fmt.Errorf("%w: channel_daily_limit", ErrPaymentChannelInvalid)
	}

	raw, ok := config["channel_daily_limit"]
	if !ok || raw == nil {
		return s.config.ChannelDailyLimit, nil
	}

	var limit float64
	switch value := raw.(type) {
	case float64:
		limit = value
	case int:
		limit = float64(value)
	case string:
		if value == "" {
			return s.config.ChannelDailyLimit, nil
		}
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return 0, fmt.Errorf("%w: channel_daily_limit", ErrPaymentChannelInvalid)
		}
		limit = parsed
	default:
		return 0, fmt.Errorf("%w: channel_daily_limit", ErrPaymentChannelInvalid)
	}

	if limit < 0 {
		return 0, fmt.Errorf("%w: channel_daily_limit", ErrPaymentChannelInvalid)
	}
	if limit == 0 {
		return s.config.ChannelDailyLimit, nil
	}
	return limit, nil
}

// getUserDailyAmount 获取用户当日已支付金额
func (s *PaymentLimitService) getUserDailyAmount(userID string) (float64, error) {
	return s.getBuyerDailyAmount(userID, "")
}

func (s *PaymentLimitService) getBuyerDailyAmount(userID, username string) (float64, error) {
	var total float64
	startMS, endMS := paymentLimitBusinessDayUnixRange(time.Now())

	query := s.db.Model(&models.Order{}).
		Where("status IN ? AND paid_at_unix_ms >= ? AND paid_at_unix_ms < ?",
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startMS, endMS)
	if userID != "" && username != "" {
		query = query.Where("(user_id = ? OR username = ?)", userID, username)
	} else if userID != "" {
		query = query.Where(serviceUserIDScope, userID)
	} else if username != "" {
		query = query.Where("username = ?", username)
	} else {
		return 0, nil
	}

	err := query.
		Select(serviceSumTotalAmountExpression).
		Scan(&total).Error

	return total, err
}

// getChannelDailyAmount 获取渠道当日已支付金额
func (s *PaymentLimitService) getChannelDailyAmount(channelID, channelOwner, channelCode string) (float64, error) {
	now := time.Now()
	if err := s.ensureNoPendingChannelReconciliation(s.db, channelOwner, channelCode, now); err != nil {
		return 0, err
	}
	var total float64
	startMS, endMS := paymentLimitBusinessDayUnixRange(now)

	err := s.db.Model(&models.Order{}).
		Where("payment_channel_id = ? AND status IN ? AND paid_at_unix_ms >= ? AND paid_at_unix_ms < ?",
			channelID,
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startMS, endMS).
		Select(serviceSumTotalAmountExpression).
		Scan(&total).Error

	return total, err
}

func (s *PaymentLimitService) ensureNoPendingChannelReconciliation(db *gorm.DB, channelOwner, channelCode string, now time.Time) error {
	if db == nil || channelOwner == "" || channelCode == "" {
		return nil
	}
	startMS, endMS := paymentLimitBusinessDayUnixRange(now)
	var count int64
	if db.Migrator().HasTable(&models.PaymentChannelReconciliationCase{}) {
		query := db.Model(&models.PaymentChannelReconciliationCase{}).
			Joins("JOIN orders ON orders.order_id = payment_channel_reconciliation_cases.order_id").
			Joins("JOIN apps ON apps.app_id = orders.app_id").
			Where("payment_channel_reconciliation_cases.status = ? AND apps.user_id = ? AND orders.payment_method = ? AND orders.status IN ?",
				models.PaymentChannelReconciliationStatusPending,
				channelOwner,
				channelCode,
				[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted})
		if db.Migrator().HasColumn(&models.Order{}, "paid_at_unix_ms") {
			query = query.Where("(orders.paid_at_unix_ms IS NULL OR (orders.paid_at_unix_ms >= ? AND orders.paid_at_unix_ms < ?))", startMS, endMS)
		}
		if err := query.Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrPaymentChannelReconciliationPending
		}
	}

	if db.Migrator().HasTable(&models.OrderPaidTimeReconciliationCase{}) {
		count = 0
		err := db.Model(&models.OrderPaidTimeReconciliationCase{}).
			Joins("JOIN orders ON orders.order_id = order_paid_time_reconciliation_cases.order_id").
			Joins("JOIN apps ON apps.app_id = orders.app_id").
			Where("order_paid_time_reconciliation_cases.status = ? AND apps.user_id = ? AND orders.payment_method = ? AND orders.status IN ?",
				models.OrderPaidTimeReconciliationStatusPending,
				channelOwner,
				channelCode,
				[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted}).
			Count(&count).Error
		if err != nil {
			return err
		}
		if count > 0 {
			return ErrPaymentChannelReconciliationPending
		}
	}
	return nil
}

// getPlatformDailyAmount 获取平台当日已支付金额
func (s *PaymentLimitService) getPlatformDailyAmount() (float64, error) {
	var total float64
	startMS, endMS := paymentLimitBusinessDayUnixRange(time.Now())

	err := s.db.Model(&models.Order{}).
		Where("status IN ? AND paid_at_unix_ms >= ? AND paid_at_unix_ms < ?",
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startMS, endMS).
		Select(serviceSumTotalAmountExpression).
		Scan(&total).Error

	return total, err
}

// GetUserDailyStats 获取用户当日支付统计
func (s *PaymentLimitService) GetUserDailyStats(userID string) (count int, amount float64, err error) {
	startMS, endMS := paymentLimitBusinessDayUnixRange(time.Now())

	var stats struct {
		Count  int
		Amount float64
	}

	err = s.db.Model(&models.Order{}).
		Where("user_id = ? AND status IN ? AND paid_at_unix_ms >= ? AND paid_at_unix_ms < ?",
			userID,
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startMS, endMS).
		Select("COUNT(*) as count, COALESCE(SUM(total_amount), 0) as amount").
		Scan(&stats).Error

	return stats.Count, stats.Amount, err
}

func paymentLimitBusinessDayUnixRange(now time.Time) (int64, int64) {
	start := biztime.GetBizDayStart(now)
	return start.UnixMilli(), start.AddDate(0, 0, 1).UnixMilli()
}

// GetLimitInfo 获取限额信息（用于前端展示）
func (s *PaymentLimitService) GetLimitInfo(userID, channelCode string) map[string]interface{} {
	channel, channelErr := s.getActivePaymentChannelByCode(channelCode)
	minAmount := s.config.MinAmount
	maxAmount := s.config.MaxAmount
	if channelErr == nil {
		minAmount = s.channelMinAmount(channel)
		maxAmount = s.channelMaxAmount(channel)
	}
	info := map[string]interface{}{
		"min_amount": minAmount,
		"max_amount": maxAmount,
	}

	// 用户当日已支付
	if s.config.UserDailyLimit > 0 {
		userDaily, _ := s.getUserDailyAmount(userID)
		info["user_daily_used"] = userDaily
		info["user_daily_limit"] = s.config.UserDailyLimit
		info["user_daily_remaining"] = max(0, s.config.UserDailyLimit-userDaily)
	}

	// 渠道当日已支付
	channelDailyLimit, _ := s.getChannelDailyLimit(channelCode)
	if channelErr == nil && channelDailyLimit > 0 {
		channelDaily, _ := s.getChannelDailyAmount(channel.ID, channel.UserID, channel.Code)
		info["channel_daily_used"] = channelDaily
		info["channel_daily_limit"] = channelDailyLimit
		info["channel_daily_remaining"] = max(0, channelDailyLimit-channelDaily)
	}

	// 平台当日已支付
	if s.config.PlatformDailyLimit > 0 {
		platformDaily, _ := s.getPlatformDailyAmount()
		info["platform_daily_used"] = platformDaily
		info["platform_daily_limit"] = s.config.PlatformDailyLimit
		info["platform_daily_remaining"] = max(0, s.config.PlatformDailyLimit-platformDaily)
	}

	return info
}

// MethodLimitStatus 渠道限额状态
type MethodLimitStatus struct {
	DailyLimit float64 `json:"daily_limit"` // 每日限额
	Used       float64 `json:"used"`        // 已使用
	Remaining  float64 `json:"remaining"`   // 剩余
	Available  bool    `json:"available"`   // 是否可用
}

// QueryMethodLimits 批量查询渠道限额状态（优化版：单次 groupBy 查询）
func (s *PaymentLimitService) QueryMethodLimits(paymentMethods []string) (map[string]MethodLimitStatus, error) {
	result := make(map[string]MethodLimitStatus)

	if len(paymentMethods) == 0 {
		return result, nil
	}

	startMS, endMS := paymentLimitBusinessDayUnixRange(time.Now())

	type methodAgg struct {
		PaymentChannelID string
		TotalAmount      float64
	}
	channelsByCode := make(map[string]*models.PaymentChannel, len(paymentMethods))
	channelIDs := make([]string, 0, len(paymentMethods))
	for _, method := range paymentMethods {
		channel, err := s.getActivePaymentChannelByCode(method)
		if err != nil {
			return nil, err
		}
		channelsByCode[method] = channel
		channelIDs = append(channelIDs, channel.ID)
	}

	var usageAggs []methodAgg
	err := s.db.Model(&models.Order{}).
		Select("payment_channel_id, SUM(total_amount) as total_amount").
		Where("payment_channel_id IN ? AND status IN ? AND paid_at_unix_ms >= ? AND paid_at_unix_ms < ?",
			channelIDs,
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startMS,
			endMS).
		Group("payment_channel_id").
		Scan(&usageAggs).Error

	if err != nil {
		return nil, err
	}

	// 构建使用量映射
	usageMap := make(map[string]float64)
	for _, agg := range usageAggs {
		usageMap[agg.PaymentChannelID] = agg.TotalAmount
	}

	// 构建结果
	for _, method := range paymentMethods {
		channel := channelsByCode[method]
		dailyLimit, err := s.parseChannelDailyLimit(channel)
		if err != nil {
			return nil, err
		}
		used := usageMap[channel.ID]
		var remaining float64
		if dailyLimit > 0 {
			remaining = max(0, dailyLimit-used)
		} else {
			remaining = -1 // 表示无限制
		}

		result[method] = MethodLimitStatus{
			DailyLimit: dailyLimit,
			Used:       used,
			Remaining:  remaining,
			Available:  dailyLimit == 0 || used < dailyLimit,
		}
	}

	return result, nil
}

// getChannelDailyLimit 获取渠道每日限额。
func (s *PaymentLimitService) getChannelDailyLimit(method string) (float64, error) {
	channel, err := s.getActivePaymentChannelByCode(method)
	if err != nil {
		return 0, err
	}
	return s.parseChannelDailyLimit(channel)
}

// BatchCheckLimits 批量检查多个用户的限额（优化版）
func (s *PaymentLimitService) BatchCheckLimits(userIDs []string, channelCode string) (map[string]bool, error) {
	result := make(map[string]bool)

	if len(userIDs) == 0 || s.config.UserDailyLimit <= 0 {
		for _, uid := range userIDs {
			result[uid] = true
		}
		return result, nil
	}

	startMS, endMS := paymentLimitBusinessDayUnixRange(time.Now())

	// 单次 groupBy 查询所有用户统计
	type userAgg struct {
		UserID      string
		TotalAmount float64
	}

	var usageAggs []userAgg
	err := s.db.Model(&models.Order{}).
		Select("user_id, SUM(total_amount) as total_amount").
		Where("user_id IN ? AND status IN ? AND paid_at_unix_ms >= ? AND paid_at_unix_ms < ?",
			userIDs,
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startMS,
			endMS).
		Group("user_id").
		Scan(&usageAggs).Error

	if err != nil {
		return nil, err
	}

	// 构建使用量映射
	usageMap := make(map[string]float64)
	for _, agg := range usageAggs {
		usageMap[agg.UserID] = agg.TotalAmount
	}

	// 检查每个用户
	for _, uid := range userIDs {
		used := usageMap[uid]
		result[uid] = used < s.config.UserDailyLimit
	}

	return result, nil
}

// max 返回较大值
func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
