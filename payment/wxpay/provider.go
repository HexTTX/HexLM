/******************************************************************************
 *  File: payment/wxpay/provider.go
 *  Description: wxpay module for provider, providing Provider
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

package wxpay

import (
	"bytes"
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
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hexlm/internal/kit"
	"hexlm/payment"
)

const (
	// 微信支付网关地址
	GatewayURL                 = "https://api.mch.weixin.qq.com"
	SandboxGatewayURL          = "https://api.mch.weixin.qq.com/sandboxnew"
	unsupportedCurrencyMessage = "wechat payment only supports CNY"
)

// Provider 微信支付提供商
type Provider struct {
	config     *payment.WxpayConfig
	privateKey *rsa.PrivateKey
	// The WeChat Pay public key in public key mode; nil when the config uses platform certificates.
	publicKey  *rsa.PublicKey
	gatewayURL string
}

// New 创建微信支付提供商
func New(config payment.ChannelConfig) (payment.Provider, error) {
	wxpayConfig, ok := config.(*payment.WxpayConfig)
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "invalid wxpay config type")
	}

	if err := wxpayConfig.Validate(); err != nil {
		return nil, err
	}

	// 解析私钥
	privateKey, err := parsePrivateKey(wxpayConfig.PrivateKey)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "failed to parse private key", err)
	}

	gatewayURL := GatewayURL

	var publicKey *rsa.PublicKey
	if wxpayConfig.PublicKey != "" {
		if publicKey, err = ParsePublicKey(wxpayConfig.PublicKey); err != nil {
			return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "failed to parse WeChat Pay public key", err)
		}
	}

	return &Provider{
		config:     wxpayConfig,
		privateKey: privateKey,
		publicKey:  publicKey,
		gatewayURL: gatewayURL,
	}, nil
}

// withExpiry asks WeChat Pay to close the order at the request's expiry.
func withExpiry(body map[string]interface{}, req *payment.CreatePaymentRequest) {
	if req.ExpireAt != nil {
		body["time_expire"] = req.ExpireAt.Format(time.RFC3339)
	}
}

// expiryOf is when the payment entry stops working: the request's expiry, else WeChat Pay's
// fifteen-minute default for unpaid orders.
func expiryOf(req *payment.CreatePaymentRequest) time.Time {
	if req.ExpireAt != nil {
		return *req.ExpireAt
	}
	return time.Now().Add(15 * time.Minute)
}

// ParsePublicKey reads a WeChat Pay public key in PEM (PUBLIC KEY or RSA PUBLIC KEY).
func ParsePublicKey(pemText string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemText)))
	if block == nil {
		return nil, fmt.Errorf("not a PEM public key")
	}
	if key, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("not an RSA public key")
	}
	return key, nil
}

// verificationKey picks the key that Wechatpay-Serial names: the WeChat Pay public key when the
// serial is its ID, otherwise the platform certificate with that serial. A serial that matches
// neither is refused rather than tried against another key.
func (p *Provider) verificationKey(serial string) (*rsa.PublicKey, error) {
	if p.publicKey != nil && serial == p.config.PublicKeyID {
		return p.publicKey, nil
	}
	cert := p.config.GetCertBySerial(serial)
	if cert == nil || !cert.IsUsableAt(time.Now()) {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "WeChat Pay signing key is unavailable for serial "+serial)
	}
	_, key, err := ParseCertificate(cert.Certificate)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "invalid WeChat Pay platform certificate", err)
	}
	return key, nil
}

func init() {
	// 注册微信支付提供商
	if err := payment.Register("wxpay", New); err != nil {
		panic(fmt.Sprintf("register wxpay provider: %v", err))
	}
}

// Name 返回提供商名称
func (p *Provider) Name() string {
	return "微信支付"
}

// Code 返回提供商代码
func (p *Provider) Code() string {
	return "wxpay"
}

func (p *Provider) Capabilities() payment.ProviderCapabilities {
	return payment.DefaultProviderCapabilities("wxpay")
}

// SupportedTypes 返回支持的支付类型
func (p *Provider) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{
		payment.PaymentTypeNative, // 扫码支付
		payment.PaymentTypeH5,     // H5支付
		payment.PaymentTypeJSAPI,  // 公众号/小程序支付
		payment.PaymentTypeApp,    // APP支付
	}
}

// CreatePayment 创建支付
func (p *Provider) CreatePayment(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	switch req.PaymentType {
	case payment.PaymentTypeNative:
		return p.createNativePay(req)
	case payment.PaymentTypeH5:
		return p.createH5Pay(req)
	case payment.PaymentTypeJSAPI:
		return p.createJSAPIPay(req)
	default:
		return nil, payment.NewPaymentError(payment.ErrCodeChannelNotSupport, "unsupported payment type: "+string(req.PaymentType))
	}
}

// createNativePay 扫码支付
func (p *Provider) createNativePay(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	currency, amountMinor, err := payment.CanonicalCreateAmount(req)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, err.Error())
	}
	if currency != "CNY" {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, unsupportedCurrencyMessage)
	}
	// 构建请求
	path := "/v3/pay/transactions/native"
	body := map[string]interface{}{
		"appid":        p.config.AppID,
		"mchid":        p.config.MchID,
		"description":  req.Subject,
		"out_trade_no": req.OrderNo,
		"notify_url":   p.config.NotifyURL,
		"amount": map[string]interface{}{
			"total":    amountMinor,
			"currency": currency,
		},
	}

	withExpiry(body, req)
	resp, err := p.doRequest("POST", path, body)
	if err != nil {
		return nil, err
	}

	// 解析响应
	codeURL, ok := resp["code_url"].(string)
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid native pay response")
	}

	expireAt := expiryOf(req)

	return &payment.CreatePaymentResponse{
		QRCode:      codeURL,
		PaymentType: payment.PaymentTypeNative,
		ExpireAt:    &expireAt,
	}, nil
}

// createH5Pay H5支付
func (p *Provider) createH5Pay(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	currency, amountMinor, err := payment.CanonicalCreateAmount(req)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, err.Error())
	}
	if currency != "CNY" {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, unsupportedCurrencyMessage)
	}
	path := "/v3/pay/transactions/h5"
	body := map[string]interface{}{
		"appid":        p.config.AppID,
		"mchid":        p.config.MchID,
		"description":  req.Subject,
		"out_trade_no": req.OrderNo,
		"notify_url":   p.config.NotifyURL,
		"amount": map[string]interface{}{
			"total":    amountMinor,
			"currency": currency,
		},
		"scene_info": map[string]interface{}{
			"payer_client_ip": req.ClientIP,
			"h5_info": map[string]interface{}{
				"type": "Wap",
			},
		},
	}

	withExpiry(body, req)
	resp, err := p.doRequest("POST", path, body)
	if err != nil {
		return nil, err
	}

	h5URL, ok := resp["h5_url"].(string)
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid h5 pay response")
	}
	if req.ReturnURL != "" {
		// WeChat sends the buyer back to redirect_url once the payment page closes; it must sit on
		// the domain registered for H5 payments.
		h5URL += "&redirect_url=" + url.QueryEscape(req.ReturnURL)
	}

	expireAt := expiryOf(req)

	return &payment.CreatePaymentResponse{
		PayURL:      h5URL,
		PaymentType: payment.PaymentTypeH5,
		ExpireAt:    &expireAt,
	}, nil
}

// createJSAPIPay 公众号/小程序支付
func (p *Provider) createJSAPIPay(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	currency, amountMinor, err := payment.CanonicalCreateAmount(req)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, err.Error())
	}
	if currency != "CNY" {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, unsupportedCurrencyMessage)
	}
	// 需要 openid
	openid, _ := req.Extra["openid"].(string)
	if openid == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "openid is required for JSAPI payment")
	}

	path := "/v3/pay/transactions/jsapi"
	body := map[string]interface{}{
		"appid":        p.config.AppID,
		"mchid":        p.config.MchID,
		"description":  req.Subject,
		"out_trade_no": req.OrderNo,
		"notify_url":   p.config.NotifyURL,
		"amount": map[string]interface{}{
			"total":    amountMinor,
			"currency": currency,
		},
		"payer": map[string]interface{}{
			"openid": openid,
		},
	}

	resp, err := p.doRequest("POST", path, body)
	if err != nil {
		return nil, err
	}

	prepayID, ok := resp["prepay_id"].(string)
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid jsapi pay response")
	}

	expireAt := expiryOf(req)

	return &payment.CreatePaymentResponse{
		PrepayID:    prepayID,
		PaymentType: payment.PaymentTypeJSAPI,
		ExpireAt:    &expireAt,
	}, nil
}

// QueryOrder 查询订单
func (p *Provider) QueryOrder(req *payment.QueryOrderRequest) (*payment.QueryOrderResponse, error) {
	var path string
	if req.OrderNo != "" {
		path = fmt.Sprintf("/v3/pay/transactions/out-trade-no/%s?mchid=%s", req.OrderNo, p.config.MchID)
	} else if req.TradeNo != "" {
		path = fmt.Sprintf("/v3/pay/transactions/id/%s?mchid=%s", req.TradeNo, p.config.MchID)
	} else {
		return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "order_no or trade_no is required")
	}

	resp, err := p.doRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}

	status := parseTradeStatus(getString(resp, "trade_state"))
	currency := strings.ToUpper(strings.TrimSpace(getString(resp, "amount.currency")))
	amountRaw := strings.TrimSpace(getString(resp, "amount.total"))
	var amountMinor int64
	if amountRaw != "" {
		parsed, err := strconv.ParseInt(amountRaw, 10, 64)
		if err != nil || parsed < 0 {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "wechat query amount or currency is invalid")
		}
		amountMinor = parsed
	}
	// WeChat omits the amount object on NOTPAY/CLOSED/REVOKED/PAYERROR responses; paid and
	// refunded trades must still carry an authoritative total and currency.
	if status == payment.PaymentStatusPaid || status == payment.PaymentStatusRefunded {
		if amountRaw == "" || currency == "" {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "wechat query amount or currency is invalid")
		}
	}
	return &payment.QueryOrderResponse{
		OrderNo:     getString(resp, "out_trade_no"),
		TradeNo:     getString(resp, "transaction_id"),
		Amount:      float64(amountMinor) / 100,
		Currency:    currency,
		AmountMinor: amountMinor,
		Status:      status,
		Disposition: payment.QueryDispositionForStatus(status),
		BuyerID:     getString(resp, "payer.openid"),
		PaidAt:      parseTime(getString(resp, "success_time")),
	}, nil
}

// VerifyNotification 验证回调通知
func (p *Provider) VerifyNotification(rawBody []byte, headers map[string]string) (*payment.PaymentNotification, error) {
	// 1. 验证 timestamp（5分钟有效期）
	timestamp := headers["Wechatpay-Timestamp"]
	if timestamp == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "missing timestamp")
	}

	ts, err := parseTimestamp(timestamp)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "invalid timestamp format")
	}

	now := time.Now().Unix()
	if abs(now-ts) > 300 {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "timestamp expired")
	}

	// 2. 验证 serial（证书序列号）
	serial := headers["Wechatpay-Serial"]
	if serial == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "missing serial")
	}

	// 3. 验签 - 使用指定序列号的证书
	nonce := headers["Wechatpay-Nonce"]
	signature := headers["Wechatpay-Signature"]

	// The notification serial is part of the trust binding; never fall back to
	// a different configured certificate after this lookup fails.
	if !p.verifySignWithSerial(timestamp, nonce, string(rawBody), signature, serial) {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "signature verification failed")
	}

	// 4. 解密回调数据
	var notifyData struct {
		ID           string `json:"id"`
		CreateTime   string `json:"create_time"`
		ResourceType string `json:"resource_type"`
		EventType    string `json:"event_type"`
		Summary      string `json:"summary"`
		Resource     struct {
			OriginalType   string `json:"original_type"`
			Algorithm      string `json:"algorithm"`
			Ciphertext     string `json:"ciphertext"`
			AssociatedData string `json:"associated_data"`
			Nonce          string `json:"nonce"`
		} `json:"resource"`
	}

	if err := json.Unmarshal(rawBody, &notifyData); err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to parse notification", err)
	}

	// AES-GCM 解密
	plaintext, err := p.decryptGCM(
		notifyData.Resource.Ciphertext,
		notifyData.Resource.AssociatedData,
		notifyData.Resource.Nonce,
	)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "failed to decrypt notification", err)
	}

	// 解析支付结果
	var paymentResult struct {
		AppID         string `json:"appid"`
		MchID         string `json:"mchid"`
		OutTradeNo    string `json:"out_trade_no"`
		TransactionID string `json:"transaction_id"`
		TradeType     string `json:"trade_type"`
		TradeState    string `json:"trade_state"`
		SuccessTime   string `json:"success_time"`
		Amount        struct {
			Total         int    `json:"total"`
			PayerTotal    int    `json:"payer_total"`
			Currency      string `json:"currency"`
			PayerCurrency string `json:"payer_currency"`
		} `json:"amount"`
		Payer struct {
			OpenID string `json:"openid"`
		} `json:"payer"`
	}

	if err := json.Unmarshal([]byte(plaintext), &paymentResult); err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to parse payment result", err)
	}

	if paymentResult.AppID != p.config.AppID || paymentResult.MchID != p.config.MchID {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "wechat notification merchant identity does not match configuration")
	}
	if strings.TrimSpace(paymentResult.OutTradeNo) == "" || strings.TrimSpace(paymentResult.TransactionID) == "" ||
		paymentResult.Amount.Currency != "CNY" || paymentResult.Amount.Total <= 0 {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "wechat notification payment facts are incomplete")
	}
	status := parseTradeStatus(paymentResult.TradeState)
	return &payment.PaymentNotification{
		OrderNo:     paymentResult.OutTradeNo,
		TradeNo:     paymentResult.TransactionID,
		Amount:      float64(paymentResult.Amount.Total) / 100,
		Currency:    paymentResult.Amount.Currency,
		AmountMinor: int64(paymentResult.Amount.Total),
		Status:      status,
		Disposition: payment.QueryDispositionForStatus(status),
		PaidAt:      parseTime(paymentResult.SuccessTime),
		BuyerID:     paymentResult.Payer.OpenID,
	}, nil
}

// Refund 退款
func (p *Provider) Refund(req *payment.RefundRequest) (*payment.RefundResponse, error) {
	currency, amountMinor, err := payment.CanonicalRefundAmount(req)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, err.Error())
	}
	if currency != "CNY" {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "wechat refund only supports CNY")
	}
	totalMinor := req.TotalAmountMinor
	if totalMinor <= 0 {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "original order total is required for wechat refund")
	}
	if amountMinor > totalMinor {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "refund amount exceeds original order total")
	}
	path := "/v3/refund/domestic/refunds"
	body := map[string]interface{}{
		"out_trade_no":  req.OrderNo,
		"out_refund_no": req.RefundNo,
		"reason":        req.Reason,
		"amount": map[string]interface{}{
			"refund":   amountMinor,
			"total":    totalMinor,
			"currency": currency,
		},
	}

	resp, err := p.doRequest("POST", path, body)
	if err != nil {
		return nil, err
	}

	status := getString(resp, "status")
	out := &payment.RefundResponse{
		RefundNo:      req.RefundNo,
		RefundTradeNo: getString(resp, "refund_id"),
		RefundAmount:  float64(amountMinor) / 100,
		Currency:      currency,
		AmountMinor:   amountMinor,
		Status:        parseRefundStatus(status),
	}
	if out.Status == payment.RefundStatusFailed {
		out.FailReason = refundFailWords(status)
	}
	return out, nil
}

// QueryRefund asks how one refund went by our refund number. A refund WeChat Pay does not have
// comes back as ErrCodeOrderNotFound: the submission never landed.
func (p *Provider) QueryRefund(req *payment.RefundQueryRequest) (*payment.RefundResponse, error) {
	if strings.TrimSpace(req.RefundNo) == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "refund number is required to query a wechat refund")
	}
	resp, err := p.doRequest("GET", "/v3/refund/domestic/refunds/"+url.PathEscape(req.RefundNo), nil)
	if err != nil {
		return nil, err
	}
	if outRefundNo := getString(resp, "out_refund_no"); outRefundNo != req.RefundNo {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "refund query response does not match requested refund")
	}
	status := getString(resp, "status")
	out := &payment.RefundResponse{RefundNo: req.RefundNo, RefundTradeNo: getString(resp, "refund_id"), Currency: "CNY", Status: parseRefundStatus(status)}
	if out.Status == payment.RefundStatusFailed {
		out.FailReason = refundFailWords(status)
	}
	return out, nil
}

// refundFailWords says why a refund WeChat Pay reports as ended without the money going back.
func refundFailWords(status string) string {
	switch status {
	case "ABNORMAL":
		return "ABNORMAL：退款到买家账户失败（账户冻结或注销），需在微信支付商户平台手动处理"
	case "CLOSED":
		return "CLOSED：退款已关闭"
	default:
		return status
	}
}

// CloseOrder 关闭订单
func (p *Provider) CloseOrder(orderNo string) error {
	path := fmt.Sprintf("/v3/pay/transactions/out-trade-no/%s/close", orderNo)
	body := map[string]interface{}{
		"mchid": p.config.MchID,
	}

	_, err := p.doRequest("POST", path, body)
	return err
}

// doRequest 执行API请求
func (p *Provider) doRequest(method, path string, body interface{}) (map[string]interface{}, error) {
	// 构建签名
	timestamp := fmt.Sprintf("%d", time.Now().Unix())
	nonce := generateNonce()
	bodyStr := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "failed to encode request", err)
		}
		bodyStr = string(b)
	}

	authorization, err := p.authorization(method, path, timestamp, nonce, bodyStr)
	if err != nil {
		return nil, err
	}

	// 构建请求
	url := p.gatewayURL + path
	var req *http.Request

	if body != nil {
		req, err = http.NewRequest(method, url, strings.NewReader(bodyStr))
	} else {
		req, err = http.NewRequest(method, url, nil)
	}
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "failed to create request", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", authorization)

	// 发送请求
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "request failed", err)
	}
	defer func() { _ = resp.Body.Close() }()

	rawBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to read response", err)
	}
	if resp.StatusCode >= 400 {
		return nil, p.errorResponse(resp, rawBody)
	}
	// Authenticate the original response before its fields influence payment state.
	if err := p.verifyResponseSignature(resp.Header, rawBody); err != nil {
		return nil, err
	}
	// Closing an order answers 204 with no body.
	if len(strings.TrimSpace(string(rawBody))) == 0 {
		return map[string]interface{}{}, nil
	}

	// Decode with UseNumber so integer totals >= 1,000,000 fen stay exact decimal strings
	// rather than float64 values that format in scientific notation ("1e+06").
	var result map[string]interface{}
	decoder := json.NewDecoder(bytes.NewReader(rawBody))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to parse response", err)
	}
	return result, nil
}

// errorResponse turns a 4xx or 5xx answer into an error. WeChat Pay signs an answer only after it
// accepted the request signature, so a signed "order does not exist" proves both keys are right;
// it is the only error that comes back as ErrCodeOrderNotFound. A refused request signature
// (401) comes back unsigned.
func (p *Provider) errorResponse(resp *http.Response, rawBody []byte) error {
	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rawBody, &body)
	text := fmt.Sprintf("HTTP %d %s: %s", resp.StatusCode, body.Code, body.Message)
	switch {
	case body.Code == "ORDER_NOT_EXIST" || body.Code == "RESOURCE_NOT_EXISTS":
		if err := p.verifyResponseSignature(resp.Header, rawBody); err != nil {
			return err
		}
		return payment.NewPaymentError(payment.ErrCodeOrderNotFound, text)
	case body.Code == "NO_STATEMENT_EXIST":
		if err := p.verifyResponseSignature(resp.Header, rawBody); err != nil {
			return err
		}
		return payment.NewPaymentError(payment.ErrCodeBillNotExist, text)
	case resp.StatusCode == http.StatusUnauthorized:
		return payment.NewPaymentError(payment.ErrCodeSignFailed, text)
	default:
		return payment.NewPaymentError(payment.ErrCodeRequestFailed, text)
	}
}

func (p *Provider) verifyResponseSignature(headers http.Header, rawBody []byte) error {
	timestamp := strings.TrimSpace(headers.Get("Wechatpay-Timestamp"))
	nonce := strings.TrimSpace(headers.Get("Wechatpay-Nonce"))
	serial := strings.TrimSpace(headers.Get("Wechatpay-Serial"))
	signatureText := strings.TrimSpace(headers.Get("Wechatpay-Signature"))
	if timestamp == "" || nonce == "" || serial == "" || signatureText == "" {
		return payment.NewPaymentError(payment.ErrCodeVerifyFailed, "missing WeChat Pay response signature headers")
	}

	publicKey, err := p.verificationKey(serial)
	if err != nil {
		return err
	}
	signature, err := base64.StdEncoding.DecodeString(signatureText)
	if err != nil {
		return payment.NewPaymentError(payment.ErrCodeVerifyFailed, "invalid WeChat Pay response signature", err)
	}
	message := fmt.Sprintf("%s\n%s\n%s\n", timestamp, nonce, rawBody)
	hashed := sha256.Sum256([]byte(message))
	if err := rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, hashed[:], signature); err != nil {
		return payment.NewPaymentError(payment.ErrCodeVerifyFailed, "WeChat Pay response signature verification failed", err)
	}
	return nil
}

// authorization builds the Authorization header of one request.
func (p *Provider) authorization(method, path, timestamp, nonce, body string) (string, error) {
	signature := p.signRequest(method, path, timestamp, nonce, body)
	if signature == "" {
		return "", payment.NewPaymentError(payment.ErrCodeSignFailed, "failed to sign request")
	}
	return fmt.Sprintf("WECHATPAY2-SHA256-RSA2048 mchid=\"%s\",nonce_str=\"%s\",timestamp=\"%s\",serial_no=\"%s\",signature=\"%s\"",
		p.config.MchID, nonce, timestamp, p.config.SerialNo, signature), nil
}

// signRequest 对请求签名
func (p *Provider) signRequest(method, path, timestamp, nonce, body string) string {
	if p == nil || p.privateKey == nil {
		return ""
	}
	message := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n", method, path, timestamp, nonce, body)
	hashed := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.privateKey, crypto.SHA256, hashed[:])
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(signature)
}

// verifySignWithSerial 使用指定序列号的证书验签
func (p *Provider) verifySignWithSerial(timestamp, nonce, body, signature, serial string) bool {
	pubKey, err := p.verificationKey(serial)
	if err != nil {
		kit.SugaredLogger.Warnf("WeChat Pay callback key unavailable: %v", err)
		return false
	}

	// 验签
	message := fmt.Sprintf("%s\n%s\n%s\n", timestamp, nonce, body)
	hashed := sha256.Sum256([]byte(message))

	sigBytes, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return false
	}

	err = rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, hashed[:], sigBytes)
	return err == nil
}

// decryptGCM AES-GCM 解密
func (p *Provider) decryptGCM(ciphertext, associatedData, nonce string) (string, error) {
	cipherBytes, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}

	key := []byte(p.config.APIV3Key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	// nonce + ciphertext + tag
	nonceBytes := []byte(nonce)
	plaintext, err := gcm.Open(nil, nonceBytes, cipherBytes, []byte(associatedData))
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

// parsePrivateKey 解析私钥
func parsePrivateKey(pemStr string) (*rsa.PrivateKey, error) {
	pemStr = strings.TrimSpace(pemStr)
	if !strings.HasPrefix(pemStr, "-----BEGIN") {
		pemStr = "-----BEGIN PRIVATE KEY-----\n" + pemStr + "\n-----END PRIVATE KEY-----"
	}

	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, fmt.Errorf("failed to decode PEM block")
	}

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
	}

	privateKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("not an RSA private key")
	}

	return privateKey, nil
}

// parseTradeStatus 解析交易状态
func parseTradeStatus(status string) payment.PaymentStatus {
	switch status {
	case "SUCCESS":
		return payment.PaymentStatusPaid
	case "REFUND":
		return payment.PaymentStatusRefunded
	case "NOTPAY", "USERPAYING":
		return payment.PaymentStatusPending
	case "CLOSED", "PAYERROR":
		return payment.PaymentStatusCancelled
	default:
		return payment.PaymentStatusFailed
	}
}

// parseRefundStatus reads a WeChat Pay refund status. ABNORMAL means the money could not reach the
// buyer's account and waits for the merchant to handle it by hand, so it is a failure here.
func parseRefundStatus(status string) payment.RefundStatus {
	switch status {
	case "SUCCESS":
		return payment.RefundStatusSuccess
	case "CLOSED", "ABNORMAL":
		return payment.RefundStatusFailed
	default:
		return payment.RefundStatusProcessing
	}
}

// generateNonce 生成随机字符串
func generateNonce() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}

// parseTimestamp 解析时间戳
func parseTimestamp(s string) (int64, error) {
	var ts int64
	_, err := fmt.Sscanf(s, "%d", &ts)
	return ts, err
}

// parseTime 解析时间
func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return &t
}

// abs 绝对值
func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

// getString 从 map 获取字符串
func getString(m map[string]interface{}, key string) string {
	keys := strings.Split(key, ".")
	current := m
	for i, k := range keys {
		if i == len(keys)-1 {
			if v, ok := current[k]; ok && v != nil {
				switch val := v.(type) {
				case string:
					return val
				case json.Number:
					return val.String()
				default:
					return fmt.Sprintf("%v", val)
				}
			}
			return ""
		}
		if next, ok := current[k].(map[string]interface{}); ok {
			current = next
		} else {
			return ""
		}
	}
	return ""
}

// getInt 从 map 获取整数
func getInt(m map[string]interface{}, key string) int {
	keys := strings.Split(key, ".")
	current := m
	for i, k := range keys {
		if i == len(keys)-1 {
			if v, ok := current[k]; ok {
				switch val := v.(type) {
				case json.Number:
					if n, err := val.Int64(); err == nil {
						return int(n)
					}
				case float64:
					return int(val)
				case int:
					return val
				}
			}
			return 0
		}
		if next, ok := current[k].(map[string]interface{}); ok {
			current = next
		} else {
			return 0
		}
	}
	return 0
}

// SignJSAPIPayload 为 JSAPI 支付生成前端签名
func (p *Provider) SignJSAPIPayload(prepayID string) (string, string) {
	timestamp := fmt.Sprintf("%d", time.Now().Unix())
	nonce := generateNonce()
	message := fmt.Sprintf("%s\n%s\n%s\n%s\n", p.config.AppID, timestamp, nonce, prepayID)
	hashed := sha256.Sum256([]byte(message))
	signature, _ := rsa.SignPKCS1v15(rand.Reader, p.privateKey, crypto.SHA256, hashed[:])
	return timestamp, base64.StdEncoding.EncodeToString(signature)
}
