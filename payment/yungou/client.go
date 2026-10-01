// Package yungou talks to YunGouOS, the aggregator that settles WeChat Pay and Alipay payments
// straight into the owner's own merchant numbers. Each wallet has its own merchant number and
// pay key; requests and callbacks are signed with that key.
package yungou

import (
	"crypto/md5"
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
