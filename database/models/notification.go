/******************************************************************************
 *  File: database/models/notification.go
 *  Description: Data models for notification, providing EmailLog and related types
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

// EmailLog 邮件发送记录
type EmailLog struct {
	LogID string `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	AppID string `gorm:"type:varchar(36);column:app_id;index" json:"app_id"`

	// 收件人信息
	ToEmail    string `gorm:"size:128;not null;column:to_email;index" json:"to_email"`
	ToUserID   string `gorm:"type:varchar(36);column:to_user_id" json:"to_user_id"`
	ToUsername string `gorm:"size:64;column:to_username" json:"to_username"`

	// 邮件内容
	Subject  string `gorm:"size:200;not null;column:subject" json:"subject"`
	Content  string `gorm:"type:text;column:content" json:"content"`
	Template string `gorm:"size:50;column:template" json:"template"`

	// 验证码信息（verify_code 仅存储加盐 SHA-256 哈希，不存明文）
	VerifyCode          string     `gorm:"size:64;column:verify_code" json:"verify_code"`
	VerifyCodeSalt      string     `gorm:"size:32;column:verify_code_salt" json:"-"`
	VerifyCodeExpiresAt *time.Time `gorm:"column:verify_code_expires_at" json:"verify_code_expires_at"`

	// 发送状态
	Status       string `gorm:"size:20;default:'pending';column:status;index" json:"status"`
	ErrorMessage string `gorm:"size:500;column:error_message" json:"error_message"`

	// 第三方信息
	Provider  string `gorm:"size:50;column:provider" json:"provider"`
	MessageID string `gorm:"size:100;column:message_id" json:"message_id"`

	// 重试信息
	RetryCount  int        `gorm:"default:0;column:retry_count" json:"retry_count"`
	LastRetryAt *time.Time `gorm:"column:last_retry_at" json:"last_retry_at"`

	// 时间戳
	CreatedAt time.Time  `gorm:"column:created_at;index" json:"created_at"`
	SentAt    *time.Time `gorm:"column:sent_at" json:"sent_at"`
}

// TableName 指定表名
func (EmailLog) TableName() string {
	return "email_logs"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (el *EmailLog) BeforeCreate(tx *gorm.DB) (err error) {
	if el.LogID == "" {
		el.LogID = uuid.New().String()
	}
	return nil
}

// EmailStatus 邮件状态枚举
const (
	EmailStatusPending = "pending"
	EmailStatusSending = "sending"
	EmailStatusSuccess = "success"
	EmailStatusFailed  = "failed"
	EmailStatusExpired = "expired"
)

// SMSLog 短信发送记录
type SMSLog struct {
	LogID string `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	AppID string `gorm:"type:varchar(36);column:app_id;index" json:"app_id"`

	// 收件人信息
	ToPhone    string `gorm:"size:20;not null;column:to_phone;index" json:"to_phone"`
	ToUserID   string `gorm:"type:varchar(36);column:to_user_id" json:"to_user_id"`
	ToUsername string `gorm:"size:64;column:to_username" json:"to_username"`

	// 短信内容
	Content      string `gorm:"type:text;not null;column:content" json:"content"`
	Template     string `gorm:"size:50;column:template" json:"template"`
	TemplateCode string `gorm:"size:50;column:template_code" json:"template_code"`

	// 验证码信息（verify_code 仅存储加盐 SHA-256 哈希，不存明文）
	VerifyCode          string     `gorm:"size:64;column:verify_code" json:"verify_code"`
	VerifyCodeSalt      string     `gorm:"size:32;column:verify_code_salt" json:"-"`
	VerifyCodeExpiresAt *time.Time `gorm:"column:verify_code_expires_at" json:"verify_code_expires_at"`

	// 发送状态
	Status       string `gorm:"size:20;default:'pending';column:status;index" json:"status"`
	ErrorMessage string `gorm:"size:500;column:error_message" json:"error_message"`

	// 第三方信息
	Provider  string `gorm:"size:50;column:provider" json:"provider"`
	MessageID string `gorm:"size:100;column:message_id" json:"message_id"`

	// 费用
	Cost float64 `gorm:"type:decimal(10,4);default:0;column:cost" json:"cost"`

	// 时间戳
	CreatedAt time.Time  `gorm:"column:created_at;index" json:"created_at"`
	SentAt    *time.Time `gorm:"column:sent_at" json:"sent_at"`
}

// TableName 指定表名
func (SMSLog) TableName() string {
	return "sms_logs"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (sl *SMSLog) BeforeCreate(tx *gorm.DB) (err error) {
	if sl.LogID == "" {
		sl.LogID = uuid.New().String()
	}
	return nil
}

// SMSStatus 短信状态枚举
const (
	SMSStatusPending = "pending"
	SMSStatusSending = "sending"
	SMSStatusSuccess = "success"
	SMSStatusFailed  = "failed"
	SMSStatusExpired = "expired"
)

// Notification 站内信
type Notification struct {
	NotificationID string `gorm:"primaryKey;type:varchar(36);column:notification_id" json:"id"`
	AppID          string `gorm:"not null;type:varchar(36);column:app_id;index" json:"app_id"`

	// 接收者
	UserID string `gorm:"not null;type:varchar(36);column:user_id;index" json:"user_id"`

	// 消息内容
	Title   string `gorm:"size:200;not null;column:title" json:"title"`
	Content string `gorm:"type:text;column:content" json:"content"`
	Type    string `gorm:"size:20;default:'system';column:type" json:"type"`

	// 关联信息
	RelatedType string `gorm:"size:50;column:related_type" json:"related_type"`
	RelatedID   string `gorm:"type:varchar(36);column:related_id" json:"related_id"`

	// 优先级
	Priority int `gorm:"default:0;column:priority" json:"priority"`

	// 状态
	IsRead bool       `gorm:"column:is_read;index" json:"is_read"`
	ReadAt *time.Time `gorm:"column:read_at" json:"read_at"`

	// 发送时间
	SentAt    time.Time  `gorm:"column:sent_at" json:"sent_at"`
	ExpiresAt *time.Time `gorm:"column:expires_at" json:"expires_at"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at;index" json:"created_at"`
}

// TableName 指定表名
func (Notification) TableName() string {
	return "notifications"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (n *Notification) BeforeCreate(tx *gorm.DB) (err error) {
	if n.NotificationID == "" {
		n.NotificationID = uuid.New().String()
	}
	return nil
}

// NotificationType 通知类型枚举
const (
	NotificationTypeSystem    = "system"
	NotificationTypeActivity  = "activity"
	NotificationTypePromotion = "promotion"
	NotificationTypeOrder     = "order"
)
