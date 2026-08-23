/******************************************************************************
 *  File: database/models/payment_limit_reservation.go
 *  Description: Data models for payment / rate limit, providing PaymentLimitBucket and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import "time"

const (
	PaymentLimitScopeBuyer    = "buyer"
	PaymentLimitScopeChannel  = "channel"
	PaymentLimitScopePlatform = "platform"

	PaymentLimitPlatformScopeKey = "platform"

	PaymentLimitReservationStatusReserved = "reserved"
	PaymentLimitReservationStatusSettled  = "settled"
	PaymentLimitReservationStatusReleased = "released"
	PaymentLimitReservationStatusBlocked  = "blocked"
)

// PaymentLimitBucket stores exact daily committed and settled payment amounts in fen.
type PaymentLimitBucket struct {
	BusinessDate   string    `gorm:"primaryKey;size:10;column:business_date" json:"business_date"`
	ScopeType      string    `gorm:"primaryKey;size:20;column:scope_type" json:"scope_type"`
	ScopeKey       string    `gorm:"primaryKey;size:100;column:scope_key" json:"scope_key"`
	ReservedAmount int64     `gorm:"not null;default:0;column:reserved_amount" json:"reserved_amount"`
	SettledAmount  int64     `gorm:"not null;default:0;column:settled_amount" json:"settled_amount"`
	CreatedAt      time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (PaymentLimitBucket) TableName() string {
	return "payment_limit_buckets"
}

// PaymentLimitReservation records which exact order owns a daily-limit commitment.
type PaymentLimitReservation struct {
	OrderID          string    `gorm:"primaryKey;size:36;column:order_id" json:"order_id"`
	OrderNo          string    `gorm:"uniqueIndex;size:32;not null;column:order_no" json:"order_no"`
	BusinessDate     string    `gorm:"size:10;not null;column:business_date" json:"business_date"`
	BuyerScopeKey    string    `gorm:"size:100;not null;column:buyer_scope_key" json:"buyer_scope_key"`
	ChannelScopeKey  string    `gorm:"size:100;not null;column:channel_scope_key" json:"channel_scope_key"`
	PlatformScopeKey string    `gorm:"size:100;not null;column:platform_scope_key" json:"platform_scope_key"`
	AmountFen        int64     `gorm:"not null;column:amount_fen" json:"amount_fen"`
	Status           string    `gorm:"size:20;not null;column:status" json:"status"`
	FailureReason    string    `gorm:"size:64;not null;default:'';column:failure_reason" json:"failure_reason"`
	CreatedAt        time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (PaymentLimitReservation) TableName() string {
	return "payment_limit_reservations"
}
