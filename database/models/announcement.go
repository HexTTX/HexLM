/******************************************************************************
 *  File: database/models/announcement.go
 *  Description: Data models for announcement, providing Announcement and related types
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

// Announcement 公告
type Announcement struct {
	AnnouncementID string         `gorm:"primaryKey;type:varchar(36);column:announcement_id" json:"id"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`

	// 归属应用
	AppID string `gorm:"index;not null;type:varchar(36)" json:"app_id"`

	// 公告内容
	Title   string `gorm:"size:200;not null" json:"title"`
	Content string `gorm:"type:text" json:"content"`

	// 类型: popup(弹窗), banner(横幅), startup(启动)
	Type string `gorm:"size:20;default:'popup'" json:"type"`

	// 优先级 (数字越大越靠前)
	Priority int `gorm:"default:0" json:"priority"`

	// 状态: draft(草稿), published(已发布), archived(已归档)
	Status string `gorm:"size:20;default:'draft'" json:"status"`

	// 发布时间
	PublishedAt *time.Time `json:"published_at"`

	// 过期时间 (null表示不过期)
	ExpiresAt *time.Time `json:"expires_at"`

	// 是否置顶
	Pinned bool `gorm:"default:false" json:"pinned"`

	// 目标用户: all(所有), online(在线), vip(会员), version(指定版本)
	TargetUsers   string `gorm:"size:20;default:'all'" json:"target_users"`
	TargetVersion string `gorm:"size:50;default:''" json:"target_version"`

	// 阅读统计
	ViewCount int `gorm:"default:0" json:"view_count"`

	// 触发发送相关
	TriggerType  string `gorm:"size:20;default:''" json:"trigger_type"` // login(登录时), idle(空闲时), days(连续天数)
	TriggerValue int    `gorm:"default:0" json:"trigger_value"`         // 触发值（如连续7天）
	IdleMinutes  int    `gorm:"default:0" json:"idle_minutes"`          // 空闲分钟数

	// 公告分类: system(系统公告), user(用户公告)
	Category string `gorm:"size:20;default:'user'" json:"category"`

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36)" json:"user_id"`
}

// BeforeCreate 创建前生成UUID
func (a *Announcement) BeforeCreate(tx *gorm.DB) error {
	if a.AnnouncementID == "" {
		a.AnnouncementID = uuid.New().String()
	}
	return nil
}

// TableName 指定表名
func (Announcement) TableName() string {
	return "announcements"
}

// AnnouncementType 公告类型枚举（展示方式）
const (
	AnnouncementTypePopup  = "popup"  // 弹窗公告
	AnnouncementTypeBanner = "banner" // 横幅公告
)

// AnnouncementStatus 公告状态枚举
const (
	AnnouncementStatusDraft     = "draft"
	AnnouncementStatusPublished = "published"
	AnnouncementStatusArchived  = "archived"
)

// AnnouncementCategory 公告分类枚举
const (
	AnnouncementCategorySystem = "system" // 系统公告（启动时显示）
	AnnouncementCategoryUser   = "user"   // 用户公告（登录后显示）
)

// AnnouncementTask 公告任务（定时发送）
type AnnouncementTask struct {
	TaskID    string    `gorm:"primaryKey;type:varchar(36);column:task_id" json:"id"`
	CreatedAt time.Time `json:"created_at"`

	// 归属应用
	AppID string `gorm:"index;not null;type:varchar(36)" json:"app_id"`

	// 公告内容
	Title    string `gorm:"size:200;not null" json:"title"`
	Content  string `gorm:"type:text" json:"content"`
	Category string `gorm:"size:20;default:'user'" json:"category"`

	// 类型: popup(弹窗), banner(横幅), startup(启动)
	Type string `gorm:"size:20;default:'popup'" json:"type"`

	// 目标用户: all(所有), online(在线), vip(VIP), version(指定版本)
	Target        string `gorm:"size:20;default:'all'" json:"target"`
	TargetVersion string `gorm:"size:50" json:"target_version"`

	// 计划发送时间
	ScheduledAt time.Time `gorm:"index" json:"scheduled_at"`

	// 状态: pending(等待中), sending(发送中), completed(已完成), failed(失败), paused(已暂停), cancelled(已取消)
	Status string `gorm:"size:20;default:'pending'" json:"status"`

	// 进度 0-100
	Progress int `gorm:"default:0" json:"progress"`

	// 统计
	SentCount int `gorm:"default:0" json:"sent_count"`
	ReadCount int `gorm:"default:0" json:"read_count"`

	// 失败原因
	FailReason string `gorm:"size:500" json:"fail_reason"`

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36)" json:"user_id"`
}

func (t *AnnouncementTask) BeforeCreate(tx *gorm.DB) error {
	if t.TaskID == "" {
		t.TaskID = uuid.NewString()
	}
	return nil
}

type AnnouncementReceipt struct {
	ReceiptID      string     `gorm:"primaryKey;type:varchar(36);column:receipt_id" json:"id"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	AppID          string     `gorm:"index:idx_announcement_receipt_user,priority:1;not null;type:varchar(36);column:app_id" json:"app_id"`
	AnnouncementID string     `gorm:"uniqueIndex:idx_announcement_receipt_unique,priority:1;index;not null;type:varchar(36);column:announcement_id" json:"announcement_id"`
	UserID         string     `gorm:"uniqueIndex:idx_announcement_receipt_unique,priority:2;index:idx_announcement_receipt_user,priority:2;not null;type:varchar(36);column:user_id" json:"user_id"`
	ReadAt         *time.Time `gorm:"column:read_at" json:"read_at"`
	ConfirmedAt    *time.Time `gorm:"column:confirmed_at" json:"confirmed_at"`
}

func (r *AnnouncementReceipt) BeforeCreate(tx *gorm.DB) error {
	if r.ReceiptID == "" {
		r.ReceiptID = uuid.New().String()
	}
	return nil
}

func (AnnouncementReceipt) TableName() string {
	return "announcement_receipts"
}

// TableName 指定表名
func (AnnouncementTask) TableName() string {
	return "announcement_tasks"
}

// AnnouncementTask 状态枚举
const (
	AnnouncementTaskStatusPending     = "pending"
	AnnouncementTaskStatusSending     = "sending"
	AnnouncementTaskStatusCompleted   = "completed"
	AnnouncementTaskStatusFailed      = "failed"
	AnnouncementTaskStatusPaused      = "paused"
	AnnouncementTaskStatusCancelled   = "cancelled"
	AnnouncementTaskStatusReconciling = "reconciling"
)
