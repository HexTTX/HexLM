/******************************************************************************
 *  File: database/models/transfer_log.go
 *  Description: Data models for logging, providing TransferLog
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

// TransferLog 转赠日志
type TransferLog struct {
	LogID string `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	AppID string `gorm:"type:varchar(36);not null;column:app_id;index" json:"app_id"`

	// 转赠类型
	TransferType string `gorm:"size:20;not null;column:transfer_type;index" json:"transfer_type"` // account, card

	// 转赠源
	Source string `gorm:"size:100;column:source" json:"source"` // 源用户名或源卡密

	// 转赠目标
	Target string `gorm:"size:100;column:target" json:"target"` // 目标用户名或目标卡密

	// 转赠卡密（如果是卡密转赠）
	CardCode string `gorm:"size:100;column:card_code" json:"card_code"`

	// 设备信息
	DeviceID   string `gorm:"size:100;column:device_id" json:"device_id"`
	DeviceInfo string `gorm:"size:255;column:device_info" json:"device_info"`

	// 网络信息
	IP        string `gorm:"size:45;column:ip" json:"ip"`
	UserAgent string `gorm:"size:500;column:user_agent" json:"user_agent"`

	// 客户端信息
	ClientVersion string `gorm:"size:50;column:client_version" json:"client_version"`

	// 转赠结果
	Status   string `gorm:"size:20;not null;column:status;index" json:"status"` // success, failed
	ErrorMsg string `gorm:"size:500;column:error_msg" json:"error_msg"`

	// 转赠信息
	FromUserID        string `gorm:"type:varchar(36);column:from_user_id" json:"from_user_id"`
	FromUsername      string `gorm:"size:64;column:from_username" json:"from_username"`
	ToUserID          string `gorm:"type:varchar(36);column:to_user_id" json:"to_user_id"`
	ToUsername        string `gorm:"size:64;column:to_username" json:"to_username"`
	TransferredTime   int    `gorm:"column:transferred_time" json:"transferred_time"`
	TransferredPoints int    `gorm:"column:transferred_points" json:"transferred_points"`

	// 转赠前后余额
	FromBeforeTime   int `gorm:"column:from_before_time" json:"from_before_time"`
	FromBeforePoints int `gorm:"column:from_before_points" json:"from_before_points"`
	FromAfterTime    int `gorm:"column:from_after_time" json:"from_after_time"`
	FromAfterPoints  int `gorm:"column:from_after_points" json:"from_after_points"`
	ToBeforeTime     int `gorm:"column:to_before_time" json:"to_before_time"`
	ToBeforePoints   int `gorm:"column:to_before_points" json:"to_before_points"`
	ToAfterTime      int `gorm:"column:to_after_time" json:"to_after_time"`
	ToAfterPoints    int `gorm:"column:to_after_points" json:"to_after_points"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 指定表名
func (TransferLog) TableName() string {
	return "transfer_logs"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (tl *TransferLog) BeforeCreate(tx *gorm.DB) (err error) {
	if tl.LogID == "" {
		tl.LogID = uuid.New().String()
	}
	return nil
}
