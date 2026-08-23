/******************************************************************************
 *  File: database/models/verification_code.go
 *  Description: Data models for verification / code, providing VerificationCode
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

// VerificationCode 验证码模型
type VerificationCode struct {
	ID        uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt *time.Time `gorm:"index;column:deleted_at" json:"-"`

	AppID       string     `gorm:"index:idx_verification_app_type;index:idx_verification_app_code;not null;size:36;column:app_id" json:"app_id"`
	Code        string     `gorm:"index:idx_verification_app_code;not null;size:64;column:code" json:"-"`
	CodeSalt    string     `gorm:"size:32;not null;default:'';column:code_salt" json:"-"`
	CodeVersion string     `gorm:"size:10;not null;default:v1;column:code_version" json:"-"`
	Type        string     `gorm:"index:idx_verification_app_type;not null;size:20;column:type" json:"type"` // register, reset_pwd, login, recharge
	Target      string     `gorm:"index:idx_verification_app_type;not null;size:100;column:target" json:"-"` // 邮箱或手机号
	Used        bool       `gorm:"default:false;column:used" json:"used"`
	UsedAt      *time.Time `gorm:"column:used_at" json:"used_at"`
	ExpiresAt   time.Time  `gorm:"column:expires_at" json:"expires_at"`
	IP          string     `gorm:"size:50;column:ip" json:"ip"`
}

// TableName 指定表名
func (VerificationCode) TableName() string {
	return "verification_codes"
}
