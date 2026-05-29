package wxpay

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strconv"
	"testing"
	"time"

	"hexlm/payment"

	"github.com/stretchr/testify/require"
)

func TestNewRejectsInvalidWxpayConfig(t *testing.T) {
	_, err := New(&payment.AlipayConfig{})
	requirePaymentErrorCode(t, err, payment.ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "invalid wxpay config type")

	_, err = New(&payment.WxpayConfig{AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012", PrivateKey: "bad"})
	requirePaymentErrorCode(t, err, payment.ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "failed to parse private key")
}

func TestNewBuildsWxpayProvider(t *testing.T) {
	privatePEM, _ := generateWxpayTestKey(t)

	provider, err := New(&payment.WxpayConfig{
		AppID:      "wx-app",
		MchID:      "mch-id",
		APIV3Key:   "12345678901234567890123456789012",
		PrivateKey: privatePEM,
		SerialNo:   "serial-no",
	})
	require.NoError(t, err)

	wx, ok := provider.(*Provider)
	require.True(t, ok)
	require.Equal(t, "微信支付", wx.Name())
	require.Equal(t, "wxpay", wx.Code())
	require.Equal(t, GatewayURL, wx.gatewayURL)
	require.ElementsMatch(t, []payment.PaymentType{payment.PaymentTypeNative, payment.PaymentTypeH5, payment.PaymentTypeJSAPI, payment.PaymentTypeApp}, wx.SupportedTypes())
}

func TestCreatePaymentRejectsUnsupportedTypeAndMissingJSAPIOpenID(t *testing.T) {
	privatePEM, _ := generateWxpayTestKey(t)
	provider, err := New(&payment.WxpayConfig{
		AppID:      "wx-app",
		MchID:      "mch-id",
		APIV3Key:   "12345678901234567890123456789012",
		PrivateKey: privatePEM,
		SerialNo:   "serial-no",
	})
	require.NoError(t, err)

	_, err = provider.CreatePayment(&payment.CreatePaymentRequest{PaymentType: payment.PaymentTypeRedirect})
	requirePaymentErrorCode(t, err, payment.ErrCodeChannelNotSupport)

	_, err = provider.CreatePayment(&payment.CreatePaymentRequest{PaymentType: payment.PaymentTypeJSAPI, Extra: map[string]interface{}{}})
	requirePaymentErrorCode(t, err, payment.ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "openid is required")
}

func TestQueryOrderRequiresOrderOrTradeNumber(t *testing.T) {
	privatePEM, _ := generateWxpayTestKey(t)
	provider, err := New(&payment.WxpayConfig{
		AppID:      "wx-app",
		MchID:      "mch-id",
		APIV3Key:   "12345678901234567890123456789012",
		PrivateKey: privatePEM,
		SerialNo:   "serial-no",
	})
	require.NoError(t, err)

	_, err = provider.QueryOrder(&payment.QueryOrderRequest{})
	requirePaymentErrorCode(t, err, payment.ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "order_no or trade_no is required")
}

func TestVerifyNotificationRejectsMissingAndExpiredTimestamp(t *testing.T) {
	privatePEM, _ := generateWxpayTestKey(t)
	provider, err := New(&payment.WxpayConfig{
		AppID:      "wx-app",
		MchID:      "mch-id",
		APIV3Key:   "12345678901234567890123456789012",
		PrivateKey: privatePEM,
		SerialNo:   "serial-no",
	})
	require.NoError(t, err)

	_, err = provider.VerifyNotification([]byte(`{}`), map[string]string{})
	requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)
	require.Contains(t, err.Error(), "missing timestamp")

	_, err = provider.VerifyNotification([]byte(`{}`), map[string]string{
		"Wechatpay-Timestamp": strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10),
	})
	requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)
	require.Contains(t, err.Error(), "timestamp expired")
}

func TestSignJSAPIPayloadReturnsTimestampAndBase64Signature(t *testing.T) {
	privatePEM, _ := generateWxpayTestKey(t)
	provider, err := New(&payment.WxpayConfig{
		AppID:      "wx-app",
		MchID:      "mch-id",
		APIV3Key:   "12345678901234567890123456789012",
		PrivateKey: privatePEM,
		SerialNo:   "serial-no",
	})
	require.NoError(t, err)

	timestamp, signature := provider.(*Provider).SignJSAPIPayload("prepay-id")

	require.NotEmpty(t, timestamp)
	_, err = strconv.ParseInt(timestamp, 10, 64)
	require.NoError(t, err)
	signatureBytes, err := base64.StdEncoding.DecodeString(signature)
	require.NoError(t, err)
	require.NotEmpty(t, signatureBytes)
}

func TestWxpayUtilityParsers(t *testing.T) {
	require.Equal(t, payment.PaymentStatusPaid, parseTradeStatus("SUCCESS"))
	require.Equal(t, payment.PaymentStatusRefunded, parseTradeStatus("REFUND"))
	require.Equal(t, payment.PaymentStatusPending, parseTradeStatus("NOTPAY"))
	require.Equal(t, payment.PaymentStatusCancelled, parseTradeStatus("CLOSED"))
	require.Equal(t, payment.PaymentStatusFailed, parseTradeStatus("UNKNOWN"))

	require.Equal(t, payment.RefundStatusSuccess, parseRefundStatus("SUCCESS"))
	require.Equal(t, payment.RefundStatusFailed, parseRefundStatus("CLOSED"))
	require.Equal(t, payment.RefundStatusProcessing, parseRefundStatus("PROCESSING"))

	require.Len(t, generateNonce(), 32)
	parsed, err := parseTimestamp("1760000000")
	require.NoError(t, err)
	require.Equal(t, int64(1760000000), parsed)
	require.NotNil(t, parseTime("2026-05-15T10:11:12Z"))
	require.Nil(t, parseTime("bad-time"))
	require.Equal(t, "value", getString(map[string]interface{}{"outer": map[string]interface{}{"inner": "value"}}, "outer.inner"))
	require.Equal(t, 12, getInt(map[string]interface{}{"outer": map[string]interface{}{"inner": float64(12)}}, "outer.inner"))
}

func generateWxpayTestKey(t *testing.T) (string, *rsa.PublicKey) {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	privateBytes, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateBytes})
	return string(privatePEM), &privateKey.PublicKey
}

func requirePaymentErrorCode(t *testing.T, err error, code payment.ErrorCode) {
	t.Helper()
	require.Error(t, err)
	require.True(t, payment.IsPaymentError(err))
	require.Equal(t, code, payment.GetErrorCode(err))
}
