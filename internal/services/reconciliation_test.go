package services

import (
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/payment"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type reconciliationAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (c *reconciliationAlertCapture) Send(payload alert.Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

func (c *reconciliationAlertCapture) waitFor(t *testing.T, want int) []alert.Payload {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		got := len(c.payloads)
		payloads := append([]alert.Payload(nil), c.payloads...)
		c.mu.Unlock()
		if got >= want {
			return payloads
		}
		time.Sleep(2 * time.Millisecond)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]alert.Payload(nil), c.payloads...)
}

func setupReconciliationAlertCapture(t *testing.T) *reconciliationAlertCapture {
	t.Helper()
	capture := &reconciliationAlertCapture{}
	restore := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restore()
		alert.ResetForTest()
	})
	return capture
}

func setupReconciliationTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	previousLogger := kit.SugaredLogger
	kit.SugaredLogger = zap.NewNop().Sugar()
	t.Cleanup(func() {
		if previousLogger != nil {
			kit.SugaredLogger = previousLogger
		}
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.Order{},
		&models.OrderAuditLog{},
		&models.Product{},
		&models.Promotion{},
		&models.PromotionUsage{},
		&models.PaymentChannel{},
		&models.PaymentLimitBucket{},
		&models.PaymentLimitReservation{},
		&models.PaymentReconciliationState{},
	))
	return db
}

func TestReconciliationServiceReconcileOrdersEmptyQueue(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)

	report, err := service.ReconcileOrders()
	require.NoError(t, err)
	require.Equal(t, 0, report.TotalChecked)
	require.Equal(t, 0, report.SyncedCount)
	require.Equal(t, 0, report.FixedCount)
	require.Equal(t, 0, report.ErrorCount)
	require.False(t, report.EndTime.IsZero())
	require.GreaterOrEqual(t, report.Duration, time.Duration(0))

	var state models.PaymentReconciliationState
	require.NoError(t, db.Where("task_name = ?", models.PaymentReconciliationTaskOrders).First(&state).Error)
	require.Equal(t, models.PaymentReconciliationStatusSuccess, state.Status)
	require.Equal(t, 0, state.TotalChecked)
	require.NotNil(t, state.FinishedAt)
	require.Empty(t, state.ErrorSummary)
}

func TestReconciliationServiceReconcileSingleOrderNotFound(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)

	_, err := service.ReconcileSingleOrder("missing-order")
	require.Error(t, err)
	require.Contains(t, err.Error(), "order not found: missing-order")
}

func TestReconciliationServiceGetReconciliationStats(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	oldPendingCreatedAt := time.Now().Add(-31 * time.Minute)
	recentPendingCreatedAt := time.Now().Add(-5 * time.Minute)
	require.NoError(t, db.Create(&models.Order{
		OrderID:   "order-expired",
		OrderNo:   "ORD-EXPIRED",
		AppID:     "app-reconciliation",
		Status:    models.OrderStatusPending,
		CreatedAt: oldPendingCreatedAt,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:   "order-pending",
		OrderNo:   "ORD-PENDING",
		AppID:     "app-reconciliation",
		Status:    models.OrderStatusPending,
		CreatedAt: recentPendingCreatedAt,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:   "order-paid",
		OrderNo:   "ORD-PAID",
		AppID:     "app-reconciliation",
		Status:    models.OrderStatusPaid,
		CreatedAt: oldPendingCreatedAt,
	}).Error)

	stats, err := service.GetReconciliationStats()
	require.NoError(t, err)
	require.EqualValues(t, 2, stats["pending_orders"])
	require.EqualValues(t, 1, stats["expired_orders"])
	require.Nil(t, stats["last_reconciliation"])
}

func TestReconciliationServiceGetReconciliationStatsReturnsLastState(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	finishedAt := time.Now()
	require.NoError(t, db.Create(&models.PaymentReconciliationState{
		TaskName:     models.PaymentReconciliationTaskOrders,
		Status:       models.PaymentReconciliationStatusFailed,
		StartedAt:    finishedAt.Add(-time.Second),
		FinishedAt:   &finishedAt,
		TotalChecked: 3,
		ErrorCount:   1,
		ErrorSummary: "ORD-1: channel not found",
	}).Error)

	stats, err := service.GetReconciliationStats()
	require.NoError(t, err)
	state, ok := stats["last_reconciliation"].(*models.PaymentReconciliationState)
	require.True(t, ok)
	require.Equal(t, models.PaymentReconciliationStatusFailed, state.Status)
	require.Equal(t, 3, state.TotalChecked)
	require.Equal(t, "ORD-1: channel not found", state.ErrorSummary)
}

func TestReconciliationServiceRecordsErrorSummary(t *testing.T) {
	db := setupReconciliationTestDB(t)
	capture := setupReconciliationAlertCapture(t)
	service := NewReconciliationService(db)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-missing-channel",
		OrderNo:       "ORD-MISSING-CHANNEL",
		AppID:         "app-reconciliation",
		Status:        models.OrderStatusPending,
		PaymentMethod: "missing",
		CreatedAt:     time.Now().Add(-2 * time.Minute),
	}).Error)

	report, err := service.ReconcileOrders()
	require.NoError(t, err)
	require.Equal(t, 1, report.TotalChecked)
	require.Equal(t, 1, report.ErrorCount)

	var state models.PaymentReconciliationState
	require.NoError(t, db.Where("task_name = ?", models.PaymentReconciliationTaskOrders).First(&state).Error)
	require.Equal(t, models.PaymentReconciliationStatusFailed, state.Status)
	require.Equal(t, 1, state.TotalChecked)
	require.Equal(t, 1, state.ErrorCount)
	require.Contains(t, state.ErrorSummary, "ORD-MISSING-CHANNEL")
	require.Contains(t, state.ErrorSummary, "channel not found")
	require.NotNil(t, state.FinishedAt)

	payloads := capture.waitFor(t, 1)
	require.Len(t, payloads, 1)
	require.Equal(t, alert.LevelWarning, payloads[0].Level)
	require.Equal(t, "支付对账出现错误", payloads[0].Title)
	require.Contains(t, payloads[0].Message, "对账任务发现 1 个错误")
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "task_name", Value: models.PaymentReconciliationTaskOrders})
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "error_count", Value: "1"})
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "error_summary", Value: state.ErrorSummary})
}

func TestReconciliationServiceMarkOrderPaid(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	order := models.Order{
		OrderID: "order-paid",
		OrderNo: "ORD-PAID",
		AppID:   "app-reconciliation",
		Status:  models.OrderStatusPending,
	}
	require.NoError(t, db.Create(&order).Error)
	paidAt := time.Now()

	err := service.markOrderPaid(&order, &payment.QueryOrderResponse{
		TradeNo: "trade-1",
		PaidAt:  &paidAt,
	})
	require.NoError(t, err)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPaid, stored.Status)
	require.Equal(t, "trade-1", stored.PaymentNo)
	require.NotNil(t, stored.PaidAt)
	var paidAtUnixMS int64
	require.NoError(t, db.Raw("SELECT paid_at_unix_ms FROM orders WHERE order_id = ?", order.OrderID).Scan(&paidAtUnixMS).Error)
	require.Equal(t, paidAt.UnixMilli(), paidAtUnixMS)

	var audit models.OrderAuditLog
	require.NoError(t, db.Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditPaid).First(&audit).Error)
	require.Equal(t, "对账系统自动补单", audit.Detail)
	require.Equal(t, "system", audit.OperatorType)
}

func TestFUL010ReconciliationMarkPaidConsumesPromotionUsage(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	order := models.Order{
		OrderID:  "order-ful010-reconciliation-paid",
		OrderNo:  "ORD-FUL010-RECONCILIATION-PAID",
		AppID:    "app-reconciliation",
		Username: "buyer-ful010-reconciliation",
		Status:   models.OrderStatusPending,
		Source:   "shop",
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&models.PromotionUsage{
		UsageID:     "usage-ful010-reconciliation-paid",
		PromotionID: "promotion-ful010-reconciliation-paid",
		AppID:       "app-reconciliation",
		OrderID:     order.OrderID,
		Status:      models.PromotionUsageStatusReserved,
	}).Error)
	paidAt := time.Now()
	businessDate := biztime.ToBizDateStr(paidAt)
	require.NoError(t, db.Create(&models.PaymentLimitBucket{
		BusinessDate:   businessDate,
		ScopeType:      models.PaymentLimitScopeBuyer,
		ScopeKey:       "username:buyer-ful010-reconciliation",
		ReservedAmount: 100,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentLimitReservation{
		OrderID:       order.OrderID,
		OrderNo:       order.OrderNo,
		BusinessDate:  businessDate,
		BuyerScopeKey: "username:buyer-ful010-reconciliation",
		AmountFen:     100,
		Status:        models.PaymentLimitReservationStatusReserved,
	}).Error)

	require.NoError(t, service.markOrderPaid(&order, &payment.QueryOrderResponse{
		TradeNo: "trade-ful010-reconciliation-paid",
		PaidAt:  &paidAt,
	}))

	var usage models.PromotionUsage
	require.NoError(t, db.Where("usage_id = ?", "usage-ful010-reconciliation-paid").First(&usage).Error)
	require.Equal(t, models.PromotionUsageStatusConsumed, usage.Status)
	require.NotNil(t, usage.ConsumedAt)
}

func TestReconciliationServiceMarkOrderPaidRejectsTradeNoAlreadyUsedByAnotherOrder(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	require.NoError(t, db.Create(&models.Order{
		OrderID:   "order-reconciliation-existing-trade",
		OrderNo:   "ORD-RECONCILIATION-EXISTING-TRADE",
		AppID:     "app-reconciliation",
		Status:    models.OrderStatusPaid,
		PaymentNo: "trade-reused",
	}).Error)
	order := models.Order{
		OrderID: "order-reconciliation-reused-trade",
		OrderNo: "ORD-RECONCILIATION-REUSED-TRADE",
		AppID:   "app-reconciliation",
		Status:  models.OrderStatusPending,
	}
	require.NoError(t, db.Create(&order).Error)

	err := service.markOrderPaid(&order, &payment.QueryOrderResponse{TradeNo: "trade-reused"})
	require.NoError(t, err)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPending, stored.Status)
	require.Empty(t, stored.PaymentNo)

	var count int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", order.OrderID).Count(&count).Error)
	require.EqualValues(t, 0, count)
}

func TestReconciliationServiceMarkOrderClosed(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-closed",
		AppID:     "app-reconciliation",
		Name:      "Closed Product",
		Type:      models.ProductTypeTime,
		Status:    models.ProductStatusActive,
		Stock:     10,
		Sold:      3,
	}).Error)
	order := models.Order{
		OrderID:   "order-closed",
		OrderNo:   "ORD-CLOSED",
		AppID:     "app-reconciliation",
		ProductID: "product-closed",
		Quantity:  2,
		Status:    models.OrderStatusPending,
	}
	require.NoError(t, db.Create(&order).Error)

	err := service.markOrderClosed(&order, "渠道订单已关闭")
	require.NoError(t, err)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCancelled, stored.Status)

	var audit models.OrderAuditLog
	require.NoError(t, db.Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditExpired).First(&audit).Error)
	require.Equal(t, "渠道订单已关闭", audit.Detail)
	require.Equal(t, "system", audit.OperatorType)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-closed").First(&product).Error)
	require.Equal(t, 1, product.Sold)
}

func TestFUL010ReconciliationCloseReleasesPromotionUsage(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-ful010-close",
		AppID:     "app-reconciliation",
		Name:      "Promotion Close Product",
		Type:      models.ProductTypeTime,
		Status:    models.ProductStatusActive,
		Stock:     1,
		Sold:      1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:   "promotion-ful010-close",
		AppID:       "app-reconciliation",
		UserID:      "admin-reconciliation",
		Name:        "Close Promotion",
		Type:        models.PromotionTypeDiscount,
		Status:      models.PromotionStatusActive,
		UsageCount:  1,
		TotalSaving: 5,
		StartAt:     &startAt,
		EndAt:       &endAt,
	}).Error)
	order := models.Order{
		OrderID:   "order-ful010-close",
		OrderNo:   "ORD-FUL010-CLOSE",
		AppID:     "app-reconciliation",
		ProductID: "product-ful010-close",
		Quantity:  1,
		Status:    models.OrderStatusPending,
		Source:    "shop",
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&models.PromotionUsage{
		UsageID:        "usage-ful010-close",
		PromotionID:    "promotion-ful010-close",
		AppID:          "app-reconciliation",
		OrderID:        order.OrderID,
		DiscountAmount: 5,
		Status:         models.PromotionUsageStatusReserved,
	}).Error)

	require.NoError(t, service.markOrderClosed(&order, "渠道订单已关闭"))
	require.NoError(t, service.markOrderClosed(&order, "渠道订单已关闭"))

	var usage models.PromotionUsage
	require.NoError(t, db.Where("usage_id = ?", "usage-ful010-close").First(&usage).Error)
	require.Equal(t, models.PromotionUsageStatusReleased, usage.Status)
	require.NotNil(t, usage.ReleasedAt)

	var promotion models.Promotion
	require.NoError(t, db.Where("channel_id = ?", "promotion-ful010-close").First(&promotion).Error)
	require.Zero(t, promotion.UsageCount)
	require.Zero(t, promotion.TotalSaving)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-ful010-close").First(&product).Error)
	require.Zero(t, product.Sold)

	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditExpired).Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)
}

func TestReconciliationServiceMarkOrderPaidSkipsNonPending(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	order := models.Order{
		OrderID: "order-completed",
		OrderNo: "ORD-COMPLETED",
		AppID:   "app-reconciliation",
		Status:  models.OrderStatusCompleted,
	}
	require.NoError(t, db.Create(&order).Error)

	err := service.markOrderPaid(&order, &payment.QueryOrderResponse{TradeNo: "trade-skip"})
	require.NoError(t, err)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCompleted, stored.Status)
	require.Empty(t, stored.PaymentNo)

	var count int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", order.OrderID).Count(&count).Error)
	require.EqualValues(t, 0, count)
}
