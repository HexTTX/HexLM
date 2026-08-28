/******************************************************************************
 *  File: internal/services/reconciliation_test.go
 *  Description: Unit tests for reconciliation module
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
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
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

type reconciliationQueryProvider struct {
	payment.Provider
	response       *payment.QueryOrderResponse
	err            error
	capabilities   payment.ProviderCapabilities
	createResponse *payment.CreatePaymentResponse
	createErr      error
	queryCalls     int
	createCalls    int
	onCreate       func(*payment.CreatePaymentRequest)
}

func (p *reconciliationQueryProvider) QueryOrder(*payment.QueryOrderRequest) (*payment.QueryOrderResponse, error) {
	p.queryCalls++
	return p.response, p.err
}

func (p *reconciliationQueryProvider) Capabilities() payment.ProviderCapabilities {
	return p.capabilities
}

func (p *reconciliationQueryProvider) CreatePayment(request *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	p.createCalls++
	if p.onCreate != nil {
		p.onCreate(request)
	}
	return p.createResponse, p.createErr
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
		&models.App{},
		&models.Order{},
		&models.OrderAuditLog{},
		&models.Product{},
		&models.Promotion{},
		&models.PromotionUsage{},
		&models.PaymentChannel{},
		&models.PaymentLimitBucket{},
		&models.PaymentLimitReservation{},
		&models.ShopPaymentReceipt{},
		&models.ShopOrderAccess{},
		&models.OrderFulfillment{},
		&models.PaymentReconciliationState{},
	))
	return db
}

func seedManagedReconciliationOrder(t *testing.T, db *gorm.DB, suffix string, now time.Time) (*models.Order, *models.PaymentChannel) {
	t.Helper()
	app := &models.App{
		AppID: "managed-" + suffix + "-app", UserID: "managed-" + suffix + "-owner",
		Status: "active", LifecycleState: "active", LifecycleFence: 3,
	}
	require.NoError(t, db.Create(app).Error)
	channel := &models.PaymentChannel{
		ID: "managed-" + suffix + "-channel", Code: "alipay", Name: "Managed " + suffix,
		Type: "online", Config: `{}`,
	}
	order := &models.Order{
		OrderID: "managed-" + suffix + "-order", OrderNo: "ORD-MANAGED-" + suffix,
		AppID: app.AppID, Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now, LifecycleFence: app.LifecycleFence,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	order.LifecycleFence = app.LifecycleFence
	return order, channel
}

func TestPrepareShopPaymentOrderSchedulesInitializingUntilProviderEntryIsReady(t *testing.T) {
	db := setupReconciliationTestDB(t)
	now := time.Date(2026, 8, 9, 8, 0, 0, 0, time.UTC)
	channel := &models.PaymentChannel{ID: "initializing-channel", Code: "alipay", Name: "Initializing", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "initializing-order", OrderNo: "ORD-INITIALIZING", AppID: "initializing-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
	}

	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	require.Equal(t, "initializing", order.PaymentInitStatus)
	require.NotNil(t, order.PaymentNextCheckAt)
	require.Equal(t, now.Add(time.Minute), order.PaymentNextCheckAt.UTC())
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, MarkShopPaymentInitialized(db, order.OrderID, &payment.CreatePaymentResponse{
		PayURL: "https://pay.example.com/orders/" + order.OrderNo,
	}, now.Add(5*time.Second)))

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, "ready", stored.PaymentInitStatus)
	require.Nil(t, stored.PaymentNextCheckAt)
}

func TestReconciliationServiceConsumesDueManagedShopPaymentCheckBeforeLegacyAgeThreshold(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "managed-query-channel", Code: "alipay", Name: "Managed Query", Type: "online", Config: `{}`}
	require.NoError(t, db.Create(&models.App{AppID: "managed-query-app", UserID: "managed-query-owner", Status: "active", LifecycleState: "active"}).Error)
	order := &models.Order{
		OrderID: "managed-query-order", OrderNo: "ORD-MANAGED-QUERY", AppID: "managed-query-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	dueAt := now.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		return &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
			OrderNo: order.OrderNo, Status: payment.PaymentStatusPending, Disposition: payment.QueryDispositionOpen,
		}}, nil
	}

	report, err := service.ReconcileOrders()
	require.NoError(t, err)
	require.Equal(t, 1, report.TotalChecked)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPending, stored.Status)
	require.NotNil(t, stored.PaymentNextCheckAt)
	require.True(t, stored.PaymentNextCheckAt.After(dueAt))
}

func TestReconciliationServiceRechecksManagedShopPaymentDueStateAfterLock(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	order, _ := seedManagedReconciliationOrder(t, db, "stale-due", now)
	dueAt := now.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)

	candidate := *order
	future := now.Add(10 * time.Minute)
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", order.OrderID).Updates(map[string]interface{}{
		"payment_init_status": "ready", "payment_next_check_at": future,
	}).Error)
	provider := &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
		OrderNo: order.OrderNo, Status: payment.PaymentStatusPending, Disposition: payment.QueryDispositionOpen,
	}}
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) { return provider, nil }

	result := service.reconcileOrder(&candidate)

	require.Equal(t, "ignored", result.Action)
	require.Zero(t, provider.queryCalls)
	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, "ready", stored.PaymentInitStatus)
	require.NotNil(t, stored.PaymentNextCheckAt)
	require.Equal(t, future.UTC(), stored.PaymentNextCheckAt.UTC())
	require.Empty(t, stored.PaymentClaimToken)
}

func TestReconciliationServiceDoesNotDowngradeReadyPaymentDuringClaimedReschedule(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Date(2026, 8, 9, 9, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	order, _ := seedManagedReconciliationOrder(t, db, "ready-reschedule", now)
	dueAt := now.Add(-time.Second)
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)

	claimed, err := service.claimManagedShopPaymentOrder(order, false)
	require.NoError(t, err)
	require.NoError(t, MarkShopPaymentInitialized(db, order.OrderID, &payment.CreatePaymentResponse{
		PayURL: "https://pay.example.com/orders/" + order.OrderNo,
	}, now.Add(time.Second)))

	require.NoError(t, service.rescheduleManagedShopPaymentCheck(claimed, now.Add(2*time.Second)))
	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, "ready", stored.PaymentInitStatus)
	require.NotEmpty(t, stored.PaymentPayloadEncrypted)
	require.Nil(t, stored.PaymentNextCheckAt)
	require.Empty(t, stored.PaymentClaimToken)
}

func TestReconciliationServiceManualSingleOrderForcesManagedShopPaymentQuery(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	order, _ := seedManagedReconciliationOrder(t, db, "manual-force", now)
	future := now.Add(10 * time.Minute)
	order.PaymentInitStatus = "ready"
	order.PaymentNextCheckAt = &future
	require.NoError(t, db.Create(order).Error)
	provider := &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
		OrderNo: order.OrderNo, Status: payment.PaymentStatusPending, Disposition: payment.QueryDispositionOpen,
	}}
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) { return provider, nil }

	result, err := service.ReconcileSingleOrder(order.OrderNo)

	require.NoError(t, err)
	require.Equal(t, "synced", result.Action)
	require.Equal(t, 1, provider.queryCalls)
}

func TestReconciliationServiceRejectsMismatchedManagedQueryOrderNumber(t *testing.T) {
	tests := []struct {
		name        string
		returnedNo  string
		disposition payment.QueryDisposition
		status      payment.PaymentStatus
	}{
		{name: "empty order number", returnedNo: "", disposition: payment.QueryDispositionOpen, status: payment.PaymentStatusPending},
		{name: "different paid order", returnedNo: "ORD-OTHER", disposition: payment.QueryDispositionPaid, status: payment.PaymentStatusPaid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupReconciliationTestDB(t)
			service := NewReconciliationService(db)
			now := time.Now().UTC()
			order, _ := seedManagedReconciliationOrder(t, db, "query-order-no", now)
			dueAt := now.Add(-time.Second)
			order.PaymentInitStatus = "unknown"
			order.PaymentNextCheckAt = &dueAt
			require.NoError(t, db.Create(order).Error)
			paidAt := now
			provider := &reconciliationQueryProvider{
				response: &payment.QueryOrderResponse{
					OrderNo: tt.returnedNo, TradeNo: "mismatched-trade", Currency: "CNY", AmountMinor: 1000,
					Status: tt.status, Disposition: tt.disposition, PaidAt: &paidAt,
				},
				capabilities:   payment.ProviderCapabilities{CreateIdempotent: true, SupportsQuery: true},
				createResponse: &payment.CreatePaymentResponse{PayURL: "https://pay.example.com/untrusted"},
			}
			service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) { return provider, nil }

			result := service.reconcileOrder(order)

			require.Equal(t, "manual_review", result.Action)
			require.Zero(t, provider.createCalls)
			var stored models.Order
			require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
			require.Equal(t, models.OrderStatusPending, stored.Status)
			require.Equal(t, "unknown", stored.PaymentInitStatus)
			require.Empty(t, stored.PaymentNo)
			require.Empty(t, stored.PaymentClaimToken)
			require.NotNil(t, stored.PaymentNextCheckAt)
			require.True(t, stored.PaymentNextCheckAt.After(now))
			var receiptCount int64
			require.NoError(t, db.Model(&models.ShopPaymentReceipt{}).Where("order_id = ?", order.OrderID).Count(&receiptCount).Error)
			require.Zero(t, receiptCount)
		})
	}
}

func TestReconciliationServiceClosesExpiredManagedQueryWithMismatchedOrderNumber(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	service.now = func() time.Time { return now }
	order, _ := seedManagedReconciliationOrder(t, db, "expired-query-order-no", now)
	expiresAt := now.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &expiresAt
	order.ExpiresAt = &expiresAt
	require.NoError(t, db.Create(order).Error)
	paidAt := now
	provider := &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
		OrderNo: "ORD-OTHER", TradeNo: "mismatched-expired-trade", Currency: "CNY", AmountMinor: 1000,
		Status: payment.PaymentStatusPaid, Disposition: payment.QueryDispositionPaid, PaidAt: &paidAt,
	}}
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) { return provider, nil }

	result := service.reconcileOrder(order)

	require.Equal(t, "fixed", result.Action)
	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCancelled, stored.Status)
	require.Equal(t, "manual_review", stored.PaymentInitStatus)
	require.Equal(t, "payment_timeout_unknown", stored.CancelReason)
	require.Nil(t, stored.PaymentNextCheckAt)
	require.Empty(t, stored.PaymentNo)
	require.Empty(t, stored.PaymentClaimToken)
	var receiptCount int64
	require.NoError(t, db.Model(&models.ShopPaymentReceipt{}).Where("order_id = ?", order.OrderID).Count(&receiptCount).Error)
	require.Zero(t, receiptCount)
}

func TestReconciliationServiceRebuildsIdempotentUnknownInitializationAfterOrderNotFound(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "managed-retry-app", UserID: "managed-retry-owner", Status: "active", MarketEnabled: true, LifecycleState: "active", LifecycleFence: 7}
	require.NoError(t, db.Create(app).Error)
	channel := &models.PaymentChannel{ID: "managed-retry-channel", Code: "alipay", Name: "Managed Retry", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "managed-retry-order", OrderNo: "ORD-MANAGED-RETRY", AppID: app.AppID,
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now, LifecycleFence: app.LifecycleFence,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	order.LifecycleFence = app.LifecycleFence
	dueAt := now.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)
	provider := &reconciliationQueryProvider{
		err:            payment.NewPaymentError(payment.ErrCodeOrderNotFound, "provider order not found"),
		capabilities:   payment.ProviderCapabilities{CreateIdempotent: true, SupportsQuery: true},
		createResponse: &payment.CreatePaymentResponse{PayURL: "https://pay.example.com/orders/" + order.OrderNo},
	}
	provider.onCreate = func(request *payment.CreatePaymentRequest) {
		require.Equal(t, order.OrderNo, request.OrderNo)
		require.Equal(t, int64(1000), request.AmountMinor)
		var claimed models.Order
		require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&claimed).Error)
		require.NotEmpty(t, claimed.PaymentClaimToken)
		require.NotNil(t, claimed.PaymentClaimExpiresAt)
		var claimedApp models.App
		require.NoError(t, db.Where("app_id = ?", app.AppID).First(&claimedApp).Error)
		require.Equal(t, claimed.PaymentClaimToken, claimedApp.LifecycleClaimToken)
		require.Equal(t, app.LifecycleFence, claimedApp.LifecycleFence)
	}
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) { return provider, nil }

	result := service.reconcileOrder(order)
	require.Equal(t, "fixed", result.Action)
	require.Equal(t, 1, provider.createCalls)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, "ready", stored.PaymentInitStatus)
	require.Empty(t, stored.PaymentClaimToken)
	require.Nil(t, stored.PaymentClaimExpiresAt)
	presentation, err := ReadShopPaymentPresentation(&stored)
	require.NoError(t, err)
	require.Equal(t, provider.createResponse.PayURL, presentation.PayURL)
	var releasedApp models.App
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&releasedApp).Error)
	require.Empty(t, releasedApp.LifecycleClaimToken)
}

func TestReconciliationServiceDoesNotRebuildIdempotentPaymentAfterUnknownQueryError(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	order, _ := seedManagedReconciliationOrder(t, db, "unknown-query", now)
	dueAt := now.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)
	provider := &reconciliationQueryProvider{
		err:            payment.NewPaymentError(payment.ErrCodeRequestFailed, "provider timeout"),
		capabilities:   payment.ProviderCapabilities{CreateIdempotent: true, SupportsQuery: true},
		createResponse: &payment.CreatePaymentResponse{PayURL: "https://pay.example.com/orders/" + order.OrderNo},
	}
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) { return provider, nil }

	result := service.reconcileOrder(order)

	require.Equal(t, "manual_review", result.Action)
	require.Zero(t, provider.createCalls)
	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPending, stored.Status)
	require.Equal(t, "unknown", stored.PaymentInitStatus)
	require.Empty(t, stored.PaymentClaimToken)
	require.NotNil(t, stored.PaymentNextCheckAt)
	require.True(t, stored.PaymentNextCheckAt.After(now))
}

func TestReconciliationServiceClaimsManagedPaymentLeaseFromLockedTime(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	order, _ := seedManagedReconciliationOrder(t, db, "claim-clock", now)
	dueAt := now.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)
	lockedTime := now.Add(10 * time.Minute)
	service.now = func() time.Time { return lockedTime }

	claimed, err := service.claimManagedShopPaymentOrder(order, false)

	require.NoError(t, err)
	require.NotNil(t, claimed.PaymentClaimedAt)
	require.Equal(t, lockedTime, claimed.PaymentClaimedAt.UTC())
	require.NotNil(t, claimed.PaymentClaimExpiresAt)
	require.Equal(t, lockedTime.Add(managedShopPaymentClaimTTL), claimed.PaymentClaimExpiresAt.UTC())
}

func TestReconciliationServiceFinalizesManagedPaymentLeaseAgainstLockedTime(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	claimTime := time.Now().UTC()
	order, _ := seedManagedReconciliationOrder(t, db, "finalize-clock", claimTime)
	dueAt := claimTime.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)

	service.now = func() time.Time { return claimTime }
	claimed, err := service.claimManagedShopPaymentOrder(order, false)
	require.NoError(t, err)
	service.now = func() time.Time { return claimTime.Add(managedShopPaymentClaimTTL + time.Second) }
	applied := false
	err = service.withManagedShopPaymentClaim(claimed, func(*gorm.DB, *models.Order, time.Time) error {
		applied = true
		return nil
	})

	require.ErrorIs(t, err, ErrShopPaymentClaimLost)
	require.False(t, applied)
}

func TestReconciliationServiceRejectsManagedPaymentWorkAfterAppFenceChanges(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "managed-fence-app", UserID: "managed-fence-owner", Status: "active", LifecycleState: "active", LifecycleFence: 9}
	require.NoError(t, db.Create(app).Error)
	channel := &models.PaymentChannel{ID: "managed-fence-channel", Code: "alipay", Name: "Managed Fence", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "managed-fence-order", OrderNo: "ORD-MANAGED-FENCE", AppID: app.AppID,
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now, LifecycleFence: app.LifecycleFence - 1,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	order.LifecycleFence = app.LifecycleFence - 1
	dueAt := now.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)
	providerResolved := false
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		providerResolved = true
		return &reconciliationQueryProvider{}, nil
	}

	result := service.reconcileOrder(order)
	require.Equal(t, "ignored", result.Action)
	require.False(t, providerResolved)
	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, "unknown", stored.PaymentInitStatus)
	require.Empty(t, stored.PaymentClaimToken)
}

func TestReconciliationServiceDoesNotResolveProviderWhileAppClaimIsActive(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	claimExpiresAt := now.Add(time.Minute)
	app := &models.App{
		AppID: "managed-busy-app", UserID: "managed-busy-owner", Status: "active", LifecycleState: "active", LifecycleFence: 5,
		LifecycleClaimToken: "other-worker", LifecycleClaimExpiresAt: &claimExpiresAt,
	}
	require.NoError(t, db.Create(app).Error)
	channel := &models.PaymentChannel{ID: "managed-busy-channel", Code: "alipay", Name: "Managed Busy", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "managed-busy-order", OrderNo: "ORD-MANAGED-BUSY", AppID: app.AppID,
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now, LifecycleFence: app.LifecycleFence,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	order.LifecycleFence = app.LifecycleFence
	dueAt := now.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)
	providerResolved := false
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		providerResolved = true
		return &reconciliationQueryProvider{}, nil
	}

	result := service.reconcileOrder(order)

	require.Equal(t, "ignored", result.Action)
	require.False(t, providerResolved)
	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Empty(t, stored.PaymentClaimToken)
	var storedApp models.App
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&storedApp).Error)
	require.Equal(t, "other-worker", storedApp.LifecycleClaimToken)
}

func TestReconciliationServiceRejectsIdempotentCreateResultAfterFenceChanges(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "managed-final-fence-app", UserID: "managed-final-fence-owner", Status: "active", LifecycleState: "active", LifecycleFence: 4}
	require.NoError(t, db.Create(app).Error)
	channel := &models.PaymentChannel{ID: "managed-final-fence-channel", Code: "alipay", Name: "Managed Final Fence", Type: "online", Config: `{}`}
	order := &models.Order{
		OrderID: "managed-final-fence-order", OrderNo: "ORD-MANAGED-FINAL-FENCE", AppID: app.AppID,
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now, LifecycleFence: app.LifecycleFence,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	order.LifecycleFence = app.LifecycleFence
	dueAt := now.Add(-time.Second)
	order.PaymentInitStatus = "unknown"
	order.PaymentNextCheckAt = &dueAt
	require.NoError(t, db.Create(order).Error)
	provider := &reconciliationQueryProvider{
		err:            payment.NewPaymentError(payment.ErrCodeOrderNotFound, "provider order not found"),
		capabilities:   payment.ProviderCapabilities{CreateIdempotent: true, SupportsQuery: true},
		createResponse: &payment.CreatePaymentResponse{PayURL: "https://pay.example.com/orders/" + order.OrderNo},
	}
	provider.onCreate = func(*payment.CreatePaymentRequest) {
		require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Update("lifecycle_fence", app.LifecycleFence+1).Error)
	}
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) { return provider, nil }

	result := service.reconcileOrder(order)

	require.Equal(t, "error", result.Action)
	require.Equal(t, 1, provider.createCalls)
	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, "unknown", stored.PaymentInitStatus)
	require.Empty(t, stored.PaymentPayloadEncrypted)
	require.Empty(t, stored.PaymentClaimToken)
	var storedApp models.App
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&storedApp).Error)
	require.Equal(t, app.LifecycleFence+1, storedApp.LifecycleFence)
	require.Empty(t, storedApp.LifecycleClaimToken)
}

func TestReconciliationServiceExpiresManagedShopUnknownAfterProviderQuery(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "managed-expiry-channel", Code: "alipay", Name: "Managed Expiry", Type: "online", Config: `{}`}
	require.NoError(t, db.Create(&models.App{AppID: "managed-expiry-app", UserID: "managed-expiry-owner", Status: "active", LifecycleState: "active"}).Error)
	order := &models.Order{
		OrderID: "managed-expiry-order", OrderNo: "ORD-MANAGED-EXPIRY", AppID: "managed-expiry-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now.Add(-time.Hour)))
	expiresAt := now.Add(-time.Minute)
	order.ExpiresAt = &expiresAt
	order.PaymentInitStatus = "unknown"
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID}).Error)
	seedReviewFUL020Reservation(t, db, "2026-08-09", "managed-expiry-buyer", channel.ID, order, 1000)
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		return &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
			OrderNo: order.OrderNo, Status: payment.PaymentStatusPending, Disposition: payment.QueryDispositionOpen,
		}}, nil
	}

	result := service.reconcileOrder(order)
	require.Equal(t, "fixed", result.Action)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCancelled, stored.Status)
	require.Equal(t, "manual_review", stored.PaymentInitStatus)
	require.Equal(t, "payment_timeout_unknown", stored.CancelReason)
	requireReviewFUL020ReservationStatus(t, db, order.OrderID, models.PaymentLimitReservationStatusReleased)
}

func TestReconciliationServiceManagedAccessWithoutLimitReservationKeepsProductStock(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "managed-access-only-channel", Code: "alipay", Name: "Managed Access Only", Type: "online", Config: `{}`}
	require.NoError(t, db.Create(&models.App{AppID: "managed-access-only-app", UserID: "managed-access-only-owner", Status: "active", LifecycleState: "active"}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "managed-access-only-product", AppID: "managed-access-only-app", Name: "Managed Access Only Product",
		Type: models.ProductTypeTime, Status: models.ProductStatusActive, Stock: 1, Sold: 1,
	}).Error)
	order := &models.Order{
		OrderID: "managed-access-only-order", OrderNo: "ORD-MANAGED-ACCESS-ONLY", AppID: "managed-access-only-app",
		ProductID: "managed-access-only-product", Quantity: 1, Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now.Add(-time.Hour)))
	expiresAt := now.Add(-time.Minute)
	order.ExpiresAt = &expiresAt
	order.PaymentInitStatus = "unknown"
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID}).Error)
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		return &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
			OrderNo: order.OrderNo, Status: payment.PaymentStatusPending, Disposition: payment.QueryDispositionOpen,
		}}, nil
	}

	result := service.reconcileOrder(order)
	require.Equal(t, "fixed", result.Action)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCancelled, stored.Status)
	var product models.Product
	require.NoError(t, db.Where("product_id = ?", order.ProductID).First(&product).Error)
	require.Equal(t, 1, product.Sold)
}

func TestReconciliationServiceManagedCloseReleasesLimitWithoutReleasingProduct(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	channel := &models.PaymentChannel{ID: "managed-limit-release-channel", Code: "alipay", Name: "Managed Limit Release", Type: "online", Config: `{}`}
	app := &models.App{AppID: "managed-limit-release-app", UserID: "managed-limit-release-owner", Status: "active", LifecycleState: "active"}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "managed-limit-release-product", AppID: app.AppID, Name: "Managed Limit Release Product",
		Type: models.ProductTypeTime, Status: models.ProductStatusActive, Stock: 1, Sold: 1,
	}).Error)
	order := &models.Order{
		OrderID: "managed-limit-release-order", OrderNo: "ORD-MANAGED-LIMIT-RELEASE", AppID: app.AppID,
		ProductID: "managed-limit-release-product", Quantity: 1, Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now.Add(-time.Hour)))
	expiresAt := now.Add(-time.Minute)
	order.ExpiresAt = &expiresAt
	order.PaymentInitStatus = "unknown"
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID}).Error)
	seedReviewFUL020Reservation(t, db, now.Format("2006-01-02"), "managed-limit-release-buyer", channel.ID, order, 1000)
	order.PaymentClaimToken = "managed-limit-release-claim"
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", order.OrderID).Update("payment_claim_token", order.PaymentClaimToken).Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return service.closeManagedShopOrderTx(tx, order, managedShopOrderCloseInput{
			ClaimToken: order.PaymentClaimToken, PaymentInitStatus: "manual_review",
			CancelReason: "payment_timeout_unknown", AuditDetail: "test close", ReleaseProduct: false, Now: now,
		})
	}))
	requireReviewFUL020ReservationStatus(t, db, order.OrderID, models.PaymentLimitReservationStatusReleased)
	var product models.Product
	require.NoError(t, db.Where("product_id = ?", order.ProductID).First(&product).Error)
	require.Equal(t, 1, product.Sold)
}

func TestReconciliationServiceManagedReservationWithoutChannelScopeKeepsProductStock(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "managed-empty-scope-app", UserID: "managed-empty-scope-owner", Status: "active", LifecycleState: "active", LifecycleFence: 3}
	channel := &models.PaymentChannel{ID: "managed-empty-scope-channel", Code: "alipay", Name: "Managed Empty Scope", Type: "online", Config: `{}`}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "managed-empty-scope-product", AppID: app.AppID, Name: "Managed Empty Scope Product",
		Type: models.ProductTypeTime, TimeValue: 30, CardUsageType: models.CardUsageLogin,
		Status: models.ProductStatusActive, Stock: 1, Sold: 1,
	}).Error)
	order := &models.Order{
		OrderID: "managed-empty-scope-order", OrderNo: "ORD-MANAGED-EMPTY-SCOPE", AppID: app.AppID,
		ProductID: "managed-empty-scope-product", Quantity: 1, Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentChannelID: &channel.ID, CreatedAt: now, LifecycleFence: app.LifecycleFence,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now.Add(-time.Hour)))
	order.LifecycleFence = app.LifecycleFence
	expiresAt := now.Add(-time.Minute)
	order.ExpiresAt = &expiresAt
	order.PaymentInitStatus = "unknown"
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID}).Error)
	seedReviewFUL020Reservation(t, db, "2026-08-09", "managed-empty-scope-buyer", channel.ID, order, 1000)
	require.NoError(t, db.Model(&models.PaymentLimitReservation{}).
		Where("order_id = ?", order.OrderID).
		Update("channel_scope_key", "").Error)
	require.NoError(t, db.Create(&models.PromotionUsage{
		PromotionID: "managed-empty-scope-promotion", AppID: order.AppID, OrderID: order.OrderID,
		BuyerKey: "managed-empty-scope-buyer", DiscountAmount: 1, Status: models.PromotionUsageStatusReserved,
	}).Error)
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		return &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
			OrderNo: order.OrderNo, Status: payment.PaymentStatusPending, Disposition: payment.QueryDispositionOpen,
		}}, nil
	}

	result := service.reconcileOrder(order)
	require.Equal(t, "fixed", result.Action)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCancelled, stored.Status)
	require.Equal(t, "manual_review", stored.PaymentInitStatus)
	var product models.Product
	require.NoError(t, db.Where("product_id = ?", order.ProductID).First(&product).Error)
	require.Equal(t, 1, product.Sold)
	requireReviewFUL020ReservationStatus(t, db, order.OrderID, models.PaymentLimitReservationStatusReleased)
	for _, scope := range []struct {
		scopeType string
		scopeKey  string
		reserved  int64
	}{
		{scopeType: models.PaymentLimitScopeBuyer, scopeKey: "managed-empty-scope-buyer", reserved: 0},
		{scopeType: models.PaymentLimitScopeChannel, scopeKey: channel.ID, reserved: 1000},
		{scopeType: models.PaymentLimitScopePlatform, scopeKey: models.PaymentLimitPlatformScopeKey, reserved: 0},
	} {
		var bucket models.PaymentLimitBucket
		require.NoError(t, db.Where("business_date = ? AND scope_type = ? AND scope_key = ?", "2026-08-09", scope.scopeType, scope.scopeKey).First(&bucket).Error)
		require.Equal(t, scope.reserved, bucket.ReservedAmount, scope.scopeType)
		require.Zero(t, bucket.SettledAmount, scope.scopeType)
	}
	var promotionUsage models.PromotionUsage
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&promotionUsage).Error)
	require.Equal(t, models.PromotionUsageStatusReserved, promotionUsage.Status)
	require.Nil(t, promotionUsage.ReleasedAt)
}

func TestReconciliationServiceIsolatesLegacyShopWithoutReservationEvidence(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	channel := models.PaymentChannel{ID: "legacy-isolated-channel", Code: "alipay", Name: "Legacy Isolated", Type: "online", Status: models.PaymentChannelStatusActive, UserID: "legacy-owner", Config: `{}`}
	require.NoError(t, db.Create(&models.App{AppID: "legacy-isolated-app", UserID: channel.UserID}).Error)
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "legacy-isolated-product", AppID: "legacy-isolated-app", Name: "Legacy Isolated Product",
		Type: models.ProductTypeTime, Status: models.ProductStatusActive, Stock: 1, Sold: 1,
	}).Error)
	order := &models.Order{
		OrderID: "legacy-isolated-order", OrderNo: "ORD-LEGACY-ISOLATED", AppID: "legacy-isolated-app",
		ProductID: "legacy-isolated-product", Quantity: 1, Source: "shop", Status: models.OrderStatusPending,
		PaymentMethod: channel.Code, PaymentChannelID: &channel.ID, TotalAmount: 10,
		CreatedAt: time.Now().Add(-31 * time.Minute),
	}
	require.NoError(t, db.Create(order).Error)
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		return &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
			OrderNo: order.OrderNo, Status: payment.PaymentStatusPending, Disposition: payment.QueryDispositionOpen,
		}}, nil
	}

	result := service.reconcileOrder(order)
	require.Equal(t, "manual_review", result.Action)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPending, stored.Status)
	require.Equal(t, "manual_review", stored.PaymentInitStatus)
	var product models.Product
	require.NoError(t, db.Where("product_id = ?", order.ProductID).First(&product).Error)
	require.Equal(t, 1, product.Sold)
}

func TestReconciliationServiceScansLegacyPendingPaidIntoManualReview(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	channel := models.PaymentChannel{ID: "legacy-scan-paid-channel", Code: "alipay", Name: "Legacy Scan Paid", Type: "online", Status: models.PaymentChannelStatusActive, UserID: "legacy-scan-owner", Config: `{}`}
	require.NoError(t, db.Create(&models.App{AppID: "legacy-scan-paid-app", UserID: channel.UserID}).Error)
	require.NoError(t, db.Create(&channel).Error)
	order := &models.Order{
		OrderID: "legacy-scan-paid-order", OrderNo: "ORD-LEGACY-SCAN-PAID", AppID: "legacy-scan-paid-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentMethod: channel.Code, PaymentProvider: "alipay", PaymentChannelID: &channel.ID,
	}
	require.NoError(t, db.Create(order).Error)
	seedReviewFUL020Reservation(t, db, "2026-08-09", "legacy-scan-paid-buyer", channel.ID, order, 1000)
	paidAt := time.Now().UTC()
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		return &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
			OrderNo: order.OrderNo, TradeNo: "legacy-scan-paid-trade", Currency: "CNY", AmountMinor: 1000,
			Status: payment.PaymentStatusPaid, Disposition: payment.QueryDispositionPaid, PaidAt: &paidAt,
		}}, nil
	}

	report, err := service.ReconcileOrders()
	require.NoError(t, err)
	require.Equal(t, 1, report.TotalChecked)
	require.Equal(t, 1, report.FixedCount)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPaid, stored.Status)
	var receipt models.ShopPaymentReceipt
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&receipt).Error)
	require.Equal(t, models.ShopPaymentReceiptStatusVerified, receipt.Status)
	var fulfillment models.OrderFulfillment
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&fulfillment).Error)
	require.Equal(t, models.OrderFulfillmentStatusManualReview, fulfillment.Status)
	require.Equal(t, "legacy_order", fulfillment.ReviewReason)
}

func TestReconciliationServiceScansLegacyOpenAndReleasesOnlyProvenReservations(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	channel := models.PaymentChannel{ID: "legacy-scan-open-channel", Code: "alipay", Name: "Legacy Scan Open", Type: "online", Status: models.PaymentChannelStatusActive, UserID: "legacy-scan-open-owner", Config: `{}`}
	require.NoError(t, db.Create(&models.App{AppID: "legacy-scan-open-app", UserID: channel.UserID}).Error)
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "legacy-scan-open-product", AppID: "legacy-scan-open-app", Name: "Legacy Scan Open Product",
		Type: models.ProductTypeTime, Status: models.ProductStatusActive, Stock: 1, Sold: 1,
	}).Error)
	order := &models.Order{
		OrderID: "legacy-scan-open-order", OrderNo: "ORD-LEGACY-SCAN-OPEN", AppID: "legacy-scan-open-app",
		ProductID: "legacy-scan-open-product", Quantity: 1, Source: "shop", Status: models.OrderStatusPending,
		PaymentMethod: channel.Code, PaymentProvider: "alipay", PaymentChannelID: &channel.ID, TotalAmount: 10,
	}
	require.NoError(t, db.Create(order).Error)
	seedReviewFUL020Reservation(t, db, "2026-08-09", "legacy-scan-open-buyer", channel.ID, order, 1000)
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		return &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
			OrderNo: order.OrderNo, Status: payment.PaymentStatusPending, Disposition: payment.QueryDispositionOpen,
		}}, nil
	}

	report, err := service.ReconcileOrders()
	require.NoError(t, err)
	require.Equal(t, 1, report.TotalChecked)
	require.Equal(t, 1, report.FixedCount)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCancelled, stored.Status)
	require.Equal(t, "manual_review", stored.PaymentInitStatus)
	require.Equal(t, "legacy_payment_unknown", stored.CancelReason)
	requireReviewFUL020ReservationStatus(t, db, order.OrderID, models.PaymentLimitReservationStatusReleased)
	var product models.Product
	require.NoError(t, db.Where("product_id = ?", order.ProductID).First(&product).Error)
	require.Zero(t, product.Sold)
}

func TestReconciliationServiceLegacyPromotionOnlyReleasesPromotionButKeepsProductStock(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)
	channel := models.PaymentChannel{ID: "legacy-promotion-only-channel", Code: "alipay", Name: "Legacy Promotion Only", Type: "online", Status: models.PaymentChannelStatusActive, UserID: "legacy-promotion-only-owner", Config: `{}`}
	require.NoError(t, db.Create(&models.App{AppID: "legacy-promotion-only-app", UserID: channel.UserID}).Error)
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "legacy-promotion-only-product", AppID: "legacy-promotion-only-app", Name: "Legacy Promotion Only Product",
		Type: models.ProductTypeTime, Status: models.ProductStatusActive, Stock: 1, Sold: 1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID: "legacy-promotion-only-promotion", AppID: "legacy-promotion-only-app", UserID: channel.UserID,
		Name: "Legacy Promotion Only", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive,
		UsageCount: 1, TotalSaving: 5, StartAt: &startAt, EndAt: &endAt,
	}).Error)
	order := &models.Order{
		OrderID: "legacy-promotion-only-order", OrderNo: "ORD-LEGACY-PROMOTION-ONLY", AppID: "legacy-promotion-only-app",
		ProductID: "legacy-promotion-only-product", Quantity: 1, Source: "shop", Status: models.OrderStatusPending,
		PaymentMethod: channel.Code, PaymentProvider: "alipay", PaymentChannelID: &channel.ID, TotalAmount: 10,
	}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.PromotionUsage{
		UsageID: "legacy-promotion-only-usage", PromotionID: "legacy-promotion-only-promotion", AppID: order.AppID,
		OrderID: order.OrderID, DiscountAmount: 5, Status: models.PromotionUsageStatusReserved,
	}).Error)
	service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) {
		return &reconciliationQueryProvider{response: &payment.QueryOrderResponse{
			OrderNo: order.OrderNo, Status: payment.PaymentStatusPending, Disposition: payment.QueryDispositionOpen,
		}}, nil
	}

	result := service.reconcileOrder(order)
	require.Equal(t, "fixed", result.Action)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusCancelled, stored.Status)
	var usage models.PromotionUsage
	require.NoError(t, db.Where("usage_id = ?", "legacy-promotion-only-usage").First(&usage).Error)
	require.Equal(t, models.PromotionUsageStatusReleased, usage.Status)
	var promotion models.Promotion
	require.NoError(t, db.Where("channel_id = ?", "legacy-promotion-only-promotion").First(&promotion).Error)
	require.Zero(t, promotion.UsageCount)
	require.Zero(t, promotion.TotalSaving)
	var product models.Product
	require.NoError(t, db.Where("product_id = ?", order.ProductID).First(&product).Error)
	require.Equal(t, 1, product.Sold)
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

func TestReconciliationServiceGetReconciliationStatsPropagatesCountErrors(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	stats, err := service.GetReconciliationStats()
	require.Error(t, err)
	require.Nil(t, stats)
	require.Contains(t, err.Error(), "count pending orders")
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

func TestReconciliationServiceReconcilesOrdinaryPaymentOutcomes(t *testing.T) {
	tests := []struct {
		name               string
		configure          func(*models.Order, *models.PaymentChannel, *reconciliationQueryProvider)
		wantAction         string
		wantMessage        string
		wantStatus         string
		wantQueryCall      int
		useDefaultResolver bool
	}{
		{
			name: "missing payment channel", wantAction: "error", wantMessage: "channel not found", wantStatus: models.OrderStatusPending,
			configure: func(order *models.Order, _ *models.PaymentChannel, _ *reconciliationQueryProvider) {
				missing := "missing-channel"
				order.PaymentChannelID = &missing
			},
		},
		{
			name: "unsupported provider", wantAction: "error", wantMessage: "unsupported payment channel", wantStatus: models.OrderStatusPending, useDefaultResolver: true,
			configure: func(_ *models.Order, channel *models.PaymentChannel, _ *reconciliationQueryProvider) {
				channel.Code = "unsupported"
			},
		},
		{
			name: "provider query failure", wantAction: "error", wantMessage: "query order failed", wantStatus: models.OrderStatusPending, wantQueryCall: 1,
			configure: func(_ *models.Order, _ *models.PaymentChannel, provider *reconciliationQueryProvider) {
				provider.err = errors.New("provider unavailable")
			},
		},
		{
			name: "mismatched provider order", wantAction: "error", wantMessage: "mismatched order number", wantStatus: models.OrderStatusPending, wantQueryCall: 1,
			configure: func(_ *models.Order, _ *models.PaymentChannel, provider *reconciliationQueryProvider) {
				provider.response = &payment.QueryOrderResponse{OrderNo: "ORD-OTHER", Status: payment.PaymentStatusPaid}
			},
		},
		{
			name: "paid provider order", wantAction: "fixed", wantMessage: "auto fixed", wantStatus: models.OrderStatusPaid, wantQueryCall: 1,
			configure: func(order *models.Order, _ *models.PaymentChannel, provider *reconciliationQueryProvider) {
				provider.response = &payment.QueryOrderResponse{OrderNo: order.OrderNo, TradeNo: "trade-paid", Status: payment.PaymentStatusPaid}
			},
		},
		{
			name: "cancelled provider order", wantAction: "fixed", wantMessage: "channel shows closed", wantStatus: models.OrderStatusCancelled, wantQueryCall: 1,
			configure: func(order *models.Order, _ *models.PaymentChannel, provider *reconciliationQueryProvider) {
				provider.response = &payment.QueryOrderResponse{OrderNo: order.OrderNo, Status: payment.PaymentStatusCancelled}
			},
		},
		{
			name: "recent pending provider order", wantAction: "synced", wantMessage: "status matched (pending)", wantStatus: models.OrderStatusPending, wantQueryCall: 1,
			configure: func(order *models.Order, _ *models.PaymentChannel, provider *reconciliationQueryProvider) {
				provider.response = &payment.QueryOrderResponse{OrderNo: order.OrderNo, Status: payment.PaymentStatusPending}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupReconciliationTestDB(t)
			service := NewReconciliationService(db)
			order, channel := seedOrdinaryReconciliationOrder(t, db, strings.ReplaceAll(tt.name, " ", "-"))
			provider := &reconciliationQueryProvider{}
			tt.configure(order, channel, provider)
			require.NoError(t, db.Save(channel).Error)
			require.NoError(t, db.Save(order).Error)
			if !tt.useDefaultResolver {
				service.providerResolver = func(*models.PaymentChannel) (payment.Provider, error) { return provider, nil }
			}

			result := service.reconcileOrder(order)

			require.Equal(t, tt.wantAction, result.Action)
			require.Contains(t, result.Message, tt.wantMessage)
			require.Equal(t, tt.wantQueryCall, provider.queryCalls)
			var stored models.Order
			require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&stored).Error)
			require.Equal(t, tt.wantStatus, stored.Status)
		})
	}
}

func seedOrdinaryReconciliationOrder(t *testing.T, db *gorm.DB, suffix string) (*models.Order, *models.PaymentChannel) {
	t.Helper()
	app := &models.App{AppID: "ordinary-" + suffix + "-app", UserID: "ordinary-" + suffix + "-owner", Status: "active"}
	channel := &models.PaymentChannel{ID: "ordinary-" + suffix + "-channel", UserID: app.UserID, Code: "alipay", Name: "Ordinary " + suffix, Type: "online", Status: models.PaymentChannelStatusActive, Config: `{}`}
	order := &models.Order{OrderID: "ordinary-" + suffix + "-order", OrderNo: "ORD-ORDINARY-" + suffix, AppID: app.AppID, Status: models.OrderStatusPending, PaymentMethod: "alipay", PaymentChannelID: &channel.ID, CreatedAt: time.Now().UTC()}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(channel).Error)
	require.NoError(t, db.Create(order).Error)
	return order, channel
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
	channelID := "channel-ful010-reconciliation"
	order := models.Order{
		OrderID:          "order-ful010-reconciliation-paid",
		OrderNo:          "ORD-FUL010-RECONCILIATION-PAID",
		AppID:            "app-reconciliation",
		Username:         "buyer-ful010-reconciliation",
		Status:           models.OrderStatusPending,
		Source:           "shop",
		TotalAmount:      1,
		Currency:         "CNY",
		PaymentProvider:  "alipay",
		PaymentMethod:    "alipay",
		PaymentChannelID: &channelID,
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

	_, err := NewShopPaymentConfirmationService(db).ConfirmPaid(t.Context(), ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: "alipay", PaymentChannelID: channelID, ChannelScope: channelID,
		TradeNo: "trade-ful010-reconciliation-paid", Currency: "CNY", AmountMinor: 100,
		PaidAt: paidAt, Disposition: payment.QueryDispositionPaid, VerifiedBy: "reconciliation",
	})
	require.NoError(t, err)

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
	require.ErrorIs(t, err, ErrPaymentTradeNumberConflict)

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

func TestReconciliationServiceWithContextNilReturnsSelf(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	svc := NewReconciliationService(db)
	require.Same(t, svc, svc.WithContext(nil)) //nolint:staticcheck // verifies nil context preserves the base service
	require.NotSame(t, svc, svc.WithContext(context.Background()))
}

func TestReconciliationServiceNowUTCHonorsInjectedClock(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	fixed := time.Date(2026, 8, 23, 15, 59, 59, 0, time.FixedZone("CST", 8*3600))
	svc := NewReconciliationService(db)
	svc.now = func() time.Time { return fixed }
	require.Equal(t, fixed.UTC(), svc.nowUTC())
}

func TestReconciliationServiceResolvesLegacyChannelByCode(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	owner := "legacy-resolve-owner"
	require.NoError(t, db.Create(&models.App{AppID: "legacy-resolve-app", UserID: owner}).Error)

	// Order without PaymentChannelID and with no snapshot resolves the legacy channel by code.
	legacyOrder := &models.Order{
		OrderID: "legacy-resolve-order", OrderNo: "ORD-LEGACY-RESOLVE", AppID: "legacy-resolve-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentMethod: "alipay", PaymentProvider: "alipay",
	}
	require.NoError(t, db.Create(legacyOrder).Error)
	channel := models.PaymentChannel{
		ID: "legacy-resolve-channel", Code: "alipay", Name: "Legacy Resolve Channel",
		Type: "online", Status: models.PaymentChannelStatusActive, UserID: owner,
	}
	require.NoError(t, db.Create(&channel).Error)

	got, err := service.resolveReconciliationPaymentChannel(legacyOrder)
	require.NoError(t, err)
	require.Equal(t, channel.ID, got.ID)

	// A second active channel with the same code is ambiguous and rejected.
	dup := channel
	dup.ID = "legacy-resolve-channel-2"
	dup.Code = "alipay"
	require.NoError(t, db.Create(&dup).Error)
	_, err = service.resolveReconciliationPaymentChannel(legacyOrder)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	// Unknown code yields no channel.
	legacyOrder.PaymentMethod = "unknown-code"
	_, err = service.resolveReconciliationPaymentChannel(legacyOrder)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestReconciliationServiceResolvesChannelFromSnapshot(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	owner := "snapshot-resolve-owner"
	require.NoError(t, db.Create(&models.App{AppID: "snapshot-resolve-app", UserID: owner}).Error)

	snapshot := shopPaymentChannelSnapshot{
		ID: "snapshot-channel", Code: "alipay", Name: "Snapshot Channel",
		Type: "online", Config: `{"key":"val"}`,
	}
	raw, err := json.Marshal(snapshot)
	require.NoError(t, err)
	encrypted, err := kit.EncryptShopSecret(string(raw), shopPaymentSnapshotDomain)
	require.NoError(t, err)
	channelID := snapshot.ID
	order := &models.Order{
		OrderID: "snapshot-resolve-order", OrderNo: "ORD-SNAPSHOT-RESOLVE", AppID: "snapshot-resolve-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		PaymentMethod: "alipay", PaymentProvider: "alipay", PaymentChannelID: &channelID,
		ShopContractVersion: 2, PaymentChannelSnapshotEncrypted: encrypted,
	}
	require.NoError(t, db.Create(order).Error)

	got, err := service.resolveReconciliationPaymentChannel(order)
	require.NoError(t, err)
	require.Equal(t, snapshot.ID, got.ID)
	require.Equal(t, snapshot.Code, got.Code)

	// A snapshot whose channel id disagrees with the order is rejected as evidence corruption.
	order.PaymentChannelID = nil
	_, err = service.resolveReconciliationPaymentChannel(order)
	require.ErrorIs(t, err, ErrShopPaymentEvidenceInvalid)
}

func TestReconciliationServiceClaimErrorSurfacesMessage(t *testing.T) {
	db := setupReconciliationTestDB(t)
	service := NewReconciliationService(db)
	require.NoError(t, db.Create(&models.App{AppID: "claim-error-app", UserID: "claim-admin"}).Error)

	order := &models.Order{
		OrderID: "claim-error-order", OrderNo: "ORD-CLAIM-ERROR", AppID: "claim-error-app",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 10,
		ShopContractVersion: 2, LifecycleFence: 1,
	}
	require.NoError(t, db.Create(order).Error)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	var result ReconciliationResult
	claimed, gotResult, handled := service.claimManagedShopPaymentForReconciliation(order, false, result)
	require.Nil(t, claimed)
	require.True(t, handled)
	require.Equal(t, "error", gotResult.Action)
	require.Contains(t, gotResult.Message, "claim shop payment work")
}
