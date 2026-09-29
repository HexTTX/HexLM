package models

import "time"

// Version is one published build of a software line together with the key pair its terminals
// trust. The build and its keys are one record: they are written together and removed together.
type Version struct {
	VersionID string `gorm:"primaryKey;size:16;column:version_id" json:"version_id"`
	AppID     string `gorm:"size:36;not null;uniqueIndex:idx_versions_app_number,priority:1;index:idx_versions_app_code,priority:1;column:app_id" json:"app_id"`
	// VersionNumber is the public semantic label, unique within a line.
	VersionNumber string `gorm:"size:50;not null;uniqueIndex:idx_versions_app_number,priority:2;column:version_number" json:"version_number"`
	// PublicKey is "hlmv1:" and base64 of the Ed25519 and X25519 public keys; SDK builds embed it.
	PublicKey string `gorm:"size:128;not null;column:public_key" json:"public_key"`
	// PrivateKey is the sealed 32-byte seed both private keys derive from. It never leaves the
	// server.
	PrivateKey string `gorm:"type:text;not null;column:private_key" json:"-"`
	Status     string `gorm:"size:16;not null;default:active;column:status" json:"status"`
	Platform   string `gorm:"size:16;not null;default:all;column:platform" json:"platform"`
	// VersionCode orders builds: a terminal upgrades only to a larger code.
	VersionCode int64  `gorm:"not null;index:idx_versions_app_code,priority:2;column:version_code" json:"version_code"`
	Title       string `gorm:"size:200;not null;default:'';column:title" json:"title"`
	Notes       string `gorm:"type:text;not null;column:notes" json:"notes"`
	// DownloadURL, Digest, SizeBytes and MinVersion come from the signed manifest and must match
	// it; a version without a manifest leaves them empty and is never offered as an upgrade.
	DownloadURL string `gorm:"size:500;not null;default:'';column:download_url" json:"download_url"`
	Digest      string `gorm:"size:128;not null;default:'';column:digest" json:"digest"`
	SizeBytes   int64  `gorm:"not null;default:0;column:size_bytes" json:"size_bytes"`
	MinVersion  string `gorm:"size:50;not null;default:'';column:min_version" json:"min_version"`
	// Manifest and ManifestSig are the raw bytes of the manifest the owner signed with the code
	// signing key and its signature, stored and served exactly as received.
	Manifest    []byte    `gorm:"column:manifest" json:"-"`
	ManifestSig []byte    `gorm:"column:manifest_sig" json:"-"`
	CreatedAt   time.Time `gorm:"not null;column:created_at" json:"created_at"`
}

// TableName returns the table of versions.
func (Version) TableName() string {
	return "versions"
}

// Version statuses. Revocation is final: it means the key was bypassed, and restoring the
// version would trust that key again.
const (
	VersionStatusActive  = "active"
	VersionStatusRevoked = "revoked"
)

// VersionPlatforms lists the platforms a version can target; all is the default.
var VersionPlatforms = []string{"all", "windows", "macos", "linux", "android", "ios"}
