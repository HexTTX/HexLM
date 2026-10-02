package models

import "time"

// Refund ask states. Pending waits for the owner; Refunding was sent to the channel and waits for
// its answer; Failed was turned down by the channel or could not be followed up and waits for a
// person; Refunded and Rejected are final. Only a refund the channel confirms moves the purchase.
const (
	RefundAskPending   = "Pending"
	RefundAskRejected  = "Rejected"
	RefundAskRefunding = "Refunding"
	RefundAskRefunded  = "Refunded"
	RefundAskFailed    = "Failed"
)

// Where a refund ask came from: the buyer on the store order page, the owner on the refund page,
// or a payment case the owner refunded from.
const (
	RefundOriginBuyer   = "Buyer"
	RefundOriginOwner   = "Owner"
	RefundOriginPayCase = "PayCase"
)

// RefundAskIDPrefix starts every refund ask identifier.
const RefundAskIDPrefix = "ra"

// OutRefundNoPrefix starts the refund number an ask is known by at the payment channel.
const OutRefundNoPrefix = "rf"

// RefundAsk is one request to give a purchase's money back. It is a record of its own rather than
// a purchase state: an ask can be turned down by the owner or by the channel, and the purchase
// only moves once the channel confirms the money went back. One ask covers the whole purchase.
type RefundAsk struct {
	// "ra" and sixteen Base58 characters.
	AskID string `gorm:"primaryKey;size:18;column:ask_id" json:"ask_id"`
	// Derived from AskID for people to read out; may collide, so it is looked up per line.
	DisplayCode string    `gorm:"size:8;not null;index:idx_refund_asks_app_display,priority:2;column:display_code" json:"display_code"`
	PurchaseID  string    `gorm:"size:18;not null;index:idx_refund_asks_purchase;column:purchase_id" json:"purchase_id"`
	AppID       string    `gorm:"size:36;not null;index:idx_refund_asks_app_display,priority:1;column:app_id" json:"app_id"`
	Origin      string    `gorm:"size:16;not null;column:origin" json:"origin"`
	Reason      string    `gorm:"size:800;not null;default:'';column:reason" json:"reason"`
	Status      string    `gorm:"size:16;not null;index:idx_refund_asks_status_submitted,priority:1;column:status" json:"status"`
	SubmittedAt time.Time `gorm:"not null;index:idx_refund_asks_status_submitted,priority:2;column:submitted_at" json:"submitted_at"`
	// The console account that started the ask; empty for the buyer's own.
	CreatedBy string `gorm:"size:36;not null;default:'';column:created_by" json:"created_by"`
	// The payment case the ask was started from; it is resolved once the money is back.
	PayCaseID  *string    `gorm:"size:36;index:idx_refund_asks_pay_case;column:pay_case_id" json:"pay_case_id,omitempty"`
	ReviewedBy string     `gorm:"size:36;not null;default:'';column:reviewed_by" json:"reviewed_by"`
	ReviewedAt *time.Time `gorm:"column:reviewed_at" json:"reviewed_at,omitempty"`
	// The owner's answer, shown to the buyer as written.
	Verdict string `gorm:"size:800;not null;default:'';column:verdict" json:"verdict"`
	// The refund number sent to the channel, made on the first submission and kept for every
	// resubmission, so the channel takes them all as the same refund.
	OutRefundNo *string `gorm:"size:24;uniqueIndex:idx_refund_asks_out_refund_no;column:out_refund_no" json:"out_refund_no,omitempty"`
	// The channel's own refund number; the aggregator can only be asked about a refund by it.
	PlatformRefundID string `gorm:"size:64;not null;default:'';column:platform_refund_id" json:"platform_refund_id"`
	// What the channel said when it turned the refund down, kept as it came.
	FailReason    string     `gorm:"size:800;not null;default:'';column:fail_reason" json:"fail_reason"`
	Attempts      int        `gorm:"not null;default:0;column:attempts" json:"attempts"`
	NextAttemptAt *time.Time `gorm:"index:idx_refund_asks_next_attempt;column:next_attempt_at" json:"-"`
	ResolvedAt    *time.Time `gorm:"column:resolved_at" json:"resolved_at,omitempty"`
	// When what the purchase granted was taken back; set together with the refund.
	ReclaimedAt *time.Time `gorm:"column:reclaimed_at" json:"reclaimed_at,omitempty"`
}

// TableName returns the table of refund asks.
func (RefundAsk) TableName() string {
	return "refund_asks"
}
