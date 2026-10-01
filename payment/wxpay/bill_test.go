package wxpay

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" // #nosec G505 -- the bill digest WeChat Pay states is SHA1
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hexlm/payment"

	"github.com/stretchr/testify/require"
)

var tradeBillHeader = strings.Split("交易时间,公众账号ID,商户号,特约商户号,设备号,微信订单号,商户订单号,用户标识,交易类型,交易状态,"+
	"付款银行,货币种类,应结订单金额,代金券金额,微信退款单号,商户退款单号,退款金额,充值券退款金额,退款类型,退款状态,商品名称,"+
	"商户数据包,手续费,费率,订单金额,申请退款金额,费率备注", ",")

func tradeBillLine(values map[string]string) string {
	cells := make([]string, len(tradeBillHeader))
	for i, name := range tradeBillHeader {
		cells[i] = "`" + values[name]
	}
	return strings.Join(cells, ",")
}

func sampleTradeBill() string {
	return strings.Join([]string{
		strings.Join(tradeBillHeader, ","),
		tradeBillLine(map[string]string{"交易时间": "2026-10-01 12:00:00", "微信订单号": "4200001", "商户订单号": "ptPaid",
			"交易状态": "SUCCESS", "应结订单金额": "29.90", "订单金额": "29.90", "退款金额": "0.00"}),
		tradeBillLine(map[string]string{"交易时间": "2026-10-01 13:00:00", "微信订单号": "4200002", "商户订单号": "ptBack",
			"交易状态": "REFUND", "微信退款单号": "50300001", "退款金额": "10.00", "订单金额": "10.00"}),
		tradeBillLine(map[string]string{"交易时间": "2026-10-01 14:00:00", "微信订单号": "4200003", "商户订单号": "ptVoid",
			"交易状态": "REVOKED", "订单金额": "5.00", "退款金额": "0.00"}),
		"总交易单数,应结订单总金额,退款总金额,充值券退款总金额,手续费总金额,订单总金额,申请退款总金额",
		"`3,`29.90,`10.00,`0.00,`0.18000,`44.90,`10.00",
	}, "\r\n") + "\r\n"
}

// billProvider serves bills from a gateway that signs its answers like WeChat Pay does.
func billProvider(t *testing.T, answer func(base, date string) (int, string)) *Provider {
	t.Helper()
	merchantKey, _ := generateWxpayTestKey(t)
	wechatKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&wechatKey.PublicKey)
	require.NoError(t, err)
	var base string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Contains(t, r.Header.Get("Authorization"), "WECHATPAY2-SHA256-RSA2048", "every bill request is signed")
		if r.URL.Path == "/v3/billdownload/file" {
			_, _ = w.Write([]byte(sampleTradeBill()))
			return
		}
		require.Equal(t, "ALL", r.URL.Query().Get("bill_type"))
		status, body := answer(base, r.URL.Query().Get("bill_date"))
		w.Header().Set("Wechatpay-Timestamp", "1760000000")
		w.Header().Set("Wechatpay-Nonce", "response-nonce")
		w.Header().Set("Wechatpay-Serial", pubKeyTestID)
		w.Header().Set("Wechatpay-Signature", signWechatResponse(t, "1760000000", "response-nonce", []byte(body), wechatKey, false))
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	base = server.URL
	provider, err := New(&payment.WxpayConfig{
		AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012",
		PrivateKey: merchantKey, SerialNo: "merchant-serial",
		PublicKeyID: pubKeyTestID, PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})),
	})
	require.NoError(t, err)
	wx := provider.(*Provider)
	wx.gatewayURL = server.URL
	return wx
}

func TestTradeBillReadsPaymentsAndRefundsAndChecksTheDigest(t *testing.T) {
	digest := sha1.Sum([]byte(sampleTradeBill())) // #nosec G401 -- mirrors the digest WeChat Pay states
	provider := billProvider(t, func(base, date string) (int, string) {
		switch date {
		case "2026-09-30":
			return http.StatusBadRequest, `{"code":"NO_STATEMENT_EXIST","message":"账单文件不存在"}`
		case "2026-09-29":
			return http.StatusOK, `{"download_url":"` + base + `/v3/billdownload/file?token=T","hash_type":"SHA1","hash_value":"00"}`
		case "2026-09-28":
			return http.StatusOK, `{"download_url":"https://elsewhere.example/v3/billdownload/file","hash_type":"SHA1","hash_value":"00"}`
		}
		return http.StatusOK, `{"download_url":"` + base + `/v3/billdownload/file?token=T","hash_type":"SHA1","hash_value":"` + hex.EncodeToString(digest[:]) + `"}`
	})

	records, err := provider.TradeBill("2026-10-01")
	require.NoError(t, err)
	require.Len(t, records, 2, "a revoked trade moves no money")
	require.Equal(t, payment.BillRecord{Kind: payment.BillPayment, OutTradeNo: "ptPaid", TradeNo: "4200001", AmountMinor: 2990, At: records[0].At}, records[0])
	require.Equal(t, "2026-10-01T12:00:00+08:00", records[0].At.Format("2006-01-02T15:04:05-07:00"))
	require.Equal(t, payment.BillRefund, records[1].Kind)
	require.Equal(t, "50300001", records[1].TradeNo, "a refund line is keyed by the refund number")
	require.EqualValues(t, 1000, records[1].AmountMinor)

	_, err = provider.TradeBill("2026-09-30")
	requirePaymentErrorCode(t, err, payment.ErrCodeBillNotExist)
	_, err = provider.TradeBill("2026-09-29")
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)
	_, err = provider.TradeBill("2026-09-28")
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)
}
