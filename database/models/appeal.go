package models

import "time"

// AppealIDPrefix starts every appeal identifier.
const AppealIDPrefix = "ap"

// Appeal verdicts.
const (
	AppealVerdictApproved = "approved"
	AppealVerdictRejected = "rejected"
)

// Appeal is an identity's appeal against one over-quota enforcement. RecordID is unique:
// one appeal per record, and a rejection is final. Where it stands follows from which of the three
// steps have a time, accepted, resolved and replied; there is no separate state.
type Appeal struct {
	// "ap" and sixteen Base58 characters; DisplayCode is read out from it.
	AppealID    string  `gorm:"primaryKey;size:18;column:appeal_id" json:"appeal_id"`
	DisplayCode string  `gorm:"size:8;not null;index:idx_appeals_app_display,priority:2;column:display_code" json:"display_code"`
	AppID       string  `gorm:"size:36;not null;index:idx_appeals_app_display,priority:1;index:idx_appeals_app_submitted,priority:1;column:app_id" json:"app_id"`
	EndUserID   *string `gorm:"size:36;index:idx_appeals_end_user;column:end_user_id" json:"end_user_id,omitempty"`
	RecordID    string  `gorm:"size:36;not null;uniqueIndex:idx_appeals_record;column:record_id" json:"record_id"`
	// The identity's own words, kept as first written.
	Reason      string    `gorm:"size:2000;not null;column:reason" json:"reason"`
	SubmittedAt time.Time `gorm:"not null;index:idx_appeals_app_submitted,priority:2;column:submitted_at" json:"submitted_at"`
	// What the enforcement was judged on, taken as of the enforcement: the signals with what each
	// took off, as JSON, and the score they left. Copies, so the evidence outlives the signals.
	SignalSnapshot string `gorm:"type:text;not null;column:signal_snapshot" json:"-"`
	ScoreThen      int    `gorm:"not null;column:score_then" json:"score_then"`
	// The console accounts that took each step.
	AcceptedAt *time.Time `gorm:"column:accepted_at" json:"accepted_at,omitempty"`
	AcceptedBy string     `gorm:"size:36;not null;default:'';column:accepted_by" json:"accepted_by"`
	Verdict    string     `gorm:"size:16;not null;default:'';column:verdict" json:"verdict"`
	ResolvedAt *time.Time `gorm:"column:resolved_at" json:"resolved_at,omitempty"`
	ResolvedBy string     `gorm:"size:36;not null;default:'';column:resolved_by" json:"resolved_by"`
	RepliedAt  *time.Time `gorm:"column:replied_at" json:"replied_at,omitempty"`
	RepliedBy  string     `gorm:"size:36;not null;default:'';column:replied_by" json:"replied_by"`
}

// TableName returns the table of appeals.
func (Appeal) TableName() string {
	return "appeals"
}
