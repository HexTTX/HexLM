/******************************************************************************
 *  File: database/models/script_error_log.go
 *  Description: Data models for logging, providing ScriptErrorLog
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

	"gorm.io/gorm"
)

// ScriptErrorLog 客户端脚本错误日志
type ScriptErrorLog struct {
	ID        uint           `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt time.Time      `gorm:"index:idx_script_error_user_app_created,priority:3,sort:desc;index:idx_script_error_user_created,priority:2,sort:desc;column:created_at" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`

	AppID  string `gorm:"index:idx_script_error_app_created;index:idx_script_error_user_app_created,priority:2;not null;size:36;column:app_id" json:"app_id"`
	UserID string `gorm:"index;index:idx_script_error_user_app_created,priority:1;index:idx_script_error_user_created,priority:1;not null;size:36;column:user_id" json:"user_id"`

	LicenseUserID string `gorm:"index;size:36;column:license_user_id" json:"license_user_id"`
	Username      string `gorm:"index;size:64;column:username" json:"username"`
	SessionID     string `gorm:"index;size:36;column:session_id" json:"session_id"`

	DeviceID      string `gorm:"index;size:128;column:device_id" json:"device_id"`
	DeviceInfo    string `gorm:"size:255;column:device_info" json:"device_info"`
	ClientVersion string `gorm:"size:50;column:client_version" json:"client_version"`

	IP        string `gorm:"size:45;column:ip" json:"ip"`
	UserAgent string `gorm:"size:500;column:user_agent" json:"user_agent"`

	Level     string `gorm:"index;size:20;column:level" json:"level"`
	Module    string `gorm:"index;size:50;column:module" json:"module"`
	ErrorCode string `gorm:"size:100;column:error_code" json:"error_code"`
	Message   string `gorm:"type:text;column:message" json:"message"`
	Stack     string `gorm:"type:text;column:stack" json:"stack"`
	FileName  string `gorm:"size:255;column:file_name" json:"file_name"`
	LineNo    int    `gorm:"column:line_no" json:"line_no"`
	ColumnNo  int    `gorm:"column:column_no" json:"column_no"`
	ExtraData string `gorm:"type:text;column:extra_data" json:"extra_data"`
}

// TableName 指定表名
func (ScriptErrorLog) TableName() string {
	return "script_error_logs"
}
