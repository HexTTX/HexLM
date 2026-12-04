package models

import "time"

// Identity modes of an end user; the mode decides which Credential columns are filled.
const (
	EndUserModeAccount = "account"
	EndUserModeOneCard = "onecard"
	EndUserModeHardKey = "hardkey"
	EndUserModeOAuthID = "oauthid"
)

// EndUser is one identity on a software line (an app). Credential says who it is and
// Entitlement what it holds; both are one-to-one with it and split off because they change at
// very different rates. Trust score, risk tags and the live enforcement state are cache-only.
type EndUser struct {
	EndUserID string    `gorm:"primaryKey;size:36;column:end_user_id" json:"end_user_id"`
	AppID     string    `gorm:"size:36;not null;index:idx_end_users_app;uniqueIndex:idx_end_users_app_invite,priority:1;column:app_id" json:"app_id"`
	Mode      string    `gorm:"size:16;not null;column:mode" json:"mode"`
	CreatedAt time.Time `gorm:"not null;index:idx_end_users_created_at;column:created_at" json:"created_at"`
	// Only the end user turns marketing reach off; mandatory notices ignore it.
	PromoOptOut bool  `gorm:"not null;column:promo_opt_out" json:"promo_opt_out"`
	LevelPoints int64 `gorm:"not null;column:level_points" json:"level_points"`
	Level       int   `gorm:"not null;column:level" json:"level"`
	// Until this moment a drop below the threshold does not lower the level.
	LevelHeldUntil *time.Time `gorm:"column:level_held_until" json:"level_held_until,omitempty"`
	// Written on first authentication and session rebuild only, never on heartbeats.
	LastSeenAt *time.Time `gorm:"index:idx_end_users_last_seen_at;column:last_seen_at" json:"last_seen_at,omitempty"`
	// SeniorSince is when the identity's unbroken subscription began, for the seniority points; a lapse
	// longer than the line's lapse days clears it, and a coin line never sets it.
	SeniorSince *time.Time `gorm:"column:senior_since" json:"senior_since,omitempty"`
	// InviteCode is the identity's own invite code, made the first time it asks for it in the client;
	// enterprise identities have none. InvitedBy is whose code it signed up with.
	InviteCode *string `gorm:"size:8;uniqueIndex:idx_end_users_app_invite,priority:2;column:invite_code" json:"invite_code,omitempty"`
	InvitedBy  *string `gorm:"size:36;index:idx_end_users_invited_by;column:invited_by" json:"invited_by,omitempty"`
}

// TableName returns the table of end-user identities.
func (EndUser) TableName() string {
	return "end_users"
}

// Credential holds the login material of one identity: one table, and the mode says which
// columns are set. Absent values are NULL so the per-line unique keys never collide on them.
// The card number, password and contacts never appear in plaintext: CardNumber is the same fast
// hash as RedeemCode.CodeHash, PasswordHash is Argon2id with the pepper, and Email/Phone are
// sealed with the storage key while their digests carry the uniqueness.
type Credential struct {
	CredentialID string    `gorm:"primaryKey;size:36;column:credential_id" json:"credential_id"`
	AppID        string    `gorm:"size:36;not null;uniqueIndex:idx_credentials_app_user_name;uniqueIndex:idx_credentials_app_card;uniqueIndex:idx_credentials_app_dog;uniqueIndex:idx_credentials_app_dog_serial;uniqueIndex:idx_credentials_app_email;uniqueIndex:idx_credentials_app_phone;column:app_id" json:"app_id"`
	EndUserID    string    `gorm:"size:36;not null;uniqueIndex:idx_credentials_end_user;column:end_user_id" json:"end_user_id"`
	CreatedAt    time.Time `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt    time.Time `gorm:"not null;column:updated_at" json:"updated_at"`

	UserName     *string `gorm:"size:64;uniqueIndex:idx_credentials_app_user_name;column:user_name" json:"user_name,omitempty"`
	PasswordHash *string `gorm:"size:255;column:password_hash" json:"-"`
	CardNumber   *string `gorm:"size:64;uniqueIndex:idx_credentials_app_card;column:card_number" json:"-"`
	// The public key of the dog's non-exportable private key, not its printed serial: lowercase hex
	// in the fixed encoding of DogKeyVer.
	DogID *string `gorm:"size:255;uniqueIndex:idx_credentials_app_dog;column:dog_id" json:"dog_id,omitempty"`
	// DogSerial is the serial printed on the dog, which the console shows and searches by. It is no
	// credential: only the dog's private key signs in.
	DogSerial *string `gorm:"size:64;uniqueIndex:idx_credentials_app_dog_serial;column:dog_serial" json:"dog_serial,omitempty"`
	// DogKeyVer names the algorithm the dog signs with: ed25519, p256 or sm2.
	DogKeyVer *string `gorm:"size:16;column:dog_key_ver" json:"dog_key_ver,omitempty"`
	DeviceID  *string `gorm:"size:128;column:device_id" json:"device_id,omitempty"`
	// Set only when the identity belongs to an enterprise (FloatIn).
	OrganizationID *string `gorm:"size:36;index:idx_credentials_organization;column:organization_id" json:"organization_id,omitempty"`

	Email             *string    `gorm:"type:text;column:email" json:"-"`
	EmailDigest       *string    `gorm:"size:64;uniqueIndex:idx_credentials_app_email;column:email_digest" json:"-"`
	Phone             *string    `gorm:"type:text;column:phone" json:"-"`
	PhoneDigest       *string    `gorm:"size:64;uniqueIndex:idx_credentials_app_phone;column:phone_digest" json:"-"`
	ContactVerifiedAt *time.Time `gorm:"column:contact_verified_at" json:"contact_verified_at,omitempty"`
}

// TableName returns the table of login credentials.
func (Credential) TableName() string {
	return "credentials"
}

// TIME tiers of the billing gear, from the lowest to the highest. Custom durations rank lowest.
const (
	TimeTierCustom = "Time-Cstm"
	TimeTierDays   = "Days"
	TimeTierWeek   = "Week"
	TimeTierMonth  = "Mont"
	TimeTierSeason = "Seas"
	TimeTierYear   = "Year"
	TimeTierLife   = "Life"
)

// Entitlement is what one identity holds on its line. Time is calendar based: ExpiresAt is the
// moment it runs out and every purchase pushes it later; offline days count like any other.
// Life needs no end, so a Life tier leaves ExpiresAt as it was and reclaiming Life falls back to it.
// Every change is a conditional atomic write: coins use in-place arithmetic, everything else
// compares Revision, so two concurrent requests can never both read "enough" and both write.
type Entitlement struct {
	EntitlementID string    `gorm:"primaryKey;size:36;column:entitlement_id" json:"entitlement_id"`
	AppID         string    `gorm:"size:36;not null;index:idx_entitlements_app;column:app_id" json:"app_id"`
	EndUserID     string    `gorm:"size:36;not null;uniqueIndex:idx_entitlements_end_user;column:end_user_id" json:"end_user_id"`
	CreatedAt     time.Time `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt     time.Time `gorm:"not null;column:updated_at" json:"updated_at"`

	// Indexed for the expiry reminder, which scans for expiries coming up.
	ExpiresAt *time.Time `gorm:"index:idx_entitlements_expires;column:expires_at" json:"expires_at,omitempty"`
	// The highest TIME tier bought so far; it only ever goes up, empty when there is no time.
	ActiveTier  string `gorm:"size:16;not null;column:active_tier" json:"active_tier"`
	CoinBalance int64  `gorm:"not null;column:coin_balance" json:"coin_balance"`
	// Comma-separated feature codes bought outright.
	FeatCodes string `gorm:"size:700;not null;column:feat_codes" json:"feat_codes"`
	// While frozen the time counts as expired; ExpiresAt already includes the frozen span.
	// Indexed for the freeze reminder, which scans for freezes about to end.
	FreezeUntil *time.Time `gorm:"index:idx_entitlements_freeze;column:freeze_until" json:"freeze_until,omitempty"`
	// Empty means the main line.
	ActiveEditionID   *string    `gorm:"size:36;column:active_edition_id" json:"active_edition_id,omitempty"`
	RebindFreeUsed    int        `gorm:"not null;column:rebind_free_used" json:"rebind_free_used"`
	RebindPeriodStart *time.Time `gorm:"column:rebind_period_start" json:"rebind_period_start,omitempty"`
	// The last device switch that used a free code; the switch interval counts from it.
	RebindLastAt *time.Time `gorm:"column:rebind_last_at" json:"rebind_last_at,omitempty"`
	// Whether what the identity holds was given away rather than bought.
	TrialGrant bool `gorm:"not null;column:trial_grant" json:"trial_grant"`
	// Bumped by every write; conditional updates compare it.
	Revision int64 `gorm:"not null;column:revision" json:"-"`
}

// TableName returns the table of entitlements.
func (Entitlement) TableName() string {
	return "entitlements"
}

// Actions an enforcement record takes. The first five are the risk engine's; Hold is only for
// a manual hold and blocks every request of the identity until someone releases it.
const (
	EnforceNotify         = "notify"
	EnforceThrottle       = "throttle"
	EnforceRestrictDevice = "restrict_device"
	EnforceDrop           = "drop"
	EnforceRevoke         = "revoke"
	EnforceHold           = "hold"
)

// Sources that are not risk tags but share the TriggeredByTag column.
const (
	EnforceTagManualHold    = "manual_hold"
	EnforceTagRefundReclaim = "refund_reclaim"
	EnforceTagCardRevoke    = "card_revoke"
)

// Enforcement record states.
const (
	EnforceStatusActive   = "active"
	EnforceStatusDegraded = "degraded"
	EnforceStatusReleased = "released"
	EnforceStatusExpired  = "expired"
)

// EnforcementRecord is one enforcement taken against an identity. AppID duplicates the
// identity's line so the storage layer can filter by line without a join. Status and ExpiresAt
// are indexed together for the step-down job, which scans for running records that ran out.
type EnforcementRecord struct {
	RecordID       string     `gorm:"primaryKey;size:36;column:record_id" json:"record_id"`
	EndUserID      *string    `gorm:"size:36;index:idx_enforcement_records_app_user_status,priority:2;column:end_user_id" json:"end_user_id,omitempty"`
	AppID          string     `gorm:"size:36;not null;index:idx_enforcement_records_app_user_status,priority:1;column:app_id" json:"app_id"`
	Action         string     `gorm:"size:32;not null;column:action" json:"action"`
	TriggeredByTag string     `gorm:"size:32;not null;column:triggered_by_tag" json:"triggered_by_tag"`
	OccurredAt     time.Time  `gorm:"not null;column:occurred_at" json:"occurred_at"`
	ExpiresAt      *time.Time `gorm:"index:idx_enforcement_records_status_expires,priority:2;column:expires_at" json:"expires_at,omitempty"`
	Status         string     `gorm:"size:16;not null;index:idx_enforcement_records_app_user_status,priority:3;index:idx_enforcement_records_status_expires,priority:1;column:status" json:"status"`
	ReleasedAt     *time.Time `gorm:"column:released_at" json:"released_at,omitempty"`
}

// TableName returns the table of enforcement records.
func (EnforcementRecord) TableName() string {
	return "enforcement_records"
}

// Kinds of redeem codes.
const (
	RedeemCodeKindPaid  = "paid"
	RedeemCodeKindTrial = "trial"
)

// RedeemCode is one issued card. The number itself is never stored: CodeHash finds the row on
// redemption, and the number is re-derived from RedeemCodeID when an order page shows it again.
// What the card grants comes from its purchase; the purchase is also the batch.
type RedeemCode struct {
	RedeemCodeID string    `gorm:"primaryKey;size:36;column:redeem_code_id" json:"redeem_code_id"`
	PurchaseID   string    `gorm:"size:36;not null;index:idx_redeem_codes_app_purchase,priority:2;column:purchase_id" json:"purchase_id"`
	AppID        string    `gorm:"size:36;not null;index:idx_redeem_codes_app_purchase,priority:1;column:app_id" json:"app_id"`
	CodeHash     string    `gorm:"size:64;not null;uniqueIndex:idx_redeem_codes_code_hash;column:code_hash" json:"-"`
	Kind         string    `gorm:"size:16;not null;column:kind" json:"kind"`
	CreatedAt    time.Time `gorm:"not null;column:created_at" json:"created_at"`
	// The redemption deadline; an unredeemed card after it is void.
	ExpiresAt           time.Time  `gorm:"not null;column:expires_at" json:"expires_at"`
	RedeemedByEndUserID *string    `gorm:"size:36;index:idx_redeem_codes_redeemed_by;column:redeemed_by_end_user_id" json:"redeemed_by_end_user_id,omitempty"`
	RedeemedAt          *time.Time `gorm:"column:redeemed_at" json:"redeemed_at,omitempty"`
	RevokedAt           *time.Time `gorm:"column:revoked_at" json:"revoked_at,omitempty"`
}

// TableName returns the table of issued cards.
func (RedeemCode) TableName() string {
	return "redeem_codes"
}

// CoinSpend is one coin deduction. It is written in the same transaction as the deduction and
// its unique key makes a retried OpID fail to insert, so a retry after a restart never charges
// twice. EndUserID is cleared when the identity is deleted; the ledger row stays.
type CoinSpend struct {
	SpendID   string    `gorm:"primaryKey;size:36;column:spend_id" json:"spend_id"`
	EndUserID *string   `gorm:"size:36;uniqueIndex:idx_coin_spends_op,priority:1;column:end_user_id" json:"end_user_id,omitempty"`
	AppID     string    `gorm:"size:36;not null;uniqueIndex:idx_coin_spends_op,priority:2;column:app_id" json:"app_id"`
	OpID      string    `gorm:"size:64;not null;uniqueIndex:idx_coin_spends_op,priority:3;column:op_id" json:"op_id"`
	Amount    int64     `gorm:"not null;column:amount" json:"amount"`
	CreatedAt time.Time `gorm:"not null;column:created_at" json:"created_at"`
}

// TableName returns the table of coin deductions.
func (CoinSpend) TableName() string {
	return "coin_spends"
}

// Reasons a TimeSpend takes time off an expiry.
const TimeSpendReasonRebind = "rebind"

// TimeSpend is one deduction of time straight off an expiry, such as a device switch paid from a
// time balance. It is written in the same transaction as the deduction and its unique key keeps a
// retried OpID from taking time twice. EndUserID is cleared when the identity is deleted; the
// ledger row stays.
type TimeSpend struct {
	SpendID   string    `gorm:"primaryKey;size:36;column:spend_id" json:"spend_id"`
	EndUserID *string   `gorm:"size:36;uniqueIndex:idx_time_spends_op,priority:1;column:end_user_id" json:"end_user_id,omitempty"`
	AppID     string    `gorm:"size:36;not null;uniqueIndex:idx_time_spends_op,priority:2;column:app_id" json:"app_id"`
	OpID      string    `gorm:"size:64;not null;uniqueIndex:idx_time_spends_op,priority:3;column:op_id" json:"op_id"`
	Seconds   int64     `gorm:"not null;column:seconds" json:"seconds"`
	Reason    string    `gorm:"size:16;not null;column:reason" json:"reason"`
	CreatedAt time.Time `gorm:"not null;column:created_at" json:"created_at"`
}

// TableName returns the table of time deductions.
func (TimeSpend) TableName() string {
	return "time_spends"
}
