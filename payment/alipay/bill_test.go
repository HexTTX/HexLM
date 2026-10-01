package alipay

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hexlm/payment"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/simplifiedchinese"
)

var billDetailHeader = strings.Split("支付宝交易号,商户订单号,业务类型,商品名称,创建时间,完成时间,门店编号,门店名称,操作员,终端号,"+
	"对方账户,订单金额（元）,商家实收（元）,支付宝红包（元）,集分宝（元）,支付宝优惠（元）,商家优惠（元）,券核销金额（元）,券名称,"+
	"商家红包消费金额（元）,卡消费金额（元）,退款批次号/请求号,服务费（元）,分润（元）,备注", ",")

func billDetailLine(values map[string]string) string {
	cells := make([]string, len(billDetailHeader))
	for i, name := range billDetailHeader {
		cells[i] = values[name] + "\t"
	}
	return strings.Join(cells, ",")
}

// sampleBillZip builds the zip Alipay hands out: GBK names and GBK CSVs, a detail file and a
// summary file.
func sampleBillZip(t *testing.T) []byte {
	t.Helper()
	detail := strings.Join([]string{
		"#支付宝业务明细查询",
		"#账号：[20880000000000010156]",
		"#-----------------------------------------业务明细列表----------------------------------------",
		strings.Join(billDetailHeader, ","),
		billDetailLine(map[string]string{"支付宝交易号": "2026100122001400001", "商户订单号": "ptPaid", "业务类型": "交易",
			"完成时间": "2026-10-01 12:00:00", "订单金额（元）": "29.90", "商家实收（元）": "29.90"}),
		billDetailLine(map[string]string{"支付宝交易号": "2026100122001400002", "商户订单号": "ptBack", "业务类型": "退款",
			"完成时间": "2026-10-01 13:00:00", "订单金额（元）": "-10.00", "退款批次号/请求号": "ptBack-rf1"}),
		"#-----------------------------------------业务明细列表结束------------------------------------",
		"#交易合计：1笔，退款合计：1笔",
	}, "\r\n")
	gbk := func(text string) string {
		encoded, err := simplifiedchinese.GBK.NewEncoder().String(text)
		require.NoError(t, err)
		return encoded
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, content := range map[string]string{
		"20880000000000010156_20261001_业务明细(汇总).csv": "#汇总\r\n",
		"20880000000000010156_20261001_业务明细.csv":     detail,
	} {
		writer, err := archive.CreateHeader(&zip.FileHeader{Name: gbk(name), NonUTF8: true, Method: zip.Deflate})
		require.NoError(t, err)
		_, err = writer.Write([]byte(gbk(content)))
		require.NoError(t, err)
	}
	require.NoError(t, archive.Close())
	return buffer.Bytes()
}

func TestTradeBillReadsTheDetailFileOfTheZip(t *testing.T) {
	privatePEM, publicPEM, privateKey, _ := generateAlipayTestKeys(t)
	provider, err := New(&payment.AlipayConfig{AppID: "alipay-app", PrivateKey: privatePEM, PublicKey: publicPEM})
	require.NoError(t, err)
	file := sampleBillZip(t)
	var answer string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bill.zip" {
			_, _ = w.Write(file)
			return
		}
		body := answer
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(signedAlipayResponse("alipay_data_dataservice_bill_downloadurl_query_response", []byte(body),
			signAlipayResponse(t, []byte(body), privateKey), "RSA2")))
	}))
	t.Cleanup(server.Close)
	alipay := provider.(*Provider)
	alipay.client.gatewayURL = server.URL

	answer = `{"code":"10000","msg":"Success","bill_download_url":"` + server.URL + `/bill.zip"}`
	records, err := alipay.TradeBill("2026-10-01")
	require.NoError(t, err)
	require.Len(t, records, 2)
	require.Equal(t, payment.BillRecord{Kind: payment.BillPayment, OutTradeNo: "ptPaid", TradeNo: "2026100122001400001", AmountMinor: 2990, At: records[0].At}, records[0])
	require.Equal(t, "2026-10-01T12:00:00+08:00", records[0].At.Format("2006-01-02T15:04:05-07:00"))
	require.Equal(t, payment.BillRecord{Kind: payment.BillRefund, OutTradeNo: "ptBack", TradeNo: "ptBack-rf1", AmountMinor: 1000, At: records[1].At}, records[1])

	answer = `{"code":"40004","msg":"Business Failed","sub_code":"isp.bill_not_exist","sub_msg":"账单不存在"}`
	_, err = alipay.TradeBill("2026-09-30")
	requirePaymentErrorCode(t, err, payment.ErrCodeBillNotExist)

	answer = `{"code":"10000","msg":"Success","bill_download_url":"http://elsewhere.example/bill.zip"}`
	_, err = alipay.TradeBill("2026-09-29")
	requirePaymentErrorCode(t, err, payment.ErrCodeResponseInvalid)

	answer = `{"code":"20000","msg":"Service Currently Unavailable","sub_code":"isp.unknow-error","sub_msg":"系统繁忙"}`
	_, err = alipay.TradeBill("2026-09-28")
	requirePaymentErrorCode(t, err, payment.ErrCodeRequestFailed)
}
