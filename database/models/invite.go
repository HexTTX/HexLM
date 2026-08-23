/******************************************************************************
 *  File: database/models/invite.go
 *  Description: Data models for invite, providing InviteCode and related types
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

// InviteCode 邀请码
type InviteCode struct {
	CodeID string `gorm:"primaryKey;type:varchar(36);column:code_id" json:"code_id"`
	AppID  string `gorm:"not null;type:varchar(36);column:app_id;index" json:"app_id"`

	// 邀请码
	Code string `gorm:"uniqueIndex;size:16;not null;column:code;index" json:"code"`

	// 归属
	InviterID string `gorm:"not null;type:varchar(36);column:inviter_id;index" json:"inviter_id"`

	// 奖励规则
	RewardType     string `gorm:"size:20;default:'points';column:reward_type" json:"reward_type"`
	RewardTime     int    `gorm:"default:0;column:reward_time" json:"reward_time"`
	RewardPoints   int    `gorm:"default:0;column:reward_points" json:"reward_points"`
	RewardCardType string `gorm:"size:32;column:reward_card_type" json:"reward_card_type"`

	// 使用限制
	MaxUses   int `gorm:"default:0;column:max_uses" json:"max_uses"`
	UsedCount int `gorm:"default:0;column:used_count" json:"used_count"`

	// 有效期
	ValidFrom  time.Time  `gorm:"not null;column:valid_from" json:"valid_from"`
	ValidUntil *time.Time `gorm:"column:valid_until" json:"valid_until"`

	// 状态
	Status string `gorm:"size:20;default:'active';column:status;index" json:"status"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 指定表名
func (InviteCode) TableName() string {
	return "invite_codes"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (ic *InviteCode) BeforeCreate(tx *gorm.DB) (err error) {
	if ic.CodeID == "" {
		ic.CodeID = uuid.New().String()
	}
	return nil
}

// InviteCodeStatus 邀请码状态枚举
const (
	InviteCodeStatusActive   = "active"
	InviteCodeStatusDisabled = "disabled"
	InviteCodeStatusExpired  = "expired"
)

// InviteRecord 邀请记录
type InviteRecord struct {
	RecordID string `gorm:"primaryKey;type:varchar(36);column:record_id" json:"record_id"`
	AppID    string `gorm:"not null;type:varchar(36);column:app_id" json:"app_id"`

	// 邀请关系
	InviterID  string `gorm:"not null;type:varchar(36);column:inviter_id;index" json:"inviter_id"`
	InviteeID  string `gorm:"not null;type:varchar(36);column:invitee_id;index" json:"invitee_id"`
	InviteCode string `gorm:"size:16;not null;column:invite_code" json:"invite_code"`

	// 奖励信息
	RewardType   string `gorm:"size:20;column:reward_type" json:"reward_type"`
	RewardTime   int    `gorm:"default:0;column:reward_time" json:"reward_time"`
	RewardPoints int    `gorm:"default:0;column:reward_points" json:"reward_points"`
	RewardCardID string `gorm:"type:varchar(36);column:reward_card_id" json:"reward_card_id"`

	// 奖励状态
	RewardStatus string `gorm:"size:20;default:'pending';column:reward_status;index" json:"reward_status"`

	// 奖励发放时间
	GrantedAt *time.Time `gorm:"column:granted_at" json:"granted_at"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 指定表名
func (InviteRecord) TableName() string {
	return "invite_records"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (ir *InviteRecord) BeforeCreate(tx *gorm.DB) (err error) {
	if ir.RecordID == "" {
		ir.RecordID = uuid.New().String()
	}
	return nil
}

// InviteRewardType 邀请奖励类型枚举
const (
	InviteRewardTypeTime   = "time"
	InviteRewardTypePoints = "points"
	InviteRewardTypeCard   = "card"
)

// InviteRewardStatus 邀请奖励状态枚举
const (
	InviteRewardStatusPending = "pending"
	InviteRewardStatusGranted = "granted"
	InviteRewardStatusExpired = "expired"
)
