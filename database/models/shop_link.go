/******************************************************************************
 *  File: database/models/shop_link.go
 *  Description: Data models for shop, providing ShopLink
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-29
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

const (
	ShopLinkOwnerAdmin = "admin"
	ShopLinkOwnerAgent = "agent"

	ShopLinkStatusActive   = "active"
	ShopLinkStatusDisabled = "disabled"
)

// ShopLink 记录公开商城销售链接与内部归属。
type ShopLink struct {
	ID         string         `gorm:"primaryKey;size:36;column:id" json:"id"`
	CreatedAt  time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt  time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`
	AppID      string         `gorm:"index;size:36;not null;column:app_id" json:"app_id"`
	OwnerType  string         `gorm:"index:idx_shop_links_owner;size:16;not null;column:owner_type" json:"owner_type"`
	OwnerID    string         `gorm:"index:idx_shop_links_owner;size:64;not null;column:owner_id" json:"owner_id"`
	Sequence   int            `gorm:"not null;column:sequence" json:"sequence"`
	RawKey     string         `gorm:"uniqueIndex;size:64;not null;column:raw_key" json:"raw_key"`
	PublicCode string         `gorm:"uniqueIndex;size:32;not null;column:public_code" json:"public_code"`
	LegacyCode *string        `gorm:"uniqueIndex;size:64;column:legacy_code" json:"legacy_code,omitempty"`
	Status     string         `gorm:"index;size:16;not null;default:active;column:status" json:"status"`
}

func (ShopLink) TableName() string {
	return "shop_links"
}

func (link *ShopLink) BeforeCreate(tx *gorm.DB) error {
	if link.ID == "" {
		link.ID = uuid.New().String()
	}
	if link.Status == "" {
		link.Status = ShopLinkStatusActive
	}
	return nil
}
