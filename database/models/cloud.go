/******************************************************************************
 *  File: database/models/cloud.go
 *  Description: Data models for cloud, providing CloudConfig and related types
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

// CloudConfig 云配置（远程配置下发）
type CloudConfig struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 归属应用
	AppID string `gorm:"index;not null;type:varchar(36)" json:"app_id"`

	// 配置信息
	Key              string  `gorm:"index:idx_cloud_config_key;size:100;not null" json:"key"`
	ClientVisibleKey *string `gorm:"size:100" json:"-"`
	Value            string  `gorm:"type:text" json:"value"`
	Type             string  `gorm:"size:20;default:'string'" json:"type"` // string, number, boolean, json
	Description      string  `gorm:"size:255" json:"description"`

	// 版本控制
	Version int `gorm:"default:1" json:"version"`

	// 状态
	Status string `gorm:"size:20;default:'active'" json:"status"`

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (CloudConfig) TableName() string {
	return "cloud_configs"
}

func (item *CloudConfig) BeforeCreate(tx *gorm.DB) (err error) {
	if item.ID == "" {
		item.ID = uuid.New().String()
	}
	if item.Status == "" {
		item.Status = CloudConfigStatusActive
	}
	item.SetClientVisibleKey()
	return nil
}

// SetClientVisibleKey maintains the database-backed client visibility invariant.
func (item *CloudConfig) SetClientVisibleKey() {
	if item.Status != CloudConfigStatusActive {
		item.ClientVisibleKey = nil
		return
	}
	visibleKey := item.Key
	item.ClientVisibleKey = &visibleKey
}

// CloudConfigKeyReconciliationCase records a legacy duplicate active-key group.
type CloudConfigKeyReconciliationCase struct {
	AppID            string     `gorm:"primaryKey;type:varchar(36);column:app_id" json:"app_id"`
	Key              string     `gorm:"primaryKey;size:100;column:config_key" json:"key"`
	ConfigIDs        string     `gorm:"type:text;not null;column:config_ids" json:"config_ids"`
	Status           string     `gorm:"size:20;not null;column:status" json:"status"`
	ResolvedConfigID *string    `gorm:"type:varchar(36);column:resolved_config_id" json:"resolved_config_id,omitempty"`
	ResolvedByUserID *string    `gorm:"type:varchar(36);column:resolved_by_user_id" json:"resolved_by_user_id,omitempty"`
	ResolvedAt       *time.Time `gorm:"column:resolved_at" json:"resolved_at,omitempty"`
	CreatedAt        time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (CloudConfigKeyReconciliationCase) TableName() string {
	return "cloud_config_key_reconciliation_cases"
}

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

// CloudPush 云推送消息
type CloudPush struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 归属应用
	AppID string `gorm:"index;not null;type:varchar(36)" json:"app_id"`

	// 推送内容
	Title   string `gorm:"size:200;not null" json:"title"`
	Content string `gorm:"type:text" json:"content"`
	Data    string `gorm:"type:text" json:"data"` // 附加数据JSON

	// 推送类型
	Type string `gorm:"size:20;default:'notification'" json:"type"` // notification, message, command

	// 目标
	TargetType  string `gorm:"size:20;not null" json:"target_type"` // all, user, device
	TargetValue string `gorm:"type:text" json:"target_value"`       // 目标值

	// 定时
	ScheduledAt *time.Time `gorm:"index:idx_cloud_pushes_status_scheduled_at,priority:2" json:"scheduled_at"`
	SentAt      *time.Time `json:"sent_at"`

	// 状态
	Status        string `gorm:"size:20;default:'pending';index:idx_cloud_pushes_status_scheduled_at,priority:1" json:"status"` // pending, sent, failed, cancelled
	FailureReason string `gorm:"size:64;default:''" json:"failure_reason,omitempty"`

	// 统计
	TotalCount   int `gorm:"default:0" json:"total_count"`   // 目标用户数
	SuccessCount int `gorm:"default:0" json:"success_count"` // 服务端已匹配、可供客户端拉取的目标数
	FailCount    int `gorm:"default:0" json:"fail_count"`    // 失败数
	ReadCount    int `gorm:"default:0" json:"read_count"`    // 已读数

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (CloudPush) TableName() string {
	return "cloud_pushes"
}

func (item *CloudPush) BeforeCreate(tx *gorm.DB) (err error) {
	if item.ID == "" {
		item.ID = uuid.New().String()
	}
	return nil
}

// CloudPushStatus 推送状态
const (
	CloudPushStatusPending   = "pending"
	CloudPushStatusSent      = "sent"
	CloudPushStatusFailed    = "failed"
	CloudPushStatusCancelled = "cancelled"
)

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

// UserStorage 用户云存储（KV存储）
type UserStorage struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 归属（复合唯一索引：同一用户同一应用下 key 唯一）
	AppID         string `gorm:"uniqueIndex:idx_user_storage_unique,priority:1;not null;type:varchar(36)" json:"app_id"`
	LicenseUserID string `gorm:"uniqueIndex:idx_user_storage_unique,priority:2;not null;type:varchar(36)" json:"license_user_id"`

	// 存储内容
	Key   string `gorm:"size:100;uniqueIndex:idx_user_storage_unique,priority:3;not null" json:"key"`
	Value string `gorm:"type:text" json:"value"`

	// 配额控制
	Size int64 `gorm:"default:0" json:"size"` // 值的大小(字节)
}

// TableName 指定表名
func (UserStorage) TableName() string {
	return "user_storage"
}

func (item *UserStorage) BeforeCreate(tx *gorm.DB) (err error) {
	if item.ID == "" {
		item.ID = uuid.New().String()
	}
	return nil
}

// AppVersion 应用版本信息
type AppVersion struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 归属应用
	AppID string `gorm:"index;uniqueIndex:idx_app_versions_app_version;not null;type:varchar(36)" json:"app_id"`

	// 版本信息
	Version     string `gorm:"size:50;uniqueIndex:idx_app_versions_app_version;not null" json:"version"` // 版本号 如 1.2.3
	VersionCode int    `gorm:"not null" json:"version_code"`                                             // 版本代码 如 123
	Title       string `gorm:"size:200" json:"title"`                                                    // 更新标题
	Description string `gorm:"type:text" json:"description"`                                             // 更新说明
	DownloadURL string `gorm:"size:500" json:"download_url"`                                             // 下载地址
	FileSize    int64  `gorm:"default:0" json:"file_size"`                                               // 文件大小
	FileHash    string `gorm:"size:64" json:"file_hash"`                                                 // 文件哈希

	// 版本密钥（双重用途）
	// 1. 客户端版本身份标识（验证客户端版本）
	// 2. 配置签名密钥（签名 /public/client/config 响应，防中间人攻击）
	// 客户端内置此密钥，永不传输
	// 管理后台可见，客户端接口不返回
	VersionKey string `gorm:"size:64;uniqueIndex" json:"version_key"`

	// 更新策略
	ForceUpdate bool   `gorm:"default:false" json:"force_update"`     // 是否强制更新
	MinVersion  string `gorm:"size:50" json:"min_version"`            // 最低兼容版本
	Platform    string `gorm:"size:50;default:'all'" json:"platform"` // 平台 all/windows/macos/linux/android/ios

	// 状态
	Status      string     `gorm:"size:20;default:'active'" json:"status"` // active/inactive
	SortOrder   int        `gorm:"default:0;column:sort_order" json:"sort_order"`
	PublishedAt *time.Time `json:"published_at"`

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (AppVersion) TableName() string {
	return "app_versions"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (v *AppVersion) BeforeCreate(tx *gorm.DB) (err error) {
	if v.ID == "" {
		v.ID = uuid.New().String()
	}
	return nil
}

// ========== 常量定义 ==========

// CloudConfigStatus 云配置状态
const (
	CloudConfigStatusActive   = "active"
	CloudConfigStatusInactive = "inactive"

	CloudConfigKeyReconciliationStatusPending  = "pending"
	CloudConfigKeyReconciliationStatusResolved = "resolved"
)

// CloudFunctionStatus 云函数状态
const (
	CloudFunctionStatusActive   = "active"
	CloudFunctionStatusInactive = "inactive"

	CloudFunctionTriggerManual = "manual"

	CloudFunctionTriggerReconciliationStatusPending  = "pending"
	CloudFunctionTriggerReconciliationStatusResolved = "resolved"
)

// AppVersionStatus 应用版本状态
const (
	AppVersionStatusActive   = "active"
	AppVersionStatusInactive = "inactive"
)
