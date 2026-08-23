/******************************************************************************
 *  File: database/models/cloud_push_receipt.go
 *  Description: Data models for cloud / receipt, providing CloudPushReceipt
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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

// CloudPushReceipt 客户端云推送回执
type CloudPushReceipt struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	AppID         string     `gorm:"index:idx_cloud_push_receipt_scope,priority:1;not null;type:varchar(36)" json:"app_id"`
	PushID        string     `gorm:"uniqueIndex:idx_cloud_push_receipt_unique,priority:1;index:idx_cloud_push_receipt_scope,priority:2;not null;type:varchar(36)" json:"push_id"`
	LicenseUserID string     `gorm:"uniqueIndex:idx_cloud_push_receipt_unique,priority:2;index;not null;type:varchar(36)" json:"license_user_id"`
	SessionID     string     `gorm:"index;type:varchar(36)" json:"session_id"`
	ReadAt        *time.Time `json:"read_at"`
}

func (CloudPushReceipt) TableName() string {
	return "cloud_push_receipts"
}

func (item *CloudPushReceipt) BeforeCreate(tx *gorm.DB) (err error) {
	if item.ID == "" {
		item.ID = uuid.New().String()
	}
	return nil
}
