/******************************************************************************
 *  File: database/models/coupon.go
 *  Description: Data models for coupon, providing Coupon and related types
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

// Coupon 优惠券
type Coupon struct {
	CouponID string `gorm:"primaryKey;type:varchar(36);column:coupon_id" json:"id"`
	AppID    string `gorm:"not null;type:varchar(36);column:app_id;index" json:"app_id"`

	// 优惠券信息
	Code        string `gorm:"uniqueIndex;size:32;not null;column:code;index" json:"code"`
	Name        string `gorm:"size:100;not null;column:name" json:"name"`
	Description string `gorm:"size:500;column:description" json:"description"`

	// 类型
	Type string `gorm:"size:20;not null;column:type" json:"type"`

	// 折扣规则
	DiscountType  string  `gorm:"size:20;column:discount_type" json:"discount_type"`
	DiscountValue float64 `gorm:"type:decimal(10,2);default:0;column:discount_value" json:"discount_value"`

	// 赠送规则
	GiftTime   int `gorm:"default:0;column:gift_time" json:"gift_time"`
	GiftPoints int `gorm:"default:0;column:gift_points" json:"gift_points"`

	// 使用条件
	MinPurchase     float64 `gorm:"type:decimal(10,2);default:0;column:min_purchase" json:"min_purchase"`
	MaxDiscount     float64 `gorm:"type:decimal(10,2);default:0;column:max_discount" json:"max_discount"`
	ApplyToProducts string  `gorm:"type:text;column:apply_to_products" json:"apply_to_products"`

	// 限制
	TotalQuantity int `gorm:"default:0;column:total_quantity" json:"total_quantity"`
	UsedQuantity  int `gorm:"default:0;column:used_quantity" json:"used_quantity"`
	LimitPerUser  int `gorm:"default:1;column:limit_per_user" json:"limit_per_user"`

	// 有效期
	ValidFrom  time.Time `gorm:"not null;column:valid_from" json:"valid_from"`
	ValidUntil time.Time `gorm:"not null;column:valid_until;index" json:"valid_until"`

	// 状态
	Status string `gorm:"size:20;default:'active';column:status;index" json:"status"`

	// 创建者
	CreatorID string `gorm:"type:varchar(36);column:creator_id" json:"creator_id"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 指定表名
func (Coupon) TableName() string {
	return "coupons"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (c *Coupon) BeforeCreate(tx *gorm.DB) (err error) {
	if c.CouponID == "" {
		c.CouponID = uuid.New().String()
	}
	return nil
}

// CouponType 优惠券类型枚举
const (
	CouponTypeDiscount = "discount"
	CouponTypeGift     = "gift"
	CouponTypeShipping = "shipping"
)

// CouponStatus 优惠券状态枚举
const (
	CouponStatusActive   = "active"
	CouponStatusDisabled = "disabled"
	CouponStatusExpired  = "expired"
)

// UserCoupon 用户优惠券
type UserCoupon struct {
	UserCouponID string `gorm:"primaryKey;type:varchar(36);column:user_coupon_id" json:"user_coupon_id"`
	UserID       string `gorm:"not null;type:varchar(36);column:user_id;index" json:"user_id"`
	AppID        string `gorm:"not null;type:varchar(36);column:app_id" json:"app_id"`
	CouponID     string `gorm:"not null;type:varchar(36);column:coupon_id;index" json:"coupon_id"`

	// 使用信息
	OrderID string     `gorm:"type:varchar(36);column:order_id" json:"order_id"`
	UsedAt  *time.Time `gorm:"column:used_at" json:"used_at"`

	// 状态
	Status string `gorm:"size:20;default:'unused';column:status;index" json:"status"`

	// 领取来源
	Source   string `gorm:"size:50;column:source" json:"source"`
	SourceID string `gorm:"type:varchar(36);column:source_id" json:"source_id"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 指定表名
func (UserCoupon) TableName() string {
	return "user_coupons"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (uc *UserCoupon) BeforeCreate(tx *gorm.DB) (err error) {
	if uc.UserCouponID == "" {
		uc.UserCouponID = uuid.New().String()
	}
	return nil
}

// UserCouponStatus 用户优惠券状态枚举
const (
	UserCouponStatusUnused  = "unused"
	UserCouponStatusUsed    = "used"
	UserCouponStatusExpired = "expired"
)
