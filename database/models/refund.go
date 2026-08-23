/******************************************************************************
 *  File: database/models/refund.go
 *  Description: Data models for refund, providing Refund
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
	"github.com/google/uuid"
	"gorm.io/gorm"
	"time"
)

// Refund 退款记录
type Refund struct {
	RefundID string `gorm:"primaryKey;type:varchar(36);column:refund_id" json:"id"`
	OrderID  string `gorm:"not null;type:varchar(36);column:order_id;index" json:"order_id"`
	OrderNo  string `gorm:"not null;size:32;column:order_no;index" json:"order_no"`
	AppID    string `gorm:"not null;type:varchar(36);column:app_id" json:"app_id"`
	// RefundOrderKey is populated only while a refund is pending, processing or
	// successfully settled. Its unique index prevents two live settlements for
	// the same order while allowing cancelled/failed history to remain.
	RefundOrderKey *string `gorm:"type:varchar(36);column:refund_order_key" json:"-"`

	// 退款信息
	RefundNo          string  `gorm:"uniqueIndex;size:32;not null;column:refund_no" json:"refund_no"`
	RefundAmount      float64 `gorm:"type:decimal(10,2);not null;column:refund_amount" json:"refund_amount"`
	RefundReason      string  `gorm:"size:500;column:refund_reason" json:"refund_reason"`
	Currency          string  `gorm:"size:3;not null;default:'';column:currency" json:"currency,omitempty"`
	RefundAmountMinor int64   `gorm:"not null;default:0;column:refund_amount_minor" json:"refund_amount_minor"`
	ShopOrderKey      *string `gorm:"uniqueIndex:idx_refunds_shop_order_key;size:36;column:shop_order_key" json:"-"`

	// 退款方式
	RefundMethod string `gorm:"size:20;column:refund_method" json:"refund_method"`
	RefundTo     string `gorm:"size:20;column:refund_to" json:"refund_to"`

	// 第三方退款信息
	ThirdPartyNo     string `gorm:"size:64;column:third_party_no" json:"third_party_no"`
	ThirdPartyStatus string `gorm:"size:20;column:third_party_status" json:"third_party_status"`

	// 状态
	Status string `gorm:"size:20;default:'pending';column:status;index;index:idx_refunds_status_next_retry_at,priority:1" json:"status"`

	// 重试机制
	RetryCount     int        `gorm:"default:0;column:retry_count" json:"retry_count"`                                                   // 已重试次数
	MaxRetry       int        `gorm:"default:3;column:max_retry" json:"max_retry"`                                                       // 最大重试次数
	NextRetryAt    *time.Time `gorm:"column:next_retry_at;index;index:idx_refunds_status_next_retry_at,priority:2" json:"next_retry_at"` // 下次重试时间
	LastError      string     `gorm:"size:500;column:last_error" json:"last_error"`                                                      // 最后错误信息
	ClaimToken     string     `gorm:"size:64;not null;default:'';index:idx_refunds_claim_token;column:claim_token" json:"-"`
	ClaimedAt      *time.Time `gorm:"column:claimed_at" json:"-"`
	ClaimExpiresAt *time.Time `gorm:"index:idx_refunds_claim_expires_at;column:claim_expires_at" json:"-"`
	LifecycleFence int64      `gorm:"not null;default:0;column:lifecycle_fence" json:"-"`

	// 审批信息
	ApplicantID    string     `gorm:"type:varchar(36);column:applicant_id" json:"applicant_id"`
	ApproverID     string     `gorm:"type:varchar(36);column:approver_id" json:"approver_id"`
	ApprovedAt     *time.Time `gorm:"column:approved_at" json:"approved_at"`
	ApprovalRemark string     `gorm:"size:500;column:approval_remark" json:"approval_remark"`

	// 时间戳
	CreatedAt   time.Time  `gorm:"column:created_at;index" json:"created_at"`
	UpdatedAt   time.Time  `gorm:"column:updated_at" json:"updated_at"`
	CompletedAt *time.Time `gorm:"column:completed_at" json:"completed_at"`
}

// TableName 指定表名
func (Refund) TableName() string {
	return "refunds"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (r *Refund) BeforeCreate(tx *gorm.DB) (err error) {
	if r.RefundID == "" {
		r.RefundID = uuid.New().String()
	}
	if r.MaxRetry == 0 {
		r.MaxRetry = 3
	}
	if refundUsesOrderKey(r.Status) && r.RefundOrderKey == nil {
		key := r.OrderID
		r.RefundOrderKey = &key
	}
	return nil
}

// RefundStatus 退款状态枚举
const (
	RefundStatusPending    = "pending"
	RefundStatusProcessing = "processing"
	RefundStatusSuccess    = "success"
	RefundStatusFailed     = "failed"
	RefundStatusCancelled  = "cancelled"
)

// CanRetry 是否可以重试
func (r *Refund) CanRetry() bool {
	return r.Status == RefundStatusFailed && r.RetryCount < r.MaxRetry
}

// ShouldRetryNow 是否应该立即重试
func (r *Refund) ShouldRetryNow() bool {
	if !r.CanRetry() {
		return false
	}
	if r.NextRetryAt == nil {
		return true
	}
	return time.Now().After(*r.NextRetryAt)
}

func refundUsesOrderKey(status string) bool {
	switch status {
	case RefundStatusPending, RefundStatusProcessing, RefundStatusSuccess:
		return true
	default:
		return false
	}
}
