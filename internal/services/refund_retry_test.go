package services

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"testing"
	"time"

	"hexmlm/database/models"
	"hexmlm/internal/kit"
	"hexmlm/payment"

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
		&models.PaymentChannel{},
	))
	return db
}

func TestRefundRetryServiceProcessRefundRetriesEmptyQueue(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)

	require.NoError(t, service.ProcessRefundRetries())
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

func TestRefundRetryServiceHandleRefundSuccess(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)
	order := models.Order{
		OrderID: "order-success",
		OrderNo: "ORD-REFUND-SUCCESS",
		AppID:   "app-refund",
		Status:  models.OrderStatusPaid,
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
	require.Equal(t, models.OrderStatusRefunded, audit.BeforeStatus)
	require.Equal(t, models.OrderStatusRefunded, audit.AfterStatus)
}

func TestRefundRetryServiceGetPaymentProviderNotFound(t *testing.T) {
	db := setupRefundRetryTestDB(t)
	service := NewRefundRetryService(db)

	_, err := service.getPaymentProvider("missing-channel")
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

	_, err := service.getPaymentProvider("alipay")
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

	_, err := service.getPaymentProvider("manual")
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

	provider, err := service.getPaymentProvider("alipay")
	require.NoError(t, err)
	require.Equal(t, "alipay", provider.Code())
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

	provider, err := service.getPaymentProvider("wechat")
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

	_, err := service.getPaymentProvider("alipay")
	require.Error(t, err)
	require.Contains(t, err.Error(), "payment channel config missing")

	require.NoError(t, db.Model(&models.PaymentChannel{}).Where("id = ?", "channel-empty-config").Update("config", `{"app_id":"app-refund"}`).Error)
	_, err = service.getPaymentProvider("alipay")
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
