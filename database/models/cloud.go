/******************************************************************************
 *  File: database/models/cloud.go
 *  Description: Data models for cloud, providing CloudFunction and related types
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

// CloudFunction 云函数
type CloudFunction struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 归属应用
	AppID string `gorm:"index;not null;type:varchar(36)" json:"app_id"`

	// 函数信息
	Name        string `gorm:"index:idx_cloud_function_name;size:100;not null" json:"name"`
	Description string `gorm:"size:500" json:"description"`
	Code        string `gorm:"type:text" json:"code"`     // 函数代码
	Runtime     string `gorm:"size:20" json:"runtime"`    // lua, javascript
	Timeout     int    `gorm:"default:30" json:"timeout"` // 超时时间(秒)

	// 触发方式
	TriggerType   string `gorm:"size:20" json:"trigger_type"`     // manual
	TriggerConfig string `gorm:"type:text" json:"trigger_config"` // 触发配置JSON

	// 状态
	Status string `gorm:"size:20;default:'active'" json:"status"`

	// 统计
	InvokeCount   int        `gorm:"default:0" json:"invoke_count"`
	LastInvokedAt *time.Time `json:"last_invoked_at"`
	AvgDuration   float64    `gorm:"default:0" json:"avg_duration"` // 平均执行时间(ms)

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36)" json:"user_id"`
}

// CloudFunctionTriggerReconciliationCase records a legacy automatic trigger that was disabled during migration.
type CloudFunctionTriggerReconciliationCase struct {
	CloudFunctionID       string    `gorm:"primaryKey;type:varchar(36);column:cloud_function_id" json:"cloud_function_id"`
	AppID                 string    `gorm:"index;not null;type:varchar(36)" json:"app_id"`
	UserID                string    `gorm:"index;not null;type:varchar(36)" json:"user_id"`
	OriginalTriggerType   string    `gorm:"size:20;not null;column:original_trigger_type" json:"original_trigger_type"`
	OriginalTriggerConfig string    `gorm:"type:text;not null;column:original_trigger_config" json:"original_trigger_config"`
	Reason                string    `gorm:"size:64;not null" json:"reason"`
	Status                string    `gorm:"size:20;not null;default:'pending'" json:"status"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

func (CloudFunctionTriggerReconciliationCase) TableName() string {
	return "cloud_function_trigger_reconciliation_cases"
}

// TableName 指定表名
func (CloudFunction) TableName() string {
	return "cloud_functions"
}

func (item *CloudFunction) BeforeCreate(tx *gorm.DB) (err error) {
	if item.ID == "" {
		item.ID = uuid.New().String()
	}
	if item.TriggerType == "" {
		item.TriggerType = CloudFunctionTriggerManual
	}
	return nil
}

// CloudStorage 云存储文件
type CloudStorage struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 归属应用
	AppID string `gorm:"index;not null;type:varchar(36)" json:"app_id"`

	// 文件信息
	Name string `gorm:"size:200;not null" json:"name"`
	Path string `gorm:"size:500;not null" json:"path"` // 存储路径
	URL  string `gorm:"size:500" json:"url"`           // 访问URL
	Type string `gorm:"size:50" json:"type"`           // 文件类型 MIME
	Size int64  `gorm:"default:0" json:"size"`         // 文件大小(字节)
	Hash string `gorm:"size:64" json:"hash"`           // 文件哈希

	// 分类
	Category string `gorm:"size:50" json:"category"` // image, document, video, audio, other

	// 访问控制
	IsPublic bool   `gorm:"default:false" json:"is_public"`
	Password string `gorm:"size:64" json:"-"` // 访问密码

	// 统计
	DownloadCount int  `gorm:"default:0" json:"download_count"`
	DeletePending bool `gorm:"not null;default:false" json:"-"`

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (CloudStorage) TableName() string {
	return "cloud_storage"
}

func (item *CloudStorage) BeforeCreate(tx *gorm.DB) (err error) {
	if item.ID == "" {
		item.ID = uuid.New().String()
	}
	return nil
}

// CloudFunctionStatus 云函数状态
const (
	CloudFunctionStatusActive   = "active"
	CloudFunctionStatusInactive = "inactive"

	CloudFunctionTriggerManual = "manual"

	CloudFunctionTriggerReconciliationStatusPending  = "pending"
	CloudFunctionTriggerReconciliationStatusResolved = "resolved"
)
