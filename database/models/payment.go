/******************************************************************************
 *  File: database/models/payment.go
 *  Description: Data models for payment, providing PaymentChannel and related types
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

// PaymentChannel 支付渠道
type PaymentChannel struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 渠道信息
	Name   string `gorm:"size:50;not null" json:"name"` // 显示名称
	Code   string `gorm:"size:32;not null" json:"code"` // 渠道代码: alipay, wechat, card...
	Type   string `gorm:"size:20;not null" json:"type"` // 类型: online(在线), offline(线下), card(卡密)
	Icon   string `gorm:"size:255" json:"icon"`         // 图标
	Remark string `gorm:"size:100" json:"remark"`       // 备注说明

	// 配置 (JSON)
	Config string `gorm:"type:text" json:"config"` // 支付配置（加密存储）

	// 费率
	FeeRate  float64 `gorm:"default:0" json:"fee_rate"`  // 手续费率 (百分比)
	FixedFee float64 `gorm:"default:0" json:"fixed_fee"` // 固定手续费

	// 限额
	MinAmount float64 `gorm:"default:0" json:"min_amount"` // 最小金额
	MaxAmount float64 `gorm:"default:0" json:"max_amount"` // 最大金额 (0表示不限)

	// 状态
	Status    string `gorm:"size:20;default:'active'" json:"status"` // active, inactive, testing
	SortOrder int    `gorm:"default:0" json:"sort_order"`

	// 健康检查
	HealthStatus    string     `gorm:"size:20;default:'unknown'" json:"health_status"` // healthy, unhealthy, unknown
	LastHealthCheck *time.Time `json:"last_health_check"`                              // 上次检查时间
	HealthMessage   string     `gorm:"size:255" json:"health_message"`                 // 健康检查消息
	LatencyMs       int        `gorm:"default:0" json:"latency_ms"`                    // 响应延迟(毫秒)

	// 统计
	TotalAmount float64 `gorm:"default:0" json:"total_amount"` // 累计交易额
	TotalCount  int     `gorm:"default:0" json:"total_count"`  // 累计交易笔数

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (PaymentChannel) TableName() string {
	return "payment_channels"
}

// BeforeCreate 创建前生成支付渠道 ID。
func (p *PaymentChannel) BeforeCreate(tx *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	return nil
}

// PaymentChannelStatus 支付渠道状态
const (
	PaymentChannelStatusActive   = "active"
	PaymentChannelStatusInactive = "inactive"
	PaymentChannelStatusTesting  = "testing"
)

// Promotion 促销活动
type Promotion struct {
	ChannelID string         `gorm:"primaryKey;type:varchar(36);column:channel_id" json:"channel_id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 归属应用 (空字符串表示全局)
	AppID string `gorm:"index;type:varchar(36)" json:"app_id"`

	// 活动信息
	Name        string `gorm:"size:100;not null" json:"name"`
	Description string `gorm:"size:500" json:"description"`
	Banner      string `gorm:"size:255" json:"banner"`    // 活动banner图
	Code        string `gorm:"size:64;index" json:"code"` // coupon 类型的商城优惠代码

	// 活动类型: discount(折扣), gift(赠送), coupon(优惠券), bundle(捆绑)
	Type string `gorm:"size:20;not null" json:"type"`

	// 折扣规则
	DiscountType  string  `gorm:"size:20" json:"discount_type"`    // percent(百分比), fixed(固定金额)
	DiscountValue float64 `gorm:"default:0" json:"discount_value"` // 折扣值

	// 赠送规则
	GiftTime   int `gorm:"default:0" json:"gift_time"`   // 赠送时间
	GiftPoints int `gorm:"default:0" json:"gift_points"` // 赠送点数

	// 使用条件
	MinPurchase   float64 `gorm:"default:0" json:"min_purchase"`    // 最低消费
	MaxUsageTotal int     `gorm:"default:0" json:"max_usage_total"` // 总使用次数限制 (0不限)
	MaxUsageUser  int     `gorm:"default:0" json:"max_usage_user"`  // 每用户使用次数限制

	// 适用范围
	ApplyToProducts string `gorm:"type:text" json:"apply_to_products"` // 适用商品ID列表 (JSON)
	ApplyToUsers    string `gorm:"size:50" json:"apply_to_users"`      // all, new, vip

	// 时间
	StartAt *time.Time `json:"start_at"`
	EndAt   *time.Time `json:"end_at"`

	// 状态
	Status string `gorm:"size:20;default:'draft'" json:"status"` // draft, active, paused, ended

	// 统计
	UsageCount  int     `gorm:"default:0" json:"usage_count"`
	TotalSaving float64 `gorm:"default:0" json:"total_saving"` // 累计优惠金额

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (Promotion) TableName() string {
	return "promotions"
}

// BeforeCreate 创建前生成促销活动 ID。
func (p *Promotion) BeforeCreate(tx *gorm.DB) error {
	if p.ChannelID == "" {
		p.ChannelID = uuid.New().String()
	}
	return nil
}

// PromotionType 促销类型
const (
	PromotionTypeDiscount = "discount"
	PromotionTypeGift     = "gift"
	PromotionTypeCoupon   = "coupon"
	PromotionTypeBundle   = "bundle"
)

// PromotionStatus 促销状态
const (
	PromotionStatusDraft  = "draft"
	PromotionStatusActive = "active"
	PromotionStatusPaused = "paused"
	PromotionStatusEnded  = "ended"
)
