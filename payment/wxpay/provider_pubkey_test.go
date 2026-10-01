package wxpay

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hexlm/payment"

	"github.com/stretchr/testify/require"
)

const pubKeyTestID = "PUB_KEY_ID_0114232134912410000000000000"

// newPubKeyModeProvider builds a provider in WeChat Pay public key mode against a server that
// signs its answers with the matching private key; forged answers carry a bad signature.
func newPubKeyModeProvider(t *testing.T, answer func(path string) (int, string, bool)) *Provider {
	t.Helper()
	merchantKey, _ := generateWxpayTestKey(t)
	wechatKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&wechatKey.PublicKey)
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, body, sign := answer(r.URL.Path)
		if sign {
			w.Header().Set("Wechatpay-Timestamp", "1760000000")
			w.Header().Set("Wechatpay-Nonce", "response-nonce")
			w.Header().Set("Wechatpay-Serial", pubKeyTestID)
			w.Header().Set("Wechatpay-Signature", signWechatResponse(t, "1760000000", "response-nonce", []byte(body), wechatKey, strings.Contains(r.URL.Path, "FORGED")))
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	provider, err := New(&payment.WxpayConfig{
		AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012",
		PrivateKey: merchantKey, SerialNo: "merchant-serial",
		PublicKeyID: pubKeyTestID, PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})),
	})
	require.NoError(t, err)
	wx := provider.(*Provider)
	wx.gatewayURL = server.URL
	return wx
}

func TestPublicKeyModeChecksAnswersWithTheWeChatPayKey(t *testing.T) {
	provider := newPubKeyModeProvider(t, func(path string) (int, string, bool) {
		switch {
		case strings.HasSuffix(path, "/close"):
			return http.StatusNoContent, "", true
		case strings.Contains(path, "PAID"), strings.Contains(path, "FORGED"):
			return http.StatusOK, `{"out_trade_no":"PAID","transaction_id":"WX-1","trade_state":"SUCCESS","amount":{"currency":"CNY","total":1990}}`, true
		case strings.Contains(path, "MISSING"):
			return http.StatusNotFound, `{"code":"ORDER_NOT_EXIST","message":"订单不存在"}`, true
		case strings.Contains(path, "BADKEY"):
			return http.StatusUnauthorized, `{"code":"SIGN_ERROR","message":"签名错误"}`, false
		}
		return http.StatusInternalServerError, `{"code":"SYSTEM_ERROR","message":"系统错误"}`, true
	})

	order, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "PAID"})
	require.NoError(t, err)
	require.Equal(t, "WX-1", order.TradeNo)
	require.NoError(t, provider.CloseOrder("PAID"), "closing answers 204 with an empty, signed body")

	_, err = provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "MISSING"})
	requirePaymentErrorCode(t, err, payment.ErrCodeOrderNotFound)
	_, err = provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "FORGED"})
	requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)
	_, err = provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "BADKEY"})
	requirePaymentErrorCode(t, err, payment.ErrCodeSignFailed)
	_, err = provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "OTHER"})
	requirePaymentErrorCode(t, err, payment.ErrCodeRequestFailed)
}

func TestNotFoundAnswersCountOnlyWhenSigned(t *testing.T) {
	provider := newPubKeyModeProvider(t, func(string) (int, string, bool) {
		return http.StatusNotFound, `{"code":"ORDER_NOT_EXIST","message":"订单不存在"}`, false
	})
	_, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "MISSING"})
	requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)
}

func TestNewRejectsAPublicKeyThatIsNotPEM(t *testing.T) {
	merchantKey, _ := generateWxpayTestKey(t)
	_, err := New(&payment.WxpayConfig{
		AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012",
		PrivateKey: merchantKey, SerialNo: "merchant-serial", PublicKeyID: pubKeyTestID, PublicKey: "not a key",
	})
	requirePaymentErrorCode(t, err, payment.ErrCodeConfigInvalid)
}
