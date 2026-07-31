package alipay

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"hexlm/payment"

	"github.com/stretchr/testify/require"
)

func TestNewRejectsInvalidAlipayConfig(t *testing.T) {
	_, err := New(&payment.WxpayConfig{})
	requirePaymentErrorCode(t, err, payment.ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "invalid alipay config type")

	_, err = New(&payment.AlipayConfig{AppID: "app-id", PrivateKey: "bad", PublicKey: "bad"})
	requirePaymentErrorCode(t, err, payment.ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "failed to parse private key")
}

func TestNewBuildsSandboxProvider(t *testing.T) {
	privatePEM, publicPEM, _, _ := generateAlipayTestKeys(t)

	provider, err := New(&payment.AlipayConfig{
		AppID:      "alipay-app",
		PrivateKey: privatePEM,
		PublicKey:  publicPEM,
		Sandbox:    true,
	})
	require.NoError(t, err)

	ali, ok := provider.(*Provider)
	require.True(t, ok)
	require.Equal(t, "支付宝", ali.Name())
	require.Equal(t, "alipay", ali.Code())
	require.Equal(t, SandboxGatewayURL, ali.gatewayURL)
	require.ElementsMatch(t, []payment.PaymentType{payment.PaymentTypeNative, payment.PaymentTypeH5, payment.PaymentTypeRedirect}, ali.SupportedTypes())
	require.Equal(t, "alipay-app", ali.config.AppID)
}

func TestProviderSignCanBeVerifiedWithConfiguredPublicKey(t *testing.T) {
	privatePEM, publicPEM, _, publicKey := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)

	signature := provider.(*Provider).Sign(map[string]string{
		"b":     "two",
		"a":     "one",
		"empty": "",
	})

	message := "a=one&b=two"
	hashed := sha256.Sum256([]byte(message))
	signatureBytes, err := base64.StdEncoding.DecodeString(signature)
	require.NoError(t, err)
	require.NoError(t, rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, hashed[:], signatureBytes))
}

func TestVerifyNotificationParsesSignedTradeStatus(t *testing.T) {
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)

	values := url.Values{
		"out_trade_no":     {"ORDER-1"},
		"trade_no":         {"TRADE-1"},
		"total_amount":     {"12.34"},
		"trade_status":     {"TRADE_SUCCESS"},
		"gmt_payment":      {"2026-05-15 10:11:12"},
		"buyer_id":         {"buyer-1"},
		"buyer_logon_id":   {"buyer@example.com"},
		"sign_type":        {"RSA2"},
		"ignored_if_empty": {""},
	}
	values.Set("sign", signAlipayValues(t, values, privateKey))

	notification, err := provider.VerifyNotification([]byte(values.Encode()), nil)
	require.NoError(t, err)
	require.Equal(t, "ORDER-1", notification.OrderNo)
	require.Equal(t, "TRADE-1", notification.TradeNo)
	require.Equal(t, 12.34, notification.Amount)
	require.Equal(t, payment.PaymentStatusPaid, notification.Status)
	require.NotNil(t, notification.PaidAt)
	require.Equal(t, "Asia/Shanghai", notification.PaidAt.Location().String())
	require.Equal(t, time.Date(2026, 5, 15, 10, 11, 12, 0, time.FixedZone("CST", 8*60*60)).Unix(), notification.PaidAt.Unix())
	require.Equal(t, "buyer-1", notification.BuyerID)
	require.Equal(t, "buyer@example.com", notification.BuyerName)
}

func TestVerifyNotificationRejectsTamperedSignature(t *testing.T) {
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)

	values := url.Values{
		"out_trade_no": {"ORDER-1"},
		"total_amount": {"12.34"},
		"trade_status": {"TRADE_SUCCESS"},
		"sign_type":    {"RSA2"},
	}
	values.Set("sign", signAlipayValues(t, values, privateKey))
	values.Set("total_amount", "99.99")

	_, err = provider.VerifyNotification([]byte(values.Encode()), nil)
	requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)
}

func generateAlipayTestKeys(t *testing.T) (string, string, *rsa.PrivateKey, *rsa.PublicKey) {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)})
	publicBytes, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	require.NoError(t, err)
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicBytes})

	return string(privatePEM), string(publicPEM), privateKey, &privateKey.PublicKey
}

func signAlipayValues(t *testing.T, values url.Values, privateKey *rsa.PrivateKey) string {
	t.Helper()
	var keys []string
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
	hashed := sha256.Sum256([]byte(strings.Join(parts, "&")))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, hashed[:])
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(signature)
}

func requirePaymentErrorCode(t *testing.T, err error, code payment.ErrorCode) {
	t.Helper()
	require.Error(t, err)
	require.True(t, payment.IsPaymentError(err))
	require.Equal(t, code, payment.GetErrorCode(err))
}
