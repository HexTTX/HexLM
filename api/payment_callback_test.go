package api

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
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
}

func TestAlipayCallbackAlertsWhenVerificationFails(t *testing.T) {
	db := setupPaymentCallbackAPITestEnv(t)
	capture := setupPaymentCallbackAlertCapture(t)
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
