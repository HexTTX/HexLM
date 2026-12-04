package models

import "time"

const (
	ConsoleMFAPrincipalUser  = "user"
	ConsoleMFAPrincipalAgent = "agent"
)

// ConsoleTOTPCredential stores the encrypted TOTP secret and hashed one-time recovery codes
// for a console account (admin, org admin, or agent).
type ConsoleTOTPCredential struct {
	ID                string     `gorm:"primaryKey;type:varchar(64);column:id" json:"id"`
	PrincipalType     string     `gorm:"type:varchar(16);not null;uniqueIndex:idx_console_totp_principal;column:principal_type" json:"principal_type"`
	PrincipalID       string     `gorm:"type:varchar(64);not null;uniqueIndex:idx_console_totp_principal;column:principal_id" json:"principal_id"`
	SecretEncrypted   string     `gorm:"type:text;not null;column:secret_encrypted" json:"-"`
	Enabled           bool       `gorm:"not null;default:false;column:enabled" json:"enabled"`
	RecoveryCodesJSON string     `gorm:"type:text;not null;column:recovery_codes_json" json:"-"`
	LastUsedStep      int64      `gorm:"not null;default:0;column:last_used_step" json:"-"`
	EnabledAt         *time.Time `gorm:"column:enabled_at" json:"enabled_at,omitempty"`
	LastUsedAt        *time.Time `gorm:"column:last_used_at" json:"last_used_at,omitempty"`
	CreatedAt         time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt         time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (ConsoleTOTPCredential) TableName() string {
	return "console_totp_credentials"
}

// ConsolePasskey stores a registered WebAuthn/Passkey credential for passwordless console login.
type ConsolePasskey struct {
	ID             string     `gorm:"primaryKey;type:varchar(64);column:id" json:"id"`
	PrincipalType  string     `gorm:"type:varchar(16);not null;index:idx_console_passkey_principal;column:principal_type" json:"principal_type"`
	PrincipalID    string     `gorm:"type:varchar(64);not null;index:idx_console_passkey_principal;column:principal_id" json:"principal_id"`
	Name           string     `gorm:"type:varchar(128);not null;column:name" json:"name"`
	CredentialID   string     `gorm:"type:varchar(512);not null;uniqueIndex:idx_console_passkey_cred_id;column:credential_id" json:"credential_id"`
	PublicKeyCOSE  string     `gorm:"type:text;not null;column:public_key_cose" json:"-"`
	Algorithm      int        `gorm:"not null;column:algorithm" json:"algorithm"`
	SignCount      uint32     `gorm:"not null;default:0;column:sign_count" json:"sign_count"`
	Transports     string     `gorm:"type:varchar(255);not null;default:'';column:transports" json:"transports"`
	AAGUID         string     `gorm:"type:varchar(64);not null;default:'';column:aaguid" json:"aaguid"`
	BackupEligible bool       `gorm:"not null;default:false;column:backup_eligible" json:"backup_eligible"`
	BackupState    bool       `gorm:"not null;default:false;column:backup_state" json:"backup_state"`
	LastUsedAt     *time.Time `gorm:"column:last_used_at" json:"last_used_at,omitempty"`
	CreatedAt      time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (ConsolePasskey) TableName() string {
	return "console_passkeys"
}
