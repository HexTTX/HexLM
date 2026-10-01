/******************************************************************************
 *  File: payment/alipay/client.go
 *  Description: alipay module for client, providing Client and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/payment"
)

const maxAlipayResponseBytes = 4 << 20

// Client 支付宝客户端
type Client struct {
	appID             string
	gatewayURL        string
	httpClient        *http.Client
	responsePublicKey *rsa.PublicKey
}

// NewClient 创建客户端

func NewClient(appID, gatewayURL string, responsePublicKey ...*rsa.PublicKey) *Client {
	var publicKey *rsa.PublicKey
	if len(responsePublicKey) > 0 {
		publicKey = responsePublicKey[0]
	}
	return &Client{
		appID:             appID,
		gatewayURL:        gatewayURL,
		responsePublicKey: publicKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Execute 执行API请求
func (c *Client) Execute(params map[string]string, privateKey interface{}) (*Response, error) {
	requestParams, err := c.prepareRequestParams(params, privateKey)
	if err != nil {
		return nil, err
	}
	if c.responsePublicKey == nil {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "Alipay response public key is not configured")
	}

	// 构建请求
	formData := url.Values{}
	for k, v := range requestParams {
		formData.Set(k, v)
	}

	// 发送请求
	resp, err := c.httpClient.PostForm(c.gatewayURL, formData)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "request failed", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, fmt.Sprintf("Alipay gateway returned HTTP %d", resp.StatusCode))
	}

	// 读取响应
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAlipayResponseBytes+1))
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to read response", err)
	}
	if len(body) > maxAlipayResponseBytes {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "Alipay response is too large")
	}

	if err := verifyResponseSignature(body, requestParams["method"], c.responsePublicKey); err != nil {
		return nil, err
	}

	// 解析已验证的响应
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to parse response", err)
	}
	if result == nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "Alipay response must be a JSON object")
	}

	return &Response{Data: result}, nil
}

// unsignedRefusal reads the error Alipay put in an unsigned answer, under the method's response
// key or error_response; nil when the answer carries no refusal.
func unsignedRefusal(rawResponse map[string]json.RawMessage, method string) error {
	for _, key := range []string{alipayResponseKey(method), "error_response"} {
		var envelope struct {
			Code    string `json:"code"`
			Msg     string `json:"msg"`
			SubCode string `json:"sub_code"`
			SubMsg  string `json:"sub_msg"`
		}
		raw, ok := rawResponse[key]
		if !ok || json.Unmarshal(raw, &envelope) != nil || envelope.Code == "" || envelope.Code == "10000" {
			continue
		}
		message := envelope.SubMsg
		if message == "" {
			message = envelope.Msg
		}
		// Some refusals come back in GBK whatever charset was asked for, and decoding turns them into
		// replacement characters; the codes say enough then.
		if !utf8.ValidString(message) || strings.ContainsRune(message, utf8.RuneError) {
			message = ""
		}
		return payment.NewPaymentError(payment.ErrCodeSignFailed, strings.TrimSuffix(strings.TrimSpace(envelope.Code+" "+envelope.SubCode+": "+message), ":"))
	}
	return nil
}

func verifyResponseSignature(body []byte, method string, publicKey *rsa.PublicKey) error {
	if publicKey == nil {
		return payment.NewPaymentError(payment.ErrCodeVerifyFailed, "Alipay response public key is not configured")
	}
	var rawResponse map[string]json.RawMessage
	if err := json.Unmarshal(body, &rawResponse); err != nil {
		return payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to parse response for verification", err)
	}
	var signatureText string
	if rawSign, ok := rawResponse["sign"]; ok && json.Unmarshal(rawSign, &signatureText) == nil {
		signatureText = strings.TrimSpace(signatureText)
	}
	if signatureText == "" {
		// Alipay leaves a refusal unsigned when it did not accept the request at all, such as an
		// unknown AppID or a bad request signature; say what it said rather than blame the
		// public key. An unsigned answer is never taken as a success.
		if refusal := unsignedRefusal(rawResponse, method); refusal != nil {
			return refusal
		}
		return payment.NewPaymentError(payment.ErrCodeVerifyFailed, "missing Alipay response signature")
	}
	if rawSignType, ok := rawResponse["sign_type"]; ok {
		var signType string
		if json.Unmarshal(rawSignType, &signType) != nil || strings.TrimSpace(signType) != "" && signType != "RSA2" {
			return payment.NewPaymentError(payment.ErrCodeVerifyFailed, "unsupported Alipay response signature type")
		}
	}
	responseKey := alipayResponseKey(method)
	responseBody, ok := rawResponse[responseKey]
	if !ok {
		responseBody, ok = rawResponse["error_response"]
	}
	if !ok {
		return payment.NewPaymentError(payment.ErrCodeVerifyFailed, "missing Alipay response body")
	}
	signature, err := base64.StdEncoding.DecodeString(signatureText)
	if err != nil {
		return payment.NewPaymentError(payment.ErrCodeVerifyFailed, "invalid Alipay response signature", err)
	}
	hashed := sha256.Sum256(responseBody)
	if err := rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, hashed[:], signature); err != nil {
		return payment.NewPaymentError(payment.ErrCodeVerifyFailed, "Alipay response signature verification failed", err)
	}
	return nil
}

func alipayResponseKey(method string) string {
	method = strings.TrimSpace(method)
	if method == "" {
		return ""
	}
	return strings.ReplaceAll(method, ".", "_") + "_response"
}

// BuildPayURL 构建支付URL
func (c *Client) BuildPayURL(params map[string]string, privateKey interface{}) (string, error) {
	requestParams, err := c.prepareRequestParams(params, privateKey)
	if err != nil {
		return "", err
	}

	// 构建URL
	values := url.Values{}
	for k, v := range requestParams {
		values.Set(k, v)
	}

	return c.gatewayURL + "?" + values.Encode(), nil
}

func (c *Client) prepareRequestParams(params map[string]string, privateKey interface{}) (map[string]string, error) {
	if params == nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "request parameters are required")
	}

	requestParams := make(map[string]string, len(params)+7)
	for k, v := range params {
		requestParams[k] = v
	}

	// 添加公共参数
	requestParams["app_id"] = c.appID
	requestParams["format"] = "JSON"
	requestParams["charset"] = "utf-8"
	requestParams["sign_type"] = "RSA2"
	requestParams["timestamp"] = time.Now().Format("2006-01-02 15:04:05")
	requestParams["version"] = "1.0"

	// 签名
	sign, err := c.sign(requestParams, privateKey)
	if err != nil {
		return nil, err
	}
	requestParams["sign"] = sign

	return requestParams, nil
}

// sign 对参数进行 RSA2 签名
func (c *Client) sign(params map[string]string, key interface{}) (string, error) {
	privateKey, ok := key.(*rsa.PrivateKey)
	if !ok || privateKey == nil {
		return "", payment.NewPaymentError(payment.ErrCodeSignFailed, "invalid RSA private key")
	}

	// 获取签名字符串
	var keys []string
	for k := range params {
		if params[k] != "" && k != "sign" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	signStr := strings.Join(parts, "&")

	hashed := sha256.Sum256([]byte(signStr))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, hashed[:])
	if err != nil {
		return "", payment.NewPaymentError(payment.ErrCodeSignFailed, "failed to sign request", err)
	}

	return base64.StdEncoding.EncodeToString(signature), nil
}

// Response 响应结构
type Response struct {
	Data map[string]interface{}
}

// getString 从 map 中获取字符串
func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", v)
	}
	return ""
}
