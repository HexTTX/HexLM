package models

import "time"

// User levels: a line's identities earn points every business day for what they
// use, pay, renew and how long and how often they stay; the points decide the level, and the level
// brings price perks and early access. Points are not money.

// LevelLedger is one business day of one identity's points. A day gets a row
// only when points came or went or the level moved; (EndUserID, SettleDay) is unique, so a rerun
// of the same day skips the identities it already wrote.
type LevelLedger struct {
	LedgerID  string `gorm:"primaryKey;size:36;column:ledger_id" json:"ledger_id"`
	AppID     string `gorm:"size:36;not null;index:idx_level_ledgers_app_day,priority:1;column:app_id" json:"app_id"`
	EndUserID string `gorm:"size:36;not null;uniqueIndex:idx_level_ledgers_user_day,priority:1;column:end_user_id" json:"end_user_id"`
	// SettleDay is the business day settled, at its start in the business time zone.
	SettleDay time.Time `gorm:"not null;uniqueIndex:idx_level_ledgers_user_day,priority:2;index:idx_level_ledgers_app_day,priority:2;column:settle_day" json:"settle_day"`
	Earned    int64     `gorm:"not null;column:earned" json:"earned"`
	// The capped parts of Earned: the monthly caps add up these columns over the month.
	NormalEarned   int64 `gorm:"not null;column:normal_earned" json:"normal_earned"`
	AdvancedEarned int64 `gorm:"not null;column:advanced_earned" json:"advanced_earned"`
	ActiveEarned   int64 `gorm:"not null;column:active_earned" json:"active_earned"`
	Deducted       int64 `gorm:"not null;column:deducted" json:"deducted"`
	Balance        int64 `gorm:"not null;column:balance" json:"balance"`
	Level          int   `gorm:"not null;column:level" json:"level"`
}

// TableName returns the table of level ledger rows.
func (LevelLedger) TableName() string {
	return "level_ledgers"
}

// ActiveDay marks a business day an identity was online: a first authentication, a session
// rebuild or a heartbeat. Kept 14 days for the daily and weekly activity points.
type ActiveDay struct {
	EndUserID string    `gorm:"primaryKey;size:36;column:end_user_id" json:"end_user_id"`
	Day       time.Time `gorm:"primaryKey;index:idx_active_days_app_day,priority:2;column:day" json:"day"`
	AppID     string    `gorm:"size:36;not null;index:idx_active_days_app_day,priority:1;column:app_id" json:"app_id"`
}

// TableName returns the table of online days.
func (ActiveDay) TableName() string {
	return "active_days"
}

// LevelCredit is one payment that earns points: an in-app order when it is
// fulfilled, credited to its buyer, or a store card when it is redeemed, credited to whoever
// redeemed it with the card's share of the order. Points are given when the day is settled and
// taken back when the order is refunded.
type LevelCredit struct {
	CreditID     string  `gorm:"primaryKey;size:36;column:credit_id" json:"credit_id"`
	AppID        string  `gorm:"size:36;not null;index:idx_level_credits_app_created,priority:1;column:app_id" json:"app_id"`
	EndUserID    string  `gorm:"size:36;not null;index:idx_level_credits_user;column:end_user_id" json:"end_user_id"`
	PurchaseID   string  `gorm:"size:36;not null;index:idx_level_credits_purchase;column:purchase_id" json:"purchase_id"`
	RedeemCodeID *string `gorm:"size:36;column:redeem_code_id" json:"redeem_code_id,omitempty"`
	PaidMinor    int64   `gorm:"not null;column:paid_minor" json:"paid_minor"`
	// Renewal marks time bought or redeemed before the old ran out or within the lapse days.
	Renewal bool `gorm:"not null;column:renewal" json:"renewal"`
	// Points is what the settlement gave for this credit, payment and renewal together.
	Points      int64      `gorm:"not null;default:0;column:points" json:"points"`
	CreatedAt   time.Time  `gorm:"not null;index:idx_level_credits_app_created,priority:2;column:created_at" json:"created_at"`
	SettledDay  *time.Time `gorm:"column:settled_day" json:"settled_day,omitempty"`
	RevokedAt   *time.Time `gorm:"column:revoked_at" json:"revoked_at,omitempty"`
	DeductedDay *time.Time `gorm:"column:deducted_day" json:"deducted_day,omitempty"`
}

// TableName returns the table of payments that earn level points.
func (LevelCredit) TableName() string {
	return "level_credits"
}

// LevelTrial is the one free trial of a higher sale edition an identity gets when its level first
// reaches the edition's trial level. Until EndsAt the edition's features, with
// those of the editions below it, join the identity's own; its edition and time stay as they are.
type LevelTrial struct {
	TrialID   string    `gorm:"primaryKey;size:36;column:trial_id" json:"trial_id"`
	AppID     string    `gorm:"size:36;not null;column:app_id" json:"app_id"`
	EndUserID string    `gorm:"size:36;not null;uniqueIndex:idx_level_trials_user_edition,priority:1;column:end_user_id" json:"end_user_id"`
	EditionID string    `gorm:"size:36;not null;uniqueIndex:idx_level_trials_user_edition,priority:2;column:edition_id" json:"edition_id"`
	StartedAt time.Time `gorm:"not null;column:started_at" json:"started_at"`
	EndsAt    time.Time `gorm:"not null;column:ends_at" json:"ends_at"`
}

// TableName returns the table of level trials.
func (LevelTrial) TableName() string {
	return "level_trials"
}
