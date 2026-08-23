/******************************************************************************
 *  File: internal/services/refund_retry_test.go
 *  Description: Unit tests for refund_retry module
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
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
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

func setupRefundRetryTestDB(t *testing.T) *gorm.DB {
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
		&models.Refund{},
		&models.Order{},
		&models.OrderAuditLog{},
		&models.RefundReconciliationCase{},
		&models.PaymentChannel{},
		&models.App{},
	))
	createRefundRetryTestApp(t, db, models.App{
		AppID:  "app-refund",
		UserID: "admin-refund",
		Name:   "Refund Test App",
	})
	return db
}

func createRefundRetryTestApp(t *testing.T, db *gorm.DB, app models.App) {
	t.Helper()
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
}

func TestRefundRetryServiceProcessRefundRetriesEmptyQueue(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)

	require.NoError(t, service.ProcessRefundRetries())
}

func TestFUL021RequestRefundHonorsPolicyAndCreatesSingleWorkflow(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	order := models.Order{
		OrderID:     "order-request-ful021",
		OrderNo:     "ORD-REQUEST-FUL021",
		AppID:       "app-refund",
		Status:      models.OrderStatusPaid,
		TotalAmount: 20,
	}
	require.NoError(t, db.Create(&order).Error)
	_, err := service.RequestRefund(order.OrderID, 10, "policy disabled", "admin-refund")
	require.ErrorIs(t, err, ErrRefundNotAllowed)

	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", order.AppID).Update("market_allow_refund", true).Error)
	refund, err := service.RequestRefund(order.OrderID, 10, "customer request", "admin-refund")
	require.NoError(t, err)
	require.Equal(t, models.RefundStatusPending, refund.Status)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefunding, storedOrder.Status)
	var audit models.OrderAuditLog
	require.NoError(t, db.Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditRefundRequested).First(&audit).Error)
	require.Equal(t, models.OrderStatusPaid, audit.BeforeStatus)
	require.Equal(t, models.OrderStatusRefunding, audit.AfterStatus)

	_, err = service.RequestRefund(order.OrderID, 10, "duplicate", "admin-refund")
	require.ErrorIs(t, err, ErrRefundAlreadyExists)
	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", order.OrderID).Count(&refundCount).Error)
	require.EqualValues(t, 1, refundCount)
}

func TestShopRefundTemporaryGuardRejectsRequestWithoutMutation(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "app-refund").Update("market_allow_refund", true).Error)

	order := models.Order{
		OrderID:             "shop-refund-request-guard",
		OrderNo:             "ORD-SHOP-REFUND-REQUEST-GUARD",
		AppID:               "app-refund",
		Source:              "shop",
		ShopContractVersion: 1,
		Status:              models.OrderStatusPaid,
		TotalAmount:         20,
	}
	require.NoError(t, db.Create(&order).Error)

	refund, err := service.RequestRefund(order.OrderID, 20, "must wait for card revocation", "admin-refund")
	require.ErrorIs(t, err, ErrShopOrderStateManaged)
	require.Nil(t, refund)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusPaid, storedOrder.Status)

	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", order.OrderID).Count(&refundCount).Error)
	require.Zero(t, refundCount)
	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", order.OrderID).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestShopRefundTemporaryGuardRejectsExistingWorkflowMutationPaths(t *testing.T) {
	type testCase struct {
		name         string
		orderStatus  string
		refundStatus string
		retryCount   int
		invoke       func(*RefundRetryService, *models.Refund) error
	}

	tests := []testCase{
		{
			name:         "worker claim",
			orderStatus:  models.OrderStatusRefunding,
			refundStatus: models.RefundStatusPending,
			invoke: func(service *RefundRetryService, refund *models.Refund) error {
				_, err := service.claimRefund(refund.RefundID, time.Now())
				return err
			},
		},
		{
			name:         "worker dispatch",
			orderStatus:  models.OrderStatusRefunding,
			refundStatus: models.RefundStatusProcessing,
			retryCount:   1,
			invoke: func(service *RefundRetryService, refund *models.Refund) error {
				return service.retryRefund(refund)
			},
		},
		{
			name:         "worker failure writeback",
			orderStatus:  models.OrderStatusRefunding,
			refundStatus: models.RefundStatusProcessing,
			retryCount:   1,
			invoke: func(service *RefundRetryService, refund *models.Refund) error {
				return service.handleRefundFailure(refund, errors.New("temporary provider failure"))
			},
		},
		{
			name:         "worker success writeback",
			orderStatus:  models.OrderStatusRefunding,
			refundStatus: models.RefundStatusProcessing,
			retryCount:   1,
			invoke: func(service *RefundRetryService, refund *models.Refund) error {
				return service.handleRefundSuccess(refund, &payment.RefundResponse{RefundTradeNo: "shop-third-party-refund"})
			},
		},
		{
			name:         "manual retry",
			orderStatus:  models.OrderStatusRefundFailed,
			refundStatus: models.RefundStatusFailed,
			retryCount:   3,
			invoke: func(service *RefundRetryService, refund *models.Refund) error {
				return service.ManualRetryRefund(refund.RefundID)
			},
		},
		{
			name:         "manual cancel",
			orderStatus:  models.OrderStatusRefunding,
			refundStatus: models.RefundStatusPending,
			invoke: func(service *RefundRetryService, refund *models.Refund) error {
				return service.CancelRefund(refund.RefundID, "unsafe cancellation")
			},
		},
		{
			name:         "manual reconciliation",
			orderStatus:  models.OrderStatusRefunding,
			refundStatus: models.RefundStatusPending,
			invoke: func(service *RefundRetryService, refund *models.Refund) error {
				_, err := service.ManualReconcileRefund(refund.RefundID, "external-ref", "unsafe reconciliation", "admin-refund")
				return err
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := setupRefundRetryTestDB(t)
			service := NewRefundRetryService(db)
			suffix := strings.ReplaceAll(test.name, " ", "-")
			nextRetry := time.Now().Add(time.Hour).UTC().Truncate(time.Millisecond)
			order := models.Order{
				OrderID:             "shop-refund-guard-order-" + suffix,
				OrderNo:             "ORD-SHOP-REFUND-GUARD-" + suffix,
				AppID:               "app-refund",
				Source:              "shop",
				ShopContractVersion: 1,
				Status:              test.orderStatus,
				TotalAmount:         20,
				PaymentMethod:       "missing-shop-provider",
			}
			refund := models.Refund{
				RefundID:     "shop-refund-guard-" + suffix,
				OrderID:      order.OrderID,
				OrderNo:      order.OrderNo,
				AppID:        order.AppID,
				RefundNo:     "REF-SHOP-GUARD-" + suffix,
				RefundAmount: 20,
				RefundReason: "temporary guard fixture",
				Status:       test.refundStatus,
				RetryCount:   test.retryCount,
				MaxRetry:     3,
				NextRetryAt:  &nextRetry,
				LastError:    "original error",
				ThirdPartyNo: "original-third-party-reference",
				CompletedAt:  nil,
			}
			require.NoError(t, db.Create(&order).Error)
			require.NoError(t, db.Create(&refund).Error)

			err := test.invoke(service, &refund)
			require.ErrorIs(t, err, ErrShopOrderStateManaged)

			var storedRefund models.Refund
			require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&storedRefund).Error)
			require.Equal(t, test.refundStatus, storedRefund.Status)
			require.Equal(t, test.retryCount, storedRefund.RetryCount)
			require.Equal(t, "original error", storedRefund.LastError)
			require.Equal(t, "original-third-party-reference", storedRefund.ThirdPartyNo)
			require.Nil(t, storedRefund.CompletedAt)
			require.NotNil(t, storedRefund.NextRetryAt)
			require.WithinDuration(t, nextRetry, *storedRefund.NextRetryAt, time.Millisecond)

			var storedOrder models.Order
			require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&storedOrder).Error)
			require.Equal(t, test.orderStatus, storedOrder.Status)
			require.Nil(t, storedOrder.RefundedAt)

			var auditCount int64
			require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", order.OrderID).Count(&auditCount).Error)
			require.Zero(t, auditCount)
		})
	}
}

func TestShopRefundTemporaryGuardDoesNotStarveOrdinaryRetryCandidates(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	now := time.Now().UTC()

	for index := 0; index < RefundRetryBatchSize; index++ {
		suffix := fmt.Sprintf("%02d", index)
		order := models.Order{
			OrderID: "shop-refund-starvation-order-" + suffix, OrderNo: "ORD-SHOP-STARVATION-" + suffix,
			AppID: "app-refund", Source: "shop", ShopContractVersion: 1,
			Status: models.OrderStatusRefunding, TotalAmount: 20,
		}
		refund := models.Refund{
			RefundID: "shop-refund-starvation-" + suffix, RefundNo: "REF-SHOP-STARVATION-" + suffix,
			OrderID: order.OrderID, OrderNo: order.OrderNo, AppID: order.AppID,
			RefundAmount: 20, Status: models.RefundStatusPending, MaxRetry: 3,
		}
		require.NoError(t, db.Create(&order).Error)
		require.NoError(t, db.Create(&refund).Error)
	}

	ordinaryOrder := models.Order{
		OrderID: "ordinary-refund-starvation-order", OrderNo: "ORD-ORDINARY-STARVATION",
		AppID: "app-refund", Status: models.OrderStatusRefunding, TotalAmount: 20,
	}
	ordinaryRefund := models.Refund{
		RefundID: "ordinary-refund-starvation", RefundNo: "REF-ORDINARY-STARVATION",
		OrderID: ordinaryOrder.OrderID, OrderNo: ordinaryOrder.OrderNo, AppID: ordinaryOrder.AppID,
		RefundAmount: 20, Status: models.RefundStatusPending, MaxRetry: 3,
	}
	require.NoError(t, db.Create(&ordinaryOrder).Error)
	require.NoError(t, db.Create(&ordinaryRefund).Error)

	candidates, err := service.retryableRefunds(now, now.Add(-RefundRetryLeaseDuration))

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, ordinaryRefund.RefundID, candidates[0].RefundID)
}

func TestFUL021ManualReconcileRequiresEvidenceAndSettlesOnce(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	order := models.Order{OrderID: "order-reconcile-ful021", OrderNo: "ORD-RECONCILE-FUL021", AppID: "app-refund", Status: models.OrderStatusRefunding, TotalAmount: 20}
	refund := models.Refund{RefundID: "refund-reconcile-ful021", OrderID: order.OrderID, OrderNo: order.OrderNo, AppID: order.AppID, RefundNo: "REF-RECONCILE-FUL021", RefundAmount: 20, Status: models.RefundStatusPending}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&refund).Error)
	require.NoError(t, db.Create(&models.RefundReconciliationCase{CaseID: "case-reconcile-ful021", OrderID: order.OrderID, OrderNo: order.OrderNo, AppID: order.AppID, OriginalStatus: order.Status, Reason: "legacy refund state"}).Error)

	_, err := service.ManualReconcileRefund(refund.RefundID, "", "", "admin-refund")
	require.ErrorIs(t, err, ErrRefundEvidenceRequired)
	_, err = service.ManualReconcileRefund("missing-refund", "external-1", "manual evidence", "admin-refund")
	require.ErrorIs(t, err, ErrRefundRecordRequired)

	completed, err := service.ManualReconcileRefund(refund.RefundID, "external-1", "bank settlement confirmed", "admin-refund")
	require.NoError(t, err)
	require.Equal(t, models.RefundStatusSuccess, completed.Status)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", order.OrderID).Error)
	require.Equal(t, models.OrderStatusRefunded, storedOrder.Status)
	var storedCase models.RefundReconciliationCase
	require.NoError(t, db.First(&storedCase, "case_id = ?", "case-reconcile-ful021").Error)
	require.Equal(t, models.RefundReconciliationStatusResolved, storedCase.Status)
	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditRefundCompleted).Count(&auditCount).Error)
	require.EqualValues(t, 1, auditCount)

	completed, err = service.ManualReconcileRefund(refund.RefundID, "external-1", "duplicate callback", "admin-refund")
	require.NoError(t, err)
	require.Equal(t, models.RefundStatusSuccess, completed.Status)
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditRefundCompleted).Count(&auditCount).Error)
	require.EqualValues(t, 1, auditCount)
}

func TestFUL003ProcessRefundRetriesReclaimsExpiredProcessingRefund(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	now := time.Now()
	staleProcessing := now.Add(-10 * time.Minute)
	pastRetry := now.Add(-time.Minute)
	order := models.Order{
		OrderID:       "order-ful003",
		OrderNo:       "ORD-FUL003",
		AppID:         "app-refund",
		PaymentMethod: "manual",
		Status:        models.OrderStatusPaid,
	}
	refund := models.Refund{
		RefundID:     "refund-ful003",
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		AppID:        order.AppID,
		RefundNo:     "REF-FUL003",
		RefundAmount: 10,
		Status:       models.RefundStatusProcessing,
		RetryCount:   0,
		MaxRetry:     3,
		NextRetryAt:  &pastRetry,
		UpdatedAt:    staleProcessing,
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&refund).Error)

	require.NoError(t, service.ProcessRefundRetries())

	var stored models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&stored).Error)
	require.Equal(t, models.RefundStatusFailed, stored.Status)
	require.Equal(t, 1, stored.RetryCount)
	require.NotNil(t, stored.NextRetryAt)
	require.True(t, stored.NextRetryAt.After(now))
}

func TestFUL031ProcessRefundRetriesSubmitsPendingRefund(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	order := models.Order{
		OrderID:       "order-ful031",
		OrderNo:       "ORD-FUL031",
		AppID:         "app-refund",
		Status:        models.OrderStatusRefunding,
		PaymentMethod: "manual",
	}
	refund := models.Refund{
		RefundID:     "refund-ful031",
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		AppID:        order.AppID,
		RefundNo:     "REF-FUL031",
		RefundAmount: 10,
		Status:       models.RefundStatusPending,
		RetryCount:   0,
		MaxRetry:     3,
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&refund).Error)

	require.NoError(t, service.ProcessRefundRetries())

	var stored models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&stored).Error)
	require.Equal(t, models.RefundStatusFailed, stored.Status)
	require.Equal(t, 1, stored.RetryCount)
	require.Contains(t, stored.LastError, "provider not found")
	require.NotNil(t, stored.NextRetryAt)
}

func TestRefundRetryServiceManualRetryRefund(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	oldNextRetry := time.Now().Add(time.Hour)
	refund := models.Refund{
		RefundID:     "refund-manual",
		OrderID:      "order-manual",
		OrderNo:      "ORD-MANUAL",
		AppID:        "app-refund",
		RefundNo:     "REF-MANUAL",
		RefundAmount: 10,
		Status:       models.RefundStatusFailed,
		RetryCount:   3,
		MaxRetry:     3,
		NextRetryAt:  &oldNextRetry,
	}
	require.NoError(t, db.Create(&refund).Error)

	require.NoError(t, service.ManualRetryRefund(refund.RefundID))

	var stored models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&stored).Error)
	require.Equal(t, models.RefundStatusFailed, stored.Status)
	require.Equal(t, 0, stored.RetryCount)
	require.NotNil(t, stored.NextRetryAt)
	require.True(t, stored.NextRetryAt.Before(time.Now().Add(time.Minute)))
}

func TestRefundRetryServiceManualRetryRefundRejectsTerminalStatus(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	refund := models.Refund{
		RefundID:     "refund-success",
		OrderID:      "order-success",
		OrderNo:      "ORD-SUCCESS",
		AppID:        "app-refund",
		RefundNo:     "REF-SUCCESS",
		RefundAmount: 10,
		Status:       models.RefundStatusSuccess,
	}
	require.NoError(t, db.Create(&refund).Error)

	err := service.ManualRetryRefund(refund.RefundID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "refund already completed")
}

func TestRefundRetryServiceCancelRefund(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	nextRetry := time.Now().Add(time.Hour)
	pending := models.Refund{
		RefundID:     "refund-cancel",
		OrderID:      "order-cancel",
		OrderNo:      "ORD-CANCEL",
		AppID:        "app-refund",
		RefundNo:     "REF-CANCEL",
		RefundAmount: 10,
		Status:       models.RefundStatusPending,
		NextRetryAt:  &nextRetry,
	}
	success := models.Refund{
		RefundID:     "refund-success-cancel",
		OrderID:      "order-success-cancel",
		OrderNo:      "ORD-SUCCESS-CANCEL",
		AppID:        "app-refund",
		RefundNo:     "REF-SUCCESS-CANCEL",
		RefundAmount: 20,
		Status:       models.RefundStatusSuccess,
		NextRetryAt:  &nextRetry,
	}
	require.NoError(t, db.Create(&pending).Error)
	require.NoError(t, db.Create(&success).Error)

	require.NoError(t, service.CancelRefund(pending.RefundID, "manual cancel"))
	require.NoError(t, service.CancelRefund(success.RefundID, "should not change"))

	var storedPending models.Refund
	require.NoError(t, db.Where("refund_id = ?", pending.RefundID).First(&storedPending).Error)
	require.Equal(t, models.RefundStatusCancelled, storedPending.Status)
	require.Equal(t, "manual cancel", storedPending.LastError)
	require.Nil(t, storedPending.NextRetryAt)

	var storedSuccess models.Refund
	require.NoError(t, db.Where("refund_id = ?", success.RefundID).First(&storedSuccess).Error)
	require.Equal(t, models.RefundStatusSuccess, storedSuccess.Status)
	require.Empty(t, storedSuccess.LastError)
	require.NotNil(t, storedSuccess.NextRetryAt)
}

func TestRefundRetryServiceCancelMissingRefundIsIdempotent(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)

	require.NoError(t, service.CancelRefund("missing-refund", "already absent"))

	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Count(&refundCount).Error)
	require.Zero(t, refundCount)
}

func TestRefundRetryServiceHandleRefundFailure(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	refund := models.Refund{
		RefundID:     "refund-failure",
		OrderID:      "order-failure",
		OrderNo:      "ORD-FAILURE",
		AppID:        "app-refund",
		RefundNo:     "REF-FAILURE",
		RefundAmount: 10,
		Status:       models.RefundStatusProcessing,
		RetryCount:   1,
		MaxRetry:     3,
	}
	require.NoError(t, db.Create(&refund).Error)

	require.NoError(t, service.handleRefundFailure(&refund, errors.New("temporary failure")))

	var stored models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&stored).Error)
	require.Equal(t, models.RefundStatusFailed, stored.Status)
	require.Equal(t, "temporary failure", stored.LastError)
	require.NotNil(t, stored.NextRetryAt)
	require.True(t, stored.NextRetryAt.After(time.Now()))
}

func TestRefundRetryServiceHandleRefundFailureMaxRetry(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	refund := models.Refund{
		RefundID:     "refund-max",
		OrderID:      "order-max",
		OrderNo:      "ORD-MAX",
		AppID:        "app-refund",
		RefundNo:     "REF-MAX",
		RefundAmount: 10,
		Status:       models.RefundStatusProcessing,
		RetryCount:   3,
		MaxRetry:     3,
	}
	require.NoError(t, db.Create(&refund).Error)

	require.NoError(t, service.handleRefundFailure(&refund, errors.New("permanent failure")))

	var stored models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&stored).Error)
	require.Equal(t, models.RefundStatusFailed, stored.Status)
	require.Equal(t, "permanent failure", stored.LastError)
	require.Nil(t, stored.NextRetryAt)
}

func TestRefundRetryServiceHandleRefundFailureRejectsStaleClaim(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	refund := models.Refund{
		RefundID:   "refund-stale-failure",
		OrderID:    "order-stale-failure",
		OrderNo:    "ORD-STALE-FAILURE",
		AppID:      "app-refund",
		RefundNo:   "REF-STALE-FAILURE",
		Status:     models.RefundStatusProcessing,
		RetryCount: 1,
		MaxRetry:   3,
	}
	require.NoError(t, db.Create(&refund).Error)
	claimUpdatedAt := refund.UpdatedAt
	newUpdatedAt := claimUpdatedAt.Add(time.Second)
	require.NoError(t, db.Model(&models.Refund{}).Where("refund_id = ?", refund.RefundID).
		Updates(map[string]interface{}{"updated_at": newUpdatedAt, "last_error": "new worker"}).Error)

	err := service.handleRefundFailure(&refund, errors.New("stale worker"))
	require.EqualError(t, err, "refund claim changed before failure settlement")
	var stored models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&stored).Error)
	require.Equal(t, models.RefundStatusProcessing, stored.Status)
	require.Equal(t, "new worker", stored.LastError)
}

// TestRefundExhaustedTriggersAlert 验证退款耗尽时触发 critical 告警。
// 这是 P2 告警闭环的关键接入点：用户钱没退回去，运维必须知道。
func TestRefundExhaustedTriggersAlert(t *testing.T) {
	oldLogger := kit.Logger
	kit.Logger = zap.NewNop()
	t.Cleanup(func() { kit.Logger = oldLogger })

	capture := &alertCapture{}
	restore := alert.SetSenderForTest(capture)
	t.Cleanup(restore)

	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	refund := models.Refund{
		RefundID:     "refund-alert",
		OrderNo:      "ORD-ALERT",
		AppID:        "app-refund",
		RefundNo:     "REF-ALERT",
		RefundAmount: 99.5,
		Status:       models.RefundStatusProcessing,
		RetryCount:   3,
		MaxRetry:     3,
	}
	require.NoError(t, db.Create(&refund).Error)

	require.NoError(t, service.handleRefundFailure(&refund, errors.New("exhausted")))

	// alert.Send 是异步的，等待送达
	require.True(t, capture.wait(1, time.Second), "应收到 1 条告警")
	require.Len(t, capture.payloads, 1)
	p := capture.payloads[0]
	require.Equal(t, alert.LevelCritical, p.Level)
	require.Contains(t, p.Title, "退款")
	require.Contains(t, p.Title, "耗尽")
	// 字段应含退款单号和订单号
	var hasRefundNo, hasOrderNo bool
	for _, f := range p.Fields {
		if f.Key == "refund_no" && f.Value == "REF-ALERT" {
			hasRefundNo = true
		}
		if f.Key == "order_no" && f.Value == "ORD-ALERT" {
			hasOrderNo = true
		}
	}
	require.True(t, hasRefundNo, "告警应含 refund_no 字段")
	require.True(t, hasOrderNo, "告警应含 order_no 字段")
}

func TestRefundRetryServiceHandleRefundSuccess(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	order := models.Order{
		OrderID: "order-success",
		OrderNo: "ORD-REFUND-SUCCESS",
		AppID:   "app-refund",
		Status:  models.OrderStatusRefunding,
	}
	refund := models.Refund{
		RefundID:     "refund-success-update",
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		AppID:        order.AppID,
		RefundNo:     "REF-SUCCESS-UPDATE",
		RefundAmount: 10,
		Status:       models.RefundStatusProcessing,
		LastError:    "old error",
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&refund).Error)

	require.NoError(t, service.handleRefundSuccess(&refund, &payment.RefundResponse{
		RefundTradeNo: "third-party-refund",
	}))

	var storedRefund models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&storedRefund).Error)
	require.Equal(t, models.RefundStatusSuccess, storedRefund.Status)
	require.Equal(t, "third-party-refund", storedRefund.ThirdPartyNo)
	require.Empty(t, storedRefund.LastError)
	require.Nil(t, storedRefund.NextRetryAt)
	require.NotNil(t, storedRefund.CompletedAt)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusRefunded, storedOrder.Status)
	require.NotNil(t, storedOrder.RefundedAt)

	var audit models.OrderAuditLog
	require.NoError(t, db.Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditRefundCompleted).First(&audit).Error)
	require.Equal(t, models.OrderStatusRefunding, audit.BeforeStatus)
	require.Equal(t, models.OrderStatusRefunded, audit.AfterStatus)
}

func TestFUL016RefundSuccessRollsBackWhenOrderTransitionFails(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	order := models.Order{
		OrderID: "order-ful016",
		OrderNo: "ORD-FUL016",
		AppID:   "app-refund",
		Status:  models.OrderStatusRefunding,
	}
	refund := models.Refund{
		RefundID:     "refund-ful016",
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		AppID:        order.AppID,
		RefundNo:     "REF-FUL016",
		RefundAmount: 10,
		Status:       models.RefundStatusProcessing,
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&refund).Error)

	callbackName := t.Name()
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == (models.Order{}).TableName() {
			_ = tx.AddError(errors.New("forced order update failure"))
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Update().Remove(callbackName))
	})

	err := service.handleRefundSuccess(&refund, &payment.RefundResponse{RefundTradeNo: "third-party-ful016"})
	require.ErrorContains(t, err, "forced order update failure")

	var storedRefund models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&storedRefund).Error)
	require.Equal(t, models.RefundStatusProcessing, storedRefund.Status)
	require.Empty(t, storedRefund.ThirdPartyNo)
	require.Nil(t, storedRefund.CompletedAt)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusRefunding, storedOrder.Status)

	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ? AND action = ?", order.OrderID, models.OrderAuditRefundCompleted).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestRefundRetryServiceGetPaymentProviderNotFound(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)

	_, err := service.getPaymentProviderForApp("app-refund", "missing-channel")
	require.Error(t, err)
	require.Contains(t, err.Error(), "payment channel not found: missing-channel")
}

func TestRefundRetryServiceGetPaymentProviderRequiresActiveChannel(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-inactive",
		Name:   "Inactive Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusInactive,
		UserID: "admin-refund",
	}).Error)

	_, err := service.getPaymentProviderForApp("app-refund", "alipay")
	require.Error(t, err)
	require.Contains(t, err.Error(), "payment channel not found: alipay")
}

func TestRefundRetryServiceGetPaymentProviderRejectsUnsupportedChannel(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-manual",
		Name:   "Manual Pay",
		Code:   "manual",
		Type:   "offline",
		Status: models.PaymentChannelStatusActive,
		UserID: "admin-refund",
	}).Error)

	_, err := service.getPaymentProviderForApp("app-refund", "manual")
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported payment channel: manual")
}

func TestRefundRetryServiceGetPaymentProviderParsesAlipayConfig(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	privateKey, publicKey := refundRetryTestRSAKeys(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-alipay",
		Name:   "Configured Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"app-refund","private_key":` + quoteJSON(privateKey) + `,"public_key":` + quoteJSON(publicKey) + `}`,
		UserID: "admin-refund",
	}).Error)

	provider, err := service.getPaymentProviderForApp("app-refund", "alipay")
	require.NoError(t, err)
	require.Equal(t, "alipay", provider.Code())
}

func TestFUL014PaymentProviderSelectionUsesOrderAppOwner(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	privateKey, publicKey := refundRetryTestRSAKeys(t)

	createRefundRetryTestApp(t, db, models.App{
		AppID:  "app-foreign",
		UserID: "admin-foreign",
		Name:   "Foreign App",
	})
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "a-foreign-alipay",
		Name:   "Foreign Invalid Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"foreign-only"}`,
		UserID: "admin-foreign",
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "z-owner-alipay",
		Name:   "Owner Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"app-refund","private_key":` + quoteJSON(privateKey) + `,"public_key":` + quoteJSON(publicKey) + `}`,
		UserID: "admin-refund",
	}).Error)

	provider, err := service.getPaymentProviderForApp("app-refund", "alipay")

	require.NoError(t, err)
	require.Equal(t, "alipay", provider.Code())
}

func TestFUL014PaymentProviderSelectionRejectsMissingApplication(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)

	_, err := service.getPaymentProviderForApp("missing-app", "alipay")

	require.Error(t, err)
	require.Contains(t, err.Error(), "refund application not found: missing-app")
}

func TestFUL014PaymentProviderSelectionDoesNotFallbackToForeignChannel(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	privateKey, publicKey := refundRetryTestRSAKeys(t)

	createRefundRetryTestApp(t, db, models.App{
		AppID:  "app-foreign",
		UserID: "admin-foreign",
		Name:   "Foreign App",
	})
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "foreign-valid-alipay",
		Name:   "Foreign Valid Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"foreign-only","private_key":` + quoteJSON(privateKey) + `,"public_key":` + quoteJSON(publicKey) + `}`,
		UserID: "admin-foreign",
	}).Error)

	_, err := service.getPaymentProviderForApp("app-refund", "alipay")

	require.Error(t, err)
	require.Contains(t, err.Error(), "payment channel not found: alipay")
}

func TestFUL014RetryRefundRejectsForeignChannelAndSchedulesRetry(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	nextRetry := time.Now().Add(-time.Minute)
	order := models.Order{
		OrderID:       "order-ful014",
		OrderNo:       "ORD-FUL014",
		AppID:         "app-refund",
		Status:        models.OrderStatusRefunding,
		PaymentMethod: "manual",
	}
	refund := models.Refund{
		RefundID:     "refund-ful014",
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		AppID:        order.AppID,
		RefundNo:     "REF-FUL014",
		RefundAmount: 10,
		Status:       models.RefundStatusFailed,
		RetryCount:   0,
		MaxRetry:     3,
		NextRetryAt:  &nextRetry,
	}

	createRefundRetryTestApp(t, db, models.App{
		AppID:  "app-foreign",
		UserID: "admin-foreign",
		Name:   "Foreign App",
	})
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "foreign-manual",
		Name:   "Foreign Manual",
		Code:   "manual",
		Type:   "offline",
		Status: models.PaymentChannelStatusActive,
		UserID: "admin-foreign",
	}).Error)
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&refund).Error)

	require.NoError(t, service.ProcessRefundRetries())

	var stored models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&stored).Error)
	require.Equal(t, models.RefundStatusFailed, stored.Status)
	require.Equal(t, 1, stored.RetryCount)
	require.Contains(t, stored.LastError, "provider not found: payment channel not found: manual")
	require.NotNil(t, stored.NextRetryAt)
	require.True(t, stored.NextRetryAt.After(time.Now()))
}

func TestRefundRetryServiceGetPaymentProviderParsesWxpayAlias(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	privateKey, _ := refundRetryTestRSAKeys(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-wechat",
		Name:   "Configured Wechat",
		Code:   "wechat",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"wx-app","mch_id":"mch-1","api_v3_key":"api-v3-key","private_key":` + quoteJSON(privateKey) + `}`,
		UserID: "admin-refund",
	}).Error)

	provider, err := service.getPaymentProviderForApp("app-refund", "wechat")
	require.NoError(t, err)
	require.Equal(t, "wxpay", provider.Code())
}

func TestRefundRetryServiceGetPaymentProviderRejectsMissingAndInvalidConfig(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-empty-config",
		Name:   "Empty Config",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		UserID: "admin-refund",
	}).Error)

	_, err := service.getPaymentProviderForApp("app-refund", "alipay")
	require.Error(t, err)
	require.Contains(t, err.Error(), "payment channel config missing")

	require.NoError(t, db.Model(&models.PaymentChannel{}).Where("id = ?", "channel-empty-config").Update("config", `{"app_id":"app-refund"}`).Error)
	_, err = service.getPaymentProviderForApp("app-refund", "alipay")
	require.Error(t, err)
	require.Contains(t, err.Error(), "payment channel config invalid")
	require.NotContains(t, err.Error(), "private_key_value")
}

func TestRefundRetryServiceRetryRefundRecordsConfigFailure(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	nextRetry := time.Now().Add(-time.Minute)
	order := models.Order{
		OrderID:       "order-config-failure",
		OrderNo:       "ORD-CONFIG-FAILURE",
		AppID:         "app-refund",
		Status:        models.OrderStatusRefunding,
		PaymentMethod: "alipay",
	}
	refund := models.Refund{
		RefundID:     "refund-config-failure",
		OrderID:      order.OrderID,
		OrderNo:      order.OrderNo,
		AppID:        order.AppID,
		RefundNo:     "REF-CONFIG-FAILURE",
		RefundAmount: 10,
		Status:       models.RefundStatusFailed,
		RetryCount:   0,
		MaxRetry:     3,
		NextRetryAt:  &nextRetry,
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&refund).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-config-failure",
		Name:   "Invalid Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"app-refund"}`,
		UserID: "admin-refund",
	}).Error)

	require.NoError(t, service.ProcessRefundRetries())

	var stored models.Refund
	require.NoError(t, db.Where("refund_id = ?", refund.RefundID).First(&stored).Error)
	require.Equal(t, models.RefundStatusFailed, stored.Status)
	require.Equal(t, 1, stored.RetryCount)
	require.Contains(t, stored.LastError, "payment channel config invalid")
	require.Contains(t, stored.LastError, "private_key is required")
	require.NotNil(t, stored.NextRetryAt)
}

func refundRetryTestRSAKeys(t *testing.T) (string, string) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)

	privateDER := x509.MarshalPKCS1PrivateKey(key)
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: privateDER})

	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})

	return string(privatePEM), string(publicPEM)
}

func quoteJSON(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

// alertCapture 记录 alert.Send 异步送达的 payload，供接入点测试断言告警触发。
type alertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (a *alertCapture) Send(p alert.Payload) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.payloads = append(a.payloads, p)
	return nil
}

func (a *alertCapture) wait(want int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		n := len(a.payloads)
		a.mu.Unlock()
		if n >= want {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return false
}

func TestRefundRetryServiceSortsCandidatesByNextRetryNilFirst(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	now := time.Now().UTC()

	orders := []models.Order{
		{OrderID: "ord-sort-a", OrderNo: "ORD-SORT-A", AppID: "app-refund", Status: models.OrderStatusRefunding, TotalAmount: 10},
		{OrderID: "ord-sort-b", OrderNo: "ORD-SORT-B", AppID: "app-refund", Status: models.OrderStatusRefunding, TotalAmount: 10},
		{OrderID: "ord-sort-c", OrderNo: "ORD-SORT-C", AppID: "app-refund", Status: models.OrderStatusRefunding, TotalAmount: 10},
	}
	require.NoError(t, db.Create(&orders).Error)
	dueFailed := now.Add(-5 * time.Minute)
	older := now.Add(-3 * time.Hour)
	refunds := []models.Refund{
		{RefundID: "refund-sort-nil", RefundNo: "REF-SORT-NIL", OrderID: "ord-sort-a", Status: models.RefundStatusPending},
		{RefundID: "refund-sort-future", RefundNo: "REF-SORT-FUTURE", OrderID: "ord-sort-b", Status: models.RefundStatusFailed, NextRetryAt: &dueFailed},
		{RefundID: "refund-sort-later", RefundNo: "REF-SORT-LATER", OrderID: "ord-sort-c", Status: models.RefundStatusProcessing, NextRetryAt: &older, UpdatedAt: now.Add(-2 * time.Hour)},
	}
	require.NoError(t, db.Create(&refunds).Error)

	got, err := service.retryableRefunds(now, now.Add(-time.Hour))
	require.NoError(t, err)
	require.Len(t, got, 3)
	// Every candidate status is picked up; the nil NextRetryAt pending candidate sorts first.
	require.Equal(t, "refund-sort-nil", got[0].RefundID)
	ids := []string{got[0].RefundID, got[1].RefundID, got[2].RefundID}
	require.ElementsMatch(t, []string{"refund-sort-nil", "refund-sort-future", "refund-sort-later"}, ids)
}
