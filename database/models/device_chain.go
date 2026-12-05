package models

import "time"

// Device is one physical machine a terminal reported, keyed by a peppered hash of the reported
// identifier. It has no software line on purpose: the same machine is the same device on every
// line, and every row that points at it carries its own line.
type Device struct {
	DeviceID        string    `gorm:"primaryKey;size:36;column:device_id" json:"device_id"`
	FingerprintHash string    `gorm:"size:64;not null;uniqueIndex:idx_devices_fingerprint;column:fingerprint_hash" json:"-"`
	FirstSeenAt     time.Time `gorm:"not null;column:first_seen_at" json:"first_seen_at"`
}

// TableName returns the table of devices.
func (Device) TableName() string {
	return "devices"
}

// ReissueCredential is one device chain: the reissue key an identity holds on one device, used
// to rebuild sessions without a first authentication. A chain lives until ExpiresAt, which is
// fixed when the chain opens, or until it is revoked.
type ReissueCredential struct {
	ChainID   string `gorm:"primaryKey;size:36;column:chain_id" json:"chain_id"`
	EndUserID string `gorm:"size:36;not null;index:idx_reissue_credentials_user_device,priority:1;index:idx_reissue_credentials_app_device,priority:3;column:end_user_id" json:"end_user_id"`
	AppID     string `gorm:"size:36;not null;index:idx_reissue_credentials_app;index:idx_reissue_credentials_app_device,priority:1;column:app_id" json:"app_id"`
	DeviceID  string `gorm:"size:36;not null;index:idx_reissue_credentials_user_device,priority:2;index:idx_reissue_credentials_app_device,priority:2;column:device_id" json:"device_id"`
	// DeviceLabel is the display name the terminal reported at first authentication. It only helps
	// the owner tell devices apart and is never used to decide anything.
	DeviceLabel string `gorm:"size:64;not null;default:'';column:device_label" json:"device_label"`
	// ReissueKeyID locates the current key; it is not a secret and changes on every rotation.
	ReissueKeyID string `gorm:"size:36;not null;uniqueIndex:idx_reissue_credentials_key;column:reissue_key_id" json:"-"`
	// ReissueKey is the sealed current key. The server decrypts with it, so it cannot be a hash.
	ReissueKey string `gorm:"type:text;not null;column:reissue_key" json:"-"`
	// Generation counts rotations; a rotation only succeeds against the generation it read.
	Generation int64      `gorm:"not null;default:1;column:generation" json:"generation"`
	CreatedAt  time.Time  `gorm:"not null;column:created_at" json:"created_at"`
	ExpiresAt  time.Time  `gorm:"not null;index:idx_reissue_credentials_expires_at;column:expires_at" json:"expires_at"`
	RevokedAt  *time.Time `gorm:"column:revoked_at" json:"revoked_at,omitempty"`
}

// TableName returns the table of device chains.
func (ReissueCredential) TableName() string {
	return "reissue_credentials"
}

// Live reports whether the chain can still rebuild sessions at now.
func (c *ReissueCredential) Live(now time.Time) bool {
	return c.RevokedAt == nil && now.Before(c.ExpiresAt)
}
