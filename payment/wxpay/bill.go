package wxpay

import (
	"bytes"
	"crypto/sha1" // #nosec G505 -- WeChat Pay states the bill digest as SHA1
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hexlm/payment"
)

// TradeBill downloads the trade bill of one day (YYYY-MM-DD, Beijing time) with payments and
// refunds. The bill address comes in a signed answer and must point back at the gateway; the
// file itself is not signed, so its SHA1 digest from that answer is checked instead.
func (p *Provider) TradeBill(date string) ([]payment.BillRecord, error) {
	answer, err := p.doRequest(http.MethodGet, "/v3/bill/tradebill?bill_date="+url.QueryEscape(date)+"&bill_type=ALL", nil)
	if err != nil {
		return nil, err
	}
	downloadURL := getString(answer, "download_url")
	if !strings.HasPrefix(downloadURL, p.gatewayURL+"/") {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill download address is not on the WeChat Pay gateway")
	}
	if hashType := getString(answer, "hash_type"); !strings.EqualFold(hashType, "SHA1") {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill digest type "+hashType+" is not supported")
	}
	body, err := p.download(downloadURL)
	if err != nil {
		return nil, err
	}
	digest := sha1.Sum(body) // #nosec G401 -- checks the digest WeChat Pay states, not a security boundary of ours
	if !strings.EqualFold(hex.EncodeToString(digest[:]), getString(answer, "hash_value")) {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill file does not match its digest")
	}
	return parseTradeBill(body)
}

// download fetches a bill file with a signed GET; the signature covers the path and query.
func (p *Provider) download(downloadURL string) ([]byte, error) {
	parsed, err := url.Parse(downloadURL)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill download address is invalid", err)
	}
	authorization, err := p.authorization(http.MethodGet, parsed.RequestURI(), fmt.Sprintf("%d", time.Now().Unix()), generateNonce(), "")
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "failed to create bill request", err)
	}
	req.Header.Set("Authorization", authorization)
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "bill download failed", err)
	}
	return payment.ReadBillBody(resp)
}

// parseTradeBill reads the CSV bill: a header line, one line per trade with every value
// prefixed by a backtick, then a summary that starts with 总交易单数. Columns are found by
// name. SUCCESS lines are payments, REFUND lines are refunds; other states move no money.
func parseTradeBill(raw []byte) ([]payment.BillRecord, error) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill file is not CSV", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	column := map[string]int{}
	for i, name := range rows[0] {
		column[strings.TrimSpace(name)] = i
	}
	for _, name := range []string{"交易时间", "微信订单号", "商户订单号", "交易状态", "微信退款单号", "退款金额"} {
		if _, ok := column[name]; !ok {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill header lacks "+name)
		}
	}
	amountColumn, ok := column["订单金额"]
	if !ok {
		if amountColumn, ok = column["应结订单金额"]; !ok {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill header lacks the order amount")
		}
	}
	location, _ := time.LoadLocation("Asia/Shanghai")
	if location == nil {
		location = time.FixedZone("CST", 8*3600)
	}
	var records []payment.BillRecord
	for _, row := range rows[1:] {
		if len(row) > 0 && strings.HasPrefix(strings.TrimSpace(row[0]), "总") {
			break
		}
		value := func(index int) string {
			if index >= len(row) {
				return ""
			}
			return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(row[index]), "`"))
		}
		var record payment.BillRecord
		switch value(column["交易状态"]) {
		case "SUCCESS":
			record = payment.BillRecord{Kind: payment.BillPayment, TradeNo: value(column["微信订单号"])}
			record.AmountMinor, err = payment.ParseMinorAmount(value(amountColumn))
		case "REFUND":
			record = payment.BillRecord{Kind: payment.BillRefund, TradeNo: value(column["微信退款单号"])}
			record.AmountMinor, err = payment.ParseMinorAmount(value(column["退款金额"]))
		default:
			continue
		}
		if err != nil {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill amount is invalid", err)
		}
		record.OutTradeNo = value(column["商户订单号"])
		if record.OutTradeNo == "" || record.TradeNo == "" {
			return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "bill line lacks an order or transaction number")
		}
		if at, err := time.ParseInLocation("2006-01-02 15:04:05", value(column["交易时间"]), location); err == nil {
			record.At = &at
		}
		records = append(records, record)
	}
	return records, nil
}
