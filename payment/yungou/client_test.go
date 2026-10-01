package yungou

import (
	"net/http"
	"net/http/httptest"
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
