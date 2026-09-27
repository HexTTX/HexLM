package models

import "time"

// Issuers of the personal third-party sign-in apps a line can offer for scan sign-up.
const (
	OAuthIssuerWechat = "wechat"
	OAuthIssuerQQ     = "qq"
	OAuthIssuerDouyin = "douyin"
)

// OAuthApp is one third-party sign-in app of an owner, at most one per issuer.
//
// Apps belong to the owner and exist before any line uses them: a line only picks which
// issuers it offers. The secret is stored encrypted and never returned. Enabled carries no
// default tag so GORM always writes false.
type OAuthApp struct {
	ID        string    `gorm:"primaryKey;size:36;column:id" json:"id"`
	CreatedAt time.Time `gorm:"column:created_at" json:"-"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`

	UserID    string `gorm:"size:36;not null;uniqueIndex:idx_oauth_apps_owner_issuer;column:user_id" json:"-"`
	Issuer    string `gorm:"size:16;not null;uniqueIndex:idx_oauth_apps_owner_issuer;column:issuer" json:"issuer"`
	AppID     string `gorm:"size:100;not null;column:app_id" json:"app_id"`
	AppSecret string `gorm:"type:text;not null;column:app_secret" json:"-"`
	Enabled   bool   `gorm:"not null;column:enabled" json:"enabled"`

	UpdatedBy string `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName returns the table of owner sign-in apps.
func (OAuthApp) TableName() string {
	return "oauth_apps"
}
