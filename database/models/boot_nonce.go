package models

import "time"

// BootNonce records one successful first authentication of a line by the SHA-256 of its inner
// nonce. It is the replay check of first authentication: the same sealed identity sent again
// within the boot time window finds its row and is refused before any slow hash. Only passed
// authentications get a row, and rows older than the window are purged, since a frame that old
// already fails the timestamp check.
type BootNonce struct {
	AppID     string    `gorm:"primaryKey;size:36;column:app_id" json:"app_id"`
	NonceHash string    `gorm:"primaryKey;size:64;column:nonce_hash" json:"-"`
	CreatedAt time.Time `gorm:"not null;index:idx_boot_nonces_created;column:created_at" json:"created_at"`
}

// TableName returns the table of first authentication nonces.
func (BootNonce) TableName() string {
	return "boot_nonces"
}
