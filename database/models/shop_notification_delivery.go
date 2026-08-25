/******************************************************************************
 *  File: database/models/shop_notification_delivery.go
 *  Description: Data models for shop / notification / delivery, providing ShopNotificationDelivery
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

const (
	ShopNotificationDeliveryStatusPending      = "pending"
	ShopNotificationDeliveryStatusSending      = "sending"
	ShopNotificationDeliveryStatusSent         = "sent"
	ShopNotificationDeliveryStatusFailed       = "failed"
	ShopNotificationDeliveryStatusManualReview = "manual_review"
)

// ShopNotificationDelivery is an at-least-once transactional email task keyed
// by order event and generation.
type ShopNotificationDelivery struct {
	DeliveryID string `gorm:"primaryKey;type:varchar(36);column:delivery_id" json:"id"`
	AppID      string `gorm:"index:idx_shop_notification_deliveries_app;not null;type:varchar(36);column:app_id" json:"app_id"`
	OrderID    string `gorm:"index:idx_shop_notification_deliveries_order;index:idx_shop_notification_deliveries_generation,priority:1;uniqueIndex:idx_shop_notification_deliveries_event_generation,priority:1;not null;type:varchar(36);column:order_id" json:"order_id"`

	EventType          string `gorm:"size:64;not null;column:event_type;index:idx_shop_notification_deliveries_generation,priority:2;uniqueIndex:idx_shop_notification_deliveries_event_generation,priority:2" json:"event_type"`
	GenerationID       string `gorm:"size:64;not null;column:generation_id;uniqueIndex:idx_shop_notification_deliveries_event_generation,priority:3" json:"generation_id"`
	GenerationSequence int64  `gorm:"not null;default:0;index:idx_shop_notification_deliveries_generation,priority:3;column:generation_sequence" json:"-"`
	MessageID          string `gorm:"size:255;not null;column:message_id" json:"-"`
	TemplateID         string `gorm:"size:64;not null;default:'';column:template_id" json:"template_id"`
	RecipientPreview   string `gorm:"size:255;not null;default:'';column:recipient_preview" json:"recipient_preview"`

	Status         string     `gorm:"size:20;not null;default:'pending';index:idx_shop_notification_deliveries_status;column:status" json:"status"`
	AttemptCount   int        `gorm:"not null;default:0;column:attempt_count" json:"attempt_count"`
	NextAttemptAt  *time.Time `gorm:"index:idx_shop_notification_deliveries_due;column:next_attempt_at" json:"next_attempt_at,omitempty"`
	ClaimToken     string     `gorm:"size:64;not null;default:'';index:idx_shop_notification_deliveries_claim;column:claim_token" json:"-"`
	ClaimedAt      *time.Time `gorm:"column:claimed_at" json:"-"`
	ClaimExpiresAt *time.Time `gorm:"index:idx_shop_notification_deliveries_claim_expires;column:claim_expires_at" json:"-"`
	LifecycleFence int64      `gorm:"not null;default:0;column:lifecycle_fence" json:"-"`

	ErrorMessage string     `gorm:"type:text;not null;column:error_message" json:"error_message,omitempty"`
	SentAt       *time.Time `gorm:"column:sent_at" json:"sent_at,omitempty"`
	CreatedAt    time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (ShopNotificationDelivery) TableName() string { return "shop_notification_deliveries" }

func (d *ShopNotificationDelivery) BeforeCreate(tx *gorm.DB) error {
	if d.DeliveryID == "" {
		d.DeliveryID = uuid.NewString()
	}
	return nil
}

// ShopNotificationDeliverySequence serializes generation allocation for one
// order/event pair. NextSequence is the next value assigned to a delivery.
type ShopNotificationDeliverySequence struct {
	OrderID      string `gorm:"primaryKey;type:varchar(36);column:order_id"`
	EventType    string `gorm:"primaryKey;size:64;column:event_type"`
	NextSequence int64  `gorm:"not null;default:1;column:next_sequence"`
}

func (ShopNotificationDeliverySequence) TableName() string {
	return "shop_notification_delivery_sequences"
}
