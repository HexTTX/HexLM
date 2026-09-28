/******************************************************************************
 *  File: database/models/order_fulfillment.go
 *  Description: Data models for order / fulfillment, providing OrderFulfillment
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
	OrderFulfillmentStatusPending      = "pending"
	OrderFulfillmentStatusProcessing   = "processing"
	OrderFulfillmentStatusDelivered    = "delivered"
	OrderFulfillmentStatusFailed       = "failed"
	OrderFulfillmentStatusManualReview = "manual_review"
	OrderFulfillmentStatusCancelling   = "cancelling"
	OrderFulfillmentStatusCancelled    = "cancelled"
	OrderFulfillmentStatusRevoking     = "revoking"
	OrderFulfillmentStatusRevoked      = "revoked"
)

// OrderFulfillment tracks durable, retryable delivery of a generated card.
// It deliberately has its own state machine instead of overloading Order.Status.
type OrderFulfillment struct {
	FulfillmentID string  `gorm:"primaryKey;type:varchar(36);column:fulfillment_id" json:"id"`
	AppID         string  `gorm:"index:idx_order_fulfillment_app;not null;type:varchar(36);column:app_id" json:"app_id"`
	OrderID       string  `gorm:"uniqueIndex:idx_order_fulfillment_order;not null;type:varchar(36);column:order_id" json:"order_id"`
	OrderNo       string  `gorm:"size:32;not null;index:idx_order_fulfillment_order_no;column:order_no" json:"order_no"`
	RedeemCodeID  *string `gorm:"uniqueIndex:idx_order_fulfillment_redeem_code;type:varchar(36);column:redeem_code_id" json:"redeem_code_id,omitempty"`

	Status       string `gorm:"size:20;not null;default:'pending';index:idx_order_fulfillment_status;column:status" json:"status"`
	ReviewReason string `gorm:"size:255;not null;default:'';column:review_reason" json:"review_reason,omitempty"`

	AttemptCount  int        `gorm:"not null;default:0;column:attempt_count" json:"attempt_count"`
	NextAttemptAt *time.Time `gorm:"index:idx_order_fulfillment_due;column:next_attempt_at" json:"next_attempt_at,omitempty"`

	ClaimToken     string     `gorm:"size:64;not null;default:'';index:idx_order_fulfillment_claim;column:claim_token" json:"-"`
	ClaimedAt      *time.Time `gorm:"column:claimed_at" json:"-"`
	ClaimExpiresAt *time.Time `gorm:"index:idx_order_fulfillment_claim_expires;column:claim_expires_at" json:"-"`
	LifecycleFence int64      `gorm:"not null;default:0;column:lifecycle_fence" json:"-"`

	RefundFreezeID *string `gorm:"type:varchar(36);index:idx_order_fulfillments_refund_freeze;column:refund_freeze_id" json:"-"`
	LastError      string  `gorm:"type:text;not null;column:last_error" json:"last_error,omitempty"`

	DeliveredAt *time.Time `gorm:"column:delivered_at" json:"delivered_at,omitempty"`
	RevokedAt   *time.Time `gorm:"column:revoked_at" json:"revoked_at,omitempty"`
	CreatedAt   time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (OrderFulfillment) TableName() string { return "order_fulfillments" }

func (f *OrderFulfillment) BeforeCreate(tx *gorm.DB) error {
	if f.FulfillmentID == "" {
		f.FulfillmentID = uuid.NewString()
	}
	return nil
}
