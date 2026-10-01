package alipay

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hexlm/payment"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// TradeBill downloads the trade bill of one day (YYYY-MM-DD, Beijing time). Alipay answers a
// signed, short-lived address of a zip file holding GBK CSVs; the detail file has one line per
// payment or refund. The address must be on an Alipay host.
func (p *Provider) TradeBill(date string) ([]payment.BillRecord, error) {
	bizContent, err := toJSON(map[string]interface{}{"bill_type": "trade", "bill_date": date})
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to encode bill query", err)
	}
	resp, err := p.client.Execute(map[string]string{
		"method":      "alipay.data.dataservice.bill.downloadurl.query",
		"biz_content": bizContent,
	}, p.privateKey)
	if err != nil {
		return nil, err
	}
	answer, ok := resp.Data["alipay_data_dataservice_bill_downloadurl_query_response"].(map[string]interface{})
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "invalid bill query response")
	}
	if strings.Contains(strings.ToLower(getString(answer, "sub_code")), "bill_not_exist") {
		return nil, payment.NewPaymentError(payment.ErrCodeBillNotExist, getString(answer, "sub_code")+": "+getString(answer, "sub_msg"))
	}
	if err := alipayRefusal(answer); err != nil {
		return nil, err
	}
	address, err := url.Parse(getString(answer, "bill_download_url"))
	if err != nil || !p.billHostAllowed(address) {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill download address is not on an Alipay host")
	}
	download, err := (&http.Client{Timeout: 60 * time.Second}).Get(address.String())
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "bill download failed", err)
	}
	body, err := payment.ReadBillBody(download)
	if err != nil {
		return nil, err
	}
	return parseBillZip(body)
}

// billHostAllowed accepts HTTPS Alipay hosts, and the gateway's own host so tests can serve
// the file next to the gateway.
func (p *Provider) billHostAllowed(address *url.URL) bool {
	host := strings.ToLower(address.Hostname())
	if address.Scheme == "https" && (host == "alipay.com" || strings.HasSuffix(host, ".alipay.com")) {
		return true
	}
	gateway, err := url.Parse(p.client.gatewayURL)
	return err == nil && gateway.Host == address.Host && gateway.Scheme == address.Scheme
}

// parseBillZip finds the detail CSV in the bill zip: the one whose name does not carry 汇总.
// Names and contents are GBK.
func parseBillZip(raw []byte) ([]payment.BillRecord, error) {
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill file is not a zip", err)
	}
	for _, file := range archive.File {
		name := file.Name
		if file.NonUTF8 {
			if decoded, err := simplifiedchinese.GBK.NewDecoder().String(name); err == nil {
				name = decoded
			}
		}
		if !strings.HasSuffix(strings.ToLower(name), ".csv") || strings.Contains(name, "汇总") {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill zip entry cannot be opened", err)
		}
		content, err := io.ReadAll(io.LimitReader(simplifiedchinese.GBK.NewDecoder().Reader(reader), payment.MaxBillBytes))
		_ = reader.Close()
		if err != nil {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill detail cannot be decoded", err)
		}
		return parseBillDetail(content)
	}
	return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill zip has no detail file")
}

// parseBillDetail reads the detail CSV: lines starting with # are notes, the first other line
// is the header, values carry padding. 交易 lines are payments and 退款 lines refunds.
func parseBillDetail(content []byte) ([]payment.BillRecord, error) {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil, nil
	}
	reader := csv.NewReader(strings.NewReader(strings.Join(lines, "\n")))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill detail is not CSV", err)
	}
	column := map[string]int{}
	for i, name := range rows[0] {
		name = strings.TrimSpace(name)
		for _, prefix := range []string{"支付宝交易号", "商户订单号", "业务类型", "完成时间", "订单金额", "退款批次号"} {
			if strings.HasPrefix(name, prefix) {
				column[prefix] = i
			}
		}
	}
	for _, name := range []string{"支付宝交易号", "商户订单号", "业务类型", "订单金额"} {
		if _, ok := column[name]; !ok {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill header lacks "+name)
		}
	}
	location, _ := time.LoadLocation("Asia/Shanghai")
	if location == nil {
		location = time.FixedZone("CST", 8*3600)
	}
	var records []payment.BillRecord
	for _, row := range rows[1:] {
		value := func(name string) string {
			index, ok := column[name]
			if !ok || index >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[index])
		}
		record := payment.BillRecord{OutTradeNo: value("商户订单号"), TradeNo: value("支付宝交易号")}
		switch value("业务类型") {
		case "交易":
			record.Kind = payment.BillPayment
		case "退款":
			record.Kind = payment.BillRefund
			if refundNo := value("退款批次号"); refundNo != "" {
				record.TradeNo = refundNo
			}
		default:
			continue
		}
		amount, err := payment.ParseMinorAmount(strings.TrimPrefix(value("订单金额"), "-"))
		if err != nil {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill amount is invalid", err)
		}
		record.AmountMinor = amount
		if record.OutTradeNo == "" || record.TradeNo == "" {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill line lacks an order or transaction number")
		}
		if at, err := time.ParseInLocation("2006-01-02 15:04:05", value("完成时间"), location); err == nil {
			record.At = &at
		}
		records = append(records, record)
	}
	return records, nil
}
