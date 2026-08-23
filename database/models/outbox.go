/******************************************************************************
 *  File: database/models/outbox.go
 *  Description: Data models for outbox, providing OutboxTask
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-01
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
	"github.com/google/uuid"
)

// OutboxTask 外发任务（邮件/短信/验证码）
type OutboxTask struct {
	ID         string     `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`

	// 任务类型: email_verify / email_reset / sms_verify / sms_reset
	Type string `gorm:"size:30;not null;index" json:"type"`

	// 接收方
	Recipient string `gorm:"size:200;not null" json:"recipient"`

	// 载荷（JSON）
	Payload string `gorm:"type:text" json:"payload"`

	// 状态: pending / processing / completed / failed
	Status string `gorm:"size:20;default:'pending';index" json:"status"`

	// 重试次数
	RetryCount int `gorm:"default:0" json:"retry_count"`
	MaxRetries int `gorm:"default:3" json:"max_retries"`

	// 最后一次错误
	LastError string `gorm:"type:text" json:"last_error,omitempty"`

	// 计划发送时间（null 表示立即）
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`

	// 实际完成时间
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

func (OutboxTask) TableName() string { return "outbox_tasks" }

func (o *OutboxTask) BeforeCreate(tx *gorm.DB) error {
	if o.ID == "" {
		o.ID = uuid.New().String()
	}
	return nil
}
