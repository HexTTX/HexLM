/******************************************************************************
 *  File: database/models/shop_payment_receipt.go
 *  Description: Data models for shop / payment / receipt, providing ShopPaymentReceipt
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
	ShopPaymentReceiptStatusPending      = "pending"
	ShopPaymentReceiptStatusVerified     = "verified"
	ShopPaymentReceiptStatusRejected     = "rejected"
	ShopPaymentReceiptStatusManualReview = "manual_review"
)

// ShopPaymentReceipt is the durable, canonical payment fact for a shop order.
// ReceiptKey is derived from provider, channel scope and trade number and is
// unique so repeated callbacks cannot create a second payment fact.
type ShopPaymentReceipt struct {
	ReceiptID string `gorm:"primaryKey;type:varchar(36);column:receipt_id" json:"id"`
	AppID     string `gorm:"index:idx_shop_payment_receipts_app;not null;type:varchar(36);column:app_id" json:"app_id"`
	OrderID   string `gorm:"uniqueIndex:idx_shop_payment_receipts_order;not null;type:varchar(36);column:order_id" json:"order_id"`

	Provider         string `gorm:"size:32;not null;index:idx_shop_payment_receipts_provider_trade,priority:1;column:provider" json:"provider"`
	PaymentChannelID string `gorm:"size:36;not null;index:idx_shop_payment_receipts_channel;column:payment_channel_id" json:"payment_channel_id"`
	ChannelScope     string `gorm:"size:128;not null;column:channel_scope" json:"channel_scope"`
	TradeNo          string `gorm:"size:128;not null;index:idx_shop_payment_receipts_provider_trade,priority:2;column:trade_no" json:"trade_no"`
	Currency         string `gorm:"size:3;not null;column:currency" json:"currency"`
	AmountMinor      int64  `gorm:"not null;column:amount_minor" json:"amount_minor"`
	ReceiptKey       string `gorm:"uniqueIndex:idx_shop_payment_receipts_key;size:64;not null;column:receipt_key" json:"-"`

	Status         string     `gorm:"size:20;not null;default:'pending';index:idx_shop_payment_receipts_status;column:status" json:"status"`
	PaidAt         *time.Time `gorm:"column:paid_at" json:"paid_at,omitempty"`
	VerifiedAt     *time.Time `gorm:"column:verified_at" json:"verified_at,omitempty"`
	VerifiedBy     string     `gorm:"size:36;not null;default:'';column:verified_by" json:"-"`
	FailureReason  string     `gorm:"size:255;not null;default:'';column:failure_reason" json:"failure_reason,omitempty"`
	LifecycleFence int64      `gorm:"not null;default:0;column:lifecycle_fence" json:"-"`
	CreatedAt      time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (ShopPaymentReceipt) TableName() string { return "shop_payment_receipts" }

func (r *ShopPaymentReceipt) BeforeCreate(tx *gorm.DB) error {
	if r.ReceiptID == "" {
		r.ReceiptID = uuid.NewString()
	}
	return nil
}
