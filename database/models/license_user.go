/******************************************************************************
 *  File: database/models/license_user.go
 *  Description: Data models for license / user, providing LicenseUser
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

// LicenseUser 授权用户（软件使用者）
type LicenseUser struct {
	UserID    string         `gorm:"primaryKey;type:varchar(36);column:user_id" json:"id"`
	CreatedAt time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`

	// 归属应用
	AppID string `gorm:"uniqueIndex:idx_license_user_app_username_unique,priority:1;index:idx_user_app_username,priority:1;index:idx_user_device_app,priority:2;index:idx_license_user_app_agent,priority:1;not null;type:varchar(36);column:app_id" json:"app_id"`

	// 归属代理（为空表示直属管理员创建）
	AgentID string `gorm:"index;index:idx_license_user_app_agent,priority:2;type:varchar(36);column:agent_id" json:"agent_id"`

	// 用户身份
	Username     string `gorm:"uniqueIndex:idx_license_user_app_username_unique,priority:2;index:idx_license_user_username;index:idx_user_app_username,priority:2;size:64;not null;column:username" json:"username"`
	PasswordHash string `gorm:"size:255;column:password_hash" json:"-"`
	Email        string `gorm:"index:idx_license_user_email;size:128;column:email" json:"email"`
	Phone        string `gorm:"size:20;column:phone" json:"phone"`

	// 账户状态: active, expired, banned, frozen
	Status string `gorm:"size:20;default:'active';column:status;index" json:"status"`

	// VIP 等级 (0=普通, 1=基础会员, 2=高级会员, 3=VIP)
	VipLevel int `gorm:"default:0;column:vip_level" json:"vip_level"`

	// 余额（按计费模式）
	BalanceTime       int  `gorm:"default:0;column:balance_time" json:"balance_time"`
	BalancePoints     int  `gorm:"default:0;column:balance_points" json:"balance_points"`
	IsPermanent       bool `gorm:"default:false;column:is_permanent" json:"is_permanent"`
	IsUnlimitedPoints bool `gorm:"default:false;column:is_unlimited_points" json:"is_unlimited_points"`

	// 设备绑定
	DeviceID         string     `gorm:"index:idx_user_device_app,priority:1;size:128;column:device_id" json:"device_id"`
	UnbindQuota      int        `gorm:"default:0;column:unbind_quota" json:"unbind_quota"`
	UnbindCountToday int        `gorm:"default:0;column:unbind_count_today" json:"unbind_count_today"`
	LastUnbindAt     *time.Time `gorm:"column:last_unbind_at" json:"last_unbind_at"`
	AdminUnbindCount int        `gorm:"default:0;column:admin_unbind_count" json:"admin_unbind_count"` // 后台强制解绑次数

	// 登录统计
	LoginCount     int        `gorm:"default:0;column:login_count" json:"login_count"`
	LoginFailCount int        `gorm:"default:0;column:login_fail_count" json:"login_fail_count"`
	LockedUntil    *time.Time `gorm:"column:locked_until" json:"locked_until"`
	LastLoginAt    *time.Time `gorm:"column:last_login_at" json:"last_login_at"`
	LastLoginIP    string     `gorm:"size:45;column:last_login_ip" json:"last_login_ip"`

	// 密码重置相关
	PendingVerifyCode    string     `gorm:"size:255;column:pending_verify_code" json:"-"`
	PendingVerifyExpires *time.Time `gorm:"column:pending_verify_expires" json:"-"`
	ResetFailCount       int        `gorm:"default:0;column:reset_fail_count" json:"-"`
	ResetLockedUntil     *time.Time `gorm:"column:reset_locked_until" json:"-"`
	LastResetAt          *time.Time `gorm:"column:last_reset_at" json:"last_reset_at"`

	// 试用标记
	TrialUsed bool `gorm:"default:false;column:trial_used" json:"trial_used"`
}

// TableName 指定表名
func (LicenseUser) TableName() string {
	return "license_users"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (lu *LicenseUser) BeforeCreate(tx *gorm.DB) (err error) {
	if lu.UserID == "" {
		lu.UserID = uuid.New().String()
	}
	return nil
}

// UserStatus 用户状态枚举
const (
	UserStatusActive  = "active"
	UserStatusExpired = "expired"
	UserStatusBanned  = "banned"
	UserStatusFrozen  = "frozen"
	UserStatusHidden  = "hidden"
)
