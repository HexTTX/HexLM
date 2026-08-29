/******************************************************************************
 *  File: internal/services/reconciliation.go
 *  Description: Business service for reconciliation, providing ReconciliationResult and related types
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
	"strings"
	"sync"
	"sync/atomic"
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
	running          atomic.Bool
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

type reconciliationQueryFailureInput struct {
	Channel              *models.PaymentChannel
	Provider             payment.Provider
	Result               ReconciliationResult
	ManagedShop          bool
	LegacyShop           bool
	LegacyReleaseProduct bool
	QueryErr             error
	QueryCheckedAt       time.Time
}

type unclaimedShopOrderCloseInput struct {
	PaymentInitStatus string
	CancelReason      string
	AuditDetail       string
	ReleaseProduct    bool
}

const (
	managedShopPaymentClaimTTL   = 2 * time.Minute
	reconciliationAppIDScope     = serviceAppIDScope
	reconciliationOrderIDScope   = "order_id = ?"
	reconciliationLoopbackSource = "127.0.0.1"
)

var ErrShopPaymentClaimLost = errors.New("shop payment claim is no longer valid")
var ErrReconciliationOrderNotFound = errors.New("reconciliation order not found")
var ErrReconciliationAlreadyRunning = errors.New("reconciliation already running")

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

// WithContext returns a request-scoped service without changing the shared scheduler instance.
func (s *ReconciliationService) WithContext(ctx context.Context) *ReconciliationService {
	if ctx == nil {
		return s
	}
	return &ReconciliationService{
		db:               s.db.WithContext(ctx),
		providerResolver: s.providerResolver,
		now:              s.now,
	}
}

func (s *ReconciliationService) nowUTC() time.Time {
	if s != nil && s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

// ReconcileOrders 对账订单（查询待支付订单并核对状态）
func (s *ReconciliationService) ReconcileOrders() (*ReconciliationReport, error) {
	if !s.running.CompareAndSwap(false, true) {
		return nil, ErrReconciliationAlreadyRunning
	}
	defer s.running.Store(false)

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
	shopNow := s.nowUTC()
	oneMinuteAgo := time.Now().Add(-1 * time.Minute)
	orders, err := s.loadReconciliationOrders(shopNow, oneMinuteAgo)
	if err != nil {
		finalErr = fmt.Errorf("query pending orders: %w", err)
		finalizeReconciliationReport(report)
		return nil, finalErr
	}

	report.TotalChecked = len(orders)
	if len(orders) == 0 {
		finalizeReconciliationReport(report)
		return report, nil
	}

	kit.SugaredLogger.Infof("reconciliation: checking %d pending orders", len(orders))

	for _, order := range orders {
		result := s.reconcileOrderWithMode(&order, false)
		report.Results = append(report.Results, result)
		countReconciliationResult(report, result)
	}

	finalizeReconciliationReport(report)

	kit.SugaredLogger.Infof("reconciliation completed: total=%d, synced=%d, fixed=%d, errors=%d, duration=%v",
		report.TotalChecked, report.SyncedCount, report.FixedCount, report.ErrorCount, report.Duration)

	return report, nil
}

func (s *ReconciliationService) loadReconciliationOrders(shopNow, oneMinuteAgo time.Time) ([]models.Order, error) {
	var orders []models.Order
	err := s.db.Where(`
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
		Limit(100).
		Find(&orders).Error
	return orders, err
}

func finalizeReconciliationReport(report *ReconciliationReport) {
	report.EndTime = time.Now()
	report.Duration = report.EndTime.Sub(report.StartTime)
}

func countReconciliationResult(report *ReconciliationReport, result ReconciliationResult) {
	switch result.Action {
	case "synced":
		report.SyncedCount++
	case "fixed":
		report.FixedCount++
	case "error":
		report.ErrorCount++
	}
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
	return s.db.Where(serviceTaskNameScope, state.TaskName).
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
		Where(serviceTaskNameScope, models.PaymentReconciliationTaskOrders).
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
	result := newReconciliationResult(order)
	managedShop := order.Source == "shop" && order.ShopContractVersion > 0
	legacyShop := isLegacyShopOrder(order)
	now := s.nowUTC()

	if managedShop {
		claimed, claimResult, handled := s.claimManagedShopPaymentForReconciliation(order, force, result)
		if handled {
			return claimResult
		}
		order = claimed
		defer func() { _ = s.releaseManagedShopPaymentClaim(order) }()
	}

	channel, channelErr := s.resolveReconciliationPaymentChannel(order)
	if channelErr != nil {
		return s.handleReconciliationChannelFailure(order, result, managedShop, legacyShop, now)
	}

	legacyReleaseProduct, legacyResult, handled := s.prepareLegacyShopReconciliation(order, &channel, result)
	if handled {
		return legacyResult
	}

	provider, providerErr := s.getProvider(&channel)
	if providerErr != nil {
		return s.handleReconciliationProviderFailure(order, result, managedShop, legacyShop, providerErr, now)
	}

	queryResp, queryCheckedAt, queryErr := s.queryReconciliationPayment(provider, order)
	if queryErr != nil {
		return s.handleReconciliationQueryFailure(order, reconciliationQueryFailureInput{
			Channel: &channel, Provider: provider, Result: result,
			ManagedShop: managedShop, LegacyShop: legacyShop, LegacyReleaseProduct: legacyReleaseProduct,
			QueryErr: queryErr, QueryCheckedAt: queryCheckedAt,
		})
	}
	if !reconciliationPaymentOrderMatches(order, queryResp) {
		return s.handleReconciliationOrderNumberMismatch(order, result, managedShop, legacyShop, queryCheckedAt)
	}

	result.ChannelOrderNo = queryResp.TradeNo
	result.ChannelStatus = string(queryResp.Status)
	if managedShop {
		return s.reconcileManagedShopPaymentQuery(order, &channel, queryResp, result, queryCheckedAt)
	}
	if legacyShop {
		return s.reconcileLegacyShopPaymentQuery(order, &channel, queryResp, result, legacyReleaseProduct)
	}
	return s.reconcileOrdinaryPaymentQuery(order, queryResp, result)
}

func newReconciliationResult(order *models.Order) ReconciliationResult {
	return ReconciliationResult{
		OrderNo:     order.OrderNo,
		LocalStatus: order.Status,
		Amount:      order.TotalAmount,
		Action:      "ignored",
	}
}

func isLegacyShopOrder(order *models.Order) bool {
	return order != nil && order.Source == "shop" && order.ShopContractVersion <= 0
}

func (s *ReconciliationService) claimManagedShopPaymentForReconciliation(order *models.Order, force bool, result ReconciliationResult) (*models.Order, ReconciliationResult, bool) {
	claimed, claimErr := s.claimManagedShopPaymentOrder(order, force)
	if claimErr == nil {
		return claimed, result, false
	}
	if errors.Is(claimErr, ErrShopPaymentClaimLost) || errors.Is(claimErr, ErrShopAppClaimBusy) {
		result.Action = "ignored"
		result.Message = "shop payment work is not claimable"
		return nil, result, true
	}
	result.Action = "error"
	result.Message = fmt.Sprintf("claim shop payment work: %v", claimErr)
	return nil, result, true
}

func (s *ReconciliationService) resolveReconciliationPaymentChannel(order *models.Order) (models.PaymentChannel, error) {
	if order.ShopContractVersion > 0 && strings.TrimSpace(order.PaymentChannelSnapshotEncrypted) != "" {
		return reconciliationPaymentChannelFromSnapshot(order)
	}
	return s.resolveLiveReconciliationPaymentChannel(order)
}

func reconciliationPaymentChannelFromSnapshot(order *models.Order) (models.PaymentChannel, error) {
	plaintext, err := kit.DecryptShopSecret(order.PaymentChannelSnapshotEncrypted, shopPaymentSnapshotDomain)
	if err != nil {
		return models.PaymentChannel{}, err
	}
	var snapshot shopPaymentChannelSnapshot
	if err := json.Unmarshal([]byte(plaintext), &snapshot); err != nil || order.PaymentChannelID == nil || snapshot.ID != strings.TrimSpace(*order.PaymentChannelID) {
		return models.PaymentChannel{}, ErrShopPaymentEvidenceInvalid
	}
	return models.PaymentChannel{
		ID: snapshot.ID, Code: snapshot.Code, Name: snapshot.Name, Type: snapshot.Type,
		Config: snapshot.Config, Status: models.PaymentChannelStatusActive,
	}, nil
}

func (s *ReconciliationService) resolveLiveReconciliationPaymentChannel(order *models.Order) (models.PaymentChannel, error) {
	var app models.App
	if err := s.db.Select("user_id").Where(reconciliationAppIDScope, order.AppID).First(&app).Error; err != nil {
		return models.PaymentChannel{}, err
	}
	if order.PaymentChannelID != nil && strings.TrimSpace(*order.PaymentChannelID) != "" {
		var channel models.PaymentChannel
		err := s.db.Where("id = ? AND user_id = ? AND status = ?", *order.PaymentChannelID, app.UserID, models.PaymentChannelStatusActive).First(&channel).Error
		return channel, err
	}
	return s.resolveLegacyReconciliationPaymentChannel(order, app.UserID)
}

func (s *ReconciliationService) resolveLegacyReconciliationPaymentChannel(order *models.Order, userID string) (models.PaymentChannel, error) {
	var channels []models.PaymentChannel
	if err := s.db.Where("code = ? AND user_id = ? AND status = ?", order.PaymentMethod, userID, models.PaymentChannelStatusActive).Limit(2).Find(&channels).Error; err != nil {
		return models.PaymentChannel{}, err
	}
	if len(channels) != 1 {
		return models.PaymentChannel{}, gorm.ErrRecordNotFound
	}
	return channels[0], nil
}

func (s *ReconciliationService) handleReconciliationChannelFailure(order *models.Order, result ReconciliationResult, managedShop, legacyShop bool, now time.Time) ReconciliationResult {
	if managedShop {
		return s.handleManagedShopPaymentFailure(order, result, now,
			"商城支付渠道快照不可用，到期后转人工核对",
			"expired shop order isolated after payment snapshot failure",
			"商城支付渠道快照不可用；订单保持原状态")
	}
	if legacyShop {
		return s.isolateLegacyShopOrder(order, result, "legacy_payment_channel_unverifiable")
	}
	result.Action = "error"
	result.Message = fmt.Sprintf("channel not found: %s", order.PaymentMethod)
	return result
}

func (s *ReconciliationService) prepareLegacyShopReconciliation(order *models.Order, channel *models.PaymentChannel, result ReconciliationResult) (bool, ReconciliationResult, bool) {
	if !isLegacyShopOrder(order) {
		return false, result, false
	}
	valid, canReleaseProduct, err := s.hasLegacyShopReservationEvidence(order, channel)
	if err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("validate legacy shop evidence: %v", err)
		return false, result, true
	}
	if !valid {
		return false, s.isolateLegacyShopOrder(order, result, "legacy_payment_evidence_missing"), true
	}
	return canReleaseProduct, result, false
}

func (s *ReconciliationService) handleReconciliationProviderFailure(order *models.Order, result ReconciliationResult, managedShop, legacyShop bool, providerErr error, now time.Time) ReconciliationResult {
	if managedShop {
		return s.handleManagedShopPaymentFailure(order, result, now,
			"支付渠道无法查询，到期后转人工核对",
			"expired shop order isolated after provider resolution failure",
			fmt.Sprintf("get shop provider failed: %v", providerErr))
	}
	if legacyShop {
		return s.isolateLegacyShopOrder(order, result, "legacy_payment_provider_unavailable")
	}
	result.Action = "error"
	result.Message = fmt.Sprintf("get provider failed: %v", providerErr)
	return result
}

func (s *ReconciliationService) handleManagedShopPaymentFailure(order *models.Order, result ReconciliationResult, now time.Time, auditDetail, expiredMessage, openMessage string) ReconciliationResult {
	if shopOrderExpiryReached(order, now) {
		if err := s.closeShopOrder(order, "manual_review", "payment_timeout_unknown", auditDetail, s.hasTrustedManagedShopReleaseEvidence(order)); err != nil {
			result.Action = "error"
			result.Message = fmt.Sprintf("close expired shop order: %v", err)
			return result
		}
		result.Action = "fixed"
		result.Message = expiredMessage
		return result
	}
	if err := s.rescheduleManagedShopPaymentCheck(order, now); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("reschedule managed shop payment check: %v", err)
		return result
	}
	result.Action = "manual_review"
	result.Message = openMessage
	return result
}

func (s *ReconciliationService) queryReconciliationPayment(provider payment.Provider, order *models.Order) (*payment.QueryOrderResponse, time.Time, error) {
	queryResp, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: order.OrderNo})
	queryCheckedAt := s.nowUTC()
	if err == nil && queryResp == nil {
		err = ErrShopPaymentEvidenceInvalid
	}
	return queryResp, queryCheckedAt, err
}

func (s *ReconciliationService) handleReconciliationQueryFailure(order *models.Order, input reconciliationQueryFailureInput) ReconciliationResult {
	if input.ManagedShop {
		return s.handleManagedShopQueryFailure(order, input.Channel, input.Provider, input.Result, input.QueryErr, input.QueryCheckedAt)
	}
	if input.LegacyShop {
		return s.handleLegacyShopQueryFailure(order, input.Result, input.LegacyReleaseProduct)
	}
	input.Result.Action = "error"
	input.Result.Message = fmt.Sprintf("query order failed: %v", input.QueryErr)
	return input.Result
}

func (s *ReconciliationService) handleManagedShopQueryFailure(order *models.Order, channel *models.PaymentChannel, provider payment.Provider, result ReconciliationResult, queryErr error, queryCheckedAt time.Time) ReconciliationResult {
	if canRebuildManagedShopPayment(order, provider, queryErr, queryCheckedAt) {
		return s.rebuildManagedShopPayment(order, channel, provider, result)
	}
	return s.handleManagedShopPaymentFailure(order, result, queryCheckedAt,
		"支付查询失败，到期后转人工核对",
		"expired shop order isolated after unknown query",
		"渠道查询结果未知；订单保持原状态")
}

func canRebuildManagedShopPayment(order *models.Order, provider payment.Provider, queryErr error, queryCheckedAt time.Time) bool {
	return !shopOrderExpiryReached(order, queryCheckedAt) &&
		(order.PaymentInitStatus == "unknown" || order.PaymentInitStatus == "initializing") &&
		provider.Capabilities().CreateIdempotent &&
		payment.GetErrorCode(queryErr) == payment.ErrCodeOrderNotFound
}

func (s *ReconciliationService) rebuildManagedShopPayment(order *models.Order, channel *models.PaymentChannel, provider payment.Provider, result ReconciliationResult) ReconciliationResult {
	createResponse, createErr := provider.CreatePayment(managedShopCreatePaymentRequest(order, channel))
	if createErr == nil {
		createErr = ValidateShopPaymentPresentation(createResponse)
	}
	if createErr != nil {
		if scheduleErr := s.rescheduleManagedShopPaymentCheck(order, s.nowUTC()); scheduleErr != nil {
			result.Action = "error"
			result.Message = fmt.Sprintf("reschedule idempotent payment initialization: %v", scheduleErr)
			return result
		}
		result.Action = "synced"
		result.Message = "idempotent payment initialization remains unknown"
		return result
	}
	if err := s.markManagedShopPaymentInitialized(order, createResponse); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("persist idempotent payment initialization: %v", err)
		return result
	}
	result.Action = "fixed"
	result.Message = "shop payment entry restored by idempotent initialization"
	return result
}

func (s *ReconciliationService) handleLegacyShopQueryFailure(order *models.Order, result ReconciliationResult, releaseProduct bool) ReconciliationResult {
	if order.Status != models.OrderStatusPending {
		return s.isolateLegacyShopOrder(order, result, "legacy_paid_query_unknown")
	}
	if err := s.closeShopOrder(order, "manual_review", "legacy_payment_unknown", "历史商城支付查询结果未知", releaseProduct); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("close legacy shop order: %v", err)
		return result
	}
	result.Action = "fixed"
	result.Message = "legacy shop order isolated after unknown query"
	return result
}

func reconciliationPaymentOrderMatches(order *models.Order, queryResp *payment.QueryOrderResponse) bool {
	return strings.TrimSpace(queryResp.OrderNo) != "" && strings.TrimSpace(queryResp.OrderNo) == strings.TrimSpace(order.OrderNo)
}

func (s *ReconciliationService) handleReconciliationOrderNumberMismatch(order *models.Order, result ReconciliationResult, managedShop, legacyShop bool, queryCheckedAt time.Time) ReconciliationResult {
	if managedShop {
		return s.handleManagedShopOrderNumberMismatch(order, result, queryCheckedAt)
	}
	if legacyShop {
		return s.isolateLegacyShopOrder(order, result, "legacy_payment_order_number_mismatch")
	}
	result.Action = "error"
	result.Message = "payment provider returned a mismatched order number"
	return result
}

func (s *ReconciliationService) handleManagedShopOrderNumberMismatch(order *models.Order, result ReconciliationResult, queryCheckedAt time.Time) ReconciliationResult {
	if shopOrderExpiryReached(order, queryCheckedAt) {
		if err := s.closeShopOrder(order, "manual_review", "payment_timeout_unknown", "到期支付查询返回了不匹配的订单号", s.hasTrustedManagedShopReleaseEvidence(order)); err != nil {
			result.Action = "error"
			result.Message = fmt.Sprintf("close expired mismatched shop payment query: %v", err)
			return result
		}
		result.Action = "fixed"
		result.Message = "expired shop order isolated after mismatched payment query"
		return result
	}
	if err := s.rescheduleManagedShopPaymentCheck(order, s.nowUTC()); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("reschedule mismatched shop payment query: %v", err)
		return result
	}
	result.Action = "manual_review"
	result.Message = "payment provider returned a mismatched order number"
	return result
}

func (s *ReconciliationService) reconcileManagedShopPaymentQuery(order *models.Order, channel *models.PaymentChannel, queryResp *payment.QueryOrderResponse, result ReconciliationResult, queryCheckedAt time.Time) ReconciliationResult {
	switch reconciliationPaymentDisposition(queryResp) {
	case payment.QueryDispositionPaid:
		return s.confirmManagedShopPaymentQuery(order, channel, queryResp, result, queryCheckedAt)
	case payment.QueryDispositionDefinitivelyUnpaid:
		return s.closeManagedShopPaymentAfterUnpaidQuery(order, result, queryCheckedAt)
	default:
		return s.rescheduleManagedShopPaymentAfterOpenQuery(order, result, queryCheckedAt)
	}
}

func reconciliationPaymentDisposition(queryResp *payment.QueryOrderResponse) payment.QueryDisposition {
	if queryResp.Disposition != "" {
		return queryResp.Disposition
	}
	return payment.QueryDispositionForStatus(queryResp.Status)
}

func (s *ReconciliationService) confirmManagedShopPaymentQuery(order *models.Order, channel *models.PaymentChannel, queryResp *payment.QueryOrderResponse, result ReconciliationResult, queryCheckedAt time.Time) ReconciliationResult {
	expired := shopOrderExpiryReached(order, queryCheckedAt)
	closeBeforeConfirmation := expired && (queryResp.PaidAt == nil || (order.ExpiresAt != nil && queryResp.PaidAt.After(*order.ExpiresAt)))
	releaseProduct := closeBeforeConfirmation && s.hasTrustedManagedShopReleaseEvidence(order)
	err := s.confirmManagedShopPayment(order, ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: normalizeShopPaymentProvider(channel.Code), PaymentChannelID: channel.ID,
		ChannelScope: channel.ID, TradeNo: queryResp.TradeNo, Currency: queryResp.Currency,
		AmountMinor: queryResp.AmountMinor, PaidAt: paymentTimeValue(queryResp.PaidAt), Disposition: reconciliationPaymentDisposition(queryResp),
		AllowLatePayment: closeBeforeConfirmation && queryResp.PaidAt != nil, VerifiedBy: "reconciliation",
	}, closeBeforeConfirmation, releaseProduct)
	if err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("confirm shop payment failed: %v", err)
		return result
	}
	result.Action = "fixed"
	result.Message = "shop order confirmed through canonical payment service"
	return result
}

func (s *ReconciliationService) closeManagedShopPaymentAfterUnpaidQuery(order *models.Order, result ReconciliationResult, queryCheckedAt time.Time) ReconciliationResult {
	if !shopOrderExpiryReached(order, queryCheckedAt) {
		if err := s.rescheduleManagedShopPaymentCheck(order, queryCheckedAt); err != nil {
			result.Action = "error"
			result.Message = fmt.Sprintf("reschedule managed shop payment check: %v", err)
			return result
		}
		result.Action = "synced"
		result.Message = "definitive unpaid evidence recorded before checkout expiry"
		return result
	}
	if err := s.closeShopOrder(order, "closed", "payment_timeout_unpaid", "渠道订单已明确未支付", s.hasTrustedManagedShopReleaseEvidence(order)); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("mark order closed failed: %v", err)
		return result
	}
	result.Action = "fixed"
	result.Message = "shop order closed after definitive unpaid evidence"
	return result
}

func (s *ReconciliationService) rescheduleManagedShopPaymentAfterOpenQuery(order *models.Order, result ReconciliationResult, queryCheckedAt time.Time) ReconciliationResult {
	if shopOrderExpiryReached(order, queryCheckedAt) {
		if err := s.closeShopOrder(order, "manual_review", "payment_timeout_unknown", "到期查询仍无法确认支付结果", s.hasTrustedManagedShopReleaseEvidence(order)); err != nil {
			result.Action = "error"
			result.Message = fmt.Sprintf("close expired shop order: %v", err)
			return result
		}
		result.Action = "fixed"
		result.Message = "expired shop order moved to payment manual review"
		return result
	}
	if err := s.rescheduleManagedShopPaymentCheck(order, queryCheckedAt); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("reschedule managed shop payment check: %v", err)
		return result
	}
	result.Action = "synced"
	result.Message = "shop payment remains open; next query scheduled"
	return result
}

func (s *ReconciliationService) reconcileLegacyShopPaymentQuery(order *models.Order, channel *models.PaymentChannel, queryResp *payment.QueryOrderResponse, result ReconciliationResult, releaseProduct bool) ReconciliationResult {
	switch reconciliationPaymentDisposition(queryResp) {
	case payment.QueryDispositionPaid:
		return s.confirmLegacyShopPaymentQuery(order, channel, queryResp, result)
	case payment.QueryDispositionDefinitivelyUnpaid:
		return s.closeLegacyShopPaymentAfterUnpaidQuery(order, result, releaseProduct)
	default:
		return s.closeLegacyShopPaymentAfterUnknownQuery(order, result, releaseProduct)
	}
}

func (s *ReconciliationService) confirmLegacyShopPaymentQuery(order *models.Order, channel *models.PaymentChannel, queryResp *payment.QueryOrderResponse, result ReconciliationResult) ReconciliationResult {
	_, err := NewShopPaymentConfirmationService(s.db).ConfirmPaid(context.Background(), ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: normalizeShopPaymentProvider(channel.Code), PaymentChannelID: channel.ID,
		ChannelScope: channel.ID, TradeNo: queryResp.TradeNo, Currency: queryResp.Currency,
		AmountMinor: queryResp.AmountMinor, PaidAt: paymentTimeValue(queryResp.PaidAt),
		Disposition: reconciliationPaymentDisposition(queryResp), VerifiedBy: "legacy_reconciliation",
	})
	if err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("confirm legacy shop payment: %v", err)
		return result
	}
	result.Action = "fixed"
	result.Message = "legacy shop payment verified for manual review"
	return result
}

func (s *ReconciliationService) closeLegacyShopPaymentAfterUnpaidQuery(order *models.Order, result ReconciliationResult, releaseProduct bool) ReconciliationResult {
	if order.Status != models.OrderStatusPending {
		return s.isolateLegacyShopOrder(order, result, "legacy_paid_query_conflict")
	}
	if err := s.closeShopOrder(order, "closed", "legacy_payment_unpaid", "历史商城订单已明确未支付", releaseProduct); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("close legacy shop order: %v", err)
		return result
	}
	result.Action = "fixed"
	result.Message = "legacy shop order closed after definitive unpaid evidence"
	return result
}

func (s *ReconciliationService) closeLegacyShopPaymentAfterUnknownQuery(order *models.Order, result ReconciliationResult, releaseProduct bool) ReconciliationResult {
	if order.Status != models.OrderStatusPending {
		return s.isolateLegacyShopOrder(order, result, "legacy_paid_query_unknown")
	}
	if err := s.closeShopOrder(order, "manual_review", "legacy_payment_unknown", "历史商城订单支付结果未知", releaseProduct); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("isolate legacy shop order: %v", err)
		return result
	}
	result.Action = "fixed"
	result.Message = "legacy shop order moved to manual review"
	return result
}

func (s *ReconciliationService) reconcileOrdinaryPaymentQuery(order *models.Order, queryResp *payment.QueryOrderResponse, result ReconciliationResult) ReconciliationResult {
	switch queryResp.Status {
	case payment.PaymentStatusPaid:
		return s.markOrdinaryReconciledOrderPaid(order, queryResp, result)
	case payment.PaymentStatusCancelled:
		return s.markOrdinaryReconciledOrderClosed(order, result, "渠道订单已关闭", "order closed (channel shows closed)")
	case payment.PaymentStatusPending:
		return s.reconcileOrdinaryPendingPayment(order, result)
	default:
		result.Action = "synced"
		result.Message = fmt.Sprintf("status matched (%s)", queryResp.Status)
		return result
	}
}

func (s *ReconciliationService) markOrdinaryReconciledOrderPaid(order *models.Order, queryResp *payment.QueryOrderResponse, result ReconciliationResult) ReconciliationResult {
	result.PaidAt = queryResp.PaidAt
	if err := s.markOrderPaid(order, queryResp); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("mark order paid failed: %v", err)
		return result
	}
	result.Action = "fixed"
	result.Message = "order synced from channel (auto fixed)"
	kit.SugaredLogger.Warnf("reconciliation: order %s auto fixed (was pending, channel shows paid)", order.OrderNo)
	return result
}

func (s *ReconciliationService) markOrdinaryReconciledOrderClosed(order *models.Order, result ReconciliationResult, reason, message string) ReconciliationResult {
	if err := s.markOrderClosed(order, reason); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("mark order closed failed: %v", err)
		return result
	}
	result.Action = "fixed"
	result.Message = message
	return result
}

func (s *ReconciliationService) reconcileOrdinaryPendingPayment(order *models.Order, result ReconciliationResult) ReconciliationResult {
	if time.Since(order.CreatedAt) <= 30*time.Minute {
		result.Action = "synced"
		result.Message = "status matched (pending)"
		return result
	}
	if err := s.markOrderClosed(order, "订单超时未支付"); err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("close expired order failed: %v", err)
		return result
	}
	result.Action = "synced"
	result.Message = "order closed (expired)"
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

func (s *ReconciliationService) lockClaimableManagedShopPayment(tx *gorm.DB, candidate *models.Order, force bool) (models.App, models.Order, time.Time, error) {
	// App is always locked before Order so deletion and all payment workers
	// acquire lifecycle rows in one deterministic order.
	app, err := lockManagedShopAppForPaymentClaim(tx, candidate)
	if err != nil {
		return app, models.Order{}, time.Time{}, err
	}

	current, err := lockManagedShopOrderForPaymentClaim(tx, candidate)
	if err != nil {
		return app, current, time.Time{}, err
	}
	lockedNow := s.nowUTC()
	if app.LifecycleState != "active" || app.LifecycleFence != candidate.LifecycleFence {
		return app, current, lockedNow, ErrShopPaymentClaimLost
	}
	if app.LifecycleClaimToken != "" && (app.LifecycleClaimExpiresAt == nil || app.LifecycleClaimExpiresAt.After(lockedNow)) {
		return app, current, lockedNow, ErrShopAppClaimBusy
	}
	if current.AppID != app.AppID || current.Source != "shop" || current.ShopContractVersion <= 0 ||
		current.Status != models.OrderStatusPending || current.LifecycleFence != app.LifecycleFence {
		return app, current, lockedNow, ErrShopPaymentClaimLost
	}
	if !force && !managedShopPaymentCheckDue(&current, lockedNow) {
		return app, current, lockedNow, ErrShopPaymentClaimLost
	}
	if current.PaymentClaimToken != "" && (current.PaymentClaimExpiresAt == nil || current.PaymentClaimExpiresAt.After(lockedNow)) {
		return app, current, lockedNow, ErrShopAppClaimBusy
	}
	return app, current, lockedNow, nil
}

func lockManagedShopAppForPaymentClaim(tx *gorm.DB, candidate *models.Order) (models.App, error) {
	var app models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationAppIDScope, candidate.AppID).First(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return app, ErrShopPaymentClaimLost
		}
		return app, err
	}
	return app, nil
}

func lockManagedShopOrderForPaymentClaim(tx *gorm.DB, candidate *models.Order) (models.Order, error) {
	var current models.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationOrderIDScope, candidate.OrderID).First(&current).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return current, ErrShopPaymentClaimLost
		}
		return current, err
	}
	return current, nil
}

func persistManagedShopPaymentClaim(tx *gorm.DB, app *models.App, order *models.Order, token string, claimedAt, expiresAt time.Time) error {
	appResult := tx.Model(&models.App{}).
		Where("app_id = ? AND lifecycle_state = ? AND lifecycle_fence = ? AND lifecycle_claim_token = ?", app.AppID, "active", app.LifecycleFence, app.LifecycleClaimToken).
		Updates(map[string]interface{}{
			"lifecycle_claim_token": token, "lifecycle_claimed_at": claimedAt, "lifecycle_claim_expires_at": expiresAt,
		})
	if appResult.Error != nil {
		return appResult.Error
	}
	if appResult.RowsAffected != 1 {
		return ErrShopPaymentClaimLost
	}

	orderResult := tx.Model(&models.Order{}).
		Where("order_id = ? AND app_id = ? AND source = ? AND shop_contract_version > 0 AND status = ? AND lifecycle_fence = ? AND payment_claim_token = ?",
			order.OrderID, order.AppID, "shop", models.OrderStatusPending, order.LifecycleFence, order.PaymentClaimToken).
		Updates(map[string]interface{}{
			"payment_claim_token": token, "payment_claimed_at": claimedAt, "payment_claim_expires_at": expiresAt, "updated_at": claimedAt,
		})
	if orderResult.Error != nil {
		return orderResult.Error
	}
	if orderResult.RowsAffected != 1 {
		return ErrShopPaymentClaimLost
	}
	return nil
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
		app, current, lockedNow, err := s.lockClaimableManagedShopPayment(tx, candidate, force)
		if err != nil {
			return err
		}
		expiresAt := lockedNow.Add(managedShopPaymentClaimTTL)
		if err := persistManagedShopPaymentClaim(tx, &app, &current, token, lockedNow, expiresAt); err != nil {
			return err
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
		app, current, verifyAt, err := s.lockVerifiedManagedShopPaymentClaim(tx, order)
		if err != nil {
			return err
		}
		if err := apply(tx, &current, verifyAt); err != nil {
			return err
		}
		if err := clearManagedShopPaymentClaim(tx, &current, order.PaymentClaimToken); err != nil {
			return err
		}
		return releaseShopAppLifecycle(tx, app.AppID, order.PaymentClaimToken)
	})
}

func (s *ReconciliationService) lockVerifiedManagedShopPaymentClaim(tx *gorm.DB, order *models.Order) (models.App, models.Order, time.Time, error) {
	var app models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationAppIDScope, order.AppID).First(&app).Error; err != nil {
		return app, models.Order{}, time.Time{}, ErrShopPaymentClaimLost
	}

	var current models.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationOrderIDScope, order.OrderID).First(&current).Error; err != nil {
		return app, current, time.Time{}, ErrShopPaymentClaimLost
	}
	verifyAt := s.nowUTC()
	if app.LifecycleState != "active" || app.LifecycleFence != order.LifecycleFence ||
		app.LifecycleClaimToken != order.PaymentClaimToken || app.LifecycleClaimExpiresAt == nil || !app.LifecycleClaimExpiresAt.After(verifyAt) {
		return app, current, verifyAt, ErrShopPaymentClaimLost
	}
	if current.AppID != app.AppID || current.Source != "shop" || current.ShopContractVersion <= 0 ||
		current.LifecycleFence != app.LifecycleFence || current.PaymentClaimToken != order.PaymentClaimToken ||
		current.PaymentClaimExpiresAt == nil || !current.PaymentClaimExpiresAt.After(verifyAt) {
		return app, current, verifyAt, ErrShopPaymentClaimLost
	}
	return app, current, verifyAt, nil
}

func clearManagedShopPaymentClaim(tx *gorm.DB, order *models.Order, token string) error {
	return tx.Model(&models.Order{}).
		Where("order_id = ? AND payment_claim_token = ?", order.OrderID, token).
		Updates(map[string]interface{}{
			"payment_claim_token": "", "payment_claimed_at": nil, "payment_claim_expires_at": nil,
		}).Error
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
	if order.Source == "shop" && order.ShopContractVersion > 0 && strings.TrimSpace(order.PaymentClaimToken) != "" {
		return s.rescheduleClaimedManagedShopPaymentCheck(order)
	}
	return s.rescheduleUnclaimedManagedShopPaymentCheck(order, now)
}

func (s *ReconciliationService) rescheduleClaimedManagedShopPaymentCheck(order *models.Order) error {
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

func (s *ReconciliationService) rescheduleUnclaimedManagedShopPaymentCheck(order *models.Order, now time.Time) error {
	next := now.Add(time.Minute)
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
		return s.closeClaimedManagedShopOrder(order, paymentInitStatus, cancelReason, auditDetail, releaseProduct)
	}
	return s.closeUnclaimedShopOrder(order, paymentInitStatus, cancelReason, auditDetail, releaseProduct)
}

func (s *ReconciliationService) closeClaimedManagedShopOrder(order *models.Order, paymentInitStatus, cancelReason, auditDetail string, releaseProduct bool) error {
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

func (s *ReconciliationService) closeUnclaimedShopOrder(order *models.Order, paymentInitStatus, cancelReason, auditDetail string, releaseProduct bool) error {
	changed := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var closeErr error
		changed, closeErr = s.closeUnclaimedShopOrderTx(tx, order, unclaimedShopOrderCloseInput{
			PaymentInitStatus: paymentInitStatus, CancelReason: cancelReason,
			AuditDetail: auditDetail, ReleaseProduct: releaseProduct,
		})
		return closeErr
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

func (s *ReconciliationService) closeUnclaimedShopOrderTx(tx *gorm.DB, order *models.Order, input unclaimedShopOrderCloseInput) (bool, error) {
	now := time.Now().UTC()
	current, err := lockPendingShopOrderForClosure(tx, order.OrderID)
	if err != nil || current == nil {
		return false, err
	}
	changed, err := cancelPendingShopOrder(tx, current, input, now)
	if err != nil || !changed {
		return false, err
	}
	if err := s.releaseUnclaimedShopOrderReservations(tx, current, input.ReleaseProduct, now); err != nil {
		return false, err
	}
	if err := models.CreateOrderAuditLog(models.OrderAuditLogInput{DB: tx, Order: current, Action: models.OrderAuditExpired,
		Detail: input.AuditDetail, OperatorID: "system", OperatorName: "reconciliation", OperatorType: "system", Source: "reconciliation", IP: reconciliationLoopbackSource}); err != nil {
		return false, err
	}
	return true, nil
}

func lockPendingShopOrderForClosure(tx *gorm.DB, orderID string) (*models.Order, error) {
	var current models.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(reconciliationOrderIDScope, orderID).First(&current).Error; err != nil {
		return nil, err
	}
	if current.Status != models.OrderStatusPending {
		return nil, nil
	}
	return &current, nil
}

func cancelPendingShopOrder(tx *gorm.DB, current *models.Order, input unclaimedShopOrderCloseInput, now time.Time) (bool, error) {
	result := tx.Model(&models.Order{}).
		Where(serviceOrderIDStatusScope, current.OrderID, models.OrderStatusPending).
		Updates(map[string]interface{}{
			"status":                    models.OrderStatusCancelled,
			"cancelled_at":              now,
			"cancel_reason":             input.CancelReason,
			"payment_init_status":       input.PaymentInitStatus,
			"payment_payload_encrypted": "",
			"payment_next_check_at":     nil,
			"payment_claim_token":       "",
			"payment_claimed_at":        nil,
			"payment_claim_expires_at":  nil,
			"remark":                    input.AuditDetail,
			"updated_at":                now,
		})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

func (s *ReconciliationService) releaseUnclaimedShopOrderReservations(tx *gorm.DB, current *models.Order, releaseProduct bool, now time.Time) error {
	if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, current, now); err != nil {
		return err
	}
	if releaseProduct {
		if err := releaseReservedOrderProductStock(tx, current); err != nil {
			return err
		}
	}
	return releasePromotionUsageReservation(tx, current, now)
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
	if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, current, input.Now); err != nil {
		return err
	}
	if input.ReleaseProduct {
		if err := releaseReservedOrderProductStock(tx, current); err != nil {
			return err
		}
		if err := releasePromotionUsageReservation(tx, current, input.Now); err != nil {
			return err
		}
	}
	if err := models.CreateOrderAuditLog(models.OrderAuditLogInput{DB: tx, Order: current, Action: models.OrderAuditExpired,
		Detail: input.AuditDetail, OperatorID: "system", OperatorName: "reconciliation", OperatorType: "system", Source: "reconciliation", IP: reconciliationLoopbackSource}); err != nil {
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
	if order == nil || queryResp == nil {
		return ErrShopPaymentEvidenceInvalid
	}
	if isManagedShopOrder(order) {
		return ErrShopPaymentEvidenceInvalid
	}
	if err := validateOrdinaryPaymentQueryAmount(order, queryResp); err != nil {
		return err
	}
	var updated bool
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		updated, err = s.markOrderPaidTx(tx, order, queryResp)
		return err
	})
	if err != nil {
		return err
	}
	if updated {
		NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	}
	return nil
}

func (s *ReconciliationService) markOrderPaidTx(tx *gorm.DB, order *models.Order, queryResp *payment.QueryOrderResponse) (bool, error) {
	paidAt := time.Now().UTC()
	if queryResp.PaidAt != nil {
		paidAt = models.NormalizePaymentTime(*queryResp.PaidAt)
	}
	if queryResp.TradeNo != "" {
		var existingCount int64
		if err := tx.Model(&models.Order{}).
			Where("payment_no = ? AND order_no <> ? AND status <> ?", queryResp.TradeNo, order.OrderNo, models.OrderStatusCancelled).
			Count(&existingCount).Error; err != nil {
			return false, err
		}
		if existingCount > 0 {
			kit.SugaredLogger.Warnf("reconciliation: trade number already used, skip order=%s trade_no=%s", order.OrderNo, queryResp.TradeNo)
			return false, ErrPaymentTradeNumberConflict
		}
	}
	if order.Source == "shop" {
		settled, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).SettleReservation(tx, order, paidAt)
		if err != nil {
			return false, err
		}
		if !settled {
			return false, ErrPaymentLimitReservationUnavailable
		}
	}

	updates := models.PaymentTimeFields(paidAt)
	updates["status"] = models.OrderStatusPaid
	updates["payment_no"] = queryResp.TradeNo
	result := tx.Model(&models.Order{}).
		Where("order_no = ? AND status = ?", order.OrderNo, models.OrderStatusPending).
		Updates(updates)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}
	if err := consumePromotionUsageReservation(tx, order, paidAt); err != nil {
		return false, err
	}
	return true, models.CreateOrderAuditLog(models.OrderAuditLogInput{DB: tx, Order: order, Action: models.OrderAuditPaid,
		Detail: "对账系统自动补单", OperatorID: "system", OperatorName: "reconciliation", OperatorType: "system", Source: "reconciliation", IP: reconciliationLoopbackSource})
}

func validateOrdinaryPaymentQueryAmount(order *models.Order, queryResp *payment.QueryOrderResponse) error {
	expectedMinor, err := expectedShopOrderMinor(order)
	if err != nil || expectedMinor <= 0 {
		return nil
	}
	actualMinor := queryResp.AmountMinor
	if actualMinor <= 0 {
		actualMinor, err = payment.ParseMinorAmount(fmt.Sprintf("%.2f", queryResp.Amount))
		if err != nil {
			return ErrShopPaymentEvidenceInvalid
		}
	}
	if actualMinor != expectedMinor {
		return ErrShopPaymentEvidenceInvalid
	}
	expectedCurrency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if expectedCurrency == "" {
		expectedCurrency = "CNY"
	}
	actualCurrency := strings.ToUpper(strings.TrimSpace(queryResp.Currency))
	if actualCurrency == "" || actualCurrency != expectedCurrency {
		return ErrShopPaymentEvidenceInvalid
	}
	return nil
}

// markOrderClosed 标记订单已关闭
func (s *ReconciliationService) markOrderClosed(order *models.Order, reason string) error {
	var updated, productSoldChanged bool
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		updated, productSoldChanged, err = s.markOrderClosedTx(tx, order, reason)
		return err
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

func (s *ReconciliationService) markOrderClosedTx(tx *gorm.DB, order *models.Order, reason string) (bool, bool, error) {
	now := time.Now()
	result := tx.Model(&models.Order{}).
		Where("order_no = ? AND status = ?", order.OrderNo, models.OrderStatusPending).
		Updates(map[string]interface{}{"status": models.OrderStatusCancelled, "cancelled_at": now})
	if result.Error != nil {
		return false, false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, false, nil
	}
	if order.Source == "shop" {
		if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, order, now); err != nil {
			return false, false, err
		}
	}

	productSoldChanged := false
	if order.ProductID != "" {
		quantity := int(order.Quantity)
		if quantity <= 0 {
			quantity = 1
		}
		productResult := tx.Model(&models.Product{}).
			Where("product_id = ? AND app_id = ? AND sold >= ?", order.ProductID, order.AppID, quantity).
			UpdateColumn("sold", gorm.Expr("sold - ?", quantity))
		if productResult.Error != nil {
			return false, false, productResult.Error
		}
		productSoldChanged = productResult.RowsAffected > 0
	}
	if err := releasePromotionUsageReservation(tx, order, now); err != nil {
		return false, false, err
	}
	return true, productSoldChanged, models.CreateOrderAuditLog(models.OrderAuditLogInput{DB: tx, Order: order, Action: models.OrderAuditExpired,
		Detail: reason, OperatorID: "system", OperatorName: "reconciliation", OperatorType: "system", Source: "reconciliation", IP: reconciliationLoopbackSource})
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
		return nil, fmt.Errorf("order not found: %s: %w", orderNo, ErrReconciliationOrderNotFound)
	}

	result := s.reconcileOrderWithMode(&order, true)
	return &result, nil
}

// ReconcileSingleOrderForOwner performs the same manual reconciliation only
// after proving that the order belongs to an application owned by userID.
// Keeping this predicate in the service prevents alternate adapters from
// turning an order number into a cross-application mutation primitive.
func (s *ReconciliationService) ReconcileSingleOrderForOwner(userID, orderNo string) (*ReconciliationResult, error) {
	var order models.Order
	if err := s.db.Model(&models.Order{}).
		Joins("JOIN apps ON apps.app_id = orders.app_id").
		Where("orders.order_no = ? AND apps.user_id = ?", orderNo, userID).
		First(&order).Error; err != nil {
		return nil, fmt.Errorf("order not found: %s: %w", orderNo, ErrReconciliationOrderNotFound)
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

	if err := s.db.Model(&models.Order{}).Where(serviceStatusScope, models.OrderStatusPending).Count(&pendingCount).Error; err != nil {
		return nil, fmt.Errorf("count pending orders: %w", err)
	}
	if err := s.db.Model(&models.Order{}).Where("status = ? AND created_at < ?", models.OrderStatusPending, thirtyMinutesAgo).Count(&expiredCount).Error; err != nil {
		return nil, fmt.Errorf("count expired orders: %w", err)
	}

	var lastState *models.PaymentReconciliationState
	var state models.PaymentReconciliationState
	if err := s.db.Where(serviceTaskNameScope, models.PaymentReconciliationTaskOrders).First(&state).Error; err == nil {
		lastState = &state
	}

	return map[string]interface{}{
		"pending_orders":      pendingCount,
		"expired_orders":      expiredCount, // 超过30分钟未支付的
		"last_reconciliation": lastState,
	}, nil
}
