/******************************************************************************
 *  File: database/models/auth_query_log.go
 *  Description: Data models for authentication / query / logging, providing AuthQueryLog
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

// AuthQueryLog 授权查询日志
type AuthQueryLog struct {
	LogID string `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	AppID string `gorm:"type:varchar(36);not null;column:app_id;index" json:"app_id"`

	// 查询类型
	QueryType string `gorm:"size:20;not null;column:query_type;index" json:"query_type"` // account, card

	// 查询目标
	Target string `gorm:"size:100;column:target" json:"target"` // 用户名或卡密

	// 设备信息
	DeviceID   string `gorm:"size:100;column:device_id" json:"device_id"`
	DeviceInfo string `gorm:"size:255;column:device_info" json:"device_info"`

	// 网络信息
	IP        string `gorm:"size:45;column:ip" json:"ip"`
	UserAgent string `gorm:"size:500;column:user_agent" json:"user_agent"`

	// 客户端信息
	ClientVersion string `gorm:"size:50;column:client_version" json:"client_version"`

	// 查询结果
	Status   string `gorm:"size:20;not null;column:status;index" json:"status"` // success, failed
	ErrorMsg string `gorm:"size:500;column:error_msg" json:"error_msg"`

	// 查询到的信息
	UserID        string `gorm:"type:varchar(36);column:user_id" json:"user_id"`
	Username      string `gorm:"size:64;column:username" json:"username"`
	BalanceTime   int    `gorm:"column:balance_time" json:"balance_time"`
	BalancePoints int    `gorm:"column:balance_points" json:"balance_points"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 指定表名
func (AuthQueryLog) TableName() string {
	return "auth_query_logs"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (aq *AuthQueryLog) BeforeCreate(tx *gorm.DB) (err error) {
	if aq.LogID == "" {
		aq.LogID = uuid.New().String()
	}
	return nil
}
