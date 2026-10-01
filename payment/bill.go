package payment

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

// BillKind tells a payment line from a refund line in a channel's daily trade bill.
type BillKind string

const (
	BillPayment BillKind = "Payment"
	BillRefund  BillKind = "Refund"
)

// MaxBillBytes bounds a downloaded bill file; a day of one merchant number is far smaller.
const MaxBillBytes = 64 << 20

// BillRecord is one line of a channel's daily trade bill. OutTradeNo is our order number;
// TradeNo is the channel's transaction number on a payment line and its refund number on a
// refund line. AmountMinor is the order amount in fen on a payment line and the refunded amount
// on a refund line.
type BillRecord struct {
	Kind        BillKind
	OutTradeNo  string
	TradeNo     string
	AmountMinor int64
	At          *time.Time
}

// BillSource is implemented by the providers that can hand over a daily trade bill. A day
// without trades comes back as ErrCodeBillNotExist.
type BillSource interface {
	TradeBill(date string) ([]BillRecord, error)
}

// ReadBillBody reads a bill download answer, refusing anything other than 200 and anything
// larger than MaxBillBytes.
func ReadBillBody(resp *http.Response) ([]byte, error) {
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, NewPaymentError(ErrCodeRequestFailed, fmt.Sprintf("bill download answered HTTP %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBillBytes+1))
	if err != nil {
		return nil, NewPaymentError(ErrCodeRequestFailed, "bill download was cut off", err)
	}
	if len(body) > MaxBillBytes {
		return nil, NewPaymentError(ErrCodeResponseInvalid, "bill file is larger than expected")
	}
	return body, nil
}
