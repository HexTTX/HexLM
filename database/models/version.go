package models

import "time"

// Version is one published build of a software line together with the key pair its terminals
// trust. The build and its keys are one record: they are written together and removed together.
type Version struct {
	VersionID string `gorm:"primaryKey;size:16;column:version_id" json:"version_id"`
	AppID     string `gorm:"size:36;not null;uniqueIndex:idx_versions_app_platform_number,priority:1;index:idx_versions_app_code,priority:1;column:app_id" json:"app_id"`
	// VersionNumber is the public semantic label, unique within a platform of a line; a version
	// for all platforms takes the number on every platform.
	VersionNumber string `gorm:"size:50;not null;uniqueIndex:idx_versions_app_platform_number,priority:3;column:version_number" json:"version_number"`
	// PublicKey is "hlmv1:" and base64 of the Ed25519 and X25519 public keys; SDK builds embed it.
	PublicKey string `gorm:"size:128;not null;column:public_key" json:"public_key"`
	// PrivateKey is the sealed 32-byte seed both private keys derive from. It never leaves the
	// server.
	PrivateKey string `gorm:"type:text;not null;column:private_key" json:"-"`
	Status     string `gorm:"size:16;not null;default:active;column:status" json:"status"`
	Platform   string `gorm:"size:16;not null;default:all;uniqueIndex:idx_versions_app_platform_number,priority:2;column:platform" json:"platform"`
	// VersionCode orders builds: a terminal upgrades only to a larger code of its platform.
	VersionCode int64  `gorm:"not null;index:idx_versions_app_code,priority:2;column:version_code" json:"version_code"`
	Title       string `gorm:"size:200;not null;default:'';column:title" json:"title"`
	Notes       string `gorm:"type:text;not null;column:notes" json:"notes"`
	// CodeSignFP is the fingerprint of the line's code signing key when the version was published,
	// the key its build embeds; empty when the line had none. Only a manifest signed by that key is
	// accepted for the version, and only versions of the same fingerprint are offered to its
	// terminals.
	CodeSignFP string `gorm:"size:32;not null;default:'';column:code_sign_fp" json:"code_sign_fp"`
	// DownloadURL, Digest, SizeBytes and MinVersionCode are read from the signed manifest when it
	// is handed in; a version without a manifest leaves them empty and is never offered.
	DownloadURL string `gorm:"size:500;not null;default:'';column:download_url" json:"download_url"`
	// Digest is the lowercase hex SHA-256 of the package.
	Digest    string `gorm:"size:128;not null;default:'';column:digest" json:"digest"`
	SizeBytes int64  `gorm:"not null;default:0;column:size_bytes" json:"size_bytes"`
	// MinVersionCode is the lowest version code the package installs over; 0 means any.
	MinVersionCode int64 `gorm:"not null;default:0;column:min_version_code" json:"min_version_code"`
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

// HasManifest reports whether a signed manifest was handed in for the version.
func (v *Version) HasManifest() bool {
	return v.DownloadURL != ""
}

// Version statuses. Revocation is final: it means the key was bypassed, and restoring the
// version would trust that key again.
const (
	VersionStatusActive  = "active"
	VersionStatusRevoked = "revoked"
)

// VersionPlatformAll is the platform of a version built for every platform.
const VersionPlatformAll = "all"

// VersionPlatforms lists the platforms a version can target; all is the default.
var VersionPlatforms = []string{VersionPlatformAll, "windows", "macos", "linux", "android", "ios"}
