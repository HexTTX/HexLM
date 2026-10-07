package models

import "time"

// Kinds of enterprise identity source. Only standard OIDC is built; DingTalk, WeCom and Feishu
// come one by one later.
const OrgProviderOIDC = "oidc"

// OrgProviderIDPrefix starts every enterprise identity source identifier. The identifier is 16
// characters long, the width of OAuthBinding.Issuer, where it names the source of a member's key.
const OrgProviderIDPrefix = "op"

// OrgProvider is the identity source of a per-user organization, at most one per organization:
// its employees sign in through it, and the first sign-in of each makes their identity.
//
// IssuerURL is the provider's issuer; the discovery document sits under it. The secret is stored
// encrypted and never returned. AuthorizationEndpoint is kept from the last save only to show
// what the client deployment needs; sign-ins read the endpoints from discovery.
type OrgProvider struct {
	ProviderID            string    `gorm:"primaryKey;size:16;column:provider_id" json:"provider_id"`
	OrganizationID        string    `gorm:"size:36;not null;uniqueIndex:idx_org_providers_organization;column:organization_id" json:"organization_id"`
	AppID                 string    `gorm:"size:36;not null;index:idx_org_providers_app;column:app_id" json:"app_id"`
	Kind                  string    `gorm:"size:16;not null;column:kind" json:"kind"`
	IssuerURL             string    `gorm:"size:255;not null;column:issuer_url" json:"issuer_url"`
	ClientID              string    `gorm:"size:255;not null;column:client_id" json:"client_id"`
	ClientSecret          string    `gorm:"type:text;not null;column:client_secret" json:"-"`
	AuthorizationEndpoint string    `gorm:"size:512;not null;default:'';column:authorization_endpoint" json:"authorization_endpoint"`
	CreatedAt             time.Time `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt             time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
	UpdatedBy             string    `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName returns the table of enterprise identity sources.
func (OrgProvider) TableName() string {
	return "org_providers"
}
