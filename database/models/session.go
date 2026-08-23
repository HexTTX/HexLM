/******************************************************************************
 *  File: database/models/session.go
 *  Description: Data models for session, providing Session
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

// Session 用户会话（用于在线状态跟踪）
type Session struct {
	SessionID string    `gorm:"primaryKey;type:varchar(36);column:session_id" json:"id"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`

	// 归属
	AppID  string `gorm:"index:idx_session_app_user_status,priority:1;not null;type:varchar(36);column:app_id" json:"app_id"`
	UserID string `gorm:"index:idx_session_app_user_status,priority:2;not null;type:varchar(36);column:user_id" json:"user_id"`

	// 会话标识
	SessionToken string `gorm:"uniqueIndex:idx_session_token;size:64;not null;column:session_token" json:"-"`

	// 设备信息
	DeviceID   string `gorm:"index:idx_session_device;size:128;column:device_id" json:"device_id"`
	DeviceInfo string `gorm:"size:255;column:device_info" json:"device_info"`

	// 网络信息
	IP        string `gorm:"size:45;column:ip" json:"ip"`
	UserAgent string `gorm:"size:255;column:user_agent" json:"user_agent"`

	// 心跳
	LastHeartbeatAt time.Time `gorm:"index:idx_session_heartbeat;index:idx_sessions_status_heartbeat,priority:2;column:last_heartbeat_at" json:"last_heartbeat_at"`
	LastSettledAt   time.Time `gorm:"index:idx_session_settlement;column:last_settled_at" json:"last_settled_at"`

	// 状态: online, offline
	Status string `gorm:"index:idx_session_app_user_status,priority:3;index:idx_sessions_status_heartbeat,priority:1;size:20;default:'online';column:status" json:"status"`
}

// TableName 指定表名
func (Session) TableName() string {
	return "sessions"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (s *Session) BeforeCreate(tx *gorm.DB) (err error) {
	if s.SessionID == "" {
		s.SessionID = uuid.New().String()
	}
	if s.LastSettledAt.IsZero() {
		s.LastSettledAt = s.LastHeartbeatAt
	}
	return nil
}

// SessionStatus 会话状态枚举
const (
	SessionStatusOnline  = "online"
	SessionStatusOffline = "offline"
)

// AdminConsoleAppID is the synthetic app id used for admin console sessions.
const AdminConsoleAppID = "admin"

// IsOnline 检查会话是否在线（心跳间隔内）
func (s *Session) IsOnline(heartbeatInterval int) bool {
	if heartbeatInterval <= 0 {
		heartbeatInterval = 60 // 默认60秒
	}
	// 超过 2 倍心跳间隔视为离线
	timeout := time.Duration(heartbeatInterval*2) * time.Second
	return time.Since(s.LastHeartbeatAt) < timeout
}
