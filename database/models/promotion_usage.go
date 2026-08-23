/******************************************************************************
 *  File: database/models/promotion_usage.go
 *  Description: Data models for promotion, providing PromotionUsage
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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
	PromotionUsageStatusReserved = "reserved"
	PromotionUsageStatusConsumed = "consumed"
	PromotionUsageStatusReleased = "released"
)

// PromotionUsage records the promotional entitlement reserved for one shop order.
type PromotionUsage struct {
	UsageID    string     `gorm:"primaryKey;type:varchar(36);column:usage_id" json:"id"`
	CreatedAt  time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at" json:"updated_at"`
	ConsumedAt *time.Time `gorm:"column:consumed_at" json:"consumed_at"`
	ReleasedAt *time.Time `gorm:"column:released_at" json:"released_at"`

	PromotionID string `gorm:"index:idx_promotion_usages_promotion_buyer_status,priority:1;index;not null;type:varchar(36);column:promotion_id" json:"promotion_id"`
	AppID       string `gorm:"index;not null;type:varchar(36);column:app_id" json:"app_id"`
	OrderID     string `gorm:"uniqueIndex;not null;type:varchar(36);column:order_id" json:"order_id"`
	BuyerKey    string `gorm:"index:idx_promotion_usages_promotion_buyer_status,priority:2;size:64;column:buyer_key" json:"buyer_key"`

	DiscountAmount float64 `gorm:"type:decimal(10,2);not null;default:0;column:discount_amount" json:"discount_amount"`
	GiftTime       int     `gorm:"not null;default:0;column:gift_time" json:"gift_time"`
	GiftPoints     int     `gorm:"not null;default:0;column:gift_points" json:"gift_points"`
	Status         string  `gorm:"index:idx_promotion_usages_promotion_buyer_status,priority:3;size:16;not null;column:status" json:"status"`
}

func (PromotionUsage) TableName() string {
	return "promotion_usages"
}

func (u *PromotionUsage) BeforeCreate(tx *gorm.DB) error {
	if u.UsageID == "" {
		u.UsageID = uuid.New().String()
	}
	return nil
}
