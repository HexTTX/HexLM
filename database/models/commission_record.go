package models

import "time"

// Commission states. A commission is written Locked: the guard period starts at
// fulfillment, the moment it is accrued, so accrual is the act rather than a state a row rests in.
// Locked turns Settlable once the guard period is over, Settled when the owner marks it paid, and
// Revoked when its order is refunded before that. Settled and Revoked are final.
const (
	CommissionLocked    = "Locked"
	CommissionSettlable = "Settlable"
	CommissionSettled   = "Settled"
	CommissionRevoked   = "Revoked"
)

// Where on the selling chain a commission sits: the seller, the agent above
// him, or the one above that.
const (
	CommissionTierSeller  = "Seller"
	CommissionTierUpline1 = "Upline1"
	CommissionTierUpline2 = "Upline2"
)

// CommissionRecord is what one agent earns on one order: each agent on the chain who earns
// anything gets a row. A negative amount is a clawback, written when an order is refunded after
// its commission was paid, and taken off the agent's next payout.
type CommissionRecord struct {
	CommissionID string `gorm:"primaryKey;size:36;column:commission_id" json:"commission_id"`
	AppID        string `gorm:"size:36;not null;index:idx_commission_records_app_accrued,priority:1;column:app_id" json:"app_id"`
	PurchaseID   string `gorm:"size:18;not null;index:idx_commission_records_purchase;column:purchase_id" json:"purchase_id"`
	AgentID      string `gorm:"size:36;not null;index:idx_commission_records_agent_status,priority:1;column:agent_id" json:"agent_id"`
	Tier         string `gorm:"size:16;not null;column:tier" json:"tier"`
	// In fen, the order's currency.
	AmountMinor int64     `gorm:"not null;column:amount_minor" json:"amount_minor"`
	Status      string    `gorm:"size:16;not null;index:idx_commission_records_agent_status,priority:2;index:idx_commission_records_status_accrued,priority:1;column:status" json:"status"`
	AccruedAt   time.Time `gorm:"not null;index:idx_commission_records_app_accrued,priority:2;index:idx_commission_records_status_accrued,priority:2;column:accrued_at" json:"accrued_at"`
	// Set together by one payout mark: every row of a payout has the same instant and reference.
	SettledAt *time.Time `gorm:"column:settled_at" json:"settled_at,omitempty"`
	SettledBy string     `gorm:"size:36;not null;default:'';column:settled_by" json:"settled_by"`
	PayoutRef string     `gorm:"size:64;not null;default:'';index:idx_commission_records_payout_ref;column:payout_ref" json:"payout_ref"`
}

// TableName returns the table of commission records.
func (CommissionRecord) TableName() string {
	return "commission_records"
}
