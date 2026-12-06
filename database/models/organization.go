package models

import "time"

// Member modes of an organization, chosen when it is made and never changed. Shared machines use
// shared credentials and hold seats by chain; per-user members each have an identity of their own,
// from the organization's identity source or an account the owner opens, and hold one seat each.
const (
	OrgMemberShared  = "shared"
	OrgMemberPerUser = "per_user"
)

// Organization states. A disabled organization admits nobody until it is enabled again.
const (
	OrgStatusActive   = "active"
	OrgStatusDisabled = "disabled"
)

// ChainCapPerSeat is how many device chains an organization may register per seat it bought.
const ChainCapPerSeat = 5

// Organization is one enterprise on a line. It buys concurrent seats: its shared credentials sign
// in on any machine, the machines on its list are eligible, and at most SeatCap of them are online
// at once. How many chains may register follows from SeatCap, see ChainCap.
type Organization struct {
	OrganizationID string `gorm:"primaryKey;size:36;column:organization_id" json:"organization_id"`
	AppID          string `gorm:"size:36;not null;uniqueIndex:idx_organizations_app_name,priority:1;column:app_id" json:"app_id"`
	Name           string `gorm:"size:64;not null;uniqueIndex:idx_organizations_app_name,priority:2;column:name" json:"name"`
	SeatCap        int    `gorm:"not null;column:seat_cap" json:"seat_cap"`
	MemberMode     string `gorm:"size:16;not null;column:member_mode" json:"member_mode"`
	Status         string `gorm:"size:16;not null;column:status" json:"status"`
	// ExpiresAt is the one end date of every seat; empty never ends. Shared credentials carry no
	// time of their own, so their rights end here too.
	ExpiresAt *time.Time `gorm:"column:expires_at" json:"expires_at,omitempty"`
	CreatedAt time.Time  `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt time.Time  `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of organizations.
func (Organization) TableName() string {
	return "organizations"
}

// ChainCap is how many live device chains the organization's credentials may hold.
func (o *Organization) ChainCap() int {
	return o.SeatCap * ChainCapPerSeat
}

// Active reports whether the organization is administratively enabled.
func (o *Organization) Active() bool {
	return o.Status == OrgStatusActive
}

// ActiveAt reports whether the organization is enabled and has not passed its end date at now.
func (o *Organization) ActiveAt(now time.Time) bool {
	return o.Active() && (o.ExpiresAt == nil || o.ExpiresAt.After(now))
}

// SeatGrant puts one device chain (Shared) or one person (PerUser) on an organization's list. A
// grant is never deleted: removing it fills RevokedAt, so the trail of who was on the list stays.
// When a machine signs in again and gets a new chain, a grant still in effect moves to it.
type SeatGrant struct {
	GrantID        string `gorm:"primaryKey;size:36;column:grant_id" json:"grant_id"`
	OrganizationID string `gorm:"size:36;not null;index:idx_seat_grants_org,priority:1;column:organization_id" json:"organization_id"`
	AppID          string `gorm:"size:36;not null;index:idx_seat_grants_app;column:app_id" json:"app_id"`
	// GrantedBy is the console account that put it on the list.
	GrantedBy string `gorm:"size:36;not null;column:granted_by" json:"granted_by"`
	// ChainID and EndUserID: one of the two, by the organization's member mode. Both are cleared
	// when the identity is erased; the row stays.
	ChainID   *string    `gorm:"size:36;index:idx_seat_grants_chain;column:chain_id" json:"chain_id,omitempty"`
	EndUserID *string    `gorm:"size:36;column:end_user_id" json:"end_user_id,omitempty"`
	GrantedAt time.Time  `gorm:"not null;column:granted_at" json:"granted_at"`
	RevokedAt *time.Time `gorm:"index:idx_seat_grants_org,priority:2;column:revoked_at" json:"revoked_at,omitempty"`
}

// TableName returns the table of seat grants.
func (SeatGrant) TableName() string {
	return "seat_grants"
}

// Outcomes of the seat gate as the seat log records them.
const (
	SeatGranted    = "granted"
	SeatUnassigned = "unassigned"
	SeatPoolFull   = "pool_full"
)

// SeatLog is one decision of the seat gate on an enterprise identity. Consecutive refusals of one
// chain with the same outcome add to Repeat and move LastAt instead of adding rows, until the chain
// is admitted again; an admission is always a row of its own.
type SeatLog struct {
	SeatLogID      string `gorm:"primaryKey;size:36;column:seat_log_id" json:"seat_log_id"`
	OrganizationID string `gorm:"size:36;not null;index:idx_seat_logs_org,priority:1;column:organization_id" json:"organization_id"`
	AppID          string `gorm:"size:36;not null;index:idx_seat_logs_app;column:app_id" json:"app_id"`
	Outcome        string `gorm:"size:16;not null;column:outcome" json:"outcome"`
	Repeat         int64  `gorm:"not null;column:repeat_count" json:"repeat"`
	// OccurredAt is when the server decided; LastAt is the latest decision the row stands for,
	// which retention counts from.
	OccurredAt time.Time  `gorm:"not null;index:idx_seat_logs_org,priority:2;column:occurred_at" json:"occurred_at"`
	LastAt     *time.Time `gorm:"index:idx_seat_logs_last;column:last_at" json:"last_at,omitempty"`
	ChainID    *string    `gorm:"size:36;index:idx_seat_logs_chain;column:chain_id" json:"chain_id,omitempty"`
	EndUserID  *string    `gorm:"size:36;column:end_user_id" json:"end_user_id,omitempty"`
}

// TableName returns the table of seat logs.
func (SeatLog) TableName() string {
	return "seat_logs"
}
