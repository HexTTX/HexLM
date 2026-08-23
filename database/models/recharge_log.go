/******************************************************************************
 *  File: database/models/recharge_log.go
 *  Description: Data models for recharge / logging, providing RechargeLog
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

// RechargeLog 充值日志
type RechargeLog struct {
	LogID string `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	AppID string `gorm:"type:varchar(36);not null;column:app_id;index" json:"app_id"`

	// 充值类型
	RechargeType string `gorm:"size:20;not null;column:recharge_type;index" json:"recharge_type"` // account, card

	// 充值目标
	Target string `gorm:"size:100;column:target" json:"target"` // 用户名或卡密

	// 充值卡密
	CardCode string `gorm:"size:100;column:card_code" json:"card_code"`

	// 设备信息
	DeviceID   string `gorm:"size:100;column:device_id" json:"device_id"`
	DeviceInfo string `gorm:"size:255;column:device_info" json:"device_info"`

	// 网络信息
	IP        string `gorm:"size:45;column:ip" json:"ip"`
	UserAgent string `gorm:"size:500;column:user_agent" json:"user_agent"`

	// 客户端信息
	ClientVersion string `gorm:"size:50;column:client_version" json:"client_version"`

	// 充值结果
	Status   string `gorm:"size:20;not null;column:status;index" json:"status"` // success, failed
	ErrorMsg string `gorm:"size:500;column:error_msg" json:"error_msg"`

	// 充值信息
	UserID      string `gorm:"type:varchar(36);column:user_id" json:"user_id"`
	Username    string `gorm:"size:64;column:username" json:"username"`
	AddedTime   int    `gorm:"column:added_time" json:"added_time"`
	AddedPoints int    `gorm:"column:added_points" json:"added_points"`

	// 充值前后余额
	BeforeTime   int `gorm:"column:before_time" json:"before_time"`
	BeforePoints int `gorm:"column:before_points" json:"before_points"`
	AfterTime    int `gorm:"column:after_time" json:"after_time"`
	AfterPoints  int `gorm:"column:after_points" json:"after_points"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 指定表名
func (RechargeLog) TableName() string {
	return "recharge_logs"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (rl *RechargeLog) BeforeCreate(tx *gorm.DB) (err error) {
	if rl.LogID == "" {
		rl.LogID = uuid.New().String()
	}
	return nil
}
