package models

import "time"

// OAuthBinding is one third-party key of an identity: a personal sign-in account an end user
// bound, or signed up with, on one line.
//
// Issuer is the ProviderID of the owner-level app (wechat, qq or douyin), or of an organization's
// identity source, and SubjectID the id that platform gives the person (the openid, or the sub). A key points at one identity only, and an identity
// holds at most one key per issuer; changing the owner's app keeps the rows, which simply stop
// matching until the old app is back.
type OAuthBinding struct {
	ID        string `gorm:"primaryKey;size:36;column:id" json:"-"`
	AppID     string `gorm:"size:36;not null;uniqueIndex:idx_oauth_bindings_subject,priority:1;uniqueIndex:idx_oauth_bindings_user_issuer,priority:1;column:app_id" json:"-"`
	EndUserID string `gorm:"size:36;not null;uniqueIndex:idx_oauth_bindings_user_issuer,priority:2;column:end_user_id" json:"-"`
	Issuer    string `gorm:"size:16;not null;uniqueIndex:idx_oauth_bindings_subject,priority:2;uniqueIndex:idx_oauth_bindings_user_issuer,priority:3;index:idx_oauth_bindings_owner_issuer,priority:2;column:issuer" json:"issuer"`
	SubjectID string `gorm:"size:128;not null;uniqueIndex:idx_oauth_bindings_subject,priority:3;column:subject_id" json:"-"`
	// OwnerID is the owner whose app the key came from, kept so the console can count an app's
	// bindings across the owner's lines without a join.
	OwnerID string    `gorm:"size:36;not null;index:idx_oauth_bindings_owner_issuer,priority:1;column:owner_id" json:"-"`
	BoundAt time.Time `gorm:"not null;column:bound_at" json:"bound_at"`
	// DisplayName is the name an organization's identity source gives the member, refreshed at each
	// sign-in; personal keys leave it empty.
	DisplayName string `gorm:"size:128;not null;default:'';column:display_name" json:"-"`
}

// TableName returns the table of third-party keys.
func (OAuthBinding) TableName() string {
	return "oauth_bindings"
}
