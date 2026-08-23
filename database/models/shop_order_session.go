/******************************************************************************
 *  File: database/models/shop_order_session.go
 *  Description: Data models for shop / order / session, providing ShopOrderSession
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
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

// ShopOrderSession is a revocable, short-lived guest order access session.
// Only the hash of the bearer token is stored.
type ShopOrderSession struct {
	SessionID string `gorm:"primaryKey;type:varchar(36);column:session_id" json:"id"`
	OrderID   string `gorm:"index:idx_shop_order_sessions_order;not null;type:varchar(36);column:order_id" json:"order_id"`
	AppID     string `gorm:"index:idx_shop_order_sessions_app;not null;type:varchar(36);column:app_id" json:"app_id"`

	TokenHash  string     `gorm:"uniqueIndex:idx_shop_order_sessions_token_hash;size:64;not null;column:token_hash" json:"-"`
	ExpiresAt  time.Time  `gorm:"index:idx_shop_order_sessions_expiry;not null;column:expires_at" json:"expires_at"`
	RevokedAt  *time.Time `gorm:"index:idx_shop_order_sessions_revoked_at;column:revoked_at" json:"-"`
	LastUsedAt *time.Time `gorm:"column:last_used_at" json:"-"`

	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (ShopOrderSession) TableName() string { return "shop_order_sessions" }

func (s *ShopOrderSession) BeforeCreate(tx *gorm.DB) error {
	if s.SessionID == "" {
		s.SessionID = uuid.NewString()
	}
	return nil
}
