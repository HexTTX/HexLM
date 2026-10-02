// Package yungou talks to YunGouOS, the aggregator that settles WeChat Pay and Alipay payments
// straight into the owner's own merchant numbers. Each wallet has its own merchant number and
// pay key; requests and callbacks are signed with that key.
package yungou

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"hexlm/payment"
)

// GatewayURL is the YunGouOS API host.
const GatewayURL = "https://api.pay.yungouos.com"

// maxAnswerBytes caps how much of an answer is read.
const maxAnswerBytes = 1 << 20

// Client calls YunGouOS for one merchant number.
type Client struct {
	MchID string
	Key   string
	// GatewayURL defaults to the YunGouOS host; tests point it at a local server.
	GatewayURL string
	HTTP       *http.Client
}

// New returns a client for one merchant number and its pay key.
func New(mchID, key string) *Client {
	return &Client{MchID: mchID, Key: key, GatewayURL: GatewayURL, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Sign is the YunGouOS signature: non-empty parameters sorted by name and joined as name=value
// with &, then &key=<pay key>, hashed with MD5 and written in upper case hex.
func Sign(params map[string]string, key string) string {
	names := make([]string, 0, len(params))
	for name, value := range params {
		if name != "sign" && value != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+params[name])
	}
	sum := md5.Sum([]byte(strings.Join(parts, "&") + "&key=" + key)) // #nosec G401 -- the YunGouOS protocol signs with MD5
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// Wallet paths: YunGouOS serves each wallet under its own path segment.
const (
	WalletWeChat = "wxpay"
	WalletAlipay = "alipay"
)

// NativePay opens a scan-to-pay order for one wallet and returns the payment link to show as a
// QR code. The amount is fen; YunGouOS takes yuan with two decimals.
func (c *Client) NativePay(wallet, outTradeNo string, amountMinor int64, subject, notifyURL string) (string, error) {
	if wallet != WalletWeChat && wallet != WalletAlipay {
		return "", payment.NewPaymentError(payment.ErrCodeChannelNotSupport, "unknown YunGouOS wallet: "+wallet)
	}
	if amountMinor <= 0 {
		return "", payment.NewPaymentError(payment.ErrCodeRequestFailed, "amount must be positive")
	}
	params := map[string]string{
		"out_trade_no": outTradeNo, "total_fee": fmt.Sprintf("%d.%02d", amountMinor/100, amountMinor%100),
		"mch_id": c.MchID, "body": subject,
	}
	params["sign"] = Sign(params, c.Key)
	// type 1 asks for the native payment link rather than a hosted QR image; the notify URL is
	// sent but, like the type, is not part of the signature.
	params["type"], params["notify_url"] = "1", notifyURL
	var reply answer
	if err := c.post("/api/pay/"+wallet+"/nativePay", params, &reply); err != nil {
		return "", err
	}
	if reply.Code != 0 {
		return "", answerError(reply.Msg)
	}
	var link string
	if err := json.Unmarshal(reply.Data, &link); err != nil || link == "" {
		return "", payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS gave no payment link")
	}
	return link, nil
}

// WapPay opens a WeChat Pay order for a phone browser outside WeChat and returns the page that
// hands the buyer to the WeChat app; returnURL is where WeChat sends the buyer afterwards. The
// signed fields are the same four as NativePay. Not yet tried against a real merchant number.
func (c *Client) WapPay(outTradeNo string, amountMinor int64, subject, notifyURL, returnURL string) (string, error) {
	if amountMinor <= 0 {
		return "", payment.NewPaymentError(payment.ErrCodeRequestFailed, "amount must be positive")
	}
	params := map[string]string{
		"out_trade_no": outTradeNo, "total_fee": fmt.Sprintf("%d.%02d", amountMinor/100, amountMinor%100),
		"mch_id": c.MchID, "body": subject,
	}
	params["sign"] = Sign(params, c.Key)
	params["notify_url"], params["return_url"] = notifyURL, returnURL
	var reply answer
	if err := c.post("/api/pay/"+WalletWeChat+"/wapPay", params, &reply); err != nil {
		return "", err
	}
	if reply.Code != 0 {
		return "", answerError(reply.Msg)
	}
	var link string
	if err := json.Unmarshal(reply.Data, &link); err != nil || link == "" {
		return "", payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS gave no payment page")
	}
	return link, nil
}

// CloseOrder closes an unpaid order of one wallet. An order YunGouOS does not have comes back as
// ErrCodeOrderNotFound, which means there is nothing to close.
func (c *Client) CloseOrder(wallet, outTradeNo string) error {
	if wallet != WalletWeChat && wallet != WalletAlipay {
		return payment.NewPaymentError(payment.ErrCodeChannelNotSupport, "unknown YunGouOS wallet: "+wallet)
	}
	params := map[string]string{"out_trade_no": outTradeNo, "mch_id": c.MchID}
	params["sign"] = Sign(params, c.Key)
	var reply answer
	if err := c.post("/api/pay/"+wallet+"/closeOrder", params, &reply); err != nil {
		return err
	}
	if reply.Code != 0 {
		return answerError(reply.Msg)
	}
	return nil
}

// notifySignedFields are the callback fields YunGouOS signs; nothing else in a callback is trusted.
var notifySignedFields = []string{"code", "orderNo", "outTradeNo", "payNo", "money", "mchId"}

// VerifyNotify checks a payment callback: the signature over the signed fields and the merchant
// number. TradeNo is the official WeChat Pay or Alipay transaction number, so reconciliation
// against the official bill lines up; code 1 is a successful payment.
func (c *Client) VerifyNotify(values url.Values) (*payment.PaymentNotification, error) {
	signed := make(map[string]string, len(notifySignedFields))
	for _, name := range notifySignedFields {
		signed[name] = values.Get(name)
	}
	sign := values.Get("sign")
	if sign == "" || !signMatches(sign, Sign(signed, c.Key)) {
		return nil, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "YunGouOS callback signature does not match")
	}
	if signed["mchId"] != c.MchID {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS callback is for another merchant number")
	}
	amountMinor, err := payment.ParseMinorAmount(signed["money"])
	if err != nil || signed["outTradeNo"] == "" || signed["payNo"] == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS callback payment facts are incomplete")
	}
	status := payment.PaymentStatusFailed
	if signed["code"] == "1" {
		status = payment.PaymentStatusPaid
	}
	return &payment.PaymentNotification{
		OrderNo: signed["outTradeNo"], TradeNo: signed["payNo"], Currency: "CNY", AmountMinor: amountMinor,
		Amount: float64(amountMinor) / 100, Status: status, Disposition: payment.QueryDispositionForStatus(status),
		Extra: map[string]interface{}{"yungou_order_no": signed["orderNo"]},
	}, nil
}

func signMatches(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(strings.ToUpper(a)), []byte(b)) == 1
}

// answer is the envelope of every YunGouOS response; code 0 is success.
type answer struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// QueryOrder looks an order up by our order number. YunGouOS does not sign its answers, so an
// answer proves only that it accepted our signature. It says an order is missing in words only;
// any message about the order not existing comes back as ErrCodeOrderNotFound.
func (c *Client) QueryOrder(outTradeNo string) (*payment.QueryOrderResponse, error) {
	params := map[string]string{"out_trade_no": outTradeNo, "mch_id": c.MchID}
	params["sign"] = Sign(params, c.Key)
	query := url.Values{}
	for name, value := range params {
		query.Set(name, value)
	}
	var reply answer
	if err := c.get("/api/system/order/getPayOrderInfo", query, &reply); err != nil {
		return nil, err
	}
	if reply.Code != 0 {
		return nil, answerError(reply.Msg)
	}
	var order struct {
		OrderNo    string `json:"orderNo"`
		OutTradeNo string `json:"outTradeNo"`
		PayNo      string `json:"payNo"`
		Money      string `json:"money"`
		PayStatus  int    `json:"payStatus"`
	}
	if err := json.Unmarshal(reply.Data, &order); err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS order answer is unreadable", err)
	}
	amountMinor, err := payment.ParseMinorAmount(order.Money)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS order amount is invalid", err)
	}
	status := payment.PaymentStatusPending
	if order.PayStatus == 1 {
		status = payment.PaymentStatusPaid
	}
	return &payment.QueryOrderResponse{
		OrderNo: order.OutTradeNo, TradeNo: order.PayNo, Currency: "CNY", AmountMinor: amountMinor,
		Amount: float64(amountMinor) / 100, Status: status, Disposition: payment.QueryDispositionForStatus(status),
	}, nil
}

// refundAnswer is the part of a refund or refund-result answer HexLM reads. refundStatus is 0
// while YunGouOS still works on it and 1 once the money went back.
type refundAnswer struct {
	RefundNo         string `json:"refundNo"`
	OutTradeNo       string `json:"outTradeNo"`
	OutTradeRefundNo string `json:"outTradeRefundNo"`
	RefundStatus     int    `json:"refundStatus"`
}

func (a refundAnswer) response() *payment.RefundResponse {
	status := payment.RefundStatusProcessing
	if a.RefundStatus == 1 {
		status = payment.RefundStatusSuccess
	}
	return &payment.RefundResponse{RefundNo: a.OutTradeRefundNo, RefundTradeNo: a.RefundNo, Currency: "CNY", Status: status}
}

// RefundOrder refunds a paid order of one wallet in full. Only the order number, the merchant
// number and the amount are signed; our refund number and the reason ride along unsigned. A
// refusal comes back as ErrCodeRefundFailed with YunGouOS's own words, and YunGouOS's refund number
// in the answer is the only key a later RefundResult accepts.
func (c *Client) RefundOrder(wallet, outTradeNo string, amountMinor int64, outRefundNo, reason string) (*payment.RefundResponse, error) {
	if wallet != WalletWeChat && wallet != WalletAlipay {
		return nil, payment.NewPaymentError(payment.ErrCodeChannelNotSupport, "unknown YunGouOS wallet: "+wallet)
	}
	if amountMinor <= 0 {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "refund amount must be positive")
	}
	params := map[string]string{"out_trade_no": outTradeNo, "mch_id": c.MchID, "money": fmt.Sprintf("%d.%02d", amountMinor/100, amountMinor%100)}
	params["sign"] = Sign(params, c.Key)
	params["out_trade_refund_no"], params["refund_desc"] = outRefundNo, reason
	var reply answer
	if err := c.post("/api/pay/"+wallet+"/refundOrder", params, &reply); err != nil {
		return nil, err
	}
	if reply.Code != 0 {
		return nil, payment.NewPaymentError(payment.ErrCodeRefundFailed, reply.Msg)
	}
	var refund refundAnswer
	if err := json.Unmarshal(reply.Data, &refund); err != nil || refund.RefundNo == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS refund answer has no refund number")
	}
	if refund.OutTradeNo != "" && refund.OutTradeNo != outTradeNo {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS refund answer is for another order")
	}
	out := refund.response()
	out.RefundNo = outRefundNo
	return out, nil
}

// RefundResult asks how a refund went by YunGouOS's own refund number.
func (c *Client) RefundResult(wallet, refundNo string) (*payment.RefundResponse, error) {
	if wallet != WalletWeChat && wallet != WalletAlipay {
		return nil, payment.NewPaymentError(payment.ErrCodeChannelNotSupport, "unknown YunGouOS wallet: "+wallet)
	}
	params := map[string]string{"refund_no": refundNo, "mch_id": c.MchID}
	params["sign"] = Sign(params, c.Key)
	var reply answer
	if err := c.post("/api/pay/"+wallet+"/getRefundResult", params, &reply); err != nil {
		return nil, err
	}
	if reply.Code != 0 {
		return nil, answerError(reply.Msg)
	}
	var refund refundAnswer
	if err := json.Unmarshal(reply.Data, &refund); err != nil || refund.RefundNo != refundNo {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS refund result does not match the refund asked about")
	}
	return refund.response(), nil
}

// answerError reads a refusal: YunGouOS has no error codes, only messages. An unknown merchant
// number ("支付商户不存在") is a wrong config, not a missing order; only a message about the
// order itself counts as one. The exact wording for a missing order is to be confirmed against
// a real merchant number before launch.
func answerError(message string) error {
	missing := strings.Contains(message, "不存在") || strings.Contains(message, "未找到") ||
		strings.Contains(message, "查询不到") || strings.Contains(message, "未查询到")
	switch {
	case strings.Contains(message, "商户") && missing, strings.Contains(message, "签名"), strings.Contains(message, "密钥"):
		return payment.NewPaymentError(payment.ErrCodeSignFailed, message)
	case strings.Contains(message, "订单") && missing:
		return payment.NewPaymentError(payment.ErrCodeOrderNotFound, message)
	default:
		return payment.NewPaymentError(payment.ErrCodeRequestFailed, message)
	}
}

func (c *Client) get(path string, query url.Values, out *answer) error {
	request, err := http.NewRequest(http.MethodGet, c.GatewayURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return payment.NewPaymentError(payment.ErrCodeRequestFailed, "failed to build YunGouOS request", err)
	}
	return c.do(request, out)
}

func (c *Client) post(path string, params map[string]string, out *answer) error {
	form := url.Values{}
	for name, value := range params {
		if value != "" {
			form.Set(name, value)
		}
	}
	request, err := http.NewRequest(http.MethodPost, c.GatewayURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return payment.NewPaymentError(payment.ErrCodeRequestFailed, "failed to build YunGouOS request", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(request, out)
}

func (c *Client) do(request *http.Request, out *answer) error {
	response, err := c.HTTP.Do(request)
	if err != nil {
		return payment.NewPaymentError(payment.ErrCodeRequestFailed, "YunGouOS request failed", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	if err != nil {
		return payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to read YunGouOS answer", err)
	}
	if response.StatusCode != http.StatusOK {
		return payment.NewPaymentError(payment.ErrCodeRequestFailed, fmt.Sprintf("YunGouOS answered HTTP %d", response.StatusCode))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS answer is not JSON", err)
	}
	return nil
}
