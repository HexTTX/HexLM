/******************************************************************************
 *  File: database/models/change_password_log.go
 *  Description: Data models for password / logging, providing ChangePasswordLog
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

// ChangePasswordLog 账号改密日志模型
type ChangePasswordLog struct {
	ID            uint      `gorm:"primarykey;autoIncrement" json:"id"`
	AppID         string    `gorm:"type:varchar(36);not null;column:app_id;index" json:"app_id"`
	Username      string    `gorm:"size:50;not null;column:username;index" json:"username"`
	EmailOrPhone  string    `gorm:"size:100;column:email_or_phone" json:"email_or_phone"`
	DeviceID      string    `gorm:"size:100;not null;column:device_id;index" json:"device_id"`
	DeviceInfo    string    `gorm:"size:255;column:device_info" json:"device_info"`
	IP            string    `gorm:"size:45;column:ip" json:"ip"`
	UserAgent     string    `gorm:"size:500;column:user_agent" json:"user_agent"`
	ClientVersion string    `gorm:"size:50;column:client_version" json:"client_version"`
	Success       bool      `gorm:"default:false;column:success;index" json:"success"`
	FailReason    string    `gorm:"size:255;column:fail_reason" json:"fail_reason"`
	CreatedAt     time.Time `gorm:"autoCreateTime;column:created_at;index" json:"created_at"`
}

// TableName 指定表名
func (ChangePasswordLog) TableName() string {
	return "change_password_logs"
}
