package api

import (
	"net/http"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupReviewFUL021APITestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldCache := core.Cache
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.Order{},
		&models.Refund{},
		&models.RefundReconciliationCase{},
		&models.OrderAuditLog{},
		&models.OperationLog{},
	))
	core.DB = db
	core.Cache = nil
	t.Cleanup(func() {
		core.DB = oldDB
		core.Cache = oldCache
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestReviewFUL021StatusEndpointRequiresRefundSettlement(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "owner-ful021"
	const appID = "app-ful021"
	const orderID = "order-ful021"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             appID,
		UserID:            ownerID,
		Name:              "FUL-021 refund app",
		MarketAllowRefund: false,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     orderID,
		OrderNo:     "ORD-FUL021",
		AppID:       appID,
		PaymentNo:   "TRADE-FUL021",
		TotalAmount: 20,
		Status:      models.OrderStatusPaid,
	}).Error)

	for _, target := range []string{models.OrderStatusRefunding, models.OrderStatusRefunded, models.OrderStatusRefundFailed} {
		response := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/"+orderID+"/status", map[string]any{
			"status": target,
		}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
		require.Equal(t, http.StatusConflict, response.Code, target)
	}

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusPaid, storedOrder.Status)
	var refundCount int64
	require.NoError(t, db.Model(&models.Refund{}).Where("order_id = ?", orderID).Count(&refundCount).Error)
	require.Zero(t, refundCount)
	var auditCount int64
	require.NoError(t, db.Model(&models.OrderAuditLog{}).Where("order_id = ?", orderID).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestReviewFUL021RefundHandlersUseControlledWorkflow(t *testing.T) {
	db := setupReviewFUL021APITestDB(t)
	const ownerID = "owner-ful021-handler"
	const appID = "app-ful021-handler"
	const orderID = "order-ful021-handler"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             appID,
		UserID:            ownerID,
		Name:              "FUL-021 handler app",
		MarketAllowRefund: true,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     orderID,
		OrderNo:     "ORD-FUL021-HANDLER",
		AppID:       appID,
		TotalAmount: 20,
		Status:      models.OrderStatusPaid,
	}).Error)

	response := invokeJSONHandler(t, RequestOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund", map[string]any{
		"amount": 10,
		"reason": "customer request",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, response.Code)
	var refund models.Refund
	require.NoError(t, db.Where("order_id = ?", orderID).First(&refund).Error)
	require.Equal(t, models.RefundStatusPending, refund.Status)

	require.NoError(t, db.Create(&models.RefundReconciliationCase{
		CaseID:         "case-ful021-handler",
		OrderID:        orderID,
		OrderNo:        "ORD-FUL021-HANDLER",
		AppID:          appID,
		OriginalStatus: models.OrderStatusRefunding,
		Reason:         "historical state",
	}).Error)
	response = invokeJSONHandler(t, ReconcileOrderRefund, http.MethodPost, "/api/orders/"+orderID+"/refund/reconcile", map[string]any{
		"refund_id":          refund.RefundID,
		"external_reference": "bank-ref-ful021",
		"reason":             "bank settlement confirmed",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, response.Code)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", orderID).Error)
	require.Equal(t, models.OrderStatusRefunded, storedOrder.Status)
}
