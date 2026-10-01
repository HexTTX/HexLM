/******************************************************************************
 *  File: database/models/logs.go
 *  Description: Data models for logs, providing OperationLog and related types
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

// OperationLog 操作日志
type OperationLog struct {
	LogID     string    `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	CreatedAt time.Time `gorm:"index:idx_operation_logs_user_app_created,priority:3,sort:desc;index:idx_operation_logs_user_created,priority:2,sort:desc" json:"created_at"`

	// 归属
	AppID  string `gorm:"index;index:idx_operation_logs_user_app_created,priority:2;type:varchar(36)" json:"app_id"`                                                            // 可为空字符串表示全局操作
	UserID string `gorm:"index;index:idx_operation_logs_user_app_created,priority:1;index:idx_operation_logs_user_created,priority:1;not null;type:varchar(36)" json:"user_id"` // 操作人（管理员）

	// 操作信息
	Module   string `gorm:"size:50;not null" json:"module"`          // 模块: user, card, order, agent...
	Action   string `gorm:"size:50;not null" json:"action"`          // 动作: create, update, delete, batch...
	TargetID string `gorm:"index;type:varchar(36)" json:"target_id"` // 操作目标ID
	Detail   string `gorm:"type:text" json:"detail"`                 // 详情JSON

	// 请求信息
	IP        string `gorm:"size:45" json:"ip"`
	UserAgent string `gorm:"size:255" json:"user_agent"`

	// 结果
	Success bool   `gorm:"default:true" json:"success"`
	Error   string `gorm:"size:500" json:"error"`
}

// TableName 指定表名
func (OperationLog) TableName() string {
	return "operation_logs"
}
