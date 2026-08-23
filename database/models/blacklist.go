/******************************************************************************
 *  File: database/models/blacklist.go
 *  Description: Data models for blacklist, providing IPBlacklist and related types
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

// IPBlacklist IP黑名单
type IPBlacklist struct {
	BlacklistID string `gorm:"primaryKey;type:varchar(36);column:blacklist_id" json:"blacklist_id"`
	AppID       string `gorm:"type:varchar(36);column:app_id" json:"app_id"`

	// IP 信息
	IPAddress string `gorm:"size:45;not null;column:ip_address;index" json:"ip_address"`
	IPRange   string `gorm:"size:50;column:ip_range" json:"ip_range"`

	// 封禁原因
	Reason     string `gorm:"size:500;column:reason" json:"reason"`
	ReasonType string `gorm:"size:50;column:reason_type" json:"reason_type"`

	// 封禁期限
	BannedAt    time.Time  `gorm:"not null;column:banned_at" json:"banned_at"`
	BannedUntil *time.Time `gorm:"column:banned_until" json:"banned_until"`

	// 操作人
	OperatorID   string `gorm:"type:varchar(36);column:operator_id" json:"operator_id"`
	OperatorType string `gorm:"size:20;column:operator_type" json:"operator_type"`

	// 状态
	Status string `gorm:"size:20;default:'active';column:status;index" json:"status"`

	// 统计
	BlockCount    int        `gorm:"default:0;column:block_count" json:"block_count"`
	LastBlockedAt *time.Time `gorm:"column:last_blocked_at" json:"last_blocked_at"`

	// 解封信息
	LiftedAt   *time.Time `gorm:"column:lifted_at" json:"lifted_at"`
	LiftedBy   string     `gorm:"type:varchar(36);column:lifted_by" json:"lifted_by"`
	LiftReason string     `gorm:"size:500;column:lift_reason" json:"lift_reason"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 指定表名
func (IPBlacklist) TableName() string {
	return "ip_blacklist"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (ib *IPBlacklist) BeforeCreate(tx *gorm.DB) (err error) {
	if ib.BlacklistID == "" {
		ib.BlacklistID = uuid.New().String()
	}
	return nil
}

// UserBlacklist 用户黑名单
type UserBlacklist struct {
	BlacklistID string `gorm:"primaryKey;type:varchar(36);column:blacklist_id" json:"blacklist_id"`
	AppID       string `gorm:"not null;type:varchar(36);column:app_id;index" json:"app_id"`

	// 用户信息
	UserID   string `gorm:"not null;type:varchar(36);column:user_id;index" json:"user_id"`
	Username string `gorm:"size:64;column:username" json:"username"`

	// 封禁原因
	Reason     string `gorm:"size:500;column:reason" json:"reason"`
	ReasonType string `gorm:"size:50;column:reason_type" json:"reason_type"`

	// 封禁期限
	BannedAt    time.Time  `gorm:"not null;column:banned_at" json:"banned_at"`
	BannedUntil *time.Time `gorm:"column:banned_until" json:"banned_until"`

	// 操作人
	OperatorID   string `gorm:"type:varchar(36);column:operator_id" json:"operator_id"`
	OperatorType string `gorm:"size:20;column:operator_type" json:"operator_type"`

	// 状态
	Status string `gorm:"size:20;default:'active';column:status;index" json:"status"`

	// 解封信息
	LiftedAt   *time.Time `gorm:"column:lifted_at" json:"lifted_at"`
	LiftedBy   string     `gorm:"type:varchar(36);column:lifted_by" json:"lifted_by"`
	LiftReason string     `gorm:"size:500;column:lift_reason" json:"lift_reason"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 指定表名
func (UserBlacklist) TableName() string {
	return "user_blacklist"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (ub *UserBlacklist) BeforeCreate(tx *gorm.DB) (err error) {
	if ub.BlacklistID == "" {
		ub.BlacklistID = uuid.New().String()
	}
	return nil
}
