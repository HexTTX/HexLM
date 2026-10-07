/******************************************************************************
 *  File: database/models/cloud.go
 *  Description: Data models for cloud, providing CloudStorage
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
