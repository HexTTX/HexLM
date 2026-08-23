/******************************************************************************
 *  File: api/payment_callback_test.go
 *  Description: Unit tests for payment_callback module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"
	"gorm.io/gorm"
)

type paymentCallbackAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (c *paymentCallbackAlertCapture) Send(payload alert.Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

func (c *paymentCallbackAlertCapture) waitFor(t *testing.T, want int) []alert.Payload {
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

func setupPaymentCallbackAlertCapture(t *testing.T) *paymentCallbackAlertCapture {
	t.Helper()
	capture := &paymentCallbackAlertCapture{}
	restore := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restore()
		alert.ResetForTest()
	})
	return capture
}

func setupPaymentCallbackAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData

	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.PaymentChannel{}, &models.Order{}, &models.App{}, &models.LicenseUser{}, &models.BalanceLog{}, &models.OrderAuditLog{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
	})

	return db
}

type unknownLengthBody struct {
	remaining int
	read      int
}

func (body *unknownLengthBody) Read(buffer []byte) (int, error) {
	if body.remaining == 0 {
		return 0, io.EOF
	}
	read := len(buffer)
	if read > body.remaining {
		read = body.remaining
	}
	for index := 0; index < read; index++ {
		buffer[index] = 'x'
	}
	body.remaining -= read
	body.read += read
	return read, nil
}

func TestPaymentCallbacksRejectOversizedUnknownLengthBodies(t *testing.T) {
	_ = setupPaymentCallbackAPITestEnv(t)
	router := gin.New()
	RegisterPaymentCallbackRoutes(router)

	for _, requestPath := range []string{
		"/payment/callback/alipay/missing-channel",
		"/payment/callback/wxpay/missing-channel",
	} {
		t.Run(requestPath, func(t *testing.T) {
			body := &unknownLengthBody{remaining: paymentCallbackBodyLimit * 2}
			request := httptest.NewRequest(http.MethodPost, requestPath, body)
			request.ContentLength = -1
			response := httptest.NewRecorder()

			router.ServeHTTP(response, request)

			require.Equal(t, http.StatusRequestEntityTooLarge, response.Code)
			require.LessOrEqual(t, body.read, paymentCallbackBodyLimit+1)
		})
	}
}

func TestAlipayCallbackReturnsFailWhenChannelConfigIsMissing(t *testing.T) {
	_ = setupPaymentCallbackAPITestEnv(t)

	router := gin.New()
	RegisterPaymentCallbackRoutes(router)

	resp := performJSONRequest(t, router, http.MethodPost, "/payment/callback/alipay/missing-channel", map[string]any{
		"out_trade_no": "ORDER-MISSING",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Equal(t, "fail", resp.Body.String())
}

func TestWxpayCallbackReturnsFailPayloadWhenChannelConfigIsMissing(t *testing.T) {
	_ = setupPaymentCallbackAPITestEnv(t)

	router := gin.New()
	RegisterPaymentCallbackRoutes(router)

	resp := performJSONRequest(t, router, http.MethodPost, "/payment/callback/wxpay/missing-channel", map[string]any{
		"out_trade_no": "ORDER-MISSING",
	}, nil)

	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "FAIL", body["code"])
	require.Equal(t, "channel not found", body["message"])
}

func TestPaymentCallbackRoutesUseDefaultChannelCodes(t *testing.T) {
	db := setupPaymentCallbackAPITestEnv(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-alipay-default",
		UserID: "owner-payment",
		Name:   "Alipay Default",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"app-only"}`,
	}).Error)

	router := gin.New()
	RegisterPaymentCallbackRoutes(router)

	resp := performJSONRequest(t, router, http.MethodPost, "/payment/callback/alipay", map[string]any{
		"out_trade_no": "ORDER-DEFAULT",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Equal(t, "fail", resp.Body.String())
}

func TestAlipayCallbackAlertsWhenProviderCreationFails(t *testing.T) {
	db := setupPaymentCallbackAPITestEnv(t)
	capture := setupPaymentCallbackAlertCapture(t)
	logs := withObservedAPILogger(t, zapcore.ErrorLevel)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-alipay-provider-bad",
		UserID: "owner-payment",
		Name:   "Alipay Bad Provider",
		Code:   "alipay-bad-provider",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"alipay-app","private_key":"bad","public_key":"bad"}`,
	}).Error)

	router := gin.New()
	RegisterPaymentCallbackRoutes(router)

	resp := performJSONRequest(t, router, http.MethodPost, "/payment/callback/alipay/alipay-bad-provider", map[string]any{
		"out_trade_no": "ORDER-PROVIDER-FAIL",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	payloads := capture.waitFor(t, 1)
	require.Len(t, payloads, 1)
	require.Equal(t, alert.LevelCritical, payloads[0].Level)
	require.Equal(t, "支付回调提供商创建失败", payloads[0].Title)
	require.Contains(t, payloads[0].Message, "支付渠道配置可能损坏")
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "channel_code", Value: "alipay-bad-provider"})
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "provider", Value: "alipay"})
	requireObservedAPILog(t, logs, "payment callback provider creation failed")
	for _, entry := range logs.All() {
		require.NotEqual(t, "payment callback verification failed", entry.Message)
	}
}

func TestAlipayCallbackAlertsWhenVerificationFails(t *testing.T) {
	db := setupPaymentCallbackAPITestEnv(t)
	capture := setupPaymentCallbackAlertCapture(t)
	logs := withObservedAPILogger(t, zapcore.ErrorLevel)
	privatePEM, publicPEM := generatePaymentCallbackAlipayTestKeys(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-alipay-verify-fail",
		UserID: "owner-payment",
		Name:   "Alipay Verify Fail",
		Code:   "alipay-verify-fail",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"alipay-app","private_key":` + quoteJSON(t, privatePEM) + `,"public_key":` + quoteJSON(t, publicPEM) + `}`,
	}).Error)

	router := gin.New()
	RegisterPaymentCallbackRoutes(router)

	resp := performJSONRequest(t, router, http.MethodPost, "/payment/callback/alipay/alipay-verify-fail", map[string]any{
		"out_trade_no": "ORDER-VERIFY-FAIL",
		"total_amount": "12.34",
		"trade_status": "TRADE_SUCCESS",
		"sign":         "bad-signature",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	payloads := capture.waitFor(t, 1)
	require.Len(t, payloads, 1)
	require.Equal(t, alert.LevelWarning, payloads[0].Level)
	require.Equal(t, "支付回调验签失败", payloads[0].Title)
	require.Contains(t, payloads[0].Message, "可能是渠道密钥不匹配或异常回调")
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "channel_code", Value: "alipay-verify-fail"})
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "provider", Value: "alipay"})
	requireObservedAPILog(t, logs, "payment callback verification failed")
	for _, entry := range logs.All() {
		require.NotEqual(t, "payment callback provider creation failed", entry.Message)
	}
}

func TestAlipayCallbackUsesShopOrderSnapshotAfterChannelKeyRotation(t *testing.T) {
	db := setupPaymentCallbackAPITestEnv(t)
	oldPrivatePEM, oldPublicPEM := generatePaymentCallbackAlipayTestKeys(t)
	newPrivatePEM, newPublicPEM := generatePaymentCallbackAlipayTestKeys(t)
	channelID := "channel-alipay-snapshot"
	channel := &models.PaymentChannel{
		ID: channelID, UserID: "owner-payment", Name: "Alipay Snapshot", Code: "alipay", Type: "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"alipay-app","private_key":` + quoteJSON(t, oldPrivatePEM) + `,"public_key":` + quoteJSON(t, oldPublicPEM) + `}`,
	}
	require.NoError(t, db.Create(channel).Error)
	order := &models.Order{
		OrderID: "order-alipay-snapshot", OrderNo: "ORD-ALIPAY-SNAPSHOT", AppID: "app-alipay-snapshot",
		Source: "shop", Status: models.OrderStatusPending, TotalAmount: 12.34,
		PaymentMethod: channel.Code, PaymentChannelID: &channelID,
	}
	require.NoError(t, services.PrepareShopPaymentOrder(order, channel, time.Now().UTC()))
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Model(&models.PaymentChannel{}).Where("id = ?", channelID).Update("config",
		`{"app_id":"alipay-app","private_key":`+quoteJSON(t, newPrivatePEM)+`,"public_key":`+quoteJSON(t, newPublicPEM)+`}`).Error)

	privateBlock, _ := pem.Decode([]byte(oldPrivatePEM))
	require.NotNil(t, privateBlock)
	oldPrivateKey, err := x509.ParsePKCS1PrivateKey(privateBlock.Bytes)
	require.NoError(t, err)
	values := url.Values{
		"out_trade_no": {order.OrderNo},
		"trade_no":     {"TRADE-ALIPAY-SNAPSHOT"},
		"total_amount": {"12.34"},
		"trade_status": {"WAIT_BUYER_PAY"},
		"sign_type":    {"RSA2"},
	}
	values.Set("sign", signPaymentCallbackAlipayValues(t, values, oldPrivateKey))

	router := gin.New()
	RegisterPaymentCallbackRoutes(router)
	request := httptest.NewRequest(http.MethodPost, "/payment/callback/alipay/"+channelID, strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "success", response.Body.String())
}

func generatePaymentCallbackAlipayTestKeys(t *testing.T) (string, string) {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)})
	publicBytes, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	require.NoError(t, err)
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicBytes})
	return string(privatePEM), string(publicPEM)
}

func quoteJSON(t *testing.T, value string) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return string(encoded)
}

func signPaymentCallbackAlipayValues(t *testing.T, values url.Values, privateKey *rsa.PrivateKey) string {
	t.Helper()
	keys := make([]string, 0, len(values))
	for key := range values {
		if key == "sign" || key == "sign_type" || values.Get(key) == "" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+values.Get(key))
	}
	digest := sha256.Sum256([]byte(strings.Join(parts, "&")))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(signature)
}
