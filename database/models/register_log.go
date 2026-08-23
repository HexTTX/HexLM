/******************************************************************************
 *  File: database/models/register_log.go
 *  Description: Data models for registration / logging, providing RegisterLog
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

// RegisterLog 注册日志模型
type RegisterLog struct {
	ID        uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt *time.Time `gorm:"index;column:deleted_at" json:"-"`

	AppID         string `gorm:"index:idx_reg_app_device;index:idx_reg_app_ip;not null;size:36;column:app_id" json:"app_id"`
	UserID        string `gorm:"index:idx_reg_user;size:36;column:user_id" json:"user_id"`
	Username      string `gorm:"size:50;column:username" json:"username"`
	Email         string `gorm:"size:100;column:email" json:"email"`
	Phone         string `gorm:"size:20;column:phone" json:"phone"`
	DeviceID      string `gorm:"index:idx_reg_app_device;size:100;column:device_id" json:"device_id"`
	IP            string `gorm:"index:idx_reg_app_ip;size:50;column:ip" json:"ip"`
	UserAgent     string `gorm:"size:500;column:user_agent" json:"user_agent"`
	DeviceInfo    string `gorm:"size:200;column:device_info" json:"device_info"`
	ClientIP      string `gorm:"size:50;column:client_ip" json:"client_ip"`
	ClientVersion string `gorm:"size:20;column:client_version" json:"client_version"`
	Status        string `gorm:"size:20;column:status" json:"status"` // success, failed
	ErrorMsg      string `gorm:"size:500;column:error_msg" json:"error_msg"`
}

// TableName 指定表名
func (RegisterLog) TableName() string {
	return "register_logs"
}
