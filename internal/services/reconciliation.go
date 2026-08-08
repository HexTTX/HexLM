package services

import (
	"context"
	"encoding/json"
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
	mu sync.Mutex
	db *gorm.DB
}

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

	// 查询待支付订单（创建超过1分钟且未支付的）
	var orders []models.Order
	oneMinuteAgo := time.Now().Add(-1 * time.Minute)
	if err := s.db.Where("status = ? AND created_at < ?",
		models.OrderStatusPending, oneMinuteAgo).
		Order("created_at DESC").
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
		result := s.reconcileOrder(&order)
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
	result := ReconciliationResult{
		OrderNo:     order.OrderNo,
		LocalStatus: order.Status,
		Amount:      order.TotalAmount,
		Action:      "ignored",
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
		if err := s.db.Select("user_id").Where("app_id = ?", order.AppID).First(&app).Error; err != nil {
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
		if order.ShopContractVersion > 0 {
			result.Action = "manual_review"
			result.Message = "商城支付渠道快照不可用；订单保持原状态"
			return result
		}
		result.Action = "error"
		result.Message = fmt.Sprintf("channel not found: %s", order.PaymentMethod)
		return result
	}

	// 获取 Provider 并查询订单状态
	provider, err := s.getProvider(&channel)
	if err != nil {
		result.Action = "error"
		result.Message = fmt.Sprintf("get provider failed: %v", err)
		return result
	}

	// 查询渠道订单状态
	queryResp, err := provider.QueryOrder(&payment.QueryOrderRequest{
		OrderNo: order.OrderNo,
	})
	if err != nil {
		if order.ShopContractVersion > 0 {
			result.Action = "manual_review"
			result.Message = "渠道查询结果未知；订单保持原状态"
			return result
		}
		result.Action = "error"
		result.Message = fmt.Sprintf("query order failed: %v", err)
		return result
	}

	result.ChannelOrderNo = queryResp.TradeNo
	result.ChannelStatus = string(queryResp.Status)
	if order.ShopContractVersion > 0 {
		disposition := queryResp.Disposition
		if disposition == "" {
			disposition = payment.QueryDispositionForStatus(queryResp.Status)
		}
		switch disposition {
		case payment.QueryDispositionPaid:
			_, err := NewShopPaymentConfirmationService(s.db).ConfirmPaid(context.Background(), ShopPaymentConfirmationInput{
				OrderID: order.OrderID, Provider: normalizeShopPaymentProvider(channel.Code), PaymentChannelID: channel.ID,
				ChannelScope: channel.ID, TradeNo: queryResp.TradeNo, Currency: queryResp.Currency,
				AmountMinor: queryResp.AmountMinor, PaidAt: paymentTimeValue(queryResp.PaidAt), Disposition: disposition,
			})
			if err != nil {
				result.Action = "error"
				result.Message = fmt.Sprintf("confirm shop payment failed: %v", err)
			} else {
				result.Action = "fixed"
				result.Message = "shop order confirmed through canonical payment service"
			}
		case payment.QueryDispositionDefinitivelyUnpaid:
			if err := s.markOrderClosed(order, "渠道订单已明确未支付"); err != nil {
				result.Action = "error"
				result.Message = fmt.Sprintf("mark order closed failed: %v", err)
			} else {
				result.Action = "fixed"
				result.Message = "shop order closed after definitive unpaid evidence"
			}
		default:
			result.Action = "manual_review"
			result.Message = "shop payment outcome is not definitive; no order state change"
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

// getProvider 获取支付提供商
func (s *ReconciliationService) getProvider(channel *models.PaymentChannel) (payment.Provider, error) {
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
			"对账系统自动补单", "system", "reconciliation", "system", "reconciliation", "127.0.0.1")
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
			reason, "system", "reconciliation", "system", "reconciliation", "127.0.0.1")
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

	result := s.reconcileOrder(&order)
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
