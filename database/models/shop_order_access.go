/******************************************************************************
 *  File: database/models/shop_order_access.go
 *  Description: Data models for shop / order, providing ShopOrderAccess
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

// ShopOrderAccess stores the one-to-one credentials for a guest shop order.
// Secrets are persisted as encrypted/derived values only; the raw values never
// belong in this model or its JSON representation.
type ShopOrderAccess struct {
	AccessID  string    `gorm:"primaryKey;type:varchar(36);column:access_id" json:"id"`
	OrderID   string    `gorm:"uniqueIndex:idx_shop_order_access_order;not null;type:varchar(36);column:order_id" json:"order_id"`
	AppID     string    `gorm:"index:idx_shop_order_access_app;not null;type:varchar(36);column:app_id" json:"app_id"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`

	// EmailCiphertext is an AES-GCM envelope and EmailDigest is a keyed HMAC
	// used for equality lookup. EmailPreview is the only value safe for logs.
	EmailCiphertext string `gorm:"type:text;not null;column:email_ciphertext" json:"-"`
	EmailDigest     string `gorm:"size:64;not null;index:idx_shop_order_access_email_digest;column:email_digest" json:"-"`
	EmailPreview    string `gorm:"size:255;not null;column:email_preview" json:"email_preview"`

	QueryPasswordHash string `gorm:"type:text;not null;column:query_password_hash" json:"-"`

	RecoveryGenerationID            string     `gorm:"size:64;not null;default:'';index:idx_shop_order_access_recovery;column:recovery_generation_id" json:"-"`
	RecoveryCodeExpiresAt           *time.Time `gorm:"column:recovery_code_expires_at;index:idx_shop_order_access_recovery_expires" json:"-"`
	RecoveryCodeConsumedAt          *time.Time `gorm:"column:recovery_code_consumed_at" json:"-"`
	RecoveryCodeSendCount           int        `gorm:"not null;default:0;column:recovery_code_send_count" json:"-"`
	RecoveryCodeSendWindowStartedAt *time.Time `gorm:"column:recovery_code_send_window_started_at" json:"-"`
	RecoveryCodeLastSentAt          *time.Time `gorm:"column:recovery_code_last_sent_at" json:"-"`
	RecoveryCodeFailedAttempts      int        `gorm:"not null;default:0;column:recovery_code_failed_attempts" json:"-"`
}

func (ShopOrderAccess) TableName() string { return "shop_order_accesses" }

func (a *ShopOrderAccess) BeforeCreate(tx *gorm.DB) error {
	if a.AccessID == "" {
		a.AccessID = uuid.NewString()
	}
	return nil
}
