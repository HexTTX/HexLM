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
