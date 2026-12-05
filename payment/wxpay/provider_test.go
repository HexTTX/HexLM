/******************************************************************************
 *  File: payment/wxpay/provider_test.go
 *  Description: Unit tests for provider module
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

package wxpay

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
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

func TestVerifyNotificationBindsSignatureToDeclaredCertificateSerial(t *testing.T) {
	merchantPEM, _ := generateWxpayTestKey(t)
	certificateA, platformKeyA := generateWxpayPlatformCertificate(t)
	certificateB, platformKeyB := generateWxpayPlatformCertificate(t)
	provider, err := New(&payment.WxpayConfig{
		AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012",
		PrivateKey: merchantPEM,
		PlatformCerts: []payment.PlatformCert{
			{SerialNo: "serial-a", Certificate: certificateA, ExpireAt: timePtr(time.Now().Add(time.Hour))},
			{SerialNo: "serial-b", Certificate: certificateB, ExpireAt: timePtr(time.Now().Add(time.Hour))},
		},
	})
	require.NoError(t, err)

	body := encryptedWechatNotification(t, "12345678901234567890123456789012", nil)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := "notification-nonce"

	_, err = provider.(*Provider).VerifyNotification(body, map[string]string{
		"Wechatpay-Timestamp": timestamp,
		"Wechatpay-Nonce":     nonce,
		"Wechatpay-Serial":    "serial-a",
		"Wechatpay-Signature": signWechatResponse(t, timestamp, nonce, body, platformKeyB, false),
	})
	requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)

	notification, err := provider.(*Provider).VerifyNotification(body, map[string]string{
		"Wechatpay-Timestamp": timestamp,
		"Wechatpay-Nonce":     nonce,
		"Wechatpay-Serial":    "serial-a",
		"Wechatpay-Signature": signWechatResponse(t, timestamp, nonce, body, platformKeyA, false),
	})
	require.NoError(t, err)
	require.Equal(t, "ORDER-1", notification.OrderNo)
}

func TestVerifyNotificationRejectsUnboundPaymentFacts(t *testing.T) {
	provider, platformKey := newWxpayNotificationTestProvider(t)
	const apiV3Key = "12345678901234567890123456789012"
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)

	for _, testCase := range []struct {
		name   string
		mutate func(map[string]interface{})
	}{
		{
			name: "different application",
			mutate: func(facts map[string]interface{}) {
				facts["appid"] = "wx-other-app"
			},
		},
		{
			name: "different merchant",
			mutate: func(facts map[string]interface{}) {
				facts["mchid"] = "other-merchant"
			},
		},
		{
			name: "missing merchant order",
			mutate: func(facts map[string]interface{}) {
				facts["out_trade_no"] = " "
			},
		},
		{
			name: "missing provider transaction",
			mutate: func(facts map[string]interface{}) {
				facts["transaction_id"] = ""
			},
		},
		{
			name: "unsupported currency",
			mutate: func(facts map[string]interface{}) {
				facts["amount"].(map[string]interface{})["currency"] = "USD"
			},
		},
		{
			name: "non-positive amount",
			mutate: func(facts map[string]interface{}) {
				facts["amount"].(map[string]interface{})["total"] = 0
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			facts := wechatNotificationPaymentFacts()
			testCase.mutate(facts)
			body := encryptedWechatNotification(t, apiV3Key, facts)
			nonce := "notification-nonce-" + strings.ReplaceAll(testCase.name, " ", "-")

			_, err := provider.VerifyNotification(body, map[string]string{
				"Wechatpay-Timestamp": timestamp,
				"Wechatpay-Nonce":     nonce,
				"Wechatpay-Serial":    "notification-serial",
				"Wechatpay-Signature": signWechatResponse(t, timestamp, nonce, body, platformKey, false),
			})
			requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)
		})
	}
}

func TestRefundRequiresAuthoritativeOriginalTotal(t *testing.T) {
	provider, server, capturedRequests := newWxpayRefundRequestTestProvider(t)
	defer server.Close()

	_, err := provider.Refund(&payment.RefundRequest{OrderNo: "ORDER-MISSING-TOTAL", RefundNo: "REFUND-MISSING-TOTAL", AmountMinor: 600, Currency: "CNY"})
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)

	_, err = provider.Refund(&payment.RefundRequest{OrderNo: "ORDER-OVER-REFUND", RefundNo: "REFUND-OVER-REFUND", AmountMinor: 1001, TotalAmountMinor: 1000, Currency: "CNY"})
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)

	partial, err := provider.Refund(&payment.RefundRequest{OrderNo: "ORDER-PARTIAL", RefundNo: "REFUND-PARTIAL", AmountMinor: 600, TotalAmountMinor: 1000, Currency: "CNY"})
	require.NoError(t, err)
	require.Equal(t, int64(600), partial.AmountMinor)

	full, err := provider.Refund(&payment.RefundRequest{OrderNo: "ORDER-FULL", RefundNo: "REFUND-FULL", AmountMinor: 1000, TotalAmountMinor: 1000, Currency: "CNY"})
	require.NoError(t, err)
	require.Equal(t, int64(1000), full.AmountMinor)

	requests := capturedRequests()
	require.Len(t, requests, 2)
	for index, want := range []struct{ refund, total float64 }{{600, 1000}, {1000, 1000}} {
		amount := requests[index]["amount"].(map[string]interface{})
		require.Equal(t, want.refund, amount["refund"])
		require.Equal(t, want.total, amount["total"])
		require.Equal(t, "CNY", amount["currency"])
	}
}

func TestQueryRefundReadsTheRefundByOurNumber(t *testing.T) {
	merchantPEM, _ := generateWxpayTestKey(t)
	platformCert, platformKey := generateWxpayPlatformCertificate(t)
	answers := map[string]struct {
		code int
		body string
	}{
		"RF-OK":   {http.StatusOK, `{"out_refund_no":"RF-OK","refund_id":"WX-R-1","status":"SUCCESS"}`},
		"RF-WAIT": {http.StatusOK, `{"out_refund_no":"RF-WAIT","refund_id":"WX-R-2","status":"PROCESSING"}`},
		"RF-BAD":  {http.StatusOK, `{"out_refund_no":"RF-BAD","refund_id":"WX-R-3","status":"ABNORMAL"}`},
		"RF-NONE": {http.StatusNotFound, `{"code":"RESOURCE_NOT_EXISTS","message":"退款单不存在"}`},
		"RF-ELSE": {http.StatusOK, `{"out_refund_no":"RF-OTHER","refund_id":"WX-R-4","status":"SUCCESS"}`},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		require.Equal(t, http.MethodGet, request.Method)
		answer := answers[strings.TrimPrefix(request.URL.Path, "/v3/refund/domestic/refunds/")]
		w.Header().Set("Wechatpay-Timestamp", "1760000000")
		w.Header().Set("Wechatpay-Nonce", "response-nonce")
		w.Header().Set("Wechatpay-Serial", "platform-serial")
		w.Header().Set("Wechatpay-Signature", signWechatResponse(t, "1760000000", "response-nonce", []byte(answer.body), platformKey, false))
		w.WriteHeader(answer.code)
		_, _ = w.Write([]byte(answer.body))
	}))
	defer server.Close()
	expiresAt := time.Now().Add(time.Hour)
	created, err := New(&payment.WxpayConfig{
		AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012", PrivateKey: merchantPEM, SerialNo: "merchant-serial",
		PlatformCerts: []payment.PlatformCert{{SerialNo: "platform-serial", Certificate: platformCert, ExpireAt: &expiresAt}},
	})
	require.NoError(t, err)
	provider := created.(*Provider)
	provider.gatewayURL = server.URL

	got, err := provider.QueryRefund(&payment.RefundQueryRequest{OrderNo: "pt1", RefundNo: "RF-OK"})
	require.NoError(t, err)
	require.Equal(t, payment.RefundStatusSuccess, got.Status)
	require.Equal(t, "WX-R-1", got.RefundTradeNo)
	got, err = provider.QueryRefund(&payment.RefundQueryRequest{OrderNo: "pt1", RefundNo: "RF-WAIT"})
	require.NoError(t, err)
	require.Equal(t, payment.RefundStatusProcessing, got.Status)
	got, err = provider.QueryRefund(&payment.RefundQueryRequest{OrderNo: "pt1", RefundNo: "RF-BAD"})
	require.NoError(t, err)
	require.Equal(t, payment.RefundStatusFailed, got.Status)
	require.Contains(t, got.FailReason, "ABNORMAL")
	_, err = provider.QueryRefund(&payment.RefundQueryRequest{OrderNo: "pt1", RefundNo: "RF-NONE"})
	requirePaymentErrorCode(t, err, payment.ErrCodeOrderNotFound)
	_, err = provider.QueryRefund(&payment.RefundQueryRequest{OrderNo: "pt1", RefundNo: "RF-ELSE"})
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)
}

func TestProviderSignRequestUsesSHA256AndRejectsMissingSigner(t *testing.T) {
	privatePEM, publicKey := generateWxpayTestKey(t)
	privateKey, err := parsePrivateKey(privatePEM)
	require.NoError(t, err)
	provider := &Provider{privateKey: privateKey}
	signatureText := provider.signRequest("POST", "/v3/test", "1700000000", "nonce", `{"a":1}`)
	signature, err := base64.StdEncoding.DecodeString(signatureText)
	require.NoError(t, err)
	message := "POST\n/v3/test\n1700000000\nnonce\n{\"a\":1}\n"
	hashed := sha256.Sum256([]byte(message))
	require.NoError(t, rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, hashed[:], signature))

	require.Empty(t, (&Provider{}).signRequest("POST", "/v3/test", "1700000000", "nonce", ""))
}

func newWxpayNotificationTestProvider(t *testing.T) (*Provider, *rsa.PrivateKey) {
	t.Helper()
	merchantPEM, _ := generateWxpayTestKey(t)
	platformCert, platformKey := generateWxpayPlatformCertificate(t)
	provider, err := New(&payment.WxpayConfig{
		AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012", PrivateKey: merchantPEM,
		PlatformCerts: []payment.PlatformCert{{SerialNo: "notification-serial", Certificate: platformCert, ExpireAt: timePtr(time.Now().Add(time.Hour))}},
	})
	require.NoError(t, err)
	return provider.(*Provider), platformKey
}

func wechatNotificationPaymentFacts() map[string]interface{} {
	return map[string]interface{}{
		"appid": "wx-app", "mchid": "mch-id", "out_trade_no": "ORDER-1", "transaction_id": "TX-1", "trade_state": "SUCCESS",
		"amount": map[string]interface{}{"total": 1990, "currency": "CNY"},
		"payer":  map[string]interface{}{"openid": "buyer-1"},
	}
}

func encryptedWechatNotification(t *testing.T, apiV3Key string, paymentFacts map[string]interface{}) []byte {
	t.Helper()
	block, err := aes.NewCipher([]byte(apiV3Key))
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)
	nonce := []byte("012345678901")
	if paymentFacts == nil {
		paymentFacts = wechatNotificationPaymentFacts()
	}
	plaintext, err := json.Marshal(paymentFacts)
	require.NoError(t, err)
	ciphertext := gcm.Seal(nil, nonce, plaintext, []byte("associated-data"))
	body, err := json.Marshal(map[string]interface{}{
		"id": "notification-1", "resource_type": "encrypt-resource",
		"resource": map[string]string{
			"algorithm":       "AEAD_AES_256_GCM",
			"ciphertext":      base64.StdEncoding.EncodeToString(ciphertext),
			"associated_data": "associated-data",
			"nonce":           string(nonce),
		},
	})
	require.NoError(t, err)
	return body
}

func newWxpayRefundRequestTestProvider(t *testing.T) (*Provider, *httptest.Server, func() []map[string]interface{}) {
	t.Helper()
	merchantPEM, _ := generateWxpayTestKey(t)
	platformCert, platformKey := generateWxpayPlatformCertificate(t)
	var (
		mu       sync.Mutex
		requests []map[string]interface{}
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var payload map[string]interface{}
		require.NoError(t, json.NewDecoder(request.Body).Decode(&payload))
		mu.Lock()
		requests = append(requests, payload)
		mu.Unlock()

		body := []byte(`{"refund_id":"WX-REFUND-1","status":"SUCCESS"}`)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Wechatpay-Timestamp", "1760000000")
		w.Header().Set("Wechatpay-Nonce", "refund-response-nonce")
		w.Header().Set("Wechatpay-Serial", "refund-response-serial")
		w.Header().Set("Wechatpay-Signature", signWechatResponse(t, "1760000000", "refund-response-nonce", body, platformKey, false))
		_, _ = w.Write(body)
	}))

	expiresAt := time.Now().Add(time.Hour)
	provider, err := New(&payment.WxpayConfig{
		AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012", PrivateKey: merchantPEM, SerialNo: "merchant-serial",
		PlatformCerts: []payment.PlatformCert{{SerialNo: "refund-response-serial", Certificate: platformCert, ExpireAt: &expiresAt}},
	})
	require.NoError(t, err)
	wxProvider := provider.(*Provider)
	wxProvider.gatewayURL = server.URL
	return wxProvider, server, func() []map[string]interface{} {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]interface{}(nil), requests...)
	}
}

func timePtr(value time.Time) *time.Time { return &value }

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

func TestH5PaymentSendsTheBuyerBackToTheOrdersAddress(t *testing.T) {
	merchantKey, _ := generateWxpayTestKey(t)
	platformCert, platformKey := generateWxpayPlatformCertificate(t)
	provider, server := newWxpayResponseTestProvider(t, merchantKey, platformCert, "h5-serial", platformKey, "")
	defer server.Close()

	response, err := provider.CreatePayment(&payment.CreatePaymentRequest{
		OrderNo: "pt1", AmountMinor: 1990, Currency: "CNY", Subject: "月卡", PaymentType: payment.PaymentTypeH5,
		ClientIP: "203.0.113.7", ReturnURL: "https://hexlm.example.com/pay/back/ticket-1",
	})
	require.NoError(t, err)
	require.Equal(t, "https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=wx1&package=1&redirect_url="+
		url.QueryEscape("https://hexlm.example.com/pay/back/ticket-1"), response.PayURL)
}

func TestProviderVerifiesWechatResponseSignatures(t *testing.T) {
	merchantKey, _ := generateWxpayTestKey(t)
	platformCert, platformKey := generateWxpayPlatformCertificate(t)
	const serial = "response-review-serial"

	for _, testCase := range []struct {
		name       string
		mode       string
		operation  func(t *testing.T, provider *Provider) error
		wantVerify bool
	}{
		{
			name: "valid create response",
			operation: func(_ *testing.T, provider *Provider) error {
				_, err := provider.CreatePayment(&payment.CreatePaymentRequest{OrderNo: "CREATE-1", AmountMinor: 1990, Currency: "CNY", Subject: "Product", PaymentType: payment.PaymentTypeNative})
				return err
			},
		},
		{
			name: "valid query response",
			operation: func(_ *testing.T, provider *Provider) error {
				_, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "QUERY-1"})
				return err
			},
		},
		{
			name: "valid refund response",
			operation: func(_ *testing.T, provider *Provider) error {
				_, err := provider.Refund(&payment.RefundRequest{OrderNo: "REFUND-1", RefundNo: "REFUND-NO-1", AmountMinor: 1990, TotalAmountMinor: 1990, Currency: "CNY"})
				return err
			},
		},
		{
			name: "valid close response",
			operation: func(_ *testing.T, provider *Provider) error {
				return provider.CloseOrder("CLOSE-1")
			},
		},
		{
			name: "missing signature",
			mode: "missing",
			operation: func(_ *testing.T, provider *Provider) error {
				_, err := provider.CreatePayment(&payment.CreatePaymentRequest{OrderNo: "CREATE-2", AmountMinor: 1990, Currency: "CNY", Subject: "Product", PaymentType: payment.PaymentTypeNative})
				return err
			},
			wantVerify: true,
		},
		{
			name: "forged signature",
			mode: "forged",
			operation: func(_ *testing.T, provider *Provider) error {
				_, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "QUERY-2"})
				return err
			},
			wantVerify: true,
		},
		{
			name: "unknown serial",
			mode: "unknown-serial",
			operation: func(_ *testing.T, provider *Provider) error {
				_, err := provider.Refund(&payment.RefundRequest{OrderNo: "REFUND-2", RefundNo: "REFUND-NO-2", AmountMinor: 1990, TotalAmountMinor: 1990, Currency: "CNY"})
				return err
			},
			wantVerify: true,
		},
		{
			name: "expired certificate",
			mode: "expired-certificate",
			operation: func(_ *testing.T, provider *Provider) error {
				_, err := provider.CreatePayment(&payment.CreatePaymentRequest{OrderNo: "CREATE-3", AmountMinor: 1990, Currency: "CNY", Subject: "Product", PaymentType: payment.PaymentTypeNative})
				return err
			},
			wantVerify: true,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			provider, server := newWxpayResponseTestProvider(t, merchantKey, platformCert, serial, platformKey, testCase.mode)
			defer server.Close()

			err := testCase.operation(t, provider)
			if testCase.wantVerify {
				requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestWxpayUtilityParsers(t *testing.T) {
	require.Equal(t, payment.PaymentStatusPaid, parseTradeStatus("SUCCESS"))
	require.Equal(t, payment.PaymentStatusRefunded, parseTradeStatus("REFUND"))
	require.Equal(t, payment.PaymentStatusPending, parseTradeStatus("NOTPAY"))
	require.Equal(t, payment.PaymentStatusCancelled, parseTradeStatus("CLOSED"))
	require.Equal(t, payment.PaymentStatusFailed, parseTradeStatus("UNKNOWN"))

	require.Equal(t, payment.RefundStatusSuccess, parseRefundStatus("SUCCESS"))
	require.Equal(t, payment.RefundStatusFailed, parseRefundStatus("CLOSED"))
	require.Equal(t, payment.RefundStatusFailed, parseRefundStatus("ABNORMAL"), "the money did not reach the buyer")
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

func newWxpayResponseTestProvider(t *testing.T, merchantKeyPEM, platformCert, serial string, platformKey *rsa.PrivateKey, mode string) (*Provider, *httptest.Server) {
	t.Helper()
	expiresAt := time.Now().Add(time.Hour)
	if mode == "expired-certificate" {
		expiresAt = time.Now().Add(-time.Hour)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		body := wxpayResponseForPath(request.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if mode != "missing" {
			responseSerial := serial
			if mode == "unknown-serial" {
				responseSerial = "unknown-serial"
			}
			w.Header().Set("Wechatpay-Timestamp", "1760000000")
			w.Header().Set("Wechatpay-Nonce", "response-nonce")
			w.Header().Set("Wechatpay-Serial", responseSerial)
			w.Header().Set("Wechatpay-Signature", signWechatResponse(t, "1760000000", "response-nonce", body, platformKey, mode == "forged"))
		}
		_, _ = w.Write(body)
	}))

	provider, err := New(&payment.WxpayConfig{
		AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012",
		PrivateKey: merchantKeyPEM, SerialNo: "merchant-serial",
		PlatformCerts: []payment.PlatformCert{{SerialNo: serial, Certificate: platformCert, ExpireAt: &expiresAt}},
	})
	require.NoError(t, err)
	wxProvider := provider.(*Provider)
	wxProvider.gatewayURL = server.URL
	return wxProvider, server
}

func wxpayResponseForPath(path string) []byte {
	switch {
	case strings.Contains(path, "/refund/"):
		return []byte(`{"refund_id":"WX-REFUND-1","status":"SUCCESS"}`)
	case strings.HasSuffix(path, "/transactions/h5"):
		return []byte(`{"h5_url":"https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=wx1&package=1"}`)
	case strings.Contains(path, "/out-trade-no/"):
		return []byte(`{"out_trade_no":"QUERY-1","transaction_id":"WX-TRADE-1","trade_state":"SUCCESS","amount":{"currency":"CNY","total":1990}}`)
	default:
		return []byte(`{"code_url":"weixin://wxpay/review"}`)
	}
}

func generateWxpayPlatformCertificate(t *testing.T) (string, *rsa.PrivateKey) {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER})), privateKey
}

func signWechatResponse(t *testing.T, timestamp, nonce string, body []byte, privateKey *rsa.PrivateKey, forge bool) string {
	t.Helper()
	message := timestamp + "\n" + nonce + "\n" + string(body) + "\n"
	if forge {
		message = timestamp + "\n" + nonce + "\nforged\n"
	}
	hashed := sha256.Sum256([]byte(message))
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

func TestQueryOrderHandlesLargeAmountsAndOmittedAmountOnUnpaidOrders(t *testing.T) {
	merchantPEM, _ := generateWxpayTestKey(t)
	platformCert, platformKey := generateWxpayPlatformCertificate(t)
	bodies := map[string]string{
		"ORDER-10K":     `{"out_trade_no":"ORDER-10K","transaction_id":"WX-10K","trade_state":"SUCCESS","amount":{"total":1000000,"currency":"CNY"}}`,
		"ORDER-LARGE":   `{"out_trade_no":"ORDER-LARGE","transaction_id":"WX-LARGE","trade_state":"SUCCESS","amount":{"total":123456789,"currency":"CNY"}}`,
		"ORDER-NOTPAY":  `{"out_trade_no":"ORDER-NOTPAY","trade_state":"NOTPAY"}`,
		"ORDER-CLOSED":  `{"out_trade_no":"ORDER-CLOSED","trade_state":"CLOSED"}`,
		"ORDER-REVOKED": `{"out_trade_no":"ORDER-REVOKED","trade_state":"REVOKED"}`,
		"ORDER-BADPAID": `{"out_trade_no":"ORDER-BADPAID","transaction_id":"WX-BAD","trade_state":"SUCCESS"}`,
		"ORDER-BADREF":  `{"out_trade_no":"ORDER-BADREF","transaction_id":"WX-REF","trade_state":"REFUND","amount":{"total":100}}`,
		"ORDER-NEG":     `{"out_trade_no":"ORDER-NEG","trade_state":"NOTPAY","amount":{"total":-1}}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		orderNo := strings.TrimPrefix(r.URL.Path, "/v3/pay/transactions/out-trade-no/")
		body := []byte(bodies[orderNo])
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Wechatpay-Timestamp", "1760000000")
		w.Header().Set("Wechatpay-Nonce", "query-nonce")
		w.Header().Set("Wechatpay-Serial", "query-serial")
		w.Header().Set("Wechatpay-Signature", signWechatResponse(t, "1760000000", "query-nonce", body, platformKey, false))
		_, _ = w.Write(body)
	}))
	defer server.Close()

	expiresAt := time.Now().Add(time.Hour)
	created, err := New(&payment.WxpayConfig{
		AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012",
		PrivateKey: merchantPEM, SerialNo: "merchant-serial",
		PlatformCerts: []payment.PlatformCert{{SerialNo: "query-serial", Certificate: platformCert, ExpireAt: &expiresAt}},
	})
	require.NoError(t, err)
	provider := created.(*Provider)
	provider.gatewayURL = server.URL

	tenK, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-10K"})
	require.NoError(t, err)
	require.Equal(t, payment.PaymentStatusPaid, tenK.Status)
	require.EqualValues(t, 1000000, tenK.AmountMinor)
	require.Equal(t, 10000.0, tenK.Amount)
	require.Equal(t, "CNY", tenK.Currency)

	large, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-LARGE"})
	require.NoError(t, err)
	require.EqualValues(t, 123456789, large.AmountMinor)

	notPay, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-NOTPAY"})
	require.NoError(t, err)
	require.Equal(t, payment.PaymentStatusPending, notPay.Status)
	require.Zero(t, notPay.AmountMinor)

	closed, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-CLOSED"})
	require.NoError(t, err)
	require.Equal(t, payment.PaymentStatusCancelled, closed.Status)
	require.Equal(t, payment.QueryDispositionDefinitivelyUnpaid, closed.Disposition)

	revoked, err := provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-REVOKED"})
	require.NoError(t, err)
	require.Equal(t, payment.PaymentStatusFailed, revoked.Status)

	_, err = provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-BADPAID"})
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)
	_, err = provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-BADREF"})
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)
	_, err = provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-NEG"})
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)
}
