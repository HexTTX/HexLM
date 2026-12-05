/******************************************************************************
 *  File: payment/alipay/provider.go
 *  Description: alipay module for provider, providing Provider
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
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	"hexlm/payment"
)

const (
	// 支付宝网关地址
	GatewayURL        = "https://openapi.alipay.com/gateway.do"
	SandboxGatewayURL = "https://openapi.alipaydev.com/gateway.do"

	// Alipay retries async notifications for up to 25 hours; a 48-hour past window
	// accepts all legitimate retries while rejecting ancient captured replays.
	alipayNotifyMaxAge        = 48 * time.Hour
	alipayNotifyMaxFutureSkew = 15 * time.Minute
)

// Provider 支付宝支付提供商
type Provider struct {
	config *payment.AlipayConfig
	client *Client

	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	gatewayURL string
	now        func() time.Time
}

// New 创建支付宝提供商
func New(config payment.ChannelConfig) (payment.Provider, error) {
	alipayConfig, ok := config.(*payment.AlipayConfig)
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "invalid alipay config type")
	}

	if err := alipayConfig.Validate(); err != nil {
		return nil, err
	}

	// 解析私钥
	privateKey, err := parsePrivateKey(alipayConfig.PrivateKey)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "failed to parse private key", err)
	}

	// 解析公钥
	publicKey, err := parsePublicKey(alipayConfig.PublicKey)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "failed to parse public key", err)
	}

	gatewayURL := GatewayURL
	if alipayConfig.Sandbox {
		gatewayURL = SandboxGatewayURL
	}

	return &Provider{
		config:     alipayConfig,
		privateKey: privateKey,
		publicKey:  publicKey,
		gatewayURL: gatewayURL,
		client:     NewClient(alipayConfig.AppID, gatewayURL, publicKey),
		now:        time.Now,
	}, nil
}

func init() {
	// 注册支付宝提供商
	if err := payment.Register("alipay", New); err != nil {
		panic(fmt.Sprintf("register alipay provider: %v", err))
	}
}

// Name 返回提供商名称
func (p *Provider) Name() string {
	return "支付宝"
}

// Code 返回提供商代码
func (p *Provider) Code() string {
	return "alipay"
}

func (p *Provider) Capabilities() payment.ProviderCapabilities {
	return payment.DefaultProviderCapabilities("alipay")
}

// SupportedTypes 返回支持的支付类型
func (p *Provider) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{
		payment.PaymentTypeNative,   // 扫码支付
		payment.PaymentTypeH5,       // H5支付
		payment.PaymentTypeRedirect, // 电脑网站支付
	}
}

// CreatePayment 创建支付
func (p *Provider) CreatePayment(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	// 根据支付类型选择不同的API
	switch req.PaymentType {
	case payment.PaymentTypeNative:
		return p.createPrecreate(req)
	case payment.PaymentTypeH5:
		return p.createWapPay(req)
	case payment.PaymentTypeRedirect:
		return p.createPagePay(req)
	default:
		return nil, payment.NewPaymentError(payment.ErrCodeChannelNotSupport, "unsupported payment type: "+string(req.PaymentType))
	}
}

// createPrecreate 扫码支付（当面付）
func (p *Provider) createPrecreate(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	_, amountMinor, err := payment.CanonicalCreateAmount(req)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, err.Error())
	}
	bizContent := map[string]interface{}{
		"out_trade_no": req.OrderNo,
		"total_amount": formatMinorAmount(amountMinor),
		"subject":      req.Subject,
	}
	withTimeout(bizContent, req)

	bizContentJSON, err := toJSON(bizContent)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to encode precreate payload", err)
	}
	params := map[string]string{
		"method":      "alipay.trade.precreate",
		"notify_url":  p.config.NotifyURL,
		"biz_content": bizContentJSON,
	}

	resp, err := p.client.Execute(params, p.privateKey)
	if err != nil {
		return nil, err
	}

	// 解析响应
	precreateResp, ok := resp.Data["alipay_trade_precreate_response"].(map[string]interface{})
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid precreate response")
	}

	code := getString(precreateResp, "code")
	if code != "10000" {
		msg := getString(precreateResp, "msg")
		subMsg := getString(precreateResp, "sub_msg")
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, fmt.Sprintf("%s: %s", msg, subMsg))
	}

	qrCode := getString(precreateResp, "qr_code")
	tradeNo := getString(precreateResp, "out_trade_no")
	if tradeNo == "" || tradeNo != req.OrderNo || qrCode == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "incomplete precreate response")
	}

	expireAt := expiryOf(req)

	return &payment.CreatePaymentResponse{
		TradeNo:     tradeNo,
		QRCode:      qrCode,
		PaymentType: payment.PaymentTypeNative,
		ExpireAt:    &expireAt,
	}, nil
}

// createWapPay H5支付
func (p *Provider) createWapPay(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	return p.createRedirectPayment(req, "alipay.trade.wap.pay", "QUICK_WAP_WAY")
}

// createPagePay creates desktop website payment requests.
func (p *Provider) createPagePay(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	return p.createRedirectPayment(req, "alipay.trade.page.pay", "FAST_INSTANT_TRADE_PAY")
}

func (p *Provider) createRedirectPayment(req *payment.CreatePaymentRequest, method, productCode string) (*payment.CreatePaymentResponse, error) {
	_, amountMinor, err := payment.CanonicalCreateAmount(req)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, err.Error())
	}
	bizContent := map[string]interface{}{
		"out_trade_no": req.OrderNo,
		"total_amount": formatMinorAmount(amountMinor),
		"subject":      req.Subject,
		"product_code": productCode,
	}
	if productCode == "QUICK_WAP_WAY" && req.ReturnURL != "" {
		// A buyer who leaves the mobile cashier part way comes back to the same place.
		bizContent["quit_url"] = req.ReturnURL
	}
	withTimeout(bizContent, req)

	bizContentJSON, err := toJSON(bizContent)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to encode payment payload", err)
	}
	// A page payment returns the buyer to the order's own return address when it has one.
	returnURL := p.config.ReturnURL
	if req.ReturnURL != "" {
		returnURL = req.ReturnURL
	}
	params := map[string]string{
		"method":      method,
		"notify_url":  p.config.NotifyURL,
		"return_url":  returnURL,
		"biz_content": bizContentJSON,
	}

	// 生成支付URL
	payURL, err := p.client.BuildPayURL(params, p.privateKey)
	if err != nil {
		return nil, err
	}

	expireAt := expiryOf(req)

	return &payment.CreatePaymentResponse{
		PayURL:      payURL,
		PaymentType: req.PaymentType,
		ExpireAt:    &expireAt,
	}, nil
}

// QueryOrder 查询订单
func (p *Provider) QueryOrder(req *payment.QueryOrderRequest) (*payment.QueryOrderResponse, error) {
	bizContent := map[string]interface{}{}
	if req.OrderNo != "" {
		bizContent["out_trade_no"] = req.OrderNo
	}
	if req.TradeNo != "" {
		bizContent["trade_no"] = req.TradeNo
	}

	bizContentJSON, err := toJSON(bizContent)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to encode query payload", err)
	}
	params := map[string]string{
		"method":      "alipay.trade.query",
		"biz_content": bizContentJSON,
	}

	resp, err := p.client.Execute(params, p.privateKey)
	if err != nil {
		return nil, err
	}

	queryResp, ok := resp.Data["alipay_trade_query_response"].(map[string]interface{})
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid query response")
	}

	if err := alipayRefusal(queryResp); err != nil {
		return nil, err
	}
	responseOrderNo := getString(queryResp, "out_trade_no")
	responseTradeNo := getString(queryResp, "trade_no")
	if responseOrderNo == "" || responseTradeNo == "" || req.OrderNo != "" && responseOrderNo != req.OrderNo || req.TradeNo != "" && responseTradeNo != req.TradeNo {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "query response does not match requested order")
	}

	tradeStatus := getString(queryResp, "trade_status")
	sendPayDate := strings.TrimSpace(getString(queryResp, "send_pay_date"))
	status := parseTradeStatus(tradeStatus)
	if tradeStatus == "TRADE_CLOSED" && sendPayDate != "" {
		// Alipay transitions a paid trade to TRADE_CLOSED once fully refunded, while an
		// unpaid expired trade closes without a send_pay_date.
		status = payment.PaymentStatusRefunded
	}
	amountText := getString(queryResp, "total_amount")
	amountMinor, err := payment.ParseMinorAmount(amountText)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid query amount", err)
	}
	return &payment.QueryOrderResponse{
		OrderNo:     responseOrderNo,
		TradeNo:     responseTradeNo,
		Amount:      float64(amountMinor) / 100,
		Currency:    "CNY",
		AmountMinor: amountMinor,
		Status:      status,
		Disposition: payment.QueryDispositionForStatus(status),
		BuyerID:     getString(queryResp, "buyer_user_id"),
		BuyerName:   getString(queryResp, "buyer_logon_id"),
		PaidAt:      parseTime(sendPayDate),
	}, nil
}

// VerifyNotification 验证回调通知
func (p *Provider) VerifyNotification(rawBody []byte, headers map[string]string) (*payment.PaymentNotification, error) {
	// 解析表单数据
	values, err := url.ParseQuery(string(rawBody))
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to parse notification", err)
	}

	// 验证签名
	sign := values.Get("sign")
	signType := values.Get("sign_type")

	if !p.verifySign(values, sign, signType) {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "signature verification failed")
	}
	// A signed callback still has to be for this app and this seller.
	if values.Get("app_id") != p.config.AppID || p.config.SellerID != "" && values.Get("seller_id") != p.config.SellerID {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "alipay notification merchant identity does not match configuration")
	}
	if notifyTimeRaw := strings.TrimSpace(values.Get("notify_time")); notifyTimeRaw != "" {
		notifyTime := parseTime(notifyTimeRaw)
		if notifyTime == nil {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid alipay notification timestamp")
		}
		nowFn := p.now
		if nowFn == nil {
			nowFn = time.Now
		}
		now := nowFn()
		if now.Sub(*notifyTime) > alipayNotifyMaxAge || notifyTime.Sub(now) > alipayNotifyMaxFutureSkew {
			return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "alipay notification timestamp outside allowed replay window")
		}
	}
	orderNo := strings.TrimSpace(values.Get("out_trade_no"))
	tradeNo := strings.TrimSpace(values.Get("trade_no"))
	if orderNo == "" || tradeNo == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "alipay notification missing order or trade number")
	}

	// 解析通知内容
	amountText := values.Get("total_amount")
	amountMinor, err := payment.ParseMinorAmount(amountText)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid notification amount", err)
	}
	paidAt := parseTime(values.Get("gmt_payment"))
	status := parseTradeStatus(values.Get("trade_status"))

	return &payment.PaymentNotification{
		OrderNo:     orderNo,
		TradeNo:     tradeNo,
		Amount:      float64(amountMinor) / 100,
		Currency:    "CNY",
		AmountMinor: amountMinor,
		Status:      status,
		Disposition: payment.QueryDispositionForStatus(status),
		PaidAt:      paidAt,
		BuyerID:     values.Get("buyer_id"),
		BuyerName:   values.Get("buyer_logon_id"),
	}, nil
}

// Refund 退款
func (p *Provider) Refund(req *payment.RefundRequest) (*payment.RefundResponse, error) {
	_, amountMinor, err := payment.CanonicalRefundAmount(req)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, err.Error())
	}
	bizContent := map[string]interface{}{
		"out_trade_no":   req.OrderNo,
		"refund_amount":  formatMinorAmount(amountMinor),
		"refund_reason":  req.Reason,
		"out_request_no": req.RefundNo,
	}

	bizContentJSON, err := toJSON(bizContent)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to encode refund payload", err)
	}
	params := map[string]string{
		"method":      "alipay.trade.refund",
		"biz_content": bizContentJSON,
	}

	resp, err := p.client.Execute(params, p.privateKey)
	if err != nil {
		return nil, err
	}

	refundResp, ok := resp.Data["alipay_trade_refund_response"].(map[string]interface{})
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid refund response")
	}

	code := getString(refundResp, "code")
	if code != "10000" {
		// A refusal names its cause in sub_code and sub_msg; msg alone only says it failed.
		reason := strings.TrimSpace(getString(refundResp, "sub_code") + "：" + getString(refundResp, "sub_msg"))
		if reason == "：" {
			reason = code + " " + getString(refundResp, "msg")
		}
		return nil, payment.NewPaymentError(payment.ErrCodeRefundFailed, reason)
	}
	if responseOrderNo := getString(refundResp, "out_trade_no"); responseOrderNo == "" || responseOrderNo != req.OrderNo {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "refund response does not match requested order")
	}

	return &payment.RefundResponse{
		RefundNo:      req.RefundNo,
		RefundTradeNo: getString(refundResp, "trade_no"),
		RefundAmount:  float64(amountMinor) / 100,
		Currency:      "CNY",
		AmountMinor:   amountMinor,
		Status:        payment.RefundStatusSuccess,
	}, nil
}

// QueryRefund asks how one refund went by the order and our refund number. Alipay answers a
// refund it made with REFUND_SUCCESS; an answer without that status means the refund did not
// happen, which comes back as ErrCodeOrderNotFound.
func (p *Provider) QueryRefund(req *payment.RefundQueryRequest) (*payment.RefundResponse, error) {
	if req.OrderNo == "" || req.RefundNo == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "order and refund numbers are required to query an alipay refund")
	}
	bizContentJSON, err := toJSON(map[string]interface{}{"out_trade_no": req.OrderNo, "out_request_no": req.RefundNo})
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to encode refund query payload", err)
	}
	resp, err := p.client.Execute(map[string]string{"method": "alipay.trade.fastpay.refund.query", "biz_content": bizContentJSON}, p.privateKey)
	if err != nil {
		return nil, err
	}
	queryResp, ok := resp.Data["alipay_trade_fastpay_refund_query_response"].(map[string]interface{})
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid refund query response")
	}
	if err := alipayRefusal(queryResp); err != nil {
		return nil, err
	}
	if getString(queryResp, "refund_status") != "REFUND_SUCCESS" {
		return nil, payment.NewPaymentError(payment.ErrCodeOrderNotFound, "alipay has no completed refund "+req.RefundNo)
	}
	if getString(queryResp, "out_trade_no") != req.OrderNo || getString(queryResp, "out_request_no") != req.RefundNo {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "refund query response does not match requested refund")
	}
	return &payment.RefundResponse{RefundNo: req.RefundNo, RefundTradeNo: getString(queryResp, "trade_no"), Currency: "CNY", Status: payment.RefundStatusSuccess}, nil
}

// CloseOrder 关闭订单
func (p *Provider) CloseOrder(orderNo string) error {
	bizContent := map[string]interface{}{
		"out_trade_no": orderNo,
	}

	bizContentJSON, err := toJSON(bizContent)
	if err != nil {
		return payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to encode close payload", err)
	}
	params := map[string]string{
		"method":      "alipay.trade.close",
		"biz_content": bizContentJSON,
	}

	resp, err := p.client.Execute(params, p.privateKey)
	if err != nil {
		return err
	}
	closeResp, ok := resp.Data["alipay_trade_close_response"].(map[string]interface{})
	if !ok {
		return payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid close response")
	}
	// A refused close, such as for a trade already paid, must not read as closed.
	return alipayRefusal(closeResp)
}

// verifySign 验证签名
func (p *Provider) verifySign(values url.Values, sign, signType string) bool {
	// 移除 sign 和 sign_type
	delete(values, "sign")
	delete(values, "sign_type")

	// 按字典序排序并拼接
	var keys []string
	for k := range values {
		if values.Get(k) != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	var parts []string
	for _, k := range keys {
		parts = append(parts, k+"="+values.Get(k))
	}
	signStr := strings.Join(parts, "&")

	// Base64 解码签名
	signBytes, err := base64.StdEncoding.DecodeString(sign)
	if err != nil {
		return false
	}

	// RSA-SHA256 验签
	hashed := sha256.Sum256([]byte(signStr))
	err = rsa.VerifyPKCS1v15(p.publicKey, crypto.SHA256, hashed[:], signBytes)
	return err == nil
}

// parsePrivateKey 解析私钥
func parsePrivateKey(pemStr string) (*rsa.PrivateKey, error) {
	// 格式化私钥
	pemStr = strings.TrimSpace(pemStr)
	if !strings.HasPrefix(pemStr, "-----BEGIN") {
		pemStr = "-----BEGIN RSA PRIVATE KEY-----\n" + pemStr + "\n-----END RSA PRIVATE KEY-----"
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

// parsePublicKey 解析公钥
func parsePublicKey(pemStr string) (*rsa.PublicKey, error) {
	pemStr = strings.TrimSpace(pemStr)
	if !strings.HasPrefix(pemStr, "-----BEGIN") {
		pemStr = "-----BEGIN PUBLIC KEY-----\n" + pemStr + "\n-----END PUBLIC KEY-----"
	}

	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, fmt.Errorf("failed to decode PEM block")
	}

	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}

	publicKey, ok := key.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("not an RSA public key")
	}

	return publicKey, nil
}

// parseTradeStatus 解析交易状态
func parseTradeStatus(status string) payment.PaymentStatus {
	switch status {
	case "TRADE_SUCCESS", "TRADE_FINISHED":
		return payment.PaymentStatusPaid
	case "TRADE_CLOSED":
		return payment.PaymentStatusCancelled
	case "WAIT_BUYER_PAY":
		return payment.PaymentStatusPending
	default:
		return payment.PaymentStatusFailed
	}
}

// withTimeout asks Alipay to close the trade at the request's expiry; timeout_express counts in
// whole minutes from now, rounded up.
func withTimeout(bizContent map[string]interface{}, req *payment.CreatePaymentRequest) {
	if req.ExpireAt == nil {
		return
	}
	minutes := int64(math.Ceil(time.Until(*req.ExpireAt).Minutes()))
	if minutes < 1 {
		minutes = 1
	}
	bizContent["timeout_express"] = fmt.Sprintf("%dm", minutes)
}

// expiryOf is when the payment entry stops working: the request's expiry, else fifteen minutes.
func expiryOf(req *payment.CreatePaymentRequest) time.Time {
	if req.ExpireAt != nil {
		return *req.ExpireAt
	}
	return time.Now().Add(15 * time.Minute)
}

// alipayRefusal reads a verified response body: 10000 is success, a trade Alipay does not have is
// ErrCodeOrderNotFound, and every other refusal is a failed request. Only the explicit not-found
// code counts as missing, so a busy system is never taken for an order that does not exist.
func alipayRefusal(body map[string]interface{}) error {
	code := getString(body, "code")
	if code == "10000" {
		return nil
	}
	subCode := getString(body, "sub_code")
	message := fmt.Sprintf("%s %s: %s", code, subCode, getString(body, "sub_msg"))
	if subCode == "ACQ.TRADE_NOT_EXIST" {
		return payment.NewPaymentError(payment.ErrCodeOrderNotFound, message)
	}
	return payment.NewPaymentError(payment.ErrCodeRequestFailed, message)
}

func formatMinorAmount(amountMinor int64) string {
	return fmt.Sprintf("%d.%02d", amountMinor/100, amountMinor%100)
}

// parseTime 解析时间
func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		location = time.FixedZone("CST", 8*60*60)
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, location)
	if err != nil {
		return nil
	}
	return &t
}

// toJSON encodes provider payloads with the standard JSON escaping rules.
func toJSON(v interface{}) (string, error) {
	payload, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

// Sign 对参数进行签名
func (p *Provider) Sign(params map[string]string) string {
	if p == nil || p.privateKey == nil {
		return ""
	}
	// 排序
	var keys []string
	for k := range params {
		if params[k] != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	// 拼接
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	signStr := strings.Join(parts, "&")

	// RSA-SHA256 签名
	hashed := sha256.Sum256([]byte(signStr))
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.privateKey, crypto.SHA256, hashed[:])
	if err != nil {
		return ""
	}

	return base64.StdEncoding.EncodeToString(signature)
}
