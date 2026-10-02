package yungou

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"hexlm/payment"

	"github.com/stretchr/testify/require"
)

func TestSignSortsSkipsEmptyAndAppendsTheKey(t *testing.T) {
	// MD5("a=1&b=2&key=secret") in upper case, computed outside Go to pin the rule.
	require.Equal(t, "9F565CCD686CFA5DC3B06B3A89E4E3AD", Sign(map[string]string{"b": "2", "a": "1", "empty": "", "sign": "old"}, "secret"))
}

func queryServer(t *testing.T, reply string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		params := map[string]string{"out_trade_no": query.Get("out_trade_no"), "mch_id": query.Get("mch_id")}
		if r.URL.Path != "/api/system/order/getPayOrderInfo" || query.Get("sign") != Sign(params, "pay-key") {
			_, _ = w.Write([]byte(`{"code":1,"msg":"签名错误","data":null}`))
			return
		}
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)
	client := New("1500000001", "pay-key")
	client.GatewayURL = server.URL
	return client
}

func TestQueryOrderReadsAPaidOrder(t *testing.T) {
	client := queryServer(t, `{"code":0,"msg":"成功","data":{"orderNo":"Y1","outTradeNo":"pt1","payNo":"4200001","money":"19.90","payStatus":1}}`)
	order, err := client.QueryOrder("pt1")
	require.NoError(t, err)
	require.Equal(t, "4200001", order.TradeNo, "the official transaction number, not the YunGouOS one")
	require.EqualValues(t, 1990, order.AmountMinor)
	require.Equal(t, payment.PaymentStatusPaid, order.Status)
}

func TestQueryOrderReadsRefusalsByTheirWords(t *testing.T) {
	_, err := queryServer(t, `{"code":1,"msg":"订单不存在","data":null}`).QueryOrder("pt-missing")
	require.Equal(t, payment.ErrCodeOrderNotFound, payment.GetErrorCode(err))

	client := queryServer(t, `{}`)
	client.Key = "wrong-key"
	_, err = client.QueryOrder("pt-missing")
	require.Equal(t, payment.ErrCodeSignFailed, payment.GetErrorCode(err))

	_, err = queryServer(t, `{"code":1,"msg":"商户已冻结","data":null}`).QueryOrder("pt1")
	require.Equal(t, payment.ErrCodeRequestFailed, payment.GetErrorCode(err))

	// The live answer for an unknown merchant number: a wrong config, not a missing order.
	_, err = queryServer(t, `{"code":1,"msg":"支付商户不存在","data":null}`).QueryOrder("pt1")
	require.Equal(t, payment.ErrCodeSignFailed, payment.GetErrorCode(err))
}

func formServer(t *testing.T, handle func(path string, form url.Values) string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		_, _ = w.Write([]byte(handle(r.URL.Path, r.PostForm)))
	}))
	t.Cleanup(server.Close)
	client := New("1500000001", "pay-key")
	client.GatewayURL = server.URL
	return client
}

func TestNativePaySignsTheFourFieldsAndReturnsTheLink(t *testing.T) {
	var got url.Values
	client := formServer(t, func(path string, form url.Values) string {
		require.Equal(t, "/api/pay/alipay/nativePay", path)
		got = form
		return `{"code":0,"msg":"成功","data":"https://qr.alipay.com/bax0001"}`
	})
	link, err := client.NativePay(WalletAlipay, "pt1", 1990, "月卡", "https://hexlm.example.com/pay/notify/mc-aaaa-aaaa")
	require.NoError(t, err)
	require.Equal(t, "https://qr.alipay.com/bax0001", link)
	require.Equal(t, "19.90", got.Get("total_fee"), "YunGouOS takes yuan")
	require.Equal(t, Sign(map[string]string{"out_trade_no": "pt1", "total_fee": "19.90", "mch_id": "1500000001", "body": "月卡"}, "pay-key"), got.Get("sign"))
	require.Equal(t, "https://hexlm.example.com/pay/notify/mc-aaaa-aaaa", got.Get("notify_url"))

	_, err = client.NativePay("unionpay", "pt1", 1990, "月卡", "")
	require.Equal(t, payment.ErrCodeChannelNotSupport, payment.GetErrorCode(err))
}

func TestWapPaySignsTheFourFieldsAndSendsTheBuyerBack(t *testing.T) {
	var got url.Values
	client := formServer(t, func(path string, form url.Values) string {
		require.Equal(t, "/api/pay/wxpay/wapPay", path)
		got = form
		return `{"code":0,"msg":"成功","data":"https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=wx1"}`
	})
	page, err := client.WapPay("pt1", 1990, "月卡", "https://hexlm.example.com/pay/notify/mc-aaaa-aaaa", "https://hexlm.example.com/pay/back/t1")
	require.NoError(t, err)
	require.Equal(t, "https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=wx1", page)
	require.Equal(t, Sign(map[string]string{"out_trade_no": "pt1", "total_fee": "19.90", "mch_id": "1500000001", "body": "月卡"}, "pay-key"), got.Get("sign"))
	require.Equal(t, "https://hexlm.example.com/pay/back/t1", got.Get("return_url"))

	_, err = formServer(t, func(string, url.Values) string { return `{"code":1,"msg":"H5支付未开通","data":null}` }).
		WapPay("pt1", 1990, "月卡", "", "")
	require.Equal(t, payment.ErrCodeRequestFailed, payment.GetErrorCode(err))
}

func TestCloseOrderTreatsAMissingOrderAsNothingToClose(t *testing.T) {
	client := formServer(t, func(path string, form url.Values) string {
		require.Equal(t, "/api/pay/wxpay/closeOrder", path)
		if form.Get("out_trade_no") == "pt-missing" {
			return `{"code":1,"msg":"订单不存在","data":null}`
		}
		return `{"code":0,"msg":"成功","data":"SUCCESS"}`
	})
	require.NoError(t, client.CloseOrder(WalletWeChat, "pt1"))
	require.Equal(t, payment.ErrCodeOrderNotFound, payment.GetErrorCode(client.CloseOrder(WalletWeChat, "pt-missing")))
}

func TestRefundOrderSignsTheThreeFieldsAndKeepsYunGouOSRefundNumber(t *testing.T) {
	var got url.Values
	client := formServer(t, func(path string, form url.Values) string {
		require.Equal(t, "/api/pay/wxpay/refundOrder", path)
		got = form
		if form.Get("out_trade_no") == "pt-poor" {
			return `{"code":1,"msg":"商户余额不足","data":null}`
		}
		return `{"code":0,"msg":"成功","data":{"refundNo":"R202610030001","outTradeNo":"pt1","outTradeRefundNo":"rf1","refundStatus":0}}`
	})
	refund, err := client.RefundOrder(WalletWeChat, "pt1", 1990, "rf1", "买错了")
	require.NoError(t, err)
	require.Equal(t, payment.RefundStatusProcessing, refund.Status)
	require.Equal(t, "R202610030001", refund.RefundTradeNo, "the only key RefundResult takes")
	require.Equal(t, "rf1", refund.RefundNo)
	require.Equal(t, "19.90", got.Get("money"))
	require.Equal(t, Sign(map[string]string{"out_trade_no": "pt1", "mch_id": "1500000001", "money": "19.90"}, "pay-key"), got.Get("sign"))
	require.Equal(t, "rf1", got.Get("out_trade_refund_no"))
	require.Equal(t, "买错了", got.Get("refund_desc"))

	_, err = client.RefundOrder(WalletWeChat, "pt-poor", 1990, "rf2", "")
	require.Equal(t, payment.ErrCodeRefundFailed, payment.GetErrorCode(err))
	require.Contains(t, err.Error(), "商户余额不足")
}

func TestRefundResultReadsTheStatusOfThatRefund(t *testing.T) {
	client := formServer(t, func(path string, form url.Values) string {
		require.Equal(t, "/api/pay/alipay/getRefundResult", path)
		require.Equal(t, Sign(map[string]string{"refund_no": form.Get("refund_no"), "mch_id": "1500000001"}, "pay-key"), form.Get("sign"))
		switch form.Get("refund_no") {
		case "R1":
			return `{"code":0,"msg":"成功","data":{"refundNo":"R1","outTradeRefundNo":"rf1","refundStatus":1}}`
		case "R2":
			return `{"code":0,"msg":"成功","data":{"refundNo":"R2","outTradeRefundNo":"rf2","refundStatus":0}}`
		default:
			return `{"code":0,"msg":"成功","data":{"refundNo":"R-OTHER","refundStatus":1}}`
		}
	})
	done, err := client.RefundResult(WalletAlipay, "R1")
	require.NoError(t, err)
	require.Equal(t, payment.RefundStatusSuccess, done.Status)
	waiting, err := client.RefundResult(WalletAlipay, "R2")
	require.NoError(t, err)
	require.Equal(t, payment.RefundStatusProcessing, waiting.Status)
	_, err = client.RefundResult(WalletAlipay, "R3")
	require.Equal(t, payment.ErrCodeResponseInvalid, payment.GetErrorCode(err))
}

func signedNotify(fields map[string]string, key string) url.Values {
	values := url.Values{}
	for name, value := range fields {
		values.Set(name, value)
	}
	signed := map[string]string{}
	for _, name := range notifySignedFields {
		signed[name] = fields[name]
	}
	values.Set("sign", Sign(signed, key))
	return values
}

func TestVerifyNotifyTrustsOnlyTheSignedFields(t *testing.T) {
	client := New("1500000001", "pay-key")
	fields := map[string]string{"code": "1", "orderNo": "Y1", "outTradeNo": "pt1", "payNo": "4200001", "money": "19.90", "mchId": "1500000001"}
	values := signedNotify(fields, "pay-key")
	values.Set("attach", "anything, it is not signed")
	notification, err := client.VerifyNotify(values)
	require.NoError(t, err)
	require.Equal(t, "pt1", notification.OrderNo)
	require.Equal(t, "4200001", notification.TradeNo, "the official transaction number")
	require.EqualValues(t, 1990, notification.AmountMinor)
	require.Equal(t, payment.PaymentStatusPaid, notification.Status)

	tampered := signedNotify(fields, "pay-key")
	tampered.Set("money", "0.01")
	_, err = client.VerifyNotify(tampered)
	require.Equal(t, payment.ErrCodeVerifyFailed, payment.GetErrorCode(err))

	other := map[string]string{"code": "1", "orderNo": "Y1", "outTradeNo": "pt1", "payNo": "4200001", "money": "19.90", "mchId": "1500000009"}
	_, err = client.VerifyNotify(signedNotify(other, "pay-key"))
	require.Equal(t, payment.ErrCodeResponseInvalid, payment.GetErrorCode(err), "signed, but for another merchant number")

	failed := map[string]string{"code": "0", "orderNo": "Y1", "outTradeNo": "pt1", "payNo": "4200001", "money": "19.90", "mchId": "1500000001"}
	notification, err = client.VerifyNotify(signedNotify(failed, "pay-key"))
	require.NoError(t, err)
	require.NotEqual(t, payment.PaymentStatusPaid, notification.Status)
}
