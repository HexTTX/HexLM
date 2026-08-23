/******************************************************************************
 *  File: database/models/device.go
 *  Description: Data models for device, providing Device and related types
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
)

// Device 设备信息
type Device struct {
	DeviceID string `gorm:"primaryKey;type:varchar(128);column:device_id" json:"id"`
	AppID    string `gorm:"not null;type:varchar(36);column:app_id;index" json:"app_id"`

	// 设备基本信息
	DeviceType     string `gorm:"size:20;column:device_type" json:"device_type"`
	DeviceBrand    string `gorm:"size:50;column:device_brand" json:"device_brand"`
	DeviceModel    string `gorm:"size:100;column:device_model" json:"device_model"`
	OSName         string `gorm:"size:50;column:os_name" json:"os_name"`
	OSVersion      string `gorm:"size:50;column:os_version" json:"os_version"`
	BrowserName    string `gorm:"size:50;column:browser_name" json:"browser_name"`
	BrowserVersion string `gorm:"size:50;column:browser_version" json:"browser_version"`

	// 设备指纹
	Fingerprint string `gorm:"size:64;column:fingerprint;index" json:"fingerprint"`

	// 统计信息
	FirstSeenAt time.Time `gorm:"not null;column:first_seen_at" json:"first_seen_at"`
	LastSeenAt  time.Time `gorm:"not null;column:last_seen_at;index" json:"last_seen_at"`
	UserCount   int       `gorm:"default:0;column:user_count" json:"user_count"`

	// 状态
	Status string `gorm:"size:20;default:'normal';column:status;index" json:"status"`

	// 备注
	Remark string `gorm:"size:500;column:remark" json:"remark"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 指定表名
func (Device) TableName() string {
	return "devices"
}

// DeviceType 设备类型枚举
const (
	DeviceTypeMobile  = "mobile"
	DeviceTypeDesktop = "desktop"
	DeviceTypeLaptop  = "laptop"
	DeviceTypeTablet  = "tablet"
)

// DeviceStatus 设备状态枚举
const (
	DeviceStatusNormal      = "normal"
	DeviceStatusBlacklisted = "blacklisted"
	DeviceStatusSuspicious  = "suspicious"
)

// DeviceBlacklist 设备黑名单
type DeviceBlacklist struct {
	BlacklistID string `gorm:"primaryKey;type:varchar(36);column:blacklist_id" json:"blacklist_id"`
	AppID       string `gorm:"not null;type:varchar(36);column:app_id" json:"app_id"`

	// 黑名单信息
	DeviceID    string `gorm:"type:varchar(128);column:device_id;index" json:"device_id"`
	DeviceInfo  string `gorm:"size:200;column:device_info" json:"device_info"`
	Fingerprint string `gorm:"size:64;column:fingerprint;index" json:"fingerprint"`
	IPAddress   string `gorm:"size:45;column:ip_address;index" json:"ip_address"`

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
func (DeviceBlacklist) TableName() string {
	return "device_blacklist"
}

// BlacklistReasonType 黑名单原因类型枚举
const (
	BlacklistReasonTypeFraud      = "fraud"
	BlacklistReasonTypeAbuse      = "abuse"
	BlacklistReasonTypeViolation  = "violation"
	BlacklistReasonTypeSuspicious = "suspicious"
)

// BlacklistStatus 黑名单状态枚举
const (
	BlacklistStatusActive  = "active"
	BlacklistStatusExpired = "expired"
	BlacklistStatusLifted  = "lifted"
)
