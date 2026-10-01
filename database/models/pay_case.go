package models

import "time"

// Kinds of payment cases: the five reconciliation differences and a paid purchase whose grant
// would not go out.
const (
	PayCaseLocalMissing   = "LocalMissing"
	PayCaseRemoteMissing  = "RemoteMissing"
	PayCaseClosedButPaid  = "ClosedButPaid"
	PayCaseAmountMismatch = "AmountMismatch"
	PayCaseRefundMissing  = "RefundMissing"
	PayCaseFulfillStuck   = "FulfillStuck"
)

// Who found a payment case.
const (
	PayCaseFoundByCallback = "Callback"
	PayCaseFoundByQuery    = "Query"
	PayCaseFoundByRecon    = "Recon"
	PayCaseFoundByFulfill  = "Fulfill"
)

// Payment case states.
const (
	PayCaseStatusOpen     = "Open"
	PayCaseStatusResolved = "Resolved"
)

// PayCase is one payment exception a person has to look at. It never moves the purchase: a person
// writes down what was done and closes the case. One case per config, kind, order number and
// transaction number, so a callback or a reconciliation run seen twice records it once.
type PayCase struct {
	PayCaseID        string  `gorm:"primaryKey;size:36;column:pay_case_id" json:"pay_case_id"`
	UserID           string  `gorm:"size:36;not null;index:idx_pay_cases_owner_status,priority:1;column:user_id" json:"-"`
	MerchantConfigID string  `gorm:"size:16;not null;uniqueIndex:idx_pay_cases_key,priority:1;column:merchant_config_id" json:"merchant_config_id"`
	AppID            *string `gorm:"size:36;column:app_id" json:"app_id,omitempty"`
	PurchaseID       *string `gorm:"size:18;index:idx_pay_cases_purchase;column:purchase_id" json:"purchase_id,omitempty"`
	Kind             string  `gorm:"size:24;not null;uniqueIndex:idx_pay_cases_key,priority:2;column:kind" json:"kind"`
	FoundBy          string  `gorm:"size:16;not null;column:found_by" json:"found_by"`
	Status           string  `gorm:"size:16;not null;index:idx_pay_cases_owner_status,priority:2;column:status" json:"status"`
	// The channel's side of the case.
	OutTradeNo        string `gorm:"size:64;not null;default:'';uniqueIndex:idx_pay_cases_key,priority:3;column:out_trade_no" json:"out_trade_no"`
	PlatformTxnID     string `gorm:"size:64;not null;default:'';uniqueIndex:idx_pay_cases_key,priority:4;column:platform_txn_id" json:"platform_txn_id"`
	RemoteAmountMinor *int64 `gorm:"column:remote_amount_minor" json:"remote_amount_minor"`
	Detail            string `gorm:"size:500;not null;default:'';column:detail" json:"detail"`
	// What the person did, written when the case is resolved.
	Resolution string     `gorm:"size:500;not null;default:'';column:resolution" json:"resolution"`
	ResolvedBy *string    `gorm:"size:36;column:resolved_by" json:"resolved_by,omitempty"`
	ResolvedAt *time.Time `gorm:"column:resolved_at" json:"resolved_at,omitempty"`
	FoundAt    time.Time  `gorm:"not null;column:found_at" json:"found_at"`
}

// TableName returns the table of payment cases.
func (PayCase) TableName() string {
	return "pay_cases"
}

// Reconciliation run states.
const (
	ReconStatusDone   = "Done"
	ReconStatusFailed = "Failed"
)

// ReconRun records how far one bill day of one direct merchant config got. Done means the bill
// was fetched and every line compared, a day without trades included; a Failed day is pulled
// again on later days until it is seven days old. Aggregator configs are not reconciled.
type ReconRun struct {
	MerchantConfigID string `gorm:"primaryKey;size:16;column:merchant_config_id" json:"merchant_config_id"`
	// The Beijing calendar day of the bill, as 2026-10-01.
	BillDate    string    `gorm:"primaryKey;size:10;column:bill_date" json:"bill_date"`
	Status      string    `gorm:"size:16;not null;column:status" json:"status"`
	Attempts    int       `gorm:"not null;default:0;column:attempts" json:"attempts"`
	BillRows    int       `gorm:"not null;default:0;column:bill_rows" json:"bill_rows"`
	CasesOpened int       `gorm:"not null;default:0;column:cases_opened" json:"cases_opened"`
	Error       string    `gorm:"size:500;not null;default:'';column:error" json:"error"`
	UpdatedAt   time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of reconciliation runs.
func (ReconRun) TableName() string {
	return "recon_runs"
}

// Daily payment cap scopes: a merchant config, or a buyer on one line.
const (
	PayCapScopeMerchant = "Merchant"
	PayCapScopeBuyer    = "Buyer"
)

// PayCapBucket counts one day of one cap scope. A hold succeeds only while held plus settled plus
// the new amount stays within the cap, checked in the same conditional update that adds it.
type PayCapBucket struct {
	// The Beijing calendar day, as 2026-10-02.
	BizDate  string `gorm:"primaryKey;size:10;column:biz_date" json:"biz_date"`
	Scope    string `gorm:"primaryKey;size:16;column:scope" json:"scope"`
	ScopeKey string `gorm:"primaryKey;size:80;column:scope_key" json:"scope_key"`
	// Unit: fen.
	HeldMinor    int64     `gorm:"not null;default:0;column:held_minor" json:"held_minor"`
	SettledMinor int64     `gorm:"not null;default:0;column:settled_minor" json:"settled_minor"`
	UpdatedAt    time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of daily payment cap buckets.
func (PayCapBucket) TableName() string {
	return "pay_cap_buckets"
}
