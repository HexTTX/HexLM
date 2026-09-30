package models

import "time"

// Purposes of a verification code: signing up for an account, or recovering its password.
const (
	VerifyPurposeSignup  = "signup"
	VerifyPurposeRecover = "recover"
)

// Results of one code request in the send log. A queued row turns sent or failed once the
// background send finishes; a skipped one never sends, because the recovery contact is unknown
// or unverified and the request answers as if a code went out.
const (
	CodeSendQueued  = "queued"
	CodeSendSent    = "sent"
	CodeSendFailed  = "failed"
	CodeSendSkipped = "skipped"
)

// VerifyCode is one code sent for account sign-up or password recovery. Only the newest row of a
// line, contact and purpose counts. The code itself is kept only as a keyed hash; the plaintext
// exists in the mail or text message alone.
type VerifyCode struct {
	VerifyCodeID string `gorm:"primaryKey;size:36;column:verify_code_id"`
	AppID        string `gorm:"size:36;not null;index:idx_verify_codes_lookup,priority:1;column:app_id"`
	Purpose      string `gorm:"size:16;not null;index:idx_verify_codes_lookup,priority:2;column:purpose"`
	// ContactKind is "email" or "phone"; ContactDigest is the same peppered digest the credential
	// columns use, so a code and an account meet on it.
	ContactKind   string `gorm:"size:8;not null;column:contact_kind"`
	ContactDigest string `gorm:"size:64;not null;index:idx_verify_codes_lookup,priority:3;column:contact_digest"`
	CodeHash      string `gorm:"size:64;not null;column:code_hash"`
	// Attempts counts wrong entries; the row stops matching at the limit.
	Attempts  int        `gorm:"not null;column:attempts"`
	ExpiresAt time.Time  `gorm:"not null;column:expires_at"`
	CreatedAt time.Time  `gorm:"not null;index:idx_verify_codes_lookup,priority:4;index:idx_verify_codes_created;column:created_at"`
	UsedAt    *time.Time `gorm:"column:used_at"`
}

// TableName returns the table of verification codes.
func (VerifyCode) TableName() string {
	return "verify_codes"
}

// CodeSendLog is one code request that passed the human check. The owner reads these on the send
// log page, and the daily cap per contact counts them, so no separate counter exists. Contacts
// appear masked only; the digest lets the owner look an exact contact up.
type CodeSendLog struct {
	LogID string `gorm:"primaryKey;size:36;column:log_id"`
	// TenantAccountID is the owner of the line, copied so the owner's log and caps need no join.
	TenantAccountID string    `gorm:"size:36;not null;index:idx_code_send_logs_owner_contact,priority:1;index:idx_code_send_logs_owner_created,priority:1;column:tenant_account_id"`
	AppID           string    `gorm:"size:36;not null;column:app_id"`
	Purpose         string    `gorm:"size:16;not null;column:purpose"`
	Channel         string    `gorm:"size:8;not null;column:channel"`
	Result          string    `gorm:"size:16;not null;column:result"`
	ContactMasked   string    `gorm:"size:128;not null;column:contact_masked"`
	ContactDigest   string    `gorm:"size:64;not null;index:idx_code_send_logs_owner_contact,priority:2;column:contact_digest"`
	CreatedAt       time.Time `gorm:"not null;index:idx_code_send_logs_owner_contact,priority:3;index:idx_code_send_logs_owner_created,priority:2;index:idx_code_send_logs_created;column:created_at"`
	// SenderConfigID is the sending service used; empty for a skipped request.
	SenderConfigID *string `gorm:"size:36;column:sender_config_id"`
	// Reason is the provider's answer when the send failed.
	Reason string     `gorm:"size:255;not null;default:'';column:reason"`
	SentAt *time.Time `gorm:"column:sent_at"`
}

// TableName returns the table of code requests.
func (CodeSendLog) TableName() string {
	return "code_send_logs"
}
