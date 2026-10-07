package models

import "time"

// JWTKeyringID is the one row of the keyring.
const JWTKeyringID = 1

// JWTKeyring is the console token signing secret and version every instance signs with. Rotating it
// writes here first; instances that did not rotate pick it up within a minute. The secret is sealed
// with the storage key.
type JWTKeyring struct {
	ID        int       `gorm:"primaryKey;column:id" json:"-"`
	Version   int       `gorm:"not null;column:version" json:"version"`
	Secret    string    `gorm:"type:text;not null;column:secret" json:"-"`
	UpdatedAt time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of the signing keyring.
func (JWTKeyring) TableName() string {
	return "jwt_keyrings"
}
