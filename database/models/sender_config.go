package models

import "time"

// Sender channels and the providers each one can use.
const (
	SenderChannelEmail = "email"
	SenderChannelSMS   = "sms"

	SenderProviderSMTP = "smtp"
)

// SenderConfig is one email or SMS sending service of an owner, used to send the verification
// codes of account sign-up and password recovery and the store's order mail.
//
// An owner may keep several per channel, but at most one per channel is enabled at a time; the
// sender is the owner, not the platform. Secrets are stored encrypted and never returned.
// Enabled carries no default tag so GORM always writes false.
type SenderConfig struct {
	ID        string    `gorm:"primaryKey;size:36;column:id" json:"id"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`

	UserID   string `gorm:"size:36;not null;index:idx_sender_configs_owner_channel;column:user_id" json:"-"`
	Channel  string `gorm:"size:16;not null;index:idx_sender_configs_owner_channel;column:channel" json:"channel"`
	Provider string `gorm:"size:16;not null;column:provider" json:"provider"`
	Name     string `gorm:"size:50;not null;column:name" json:"name"`

	// Email: the sender name shown in the From line. SMS: the message signature.
	SenderName string `gorm:"size:100;not null;default:'';column:sender_name" json:"sender_name"`
	// Email: the SMTP host. SMS: an optional custom API endpoint.
	Endpoint string `gorm:"size:255;not null;default:'';column:endpoint" json:"endpoint"`
	Port     string `gorm:"size:8;not null;default:'';column:port" json:"port"`
	// Email: the login account, also the From address.
	Account string `gorm:"size:255;not null;default:'';column:account" json:"account"`
	// SMS: the provider's access key ID; encrypted like the secret.
	AccessKey string `gorm:"type:text;not null;column:access_key" json:"-"`
	// Email: the SMTP password. SMS: the provider's secret key.
	Secret      string `gorm:"type:text;not null;column:secret" json:"-"`
	TemplateID  string `gorm:"size:100;not null;default:'';column:template_id" json:"template_id"`
	AppID       string `gorm:"size:100;not null;default:'';column:app_id" json:"app_id"`
	Region      string `gorm:"size:50;not null;default:'';column:region" json:"region"`
	TemplateVar string `gorm:"size:50;not null;default:'';column:template_var" json:"template_var"`
	Enabled     bool   `gorm:"not null;column:enabled" json:"enabled"`

	UpdatedBy string `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName returns the table of owner sending services.
func (SenderConfig) TableName() string {
	return "sender_configs"
}
