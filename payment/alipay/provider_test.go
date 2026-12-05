/******************************************************************************
 *  File: payment/alipay/provider_test.go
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

package alipay

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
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

func TestCreatePaymentKeepsH5AndRedirectContractsDistinct(t *testing.T) {
	privatePEM, publicPEM, _, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{
		AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM,
		NotifyURL: "https://shop.example/payment/callback/alipay/channel-1",
		ReturnURL: "https://shop.example/shop/demo/orders/ORDER-1",
	})
	require.NoError(t, err)

	for _, testCase := range []struct {
		name        string
		paymentType payment.PaymentType
		method      string
		productCode string
	}{
		{name: "h5", paymentType: payment.PaymentTypeH5, method: "alipay.trade.wap.pay", productCode: "QUICK_WAP_WAY"},
		{name: "redirect", paymentType: payment.PaymentTypeRedirect, method: "alipay.trade.page.pay", productCode: "FAST_INSTANT_TRADE_PAY"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			response, err := provider.CreatePayment(&payment.CreatePaymentRequest{
				OrderNo: "ORDER-1", AmountMinor: 1990, Currency: "CNY", Subject: "Product",
				PaymentType: testCase.paymentType,
			})
			require.NoError(t, err)

			payURL, err := url.Parse(response.PayURL)
			require.NoError(t, err)
			query := payURL.Query()
			require.Equal(t, testCase.method, query.Get("method"))
			require.Equal(t, "https://shop.example/payment/callback/alipay/channel-1", query.Get("notify_url"))
			require.Equal(t, "https://shop.example/shop/demo/orders/ORDER-1", query.Get("return_url"))

			var bizContent map[string]string
			require.NoError(t, json.Unmarshal([]byte(query.Get("biz_content")), &bizContent))
			require.Equal(t, testCase.productCode, bizContent["product_code"])
			require.Equal(t, "19.90", bizContent["total_amount"])
		})
	}
}

func TestMobilePaymentReturnsToTheOrdersOwnAddress(t *testing.T) {
	privatePEM, publicPEM, _, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM, ReturnURL: "https://shop.example/fallback"})
	require.NoError(t, err)

	response, err := provider.CreatePayment(&payment.CreatePaymentRequest{
		OrderNo: "pt1", AmountMinor: 1990, Currency: "CNY", Subject: "月卡", PaymentType: payment.PaymentTypeH5,
		ReturnURL: "https://hexlm.example.com/pay/back/ticket-1",
	})
	require.NoError(t, err)
	payURL, err := url.Parse(response.PayURL)
	require.NoError(t, err)
	require.Equal(t, "https://hexlm.example.com/pay/back/ticket-1", payURL.Query().Get("return_url"))
	var bizContent map[string]string
	require.NoError(t, json.Unmarshal([]byte(payURL.Query().Get("biz_content")), &bizContent))
	require.Equal(t, "https://hexlm.example.com/pay/back/ticket-1", bizContent["quit_url"], "leaving the cashier comes back the same way")
}

func TestProviderRejectsUnsignedAlipayCreateResponse(t *testing.T) {
	privatePEM, publicPEM, _, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"alipay_trade_precreate_response":{"code":"10000","qr_code":"https://pay.example/qr"}}`))
	}))
	defer server.Close()
	provider.(*Provider).client.gatewayURL = server.URL

	_, err = provider.CreatePayment(&payment.CreatePaymentRequest{
		OrderNo: "ORDER-UNSIGNED", AmountMinor: 1990, Currency: "CNY", Subject: "Product", PaymentType: payment.PaymentTypeNative,
	})
	requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)
}

func TestProviderCreatePaymentEscapesPayloadAndRequiresCorrelation(t *testing.T) {
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)

	responseBody := []byte(`{"code":"10000","out_trade_no":"ORDER-1","qr_code":"https://pay.example/qr"}`)
	response := signedAlipayResponse("alipay_trade_precreate_response", responseBody, signAlipayResponse(t, responseBody, privateKey), "RSA2")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		var payload map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(r.PostForm.Get("biz_content")), &payload))
		require.Equal(t, `Product "quoted"`, payload["subject"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	defer server.Close()
	provider.(*Provider).client.gatewayURL = server.URL

	result, err := provider.CreatePayment(&payment.CreatePaymentRequest{
		OrderNo: "ORDER-1", AmountMinor: 1990, Currency: "CNY", Subject: `Product "quoted"`, PaymentType: payment.PaymentTypeNative,
	})
	require.NoError(t, err)
	require.Equal(t, "ORDER-1", result.TradeNo)
}

func TestProviderRejectsIncompleteAlipayCreateResponse(t *testing.T) {
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)
	responseBody := []byte(`{"code":"10000","out_trade_no":"OTHER-ORDER"}`)
	response := signedAlipayResponse("alipay_trade_precreate_response", responseBody, signAlipayResponse(t, responseBody, privateKey), "RSA2")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	defer server.Close()
	provider.(*Provider).client.gatewayURL = server.URL

	_, err = provider.CreatePayment(&payment.CreatePaymentRequest{
		OrderNo: "ORDER-1", AmountMinor: 1990, Currency: "CNY", Subject: "Product", PaymentType: payment.PaymentTypeNative,
	})
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)
}

func TestProviderRefundEscapesReasonAndRequiresOrderCorrelation(t *testing.T) {
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)

	responseBody := []byte(`{"code":"10000","out_trade_no":"ORDER-1","trade_no":"TRADE-1"}`)
	response := signedAlipayResponse("alipay_trade_refund_response", responseBody, signAlipayResponse(t, responseBody, privateKey), "RSA2")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		var payload map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(r.PostForm.Get("biz_content")), &payload))
		require.Equal(t, `Refund for "quoted" product`, payload["refund_reason"])
		_, _ = w.Write([]byte(response))
	}))
	defer server.Close()
	provider.(*Provider).client.gatewayURL = server.URL

	result, err := provider.Refund(&payment.RefundRequest{
		OrderNo: "ORDER-1", RefundNo: "REFUND-1", AmountMinor: 1990, Currency: "CNY", Reason: `Refund for "quoted" product`,
	})
	require.NoError(t, err)
	require.Equal(t, "TRADE-1", result.RefundTradeNo)
}

func TestProviderSignRejectsMissingPrivateKey(t *testing.T) {
	provider := &Provider{}
	require.NotPanics(t, func() {
		require.Empty(t, provider.Sign(map[string]string{"a": "one"}))
	})
}

func TestVerifyNotificationParsesSignedTradeStatus(t *testing.T) {
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)

	values := url.Values{
		"app_id":           {"alipay-app"},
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

func TestVerifyNotificationRefusesAnotherAppOrSeller(t *testing.T) {
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", SellerID: "2088000000000001", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)
	notify := func(appID, sellerID string) error {
		values := url.Values{
			"app_id": {appID}, "seller_id": {sellerID}, "out_trade_no": {"ORDER-1"}, "trade_no": {"TRADE-1"},
			"total_amount": {"12.34"}, "trade_status": {"TRADE_SUCCESS"}, "sign_type": {"RSA2"},
		}
		values.Set("sign", signAlipayValues(t, values, privateKey))
		_, err := provider.VerifyNotification([]byte(values.Encode()), nil)
		return err
	}
	require.NoError(t, notify("alipay-app", "2088000000000001"))
	requirePaymentErrorCode(t, notify("other-app", "2088000000000001"), payment.ErrCodeResponseInvalid)
	requirePaymentErrorCode(t, notify("alipay-app", "2088000000000009"), payment.ErrCodeResponseInvalid)
}

func TestVerifyNotificationRejectsStaleOrFutureNotifyTime(t *testing.T) {
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	rawProvider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)
	provider := rawProvider.(*Provider)
	shanghai := time.FixedZone("CST", 8*60*60)
	fixedNow := time.Date(2026, 6, 10, 12, 0, 0, 0, shanghai)
	provider.now = func() time.Time { return fixedNow }

	send := func(notifyTime string) error {
		values := url.Values{
			"app_id":       {"alipay-app"},
			"out_trade_no": {"ORDER-1"},
			"trade_no":     {"TRADE-1"},
			"total_amount": {"12.34"},
			"trade_status": {"TRADE_SUCCESS"},
			"notify_time":  {notifyTime},
			"sign_type":    {"RSA2"},
		}
		values.Set("sign", signAlipayValues(t, values, privateKey))
		_, err := provider.VerifyNotification([]byte(values.Encode()), nil)
		return err
	}

	require.NoError(t, send("2026-06-10 11:55:00"))
	require.NoError(t, send("2026-06-09 12:00:00"), "24h Alipay retry stays accepted")
	requirePaymentErrorCode(t, send("2026-06-08 11:59:59"), payment.ErrCodeVerifyFailed)
	requirePaymentErrorCode(t, send("2026-06-10 12:15:01"), payment.ErrCodeVerifyFailed)
	requirePaymentErrorCode(t, send("not-a-timestamp"), payment.ErrCodeResponseInvalid)
}

// alipayAnswering returns a provider whose gateway answers every call with the signed body.
func alipayAnswering(t *testing.T, responseKey, body string) *Provider {
	t.Helper()
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)
	response := signedAlipayResponse(responseKey, []byte(body), signAlipayResponse(t, []byte(body), privateKey), "RSA2")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	alipay := provider.(*Provider)
	alipay.client.gatewayURL = server.URL
	return alipay
}

func TestQueryCountsOnlyTradeNotExistAsMissing(t *testing.T) {
	missing := alipayAnswering(t, "alipay_trade_query_response", `{"code":"40004","msg":"Business Failed","sub_code":"ACQ.TRADE_NOT_EXIST","sub_msg":"交易不存在"}`)
	_, err := missing.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-1"})
	requirePaymentErrorCode(t, err, payment.ErrCodeOrderNotFound)

	busy := alipayAnswering(t, "alipay_trade_query_response", `{"code":"20000","msg":"Service Currently Unavailable","sub_code":"aop.ACQ.SYSTEM_ERROR","sub_msg":"系统繁忙"}`)
	_, err = busy.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-1"})
	requirePaymentErrorCode(t, err, payment.ErrCodeRequestFailed)
}

func TestRefundRefusalNamesItsCause(t *testing.T) {
	poor := alipayAnswering(t, "alipay_trade_refund_response", `{"code":"40004","msg":"Business Failed","sub_code":"ACQ.SELLER_BALANCE_NOT_ENOUGH","sub_msg":"卖家余额不足"}`)
	_, err := poor.Refund(&payment.RefundRequest{OrderNo: "ORDER-1", RefundNo: "RF-1", AmountMinor: 990, TotalAmountMinor: 990, Currency: "CNY"})
	requirePaymentErrorCode(t, err, payment.ErrCodeRefundFailed)
	require.Contains(t, err.Error(), "ACQ.SELLER_BALANCE_NOT_ENOUGH：卖家余额不足")
}

func TestQueryRefundCountsOnlyACompletedRefund(t *testing.T) {
	done := alipayAnswering(t, "alipay_trade_fastpay_refund_query_response",
		`{"code":"10000","msg":"Success","out_trade_no":"ORDER-1","out_request_no":"RF-1","trade_no":"2026100322001","refund_status":"REFUND_SUCCESS"}`)
	got, err := done.QueryRefund(&payment.RefundQueryRequest{OrderNo: "ORDER-1", RefundNo: "RF-1"})
	require.NoError(t, err)
	require.Equal(t, payment.RefundStatusSuccess, got.Status)

	none := alipayAnswering(t, "alipay_trade_fastpay_refund_query_response", `{"code":"10000","msg":"Success"}`)
	_, err = none.QueryRefund(&payment.RefundQueryRequest{OrderNo: "ORDER-1", RefundNo: "RF-1"})
	requirePaymentErrorCode(t, err, payment.ErrCodeOrderNotFound)

	other := alipayAnswering(t, "alipay_trade_fastpay_refund_query_response",
		`{"code":"10000","msg":"Success","out_trade_no":"ORDER-1","out_request_no":"RF-9","refund_status":"REFUND_SUCCESS"}`)
	_, err = other.QueryRefund(&payment.RefundQueryRequest{OrderNo: "ORDER-1", RefundNo: "RF-1"})
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)

	busy := alipayAnswering(t, "alipay_trade_fastpay_refund_query_response", `{"code":"20000","msg":"Service Currently Unavailable","sub_code":"aop.ACQ.SYSTEM_ERROR","sub_msg":"系统繁忙"}`)
	_, err = busy.QueryRefund(&payment.RefundQueryRequest{OrderNo: "ORDER-1", RefundNo: "RF-1"})
	requirePaymentErrorCode(t, err, payment.ErrCodeRequestFailed)
}

func TestCloseReadsTheAnswerCode(t *testing.T) {
	closed := alipayAnswering(t, "alipay_trade_close_response", `{"code":"10000","msg":"Success","out_trade_no":"ORDER-1"}`)
	require.NoError(t, closed.CloseOrder("ORDER-1"))

	paid := alipayAnswering(t, "alipay_trade_close_response", `{"code":"40004","msg":"Business Failed","sub_code":"ACQ.TRADE_STATUS_ERROR","sub_msg":"交易状态不合法"}`)
	requirePaymentErrorCode(t, paid.CloseOrder("ORDER-1"), payment.ErrCodeRequestFailed)

	missing := alipayAnswering(t, "alipay_trade_close_response", `{"code":"40004","msg":"Business Failed","sub_code":"ACQ.TRADE_NOT_EXIST","sub_msg":"交易不存在"}`)
	requirePaymentErrorCode(t, missing.CloseOrder("ORDER-1"), payment.ErrCodeOrderNotFound)
}

func TestQueryDistinguishesRefundedTradeClosedFromUnpaidClosed(t *testing.T) {
	refunded := alipayAnswering(t, "alipay_trade_query_response",
		`{"code":"10000","msg":"Success","out_trade_no":"ORDER-1","trade_no":"TRADE-1","trade_status":"TRADE_CLOSED","total_amount":"29.90","send_pay_date":"2026-10-01 23:59:58"}`)
	got, err := refunded.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-1"})
	require.NoError(t, err)
	require.Equal(t, payment.PaymentStatusRefunded, got.Status)
	require.Equal(t, payment.QueryDispositionUnknown, got.Disposition)
	require.NotNil(t, got.PaidAt)

	unpaidClosed := alipayAnswering(t, "alipay_trade_query_response",
		`{"code":"10000","msg":"Success","out_trade_no":"ORDER-2","trade_no":"TRADE-2","trade_status":"TRADE_CLOSED","total_amount":"29.90"}`)
	got, err = unpaidClosed.QueryOrder(&payment.QueryOrderRequest{OrderNo: "ORDER-2"})
	require.NoError(t, err)
	require.Equal(t, payment.PaymentStatusCancelled, got.Status)
	require.Equal(t, payment.QueryDispositionDefinitivelyUnpaid, got.Disposition)
	require.Nil(t, got.PaidAt)
}
