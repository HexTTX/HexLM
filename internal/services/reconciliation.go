package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/payment"
	"hexlm/payment/alipay"
	"hexlm/payment/wxpay"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ReconciliationResult 对账结果
type ReconciliationResult struct {
	OrderNo        string     `json:"order_no"`
	ChannelOrderNo string     `json:"channel_order_no"`
	LocalStatus    string     `json:"local_status"`
	ChannelStatus  string     `json:"channel_status"`
	Amount         float64    `json:"amount"`
	PaidAt         *time.Time `json:"paid_at"`
	Action         string     `json:"action"` // synced, fixed, ignored
	Message        string     `json:"message"`
}

// ReconciliationReport 对账报告
type ReconciliationReport struct {
	TotalChecked int                    `json:"total_checked"`
	SyncedCount  int                    `json:"synced_count"`
	FixedCount   int                    `json:"fixed_count"`
	ErrorCount   int                    `json:"error_count"`
	StartTime    time.Time              `json:"start_time"`
	EndTime      time.Time              `json:"end_time"`
	Duration     time.Duration          `json:"duration"`
	Results      []ReconciliationResult `json:"results,omitempty"`
}

// ReconciliationService 对账服务
type ReconciliationService struct {
	mu               sync.Mutex
	db               *gorm.DB
	providerResolver func(*models.PaymentChannel) (payment.Provider, error)
	now              func() time.Time
}

type managedShopOrderCloseInput struct {
	ClaimToken        string
	PaymentInitStatus string
	CancelReason      string
	AuditDetail       string
	ReleaseProduct    bool
	Now               time.Time
}

const (
	managedShopPaymentClaimTTL   = 2 * time.Minute
	reconciliationAppIDScope     = "app_id = ?"
	reconciliationOrderIDScope   = "order_id = ?"
	reconciliationLoopbackSource = "127.0.0.1"
)

var ErrShopPaymentClaimLost = errors.New("shop payment claim is no longer valid")

var reconciliationService *ReconciliationService
var reconciliationOnce sync.Once

// GetReconciliationService 获取单例
func GetReconciliationService() *ReconciliationService {
	reconciliationOnce.Do(func() {
		reconciliationService = NewReconciliationService()
	})
	return reconciliationService
}

// NewReconciliationService 创建订单对账服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewReconciliationService(db ...*gorm.DB) *ReconciliationService {
	return &ReconciliationService{db: selectServiceDB(db...)}
}

func (s *ReconciliationService) nowUTC() time.Time {
	if s != nil && s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

// ReconcileOrders 对账订单（查询待支付订单并核对状态）
func (s *ReconciliationService) ReconcileOrders() (*ReconciliationReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	report := &ReconciliationReport{
		StartTime: time.Now(),
	}
	if err := s.recordReconciliationStart(report.StartTime); err != nil {
		return nil, err
	}
	finalErr := error(nil)
	defer func() {
		if err := s.recordReconciliationFinish(report, finalErr); err != nil {
			kit.SugaredLogger.Warnf("record reconciliation state failed: %v", err)
		}
	}()

	// Query ordinary pending orders, due managed-shop payment checks, and the
	// bounded legacy shop compatibility set. Managed orders use their persisted
	// schedule/expiry instead of inheriting the historical one-minute threshold.
	var orders []models.Order
	shopNow := s.nowUTC()
	oneMinuteAgo := time.Now().Add(-1 * time.Minute)
	if err := s.db.Where(`
		(status = ? AND COALESCE(source, '') <> ? AND created_at < ?)
		OR (status = ? AND source = ? AND shop_contract_version > 0 AND
			((payment_next_check_at IS NOT NULL AND payment_next_check_at <= ?) OR
			 (expires_at IS NOT NULL AND expires_at <= ?)))
		OR (status IN ? AND source = ? AND shop_contract_version = 0 AND
			expires_at IS NULL AND payment_init_status = '' AND
			NOT EXISTS (SELECT 1 FROM shop_order_accesses access WHERE access.order_id = orders.order_id) AND
			NOT EXISTS (SELECT 1 FROM shop_payment_receipts receipt WHERE receipt.order_id = orders.order_id))`,
		models.OrderStatusPending, "shop", oneMinuteAgo,
		models.OrderStatusPending, "shop", shopNow, shopNow,
		[]string{models.OrderStatusPending, models.OrderStatusPaid}, "shop").
		Order("created_at ASC, order_id ASC").
		Limit(100). // 每次最多处理100个
		Find(&orders).Error; err != nil {
		finalErr = fmt.Errorf("query pending orders: %w", err)
		report.EndTime = time.Now()
		report.Duration = report.EndTime.Sub(report.StartTime)
		return nil, finalErr
	}

	report.TotalChecked = len(orders)
	if len(orders) == 0 {
		report.EndTime = time.Now()
		report.Duration = report.EndTime.Sub(report.StartTime)
		return report, nil
	}

	kit.SugaredLogger.Infof("reconciliation: checking %d pending orders", len(orders))

	for _, order := range orders {
		result := s.reconcileOrderWithMode(&order, false)
		report.Results = append(report.Results, result)

		switch result.Action {
		case "synced":
			report.SyncedCount++
		case "fixed":
			report.FixedCount++
		case "error":
			report.ErrorCount++
		}
	}

	report.EndTime = time.Now()
	report.Duration = report.EndTime.Sub(report.StartTime)

	kit.SugaredLogger.Infof("reconciliation completed: total=%d, synced=%d, fixed=%d, errors=%d, duration=%v",
		report.TotalChecked, report.SyncedCount, report.FixedCount, report.ErrorCount, report.Duration)

	return report, nil
}

func (s *ReconciliationService) recordReconciliationStart(startedAt time.Time) error {
	state := models.PaymentReconciliationState{
		TaskName:  models.PaymentReconciliationTaskOrders,
		Status:    models.PaymentReconciliationStatusRunning,
		StartedAt: startedAt,
	}
	updates := map[string]interface{}{
		"status":        state.Status,
		"started_at":    state.StartedAt,
		"finished_at":   nil,
		"total_checked": 0,
		"synced_count":  0,
		"fixed_count":   0,
		"error_count":   0,
		"error_summary": "",
	}
	return s.db.Where("task_name = ?", state.TaskName).
		Assign(updates).
		FirstOrCreate(&state).Error
}

func (s *ReconciliationService) recordReconciliationFinish(report *ReconciliationReport, runErr error) error {
	if report.EndTime.IsZero() {
		report.EndTime = time.Now()
		report.Duration = report.EndTime.Sub(report.StartTime)
	}

	status := models.PaymentReconciliationStatusSuccess
	errorSummary := reconciliationErrorSummary(report, runErr)
	if runErr != nil || report.ErrorCount > 0 {
		status = models.PaymentReconciliationStatusFailed
	}

	updates := map[string]interface{}{
		"status":        status,
		"started_at":    report.StartTime,
		"finished_at":   report.EndTime,
		"total_checked": report.TotalChecked,
		"synced_count":  report.SyncedCount,
		"fixed_count":   report.FixedCount,
		"error_count":   report.ErrorCount,
		"error_summary": errorSummary,
	}

	if err := s.db.Model(&models.PaymentReconciliationState{}).
		Where("task_name = ?", models.PaymentReconciliationTaskOrders).
		Updates(updates).Error; err != nil {
		return err
	}
	if status == models.PaymentReconciliationStatusFailed {
		alertReconciliationErrors(report, runErr, errorSummary)
	}
	return nil
}

func reconciliationErrorSummary(report *ReconciliationReport, runErr error) string {
	if runErr != nil {
		return truncateReconciliationSummary(runErr.Error())
	}

	if report == nil || report.ErrorCount == 0 {
		return ""
	}

	messages := make([]string, 0, report.ErrorCount)
	for _, result := range report.Results {
		if result.Action != "error" || result.Message == "" {
			continue
		}
		messages = append(messages, result.OrderNo+": "+result.Message)
		if len(messages) >= 3 {
			break
		}
	}
	return truncateReconciliationSummary(strings.Join(messages, "; "))
}

func truncateReconciliationSummary(message string) string {
	const maxLen = 500
	if len(message) <= maxLen {
		return message
	}
	return message[:maxLen]
}

func alertReconciliationErrors(report *ReconciliationReport, runErr error, errorSummary string) {
	errorCount := 0
	totalChecked := 0
	if report != nil {
		errorCount = report.ErrorCount
		totalChecked = report.TotalChecked
	}
	if runErr != nil && errorCount == 0 {
		errorCount = 1
	}

	alert.SendEvent("reconciliation.mismatch", alert.LevelWarning,
		fmt.Sprintf("payment_reconciliation_errors:%s", models.PaymentReconciliationTaskOrders),
		"支付对账出现错误",
		fmt.Sprintf("对账任务发现 %d 个错误，需检查支付渠道或订单状态同步", errorCount),
		alert.Field{Key: "task_name", Value: models.PaymentReconciliationTaskOrders},
		alert.Field{Key: "total_checked", Value: fmt.Sprintf("%d", totalChecked)},
		alert.Field{Key: "error_count", Value: fmt.Sprintf("%d", errorCount)},
		alert.Field{Key: "error_summary", Value: errorSummary},
	)
}

// reconcileOrder 对账单个订单
func (s *ReconciliationService) reconcileOrder(order *models.Order) ReconciliationResult {
	return s.reconcileOrderWithMode(order, false)
}

func (s *ReconciliationService) reconcileOrderWithMode(order *models.Order, force bool) ReconciliationResult {
	result := ReconciliationResult{
		OrderNo:     order.OrderNo,
		LocalStatus: order.Status,
		Amount:      order.TotalAmount,
		Action:      "ignored",
	}
	managedShop := order.Source == "shop" && order.ShopContractVersion > 0
	legacyShop := order.Source == "shop" && order.ShopContractVersion <= 0
	legacyReleaseProduct := false
	now := s.nowUTC()
	if managedShop {
		claimed, claimErr := s.claimManagedShopPaymentOrder(order, force)
		if claimErr != nil {
			if errors.Is(claimErr, ErrShopPaymentClaimLost) || errors.Is(claimErr, ErrShopAppClaimBusy) {
				result.Action = "ignored"
				result.Message = "shop payment work is not claimable"
				return result
			}
			result.Action = "error"
			result.Message = fmt.Sprintf("claim shop payment work: %v", claimErr)
			return result
		}
		order = claimed
		defer func() {
			_ = s.releaseManagedShopPaymentClaim(order)
		}()
	}

	var channel models.PaymentChannel
	var channelErr error
	if order.ShopContractVersion > 0 && strings.TrimSpace(order.PaymentChannelSnapshotEncrypted) != "" {
		plaintext, decryptErr := kit.DecryptShopSecret(order.PaymentChannelSnapshotEncrypted, shopPaymentSnapshotDomain)
		if decryptErr == nil {
			var snapshot shopPaymentChannelSnapshot
			if json.Unmarshal([]byte(plaintext), &snapshot) == nil && order.PaymentChannelID != nil && snapshot.ID == strings.TrimSpace(*order.PaymentChannelID) {
				channel = models.PaymentChannel{ID: snapshot.ID, Code: snapshot.Code, Name: snapshot.Name, Type: snapshot.Type, Config: snapshot.Config, Status: models.PaymentChannelStatusActive}
			} else {
				channelErr = ErrShopPaymentEvidenceInvalid
			}
		} else {
			channelErr = decryptErr
		}
	} else {
		// 获取支付渠道。旧订单只允许唯一 code 回退。
		var app models.App
		if err := s.db.Select("user_id").Where(reconciliationAppIDScope, order.AppID).First(&app).Error; err != nil {
			channelErr = err
		} else if order.PaymentChannelID != nil && strings.TrimSpace(*order.PaymentChannelID) != "" {
			channelErr = s.db.Where("id = ? AND user_id = ? AND status = ?", *order.PaymentChannelID, app.UserID, models.PaymentChannelStatusActive).First(&channel).Error
		} else {
			var channels []models.PaymentChannel
			channelErr = s.db.Where("code = ? AND user_id = ? AND status = ?", order.PaymentMethod, app.UserID, models.PaymentChannelStatusActive).Limit(2).Find(&channels).Error
			if channelErr == nil && len(channels) == 1 {
				channel = channels[0]
			} else if channelErr == nil {
				channelErr = gorm.ErrRecordNotFound
			}
		}
	}
	if channelErr != nil {
		if managedShop {
			if shopOrderExpiryReached(order, now) {
				if err := s.closeShopOrder(order, "manual_review", "payment_timeout_unknown", "商城支付渠道快照不可用，到期后转人工核对", s.hasTrustedManagedShopReleaseEvidence(order)); err != nil {
					result.Action = "error"
					result.Message = fmt.Sprintf("close expired shop order: %v", err)
				} else {
					result.Action = "fixed"
					result.Message = "expired shop order isolated after payment snapshot failure"
				}
				return result
			}
			_ = s.rescheduleManagedShopPaymentCheck(order, now)
			result.Action = "manual_review"
			result.Message = "商城支付渠道快照不可用；订单保持原状态"
			return result
		}
		if legacyShop {
			return s.isolateLegacyShopOrder(order, result, "legacy_payment_channel_unverifiable")
		}
		result.Action = "error"
		result.Message = fmt.Sprintf("channel not found: %s", order.PaymentMethod)
		return result
	}
	if legacyShop {
		valid, canReleaseProduct, evidenceErr := s.hasLegacyShopReservationEvidence(order, &channel)
		if evidenceErr != nil {
			result.Action = "error"
			result.Message = fmt.Sprintf("validate legacy shop evidence: %v", evidenceErr)
			return result
		}
		if !valid {
			return s.isolateLegacyShopOrder(order, result, "legacy_payment_evidence_missing")
		}
		legacyReleaseProduct = canReleaseProduct
	}

	// 获取 Provider 并查询订单状态
	provider, err := s.getProvider(&channel)
	if err != nil {
		if managedShop {
			if shopOrderExpiryReached(order, now) {
				if closeErr := s.closeShopOrder(order, "manual_review", "payment_timeout_unknown", "支付渠道无法查询，到期后转人工核对", s.hasTrustedManagedShopReleaseEvidence(order)); closeErr != nil {
					result.Action = "error"
					result.Message = fmt.Sprintf("close expired shop order: %v", closeErr)
				} else {
					result.Action = "fixed"
					result.Message = "expired shop order isolated after provider resolution failure"
				}
				return result
			}
			_ = s.rescheduleManagedShopPaymentCheck(order, now)
			result.Action = "manual_review"
			result.Message = fmt.Sprintf("get shop provider failed: %v", err)
			return result
		}
		if legacyShop {
			return s.isolateLegacyShopOrder(order, result, "legacy_payment_provider_unavailable")
		}
		result.Action = "error"
		result.Message = fmt.Sprintf("get provider failed: %v", err)
		return result
	}

	// 查询渠道订单状态
	queryResp, err := provider.QueryOrder(&payment.QueryOrderRequest{
		OrderNo: order.OrderNo,
	})
	queryCheckedAt := s.nowUTC()
	if err == nil && queryResp == nil {
		err = ErrShopPaymentEvidenceInvalid
	}
	if err != nil {
		if managedShop {
			expired := shopOrderExpiryReached(order, queryCheckedAt)
			canRebuild := !expired &&
				(order.PaymentInitStatus == "unknown" || order.PaymentInitStatus == "initializing") &&
				provider.Capabilities().CreateIdempotent &&
				payment.GetErrorCode(err) == payment.ErrCodeOrderNotFound
			if canRebuild {
				createResponse, createErr := provider.CreatePayment(managedShopCreatePaymentRequest(order, &channel))
				if createErr == nil {
					createErr = ValidateShopPaymentPresentation(createResponse)
				}
				if createErr != nil {
					if scheduleErr := s.rescheduleManagedShopPaymentCheck(order, s.nowUTC()); scheduleErr != nil {
						result.Action = "error"
						result.Message = fmt.Sprintf("reschedule idempotent payment initialization: %v", scheduleErr)
					} else {
						result.Action = "synced"
						result.Message = "idempotent payment initialization remains unknown"
					}
					return result
				}
				if err := s.markManagedShopPaymentInitialized(order, createResponse); err != nil {
					result.Action = "error"
					result.Message = fmt.Sprintf("persist idempotent payment initialization: %v", err)
				} else {
					result.Action = "fixed"
					result.Message = "shop payment entry restored by idempotent initialization"
				}
				return result
			}
			if expired {
				if closeErr := s.closeShopOrder(order, "manual_review", "payment_timeout_unknown", "支付查询失败，到期后转人工核对", s.hasTrustedManagedShopReleaseEvidence(order)); closeErr != nil {
					result.Action = "error"
					result.Message = fmt.Sprintf("close expired shop order: %v", closeErr)
				} else {
					result.Action = "fixed"
					result.Message = "expired shop order isolated after unknown query"
				}
				return result
			}
			_ = s.rescheduleManagedShopPaymentCheck(order, queryCheckedAt)
			result.Action = "manual_review"
			result.Message = "渠道查询结果未知；订单保持原状态"
			return result
		}
		if legacyShop {
			if order.Status == models.OrderStatusPending {
				if closeErr := s.closeShopOrder(order, "manual_review", "legacy_payment_unknown", "历史商城支付查询结果未知", legacyReleaseProduct); closeErr != nil {
					result.Action = "error"
					result.Message = fmt.Sprintf("close legacy shop order: %v", closeErr)
				} else {
					result.Action = "fixed"
					result.Message = "legacy shop order isolated after unknown query"
				}
				return result
			}
			return s.isolateLegacyShopOrder(order, result, "legacy_paid_query_unknown")
		}
		result.Action = "error"
		result.Message = fmt.Sprintf("query order failed: %v", err)
		return result
	}
	returnedOrderNo := strings.TrimSpace(queryResp.OrderNo)
	expectedOrderNo := strings.TrimSpace(order.OrderNo)
	if returnedOrderNo == "" || returnedOrderNo != expectedOrderNo {
		if managedShop {
			if shopOrderExpiryReached(order, queryCheckedAt) {
				if closeErr := s.closeShopOrder(order, "manual_review", "payment_timeout_unknown", "到期支付查询返回了不匹配的订单号", s.hasTrustedManagedShopReleaseEvidence(order)); closeErr != nil {
					result.Action = "error"
					result.Message = fmt.Sprintf("close expired mismatched shop payment query: %v", closeErr)
				} else {
					result.Action = "fixed"
					result.Message = "expired shop order isolated after mismatched payment query"
				}
				return result
			}
			if scheduleErr := s.rescheduleManagedShopPaymentCheck(order, s.nowUTC()); scheduleErr != nil {
				result.Action = "error"
				result.Message = fmt.Sprintf("reschedule mismatched shop payment query: %v", scheduleErr)
			} else {
				result.Action = "manual_review"
				result.Message = "payment provider returned a mismatched order number"
			}
			return result
		}
		if legacyShop {
			return s.isolateLegacyShopOrder(order, result, "legacy_payment_order_number_mismatch")
		}
		result.Action = "error"
		result.Message = "payment provider returned a mismatched order number"
		return result
	}

	result.ChannelOrderNo = queryResp.TradeNo
	result.ChannelStatus = string(queryResp.Status)
	if managedShop {
		disposition := queryResp.Disposition
		if disposition == "" {
			disposition = payment.QueryDispositionForStatus(queryResp.Status)
		}
		expired := shopOrderExpiryReached(order, queryCheckedAt)
		switch disposition {
		case payment.QueryDispositionPaid:
			closeBeforeConfirmation := expired && (queryResp.PaidAt == nil || (order.ExpiresAt != nil && queryResp.PaidAt.After(*order.ExpiresAt)))
			releaseProduct := false
			if closeBeforeConfirmation {
				releaseProduct = s.hasTrustedManagedShopReleaseEvidence(order)
			}
			err := s.confirmManagedShopPayment(order, ShopPaymentConfirmationInput{
				OrderID: order.OrderID, Provider: normalizeShopPaymentProvider(channel.Code), PaymentChannelID: channel.ID,
				ChannelScope: channel.ID, TradeNo: queryResp.TradeNo, Currency: queryResp.Currency,
				AmountMinor: queryResp.AmountMinor, PaidAt: paymentTimeValue(queryResp.PaidAt), Disposition: disposition,
				AllowLatePayment: closeBeforeConfirmation && queryResp.PaidAt != nil, VerifiedBy: "reconciliation",
			}, closeBeforeConfirmation, releaseProduct)
			if err != nil {
				result.Action = "error"
				result.Message = fmt.Sprintf("confirm shop payment failed: %v", err)
			} else {
				result.Action = "fixed"
				result.Message = "shop order confirmed through canonical payment service"
			}
		case payment.QueryDispositionDefinitivelyUnpaid:
			if !expired {
				_ = s.rescheduleManagedShopPaymentCheck(order, queryCheckedAt)
				result.Action = "synced"
				result.Message = "definitive unpaid evidence recorded before checkout expiry"
				break
			}
			if err := s.closeShopOrder(order, "closed", "payment_timeout_unpaid", "渠道订单已明确未支付", s.hasTrustedManagedShopReleaseEvidence(order)); err != nil {
				result.Action = "error"
				result.Message = fmt.Sprintf("mark order closed failed: %v", err)
			} else {
				result.Action = "fixed"
				result.Message = "shop order closed after definitive unpaid evidence"
			}
		default:
			if expired {
				if err := s.closeShopOrder(order, "manual_review", "payment_timeout_unknown", "到期查询仍无法确认支付结果", s.hasTrustedManagedShopReleaseEvidence(order)); err != nil {
					result.Action = "error"
					result.Message = fmt.Sprintf("close expired shop order: %v", err)
				} else {
					result.Action = "fixed"
					result.Message = "expired shop order moved to payment manual review"
				}
			} else {
				_ = s.rescheduleManagedShopPaymentCheck(order, queryCheckedAt)
				result.Action = "synced"
				result.Message = "shop payment remains open; next query scheduled"
			}
		}
		return result
	}
	if legacyShop {
		disposition := queryResp.Disposition
		if disposition == "" {
			disposition = payment.QueryDispositionForStatus(queryResp.Status)
		}
		switch disposition {
		case payment.QueryDispositionPaid:
			_, err := NewShopPaymentConfirmationService(s.db).ConfirmPaid(context.Background(), ShopPaymentConfirmationInput{
				OrderID: order.OrderID, Provider: normalizeShopPaymentProvider(channel.Code), PaymentChannelID: channel.ID,
				ChannelScope: channel.ID, TradeNo: queryResp.TradeNo, Currency: queryResp.Currency,
				AmountMinor: queryResp.AmountMinor, PaidAt: paymentTimeValue(queryResp.PaidAt),
				Disposition: disposition, VerifiedBy: "legacy_reconciliation",
			})
			if err != nil {
				result.Action = "error"
				result.Message = fmt.Sprintf("confirm legacy shop payment: %v", err)
			} else {
				result.Action = "fixed"
				result.Message = "legacy shop payment verified for manual review"
			}
		case payment.QueryDispositionDefinitivelyUnpaid:
			if order.Status != models.OrderStatusPending {
				return s.isolateLegacyShopOrder(order, result, "legacy_paid_query_conflict")
			}
			if err := s.closeShopOrder(order, "closed", "legacy_payment_unpaid", "历史商城订单已明确未支付", legacyReleaseProduct); err != nil {
				result.Action = "error"
				result.Message = fmt.Sprintf("close legacy shop order: %v", err)
			} else {
				result.Action = "fixed"
				result.Message = "legacy shop order closed after definitive unpaid evidence"
			}
		default:
			if order.Status != models.OrderStatusPending {
				return s.isolateLegacyShopOrder(order, result, "legacy_paid_query_unknown")
			}
			if err := s.closeShopOrder(order, "manual_review", "legacy_payment_unknown", "历史商城订单支付结果未知", legacyReleaseProduct); err != nil {
				result.Action = "error"
				result.Message = fmt.Sprintf("isolate legacy shop order: %v", err)
			} else {
				result.Action = "fixed"
				result.Message = "legacy shop order moved to manual review"
			}
		}
		return result
	}

	// 根据渠道状态处理
	switch queryResp.Status {
	case payment.PaymentStatusPaid:
		// 渠道已支付，但本地未更新 -> 补单
		result.PaidAt = queryResp.PaidAt
		if err := s.markOrderPaid(order, queryResp); err != nil {
			result.Action = "error"
			result.Message = fmt.Sprintf("mark order paid failed: %v", err)
		} else {
			result.Action = "fixed"
			result.Message = "order synced from channel (auto fixed)"
			kit.SugaredLogger.Warnf("reconciliation: order %s auto fixed (was pending, channel shows paid)", order.OrderNo)
		}

	case payment.PaymentStatusCancelled:
		// 渠道已关闭/取消，但本地未更新 -> 关闭订单
		if err := s.markOrderClosed(order, "渠道订单已关闭"); err != nil {
			result.Action = "error"
			result.Message = fmt.Sprintf("mark order closed failed: %v", err)
		} else {
			result.Action = "fixed"
			result.Message = "order closed (channel shows closed)"
		}

	case payment.PaymentStatusPending:
		// 两边都是待支付，检查是否超时
		if time.Since(order.CreatedAt) > 30*time.Minute {
			// 超过30分钟未支付，关闭订单
			if err := s.markOrderClosed(order, "订单超时未支付"); err != nil {
				result.Action = "error"
				result.Message = fmt.Sprintf("close expired order failed: %v", err)
			} else {
				result.Action = "synced"
				result.Message = "order closed (expired)"
			}
		} else {
			result.Action = "synced"
			result.Message = "status matched (pending)"
		}

	default:
		result.Action = "synced"
		result.Message = fmt.Sprintf("status matched (%s)", queryResp.Status)
	}

	return result
}

func normalizeShopPaymentProvider(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "wechat", "wxpay":
		return "wxpay"
	case "alipay":
		return "alipay"
	default:
		return strings.ToLower(strings.TrimSpace(code))
	}
}

func managedShopCreatePaymentRequest(order *models.Order, channel *models.PaymentChannel) *payment.CreatePaymentRequest {
	request := &payment.CreatePaymentRequest{PaymentType: payment.PaymentTypeNative}
	if order != nil {
		request.OrderNo = order.OrderNo
		request.Amount = order.TotalAmount
		request.Currency = order.Currency
		request.AmountMinor = order.TotalAmountMinor
		request.Subject = order.ProductName
		request.Description = fmt.Sprintf("购买: %s", order.ProductName)
		request.ClientIP = order.IP
	}
	if channel == nil || strings.TrimSpace(channel.Config) == "" {
		return request
	}
	switch normalizeShopPaymentProvider(channel.Code) {
	case "alipay":
		var config payment.AlipayConfig
		if json.Unmarshal([]byte(channel.Config), &config) == nil {
			request.NotifyURL = config.NotifyURL
			request.ReturnURL = config.ReturnURL
		}
	case "wxpay":
		var config payment.WxpayConfig
		if json.Unmarshal([]byte(channel.Config), &config) == nil {
			request.NotifyURL = config.NotifyURL
		}
	}
	return request
}

func shopOrderExpiryReached(order *models.Order, now time.Time) bool {
	return order != nil && order.ExpiresAt != nil && !order.ExpiresAt.After(now)
}

func managedShopPaymentCheckDue(order *models.Order, now time.Time) bool {
	if order == nil {
		return false
	}
	return (order.PaymentNextCheckAt != nil && !order.PaymentNextCheckAt.After(now)) ||
		(order.ExpiresAt != nil && !order.ExpiresAt.After(now))
}

func (s *ReconciliationService) claimManagedShopPaymentOrder(candidate *models.Order, force bool) (*models.Order, error) {
	if s == nil || s.db == nil || candidate == nil || strings.TrimSpace(candidate.AppID) == "" || strings.TrimSpace(candidate.OrderID) == "" {
		return nil, ErrShopPaymentClaimLost
	}
	token, err := newShopClaimToken()
	if err != nil {
		return nil, err
	}
	var claimed *models.Order
	err = s.db.Transaction(func(tx *gorm.DB) error {
		// App is always locked before Order so deletion and all payment workers
		// acquire lifecycle rows in one deterministic order.
		var app models.App
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationAppIDScope, candidate.AppID).First(&app).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrShopPaymentClaimLost
			}
			return err
		}

		var current models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationOrderIDScope, candidate.OrderID).First(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrShopPaymentClaimLost
			}
			return err
		}
		lockedNow := s.nowUTC()
		expiresAt := lockedNow.Add(managedShopPaymentClaimTTL)
		if app.LifecycleState != "active" || app.LifecycleFence != candidate.LifecycleFence {
			return ErrShopPaymentClaimLost
		}
		if app.LifecycleClaimToken != "" && (app.LifecycleClaimExpiresAt == nil || app.LifecycleClaimExpiresAt.After(lockedNow)) {
			return ErrShopAppClaimBusy
		}
		if current.AppID != app.AppID || current.Source != "shop" || current.ShopContractVersion <= 0 ||
			current.Status != models.OrderStatusPending || current.LifecycleFence != app.LifecycleFence {
			return ErrShopPaymentClaimLost
		}
		if !force && !managedShopPaymentCheckDue(&current, lockedNow) {
			return ErrShopPaymentClaimLost
		}
		if current.PaymentClaimToken != "" && (current.PaymentClaimExpiresAt == nil || current.PaymentClaimExpiresAt.After(lockedNow)) {
			return ErrShopAppClaimBusy
		}

		appResult := tx.Model(&models.App{}).
			Where("app_id = ? AND lifecycle_state = ? AND lifecycle_fence = ? AND lifecycle_claim_token = ?", app.AppID, "active", app.LifecycleFence, app.LifecycleClaimToken).
			Updates(map[string]interface{}{
				"lifecycle_claim_token": token, "lifecycle_claimed_at": lockedNow, "lifecycle_claim_expires_at": expiresAt,
			})
		if appResult.Error != nil {
			return appResult.Error
		}
		if appResult.RowsAffected != 1 {
			return ErrShopPaymentClaimLost
		}
		orderResult := tx.Model(&models.Order{}).
			Where("order_id = ? AND app_id = ? AND source = ? AND shop_contract_version > 0 AND status = ? AND lifecycle_fence = ? AND payment_claim_token = ?",
				current.OrderID, current.AppID, "shop", models.OrderStatusPending, current.LifecycleFence, current.PaymentClaimToken).
			Updates(map[string]interface{}{
				"payment_claim_token": token, "payment_claimed_at": lockedNow, "payment_claim_expires_at": expiresAt, "updated_at": lockedNow,
			})
		if orderResult.Error != nil {
			return orderResult.Error
		}
		if orderResult.RowsAffected != 1 {
			return ErrShopPaymentClaimLost
		}
		current.PaymentClaimToken = token
		current.PaymentClaimedAt = &lockedNow
		current.PaymentClaimExpiresAt = &expiresAt
		claimed = &current
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

func (s *ReconciliationService) withManagedShopPaymentClaim(order *models.Order, apply func(*gorm.DB, *models.Order, time.Time) error) error {
	if s == nil || s.db == nil || order == nil || strings.TrimSpace(order.PaymentClaimToken) == "" || apply == nil {
		return ErrShopPaymentClaimLost
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var app models.App
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationAppIDScope, order.AppID).First(&app).Error; err != nil {
			return ErrShopPaymentClaimLost
		}

		var current models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationOrderIDScope, order.OrderID).First(&current).Error; err != nil {
			return ErrShopPaymentClaimLost
		}
		verifyAt := s.nowUTC()
		if app.LifecycleState != "active" || app.LifecycleFence != order.LifecycleFence ||
			app.LifecycleClaimToken != order.PaymentClaimToken || app.LifecycleClaimExpiresAt == nil || !app.LifecycleClaimExpiresAt.After(verifyAt) {
			return ErrShopPaymentClaimLost
		}
		if current.AppID != app.AppID || current.Source != "shop" || current.ShopContractVersion <= 0 ||
			current.LifecycleFence != app.LifecycleFence || current.PaymentClaimToken != order.PaymentClaimToken ||
			current.PaymentClaimExpiresAt == nil || !current.PaymentClaimExpiresAt.After(verifyAt) {
			return ErrShopPaymentClaimLost
		}
		if err := apply(tx, &current, verifyAt); err != nil {
			return err
		}
		if err := tx.Model(&models.Order{}).
			Where("order_id = ? AND payment_claim_token = ?", current.OrderID, order.PaymentClaimToken).
			Updates(map[string]interface{}{
				"payment_claim_token": "", "payment_claimed_at": nil, "payment_claim_expires_at": nil,
			}).Error; err != nil {
			return err
		}
		return releaseShopAppLifecycle(tx, app.AppID, order.PaymentClaimToken)
	})
}

func (s *ReconciliationService) releaseManagedShopPaymentClaim(order *models.Order) error {
	if s == nil || s.db == nil || order == nil || strings.TrimSpace(order.PaymentClaimToken) == "" {
		return nil
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := releaseShopAppLifecycle(tx, order.AppID, order.PaymentClaimToken); err != nil {
			return err
		}
		return tx.Model(&models.Order{}).
			Where("order_id = ? AND payment_claim_token = ?", order.OrderID, order.PaymentClaimToken).
			Updates(map[string]interface{}{
				"payment_claim_token": "", "payment_claimed_at": nil, "payment_claim_expires_at": nil,
			}).Error
	})
}

func (s *ReconciliationService) markManagedShopPaymentInitialized(order *models.Order, response *payment.CreatePaymentResponse) error {
	if order == nil || strings.TrimSpace(order.PaymentClaimToken) == "" {
		return ErrShopPaymentClaimLost
	}
	if err := ValidateShopPaymentPresentation(response); err != nil {
		return err
	}
	return s.withManagedShopPaymentClaim(order, func(tx *gorm.DB, current *models.Order, now time.Time) error {
		if current.Status != models.OrderStatusPending {
			return ErrOrderStatusChanged
		}
		return MarkShopPaymentInitialized(tx, current.OrderID, response, now)
	})
}

func (s *ReconciliationService) rescheduleManagedShopPaymentCheck(order *models.Order, now time.Time) error {
	if order == nil {
		return ErrShopPaymentEvidenceInvalid
	}
	next := now.Add(time.Minute)
	if order.Source == "shop" && order.ShopContractVersion > 0 && strings.TrimSpace(order.PaymentClaimToken) != "" {
		return s.withManagedShopPaymentClaim(order, func(tx *gorm.DB, current *models.Order, verifiedAt time.Time) error {
			if current.Status != models.OrderStatusPending {
				return ErrOrderStatusChanged
			}
			if current.PaymentInitStatus == "ready" {
				presentation, err := ReadShopPaymentPresentation(current)
				if err == nil && ValidateShopPaymentPresentation(&payment.CreatePaymentResponse{
					PayURL: presentation.PayURL,
					QRCode: presentation.QRCode,
				}) == nil {
					// The checkout request can finish after this worker claimed an
					// initializing order. Preserve its durable payment entry rather
					// than overwriting it with the worker's stale unknown result.
					return nil
				}
			}
			result := tx.Model(&models.Order{}).
				Where("order_id = ? AND status = ? AND payment_claim_token = ?", current.OrderID, models.OrderStatusPending, order.PaymentClaimToken).
				Updates(map[string]interface{}{
					"payment_init_status": "unknown", "payment_next_check_at": verifiedAt.Add(time.Minute), "updated_at": verifiedAt,
				})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrShopPaymentClaimLost
			}
			return nil
		})
	}
	return s.db.Model(&models.Order{}).
		Where("order_id = ? AND source = ? AND shop_contract_version > 0 AND status = ?", order.OrderID, "shop", models.OrderStatusPending).
		Updates(map[string]interface{}{
			"payment_init_status":   "unknown",
			"payment_next_check_at": next,
			"updated_at":            now,
		}).Error
}

func (s *ReconciliationService) hasTrustedManagedShopReleaseEvidence(order *models.Order) bool {
	if order == nil || order.ShopContractVersion <= 0 || order.Source != "shop" {
		return false
	}
	var accessCount int64
	if err := s.db.Model(&models.ShopOrderAccess{}).
		Where("order_id = ? AND app_id = ?", order.OrderID, order.AppID).
		Count(&accessCount).Error; err != nil || accessCount != 1 {
		return false
	}
	var reservation models.PaymentLimitReservation
	if err := s.db.Where("order_id = ? AND order_no = ? AND status = ?", order.OrderID, order.OrderNo, models.PaymentLimitReservationStatusReserved).
		First(&reservation).Error; err != nil {
		return false
	}
	expectedMinor, err := expectedShopOrderMinor(order)
	if err != nil || reservation.AmountFen != expectedMinor {
		return false
	}
	if order.PaymentChannelID == nil || strings.TrimSpace(*order.PaymentChannelID) == "" {
		return false
	}
	channelScope := strings.TrimSpace(reservation.ChannelScopeKey)
	return channelScope != "" && channelScope == strings.TrimSpace(*order.PaymentChannelID)
}

func (s *ReconciliationService) hasLegacyShopReservationEvidence(order *models.Order, channel *models.PaymentChannel) (bool, bool, error) {
	if order == nil || channel == nil || order.Source != "shop" || order.ShopContractVersion > 0 {
		return false, false, nil
	}
	if normalizeShopPaymentProvider(order.PaymentMethod) != normalizeShopPaymentProvider(channel.Code) {
		return false, false, nil
	}
	if order.PaymentChannelID != nil && strings.TrimSpace(*order.PaymentChannelID) != "" && strings.TrimSpace(*order.PaymentChannelID) != channel.ID {
		return false, false, nil
	}
	if order.Status == models.OrderStatusPaid {
		return strings.TrimSpace(order.PaymentNo) != "", false, nil
	}

	var reservation models.PaymentLimitReservation
	err := s.db.Where("order_id = ? AND order_no = ? AND status = ?", order.OrderID, order.OrderNo, models.PaymentLimitReservationStatusReserved).
		First(&reservation).Error
	if err == nil {
		channelScope := strings.TrimSpace(reservation.ChannelScopeKey)
		expectedMinor, amountErr := expectedShopOrderMinor(order)
		if amountErr != nil || reservation.AmountFen != expectedMinor {
			return false, false, nil
		}
		if channelScope == "" || channelScope == channel.ID || normalizeShopPaymentProvider(channelScope) == normalizeShopPaymentProvider(order.PaymentMethod) {
			return true, true, nil
		}
		return false, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, false, err
	}

	var promotionCount int64
	if err := s.db.Model(&models.PromotionUsage{}).
		Where("order_id = ? AND app_id = ? AND status = ?", order.OrderID, order.AppID, models.PromotionUsageStatusReserved).
		Count(&promotionCount).Error; err != nil {
		return false, false, err
	}
	return promotionCount > 0, false, nil
}

func (s *ReconciliationService) isolateLegacyShopOrder(order *models.Order, result ReconciliationResult, reason string) ReconciliationResult {
	now := time.Now().UTC()
	update := s.db.Model(&models.Order{}).
		Where("order_id = ? AND source = ? AND shop_contract_version = 0 AND status = ?", order.OrderID, "shop", order.Status).
		Updates(map[string]interface{}{
			"payment_init_status":   "manual_review",
			"payment_init_error":    reason,
			"payment_next_check_at": nil,
			"updated_at":            now,
		})
	if update.Error != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("isolate legacy shop order: %v", update.Error)
		return result
	}
	alert.SendEvent("shop.legacy_payment_review", alert.LevelWarning,
		"legacy_shop_payment_review:"+order.OrderID,
		"历史商城订单需要人工核对",
		"历史商城订单缺少可验证的渠道或服务端预占证据，已隔离且未释放库存",
		alert.Field{Key: "order_id", Value: order.OrderID},
		alert.Field{Key: "reason", Value: reason},
	)
	result.Action = "manual_review"
	result.Message = reason
	return result
}

func (s *ReconciliationService) closeShopOrder(order *models.Order, paymentInitStatus, cancelReason, auditDetail string, releaseProduct bool) error {
	if order == nil {
		return ErrShopPaymentEvidenceInvalid
	}
	if order.Source == "shop" && order.ShopContractVersion > 0 && strings.TrimSpace(order.PaymentClaimToken) != "" {
		input := managedShopOrderCloseInput{
			ClaimToken: order.PaymentClaimToken, PaymentInitStatus: paymentInitStatus,
			CancelReason: cancelReason, AuditDetail: auditDetail, ReleaseProduct: releaseProduct,
		}
		changed := false
		err := s.withManagedShopPaymentClaim(order, func(tx *gorm.DB, current *models.Order, now time.Time) error {
			input.Now = now
			if err := s.closeManagedShopOrderTx(tx, current, input); err != nil {
				return err
			}
			changed = true
			return nil
		})
		if err != nil {
			return err
		}
		if changed {
			NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
			if releaseProduct && hasReservedOrderProductStock(order) {
				invalidateScopedProductListCache()
			}
		}
		return nil
	}
	changed := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var current models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationOrderIDScope, order.OrderID).First(&current).Error; err != nil {
			return err
		}
		if current.Status != models.OrderStatusPending {
			return nil
		}
		updates := map[string]interface{}{
			"status":                    models.OrderStatusCancelled,
			"cancelled_at":              now,
			"cancel_reason":             cancelReason,
			"payment_init_status":       paymentInitStatus,
			"payment_payload_encrypted": "",
			"payment_next_check_at":     nil,
			"payment_claim_token":       "",
			"payment_claimed_at":        nil,
			"payment_claim_expires_at":  nil,
			"remark":                    auditDetail,
			"updated_at":                now,
		}
		result := tx.Model(&models.Order{}).
			Where("order_id = ? AND status = ?", current.OrderID, models.OrderStatusPending).
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		changed = true
		if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, &current, now); err != nil {
			return err
		}
		if releaseProduct {
			if err := releaseReservedOrderProductStock(tx, &current); err != nil {
				return err
			}
		}
		if err := releasePromotionUsageReservation(tx, &current, now); err != nil {
			return err
		}
		return models.CreateOrderAuditLog(tx, &current, models.OrderAuditExpired,
			auditDetail, "system", "reconciliation", "system", "reconciliation", reconciliationLoopbackSource)
	})
	if err != nil {
		return err
	}
	if changed {
		NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
		if releaseProduct && hasReservedOrderProductStock(order) {
			invalidateScopedProductListCache()
		}
	}
	return nil
}

func (s *ReconciliationService) closeManagedShopOrderTx(tx *gorm.DB, current *models.Order, input managedShopOrderCloseInput) error {
	if tx == nil || current == nil || current.Status != models.OrderStatusPending || strings.TrimSpace(input.ClaimToken) == "" {
		return ErrOrderStatusChanged
	}
	result := tx.Model(&models.Order{}).
		Where("order_id = ? AND status = ? AND payment_claim_token = ?", current.OrderID, models.OrderStatusPending, input.ClaimToken).
		Updates(map[string]interface{}{
			"status": models.OrderStatusCancelled, "cancelled_at": input.Now, "cancel_reason": input.CancelReason,
			"payment_init_status": input.PaymentInitStatus, "payment_payload_encrypted": "", "payment_next_check_at": nil,
			"remark": input.AuditDetail, "updated_at": input.Now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrShopPaymentClaimLost
	}
	if input.ReleaseProduct {
		if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, current, input.Now); err != nil {
			return err
		}
		if err := releaseReservedOrderProductStock(tx, current); err != nil {
			return err
		}
		if err := releasePromotionUsageReservation(tx, current, input.Now); err != nil {
			return err
		}
	}
	if err := models.CreateOrderAuditLog(tx, current, models.OrderAuditExpired,
		input.AuditDetail, "system", "reconciliation", "system", "reconciliation", reconciliationLoopbackSource); err != nil {
		return err
	}
	current.Status = models.OrderStatusCancelled
	current.PaymentInitStatus = input.PaymentInitStatus
	current.CancelReason = input.CancelReason
	current.CancelledAt = &input.Now
	return nil
}

func (s *ReconciliationService) confirmManagedShopPayment(order *models.Order, input ShopPaymentConfirmationInput, closeBeforeConfirmation, releaseProduct bool) error {
	if order == nil || strings.TrimSpace(order.PaymentClaimToken) == "" {
		return ErrShopPaymentClaimLost
	}
	err := s.withManagedShopPaymentClaim(order, func(tx *gorm.DB, current *models.Order, now time.Time) error {
		if closeBeforeConfirmation {
			if err := s.closeManagedShopOrderTx(tx, current, managedShopOrderCloseInput{
				ClaimToken: order.PaymentClaimToken, PaymentInitStatus: "manual_review",
				CancelReason: "payment_timeout_unknown", AuditDetail: "到期查询发现迟到或付款时间不明",
				ReleaseProduct: releaseProduct, Now: now,
			}); err != nil {
				return err
			}
		}
		_, err := NewShopPaymentConfirmationService(tx).ConfirmPaid(context.Background(), input)
		return err
	})
	if err == nil && closeBeforeConfirmation {
		NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
		if releaseProduct && hasReservedOrderProductStock(order) {
			invalidateScopedProductListCache()
		}
	}
	return err
}

// getProvider 获取支付提供商
func (s *ReconciliationService) getProvider(channel *models.PaymentChannel) (payment.Provider, error) {
	if s.providerResolver != nil {
		return s.providerResolver(channel)
	}
	switch channel.Code {
	case "alipay":
		config := &payment.AlipayConfig{}
		if channel.Config != "" {
			if err := parseConfig(channel.Config, config); err != nil {
				return nil, err
			}
		}
		return alipay.New(config)

	case "wxpay", "wechat":
		config := &payment.WxpayConfig{}
		if channel.Config != "" {
			if err := parseConfig(channel.Config, config); err != nil {
				return nil, err
			}
		}
		return wxpay.New(config)

	default:
		return nil, fmt.Errorf("unsupported payment channel: %s", channel.Code)
	}
}

// markOrderPaid 标记订单已支付
func (s *ReconciliationService) markOrderPaid(order *models.Order, queryResp *payment.QueryOrderResponse) error {
	if isManagedShopOrder(order) {
		return ErrShopPaymentEvidenceInvalid
	}
	updated := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var paidAt time.Time
		if queryResp.PaidAt != nil {
			paidAt = models.NormalizePaymentTime(*queryResp.PaidAt)
		} else {
			paidAt = time.Now().UTC()
		}

		if queryResp.TradeNo != "" {
			var existingCount int64
			if err := tx.Model(&models.Order{}).
				Where("payment_no = ? AND order_no <> ? AND status <> ?", queryResp.TradeNo, order.OrderNo, models.OrderStatusCancelled).
				Count(&existingCount).Error; err != nil {
				return err
			}
			if existingCount > 0 {
				kit.SugaredLogger.Warnf("reconciliation: trade number already used, skip order=%s trade_no=%s", order.OrderNo, queryResp.TradeNo)
				return nil
			}
		}
		if order.Source == "shop" {
			settled, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).SettleReservation(tx, order, paidAt)
			if err != nil {
				return err
			}
			if !settled {
				return ErrPaymentLimitReservationUnavailable
			}
		}

		updates := models.PaymentTimeFields(paidAt)
		updates["status"] = models.OrderStatusPaid
		updates["payment_no"] = queryResp.TradeNo

		result := tx.Model(&models.Order{}).
			Where("order_no = ? AND status = ?", order.OrderNo, models.OrderStatusPending).
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		updated = true
		if err := consumePromotionUsageReservation(tx, order, paidAt); err != nil {
			return err
		}

		// 记录审计日志
		return models.CreateOrderAuditLog(tx, order, models.OrderAuditPaid,
			"对账系统自动补单", "system", "reconciliation", "system", "reconciliation", reconciliationLoopbackSource)
	})
	if err != nil {
		return err
	}
	if updated {
		NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	}
	return nil
}

// markOrderClosed 标记订单已关闭
func (s *ReconciliationService) markOrderClosed(order *models.Order, reason string) error {
	updated := false
	productSoldChanged := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		updates := map[string]interface{}{
			"status":       models.OrderStatusCancelled,
			"cancelled_at": now,
		}

		result := tx.Model(&models.Order{}).
			Where("order_no = ? AND status = ?", order.OrderNo, models.OrderStatusPending).
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		updated = true
		if order.Source == "shop" {
			if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, order, now); err != nil {
				return err
			}
		}

		if order.ProductID != "" {
			quantity := int(order.Quantity)
			if quantity <= 0 {
				quantity = 1
			}
			productResult := tx.Model(&models.Product{}).
				Where("product_id = ? AND app_id = ? AND sold >= ?", order.ProductID, order.AppID, quantity).
				UpdateColumn("sold", gorm.Expr("sold - ?", quantity))
			if productResult.Error != nil {
				return productResult.Error
			}
			if productResult.RowsAffected > 0 {
				productSoldChanged = true
			}
		}
		if err := releasePromotionUsageReservation(tx, order, now); err != nil {
			return err
		}

		// 记录审计日志
		return models.CreateOrderAuditLog(tx, order, models.OrderAuditExpired,
			reason, "system", "reconciliation", "system", "reconciliation", reconciliationLoopbackSource)
	})
	if err != nil {
		return err
	}
	if updated {
		NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	}
	if productSoldChanged {
		invalidateScopedProductListCache()
	}
	return nil
}

// parseConfig 解析配置
func parseConfig(configStr string, config interface{}) error {
	return json.Unmarshal([]byte(configStr), config)
}

// StartReconciliationScheduler 启动对账定时任务（每5分钟）
func StartReconciliationScheduler() {
	stop := make(chan struct{})
	if !serviceSchedulerWaits.begin("reconciliation", func() { close(stop) }) {
		return
	}
	ticker := time.NewTicker(5 * time.Minute)
	go func() {
		defer serviceSchedulerWaits.finish("reconciliation")
		// recover 防止 panic 让对账（支付补单兜底）永久停摆且无人察觉
		defer func() {
			if r := recover(); r != nil {
				kit.SugaredLogger.Error("reconciliation scheduler panicked: %v", r)
				alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
					"scheduler_panic:reconciliation",
					"对账调度器崩溃",
					fmt.Sprintf("对账调度器 goroutine panic，已停止，依赖对账补单的丢单将无法恢复，需运维介入: %v", r),
				)
			}
		}()
		// 启动后延迟1分钟执行第一次
		delay := time.NewTimer(1 * time.Minute)
		select {
		case <-stop:
			if !delay.Stop() {
				select {
				case <-delay.C:
				default:
				}
			}
			return
		case <-delay.C:
		}
		select {
		case <-stop:
			return
		default:
		}
		runAsSchedulerLeaseOwner(GetReconciliationService().db, "reconciliation", func() {
			if _, err := GetReconciliationService().ReconcileOrders(); err != nil {
				kit.SugaredLogger.Warnf("order reconciliation failed: %v", err)
			}
		})

		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				select {
				case <-stop:
					return
				default:
				}
				kit.SugaredLogger.Info("starting order reconciliation...")
				runAsSchedulerLeaseOwner(GetReconciliationService().db, "reconciliation", func() {
					if _, err := GetReconciliationService().ReconcileOrders(); err != nil {
						kit.SugaredLogger.Warnf("order reconciliation failed: %v", err)
					}
				})
			}
		}
	}()
}

func StopReconciliationScheduler() {
	serviceSchedulerWaits.stop("reconciliation")
}

func WaitReconciliationScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait("reconciliation", ctx)
}

// ReconcileSingleOrder 对账单个订单（手动触发）
func (s *ReconciliationService) ReconcileSingleOrder(orderNo string) (*ReconciliationResult, error) {
	var order models.Order
	if err := s.db.Where("order_no = ?", orderNo).First(&order).Error; err != nil {
		return nil, fmt.Errorf("order not found: %s", orderNo)
	}

	result := s.reconcileOrderWithMode(&order, true)
	return &result, nil
}

// GetReconciliationStats 获取对账统计
func (s *ReconciliationService) GetReconciliationStats() (map[string]interface{}, error) {
	var pendingCount int64
	var expiredCount int64

	now := time.Now()
	thirtyMinutesAgo := now.Add(-30 * time.Minute)

	s.db.Model(&models.Order{}).Where("status = ?", models.OrderStatusPending).Count(&pendingCount)
	s.db.Model(&models.Order{}).Where("status = ? AND created_at < ?", models.OrderStatusPending, thirtyMinutesAgo).Count(&expiredCount)

	var lastState *models.PaymentReconciliationState
	var state models.PaymentReconciliationState
	if err := s.db.Where("task_name = ?", models.PaymentReconciliationTaskOrders).First(&state).Error; err == nil {
		lastState = &state
	}

	return map[string]interface{}{
		"pending_orders":      pendingCount,
		"expired_orders":      expiredCount, // 超过30分钟未支付的
		"last_reconciliation": lastState,
	}, nil
}
