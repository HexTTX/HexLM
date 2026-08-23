/******************************************************************************
 *  File: database/models/client_config_nonce.go
 *  Description: Data models for client / configuration / nonce, providing ClientConfigNonce
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ClientConfigNonce records a consumed public client configuration nonce. The
// composite unique index on (app_id, nonce_hash) scopes replay protection to
// each application. NonceHash is a SHA-256 digest; raw client nonces are never
// persisted.
type ClientConfigNonce struct {
	ID        string    `gorm:"primaryKey;type:varchar(36);column:id" json:"id"`
	AppID     string    `gorm:"size:36;not null;uniqueIndex:idx_client_config_nonces_app_hash,priority:1;column:app_id" json:"app_id"`
	NonceHash string    `gorm:"size:64;not null;uniqueIndex:idx_client_config_nonces_app_hash,priority:2;column:nonce_hash" json:"-"`
	ExpiresAt time.Time `gorm:"not null;index:idx_client_config_nonces_expires_at;column:expires_at" json:"expires_at"`
	CreatedAt time.Time `gorm:"not null;column:created_at" json:"created_at"`
}

func (ClientConfigNonce) TableName() string {
	return "client_config_nonces"
}

func (n *ClientConfigNonce) BeforeCreate(tx *gorm.DB) error {
	if n.ID == "" {
		n.ID = uuid.New().String()
	}
	return nil
}
