/******************************************************************************
 *  File: payment/alipay/client_test.go
 *  Description: Unit tests for client module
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
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"

	"hexlm/payment"

	"github.com/stretchr/testify/require"
)

func TestClientBuildPayURLAddsCommonParameters(t *testing.T) {
	_, _, privateKey, _ := generateAlipayTestKeys(t)
	client := NewClient("app-id", "https://gateway.example/pay")

	payURL, err := client.BuildPayURL(map[string]string{
		"method":      "alipay.trade.wap.pay",
		"return_url":  "https://return.example",
		"biz_content": `{"subject":"Order"}`,
	}, privateKey)
	require.NoError(t, err)

	parsed, err := url.Parse(payURL)
	require.NoError(t, err)
	query := parsed.Query()
	require.Equal(t, "https", parsed.Scheme)
	require.Equal(t, "gateway.example", parsed.Host)
	require.Equal(t, "/pay", parsed.Path)
	require.Equal(t, "app-id", query.Get("app_id"))
	require.Equal(t, "JSON", query.Get("format"))
	require.Equal(t, "utf-8", query.Get("charset"))
	require.Equal(t, "RSA2", query.Get("sign_type"))
	require.Equal(t, "1.0", query.Get("version"))
	require.Equal(t, "alipay.trade.wap.pay", query.Get("method"))
	require.Contains(t, query, "timestamp")
	require.Contains(t, query, "sign")
}

func TestFUL012ClientExecutePostsCommonParametersAndVerifiableSignature(t *testing.T) {
	_, _, privateKey, publicKey := generateAlipayTestKeys(t)
	var received url.Values
	responseBody := []byte(`{"code":"10000"}`)
	responseSignature := signAlipayResponse(t, responseBody, privateKey)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.NoError(t, r.ParseForm())
		received = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(signedAlipayResponse("alipay_trade_query_response", responseBody, responseSignature, "RSA2")))
	}))
	defer server.Close()

	client := NewClient("app-id", server.URL, publicKey)
	response, err := client.Execute(map[string]string{
		"method":      "alipay.trade.query",
		"biz_content": `{"out_trade_no":"ORDER-1"}`,
	}, privateKey)
	require.NoError(t, err)

	require.Equal(t, "app-id", received.Get("app_id"))
	require.Equal(t, "JSON", received.Get("format"))
	require.Equal(t, "RSA2", received.Get("sign_type"))
	require.Equal(t, "alipay.trade.query", received.Get("method"))
	require.Contains(t, received, "timestamp")
	require.Contains(t, received, "sign")
	signature, err := base64.StdEncoding.DecodeString(received.Get("sign"))
	require.NoError(t, err)
	hashed := sha256.Sum256([]byte(clientSigningString(received)))
	require.NoError(t, rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, hashed[:], signature))
	require.Contains(t, response.Data, "alipay_trade_query_response")
}

func TestClientExecuteRejectsInvalidJSONResponse(t *testing.T) {
	_, _, privateKey, publicKey := generateAlipayTestKeys(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{bad-json"))
	}))
	defer server.Close()

	client := NewClient("app-id", server.URL, publicKey)
	_, err := client.Execute(map[string]string{"method": "alipay.trade.query"}, privateKey)

	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to parse response for verification")
}

func TestClientExecuteRejectsUnauthenticatedAndNonSuccessResponses(t *testing.T) {
	_, _, privateKey, publicKey := generateAlipayTestKeys(t)
	for _, testCase := range []struct {
		name       string
		statusCode int
		body       string
		wantCode   payment.ErrorCode
	}{
		{name: "missing signature", statusCode: http.StatusOK, body: `{"alipay_trade_query_response":{"code":"10000"}}`, wantCode: payment.ErrCodeVerifyFailed},
		// An unknown AppID comes back unsigned; it reads as a request Alipay did not accept.
		{name: "unsigned refusal", statusCode: http.StatusOK, body: `{"alipay_trade_query_response":{"code":"40002","msg":"Invalid Arguments","sub_code":"isv.invalid-app-id","sub_msg":"无效的AppID参数"}}`, wantCode: payment.ErrCodeSignFailed},
		{name: "unsigned error response", statusCode: http.StatusOK, body: `{"error_response":{"code":"40002","msg":"Invalid Arguments","sub_code":"isv.invalid-signature","sub_msg":"验签出错"}}`, wantCode: payment.ErrCodeSignFailed},
		{name: "gateway failure", statusCode: http.StatusBadGateway, body: `{"error":"temporarily unavailable"}`, wantCode: payment.ErrCodeRequestFailed},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(testCase.statusCode)
				_, _ = w.Write([]byte(testCase.body))
			}))
			defer server.Close()

			client := NewClient("app-id", server.URL, publicKey)
			response, err := client.Execute(map[string]string{"method": "alipay.trade.query"}, privateKey)
			require.Nil(t, response)
			requirePaymentErrorCode(t, err, testCase.wantCode)
		})
	}
}

func TestClientExecuteRequiresVerificationKeyBeforeDispatch(t *testing.T) {
	_, _, privateKey, _ := generateAlipayTestKeys(t)
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	response, err := NewClient("app-id", server.URL).Execute(map[string]string{"method": "alipay.trade.query"}, privateKey)
	require.Nil(t, response)
	requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)
	require.Zero(t, requestCount)
}

func TestClientExecuteVerifiesAlipayResponseSignatures(t *testing.T) {
	_, _, privateKey, publicKey := generateAlipayTestKeys(t)
	responseBody := []byte(`{"code":"10000","out_trade_no":"ORDER-1"}`)
	validSignature := signAlipayResponse(t, responseBody, privateKey)

	for _, testCase := range []struct {
		name       string
		method     string
		response   string
		wantVerify bool
	}{
		{
			name:     "valid create response",
			method:   "alipay.trade.precreate",
			response: signedAlipayResponse("alipay_trade_precreate_response", responseBody, validSignature, "RSA2"),
		},
		{
			name:     "valid query response",
			method:   "alipay.trade.query",
			response: signedAlipayResponse("alipay_trade_query_response", responseBody, validSignature, "RSA2"),
		},
		{
			name:     "valid refund response",
			method:   "alipay.trade.refund",
			response: signedAlipayResponse("alipay_trade_refund_response", responseBody, validSignature, "RSA2"),
		},
		{
			name:     "valid close response",
			method:   "alipay.trade.close",
			response: signedAlipayResponse("alipay_trade_close_response", responseBody, validSignature, "RSA2"),
		},
		{
			name:     "valid gateway error response",
			method:   "alipay.trade.query",
			response: signedAlipayResponse("error_response", responseBody, validSignature, "RSA2"),
		},
		{
			name:       "missing signature",
			method:     "alipay.trade.query",
			response:   `{"alipay_trade_query_response":{"code":"10000"}}`,
			wantVerify: true,
		},
		{
			name:       "forged signature",
			method:     "alipay.trade.query",
			response:   signedAlipayResponse("alipay_trade_query_response", responseBody, signAlipayResponse(t, []byte(`{"code":"forged"}`), privateKey), "RSA2"),
			wantVerify: true,
		},
		{
			name:       "unsupported signature type",
			method:     "alipay.trade.query",
			response:   signedAlipayResponse("alipay_trade_query_response", responseBody, validSignature, "RSA"),
			wantVerify: true,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(testCase.response))
			}))
			defer server.Close()

			response, err := NewClient("app-id", server.URL, publicKey).Execute(map[string]string{
				"method": testCase.method,
			}, privateKey)
			if testCase.wantVerify {
				requirePaymentErrorCode(t, err, payment.ErrCodeVerifyFailed)
				require.Nil(t, response)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, response)
		})
	}
}

func TestFUL012ClientBuildPayURLSignsCanonicalParameters(t *testing.T) {
	_, _, privateKey, publicKey := generateAlipayTestKeys(t)
	client := NewClient("app-id", "https://gateway.example/pay")

	payURL, err := client.BuildPayURL(map[string]string{
		"method":      "alipay.trade.wap.pay",
		"biz_content": `{"subject":"Order"}`,
		"a":           "first",
		"z":           "last",
		"empty":       "",
		"sign":        "stale-signature",
	}, privateKey)
	require.NoError(t, err)

	parsed, err := url.Parse(payURL)
	require.NoError(t, err)
	query := parsed.Query()
	signature, err := base64.StdEncoding.DecodeString(query.Get("sign"))
	require.NoError(t, err)
	require.NotEmpty(t, signature)

	canonical := clientSigningString(query)
	require.NotContains(t, canonical, "sign=")
	require.Contains(t, canonical, "sign_type=RSA2")
	hashed := sha256.Sum256([]byte(canonical))
	require.NoError(t, rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, hashed[:], signature))
}

func TestFUL012ClientBuildPayURLDoesNotMutateInput(t *testing.T) {
	_, _, privateKey, _ := generateAlipayTestKeys(t)
	client := NewClient("app-id", "https://gateway.example/pay")
	params := map[string]string{
		"method": "alipay.trade.wap.pay",
		"sign":   "stale-signature",
	}

	_, err := client.BuildPayURL(params, privateKey)

	require.NoError(t, err)
	require.Equal(t, map[string]string{
		"method": "alipay.trade.wap.pay",
		"sign":   "stale-signature",
	}, params)
}

func TestFUL012ClientExecuteRejectsNilParametersBeforeDispatch(t *testing.T) {
	_, _, privateKey, _ := generateAlipayTestKeys(t)
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
	}))
	defer server.Close()

	client := NewClient("app-id", server.URL)
	var response *Response
	var err error
	require.NotPanics(t, func() {
		response, err = client.Execute(nil, privateKey)
	})

	require.Nil(t, response)
	requirePaymentErrorCode(t, err, payment.ErrCodeRequestFailed)
	require.Zero(t, requestCount)
}

func TestFUL012ClientBuildPayURLSupportsConcurrentReadOnlyParameters(t *testing.T) {
	_, _, privateKey, _ := generateAlipayTestKeys(t)
	client := NewClient("app-id", "https://gateway.example/pay")
	params := map[string]string{"method": "alipay.trade.wap.pay"}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := client.BuildPayURL(params, privateKey)
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, map[string]string{"method": "alipay.trade.wap.pay"}, params)
}

func TestFUL012ClientExecuteDoesNotDispatchOnInvalidSigningKey(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"alipay_trade_query_response":{"code":"10000"}}`))
	}))
	defer server.Close()

	client := NewClient("app-id", server.URL)
	_, err := client.Execute(map[string]string{"method": "alipay.trade.query"}, nil)

	requirePaymentErrorCode(t, err, payment.ErrCodeSignFailed)
	require.Zero(t, requestCount)
}

func TestFUL012ClientBuildPayURLRejectsInvalidSigningKey(t *testing.T) {
	client := NewClient("app-id", "https://gateway.example/pay")

	payURL, err := client.BuildPayURL(map[string]string{"method": "alipay.trade.wap.pay"}, "not-an-rsa-key")

	require.Empty(t, payURL)
	requirePaymentErrorCode(t, err, payment.ErrCodeSignFailed)
}

func clientSigningString(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		if values.Get(key) != "" && key != "sign" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+values.Get(key))
	}
	return strings.Join(parts, "&")
}

func signAlipayResponse(t *testing.T, responseBody []byte, privateKey *rsa.PrivateKey) string {
	t.Helper()
	hashed := sha256.Sum256(responseBody)
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, hashed[:])
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(signature)
}

func signedAlipayResponse(responseKey string, responseBody []byte, signature, signType string) string {
	return `{"` + responseKey + `":` + string(responseBody) + `,"sign":"` + signature + `","sign_type":"` + signType + `"}`
}

func TestClientDropsRefusalTextThatCameBackInGBK(t *testing.T) {
	_, _, privateKey, publicKey := generateAlipayTestKeys(t)
	// "无效的AppID" in GBK bytes, as Alipay sends it whatever charset was asked for.
	body := "{\"alipay_trade_query_response\":{\"code\":\"40002\",\"msg\":\"Invalid Arguments\",\"sub_code\":\"isv.invalid-app-id\",\"sub_msg\":\"\xce\xde\xd0\xa7\xb5\xc4AppID\"}}"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	_, err := NewClient("app-id", server.URL, publicKey).Execute(map[string]string{"method": "alipay.trade.query"}, privateKey)
	requirePaymentErrorCode(t, err, payment.ErrCodeSignFailed)
	var paymentErr *payment.PaymentError
	require.ErrorAs(t, err, &paymentErr)
	require.Equal(t, "40002 isv.invalid-app-id", paymentErr.Message)
}
