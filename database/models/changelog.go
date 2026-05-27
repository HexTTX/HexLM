package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Changelog 更新日志
type Changelog struct {
	ChangelogID string    `json:"changelog_id" gorm:"primaryKey;type:varchar(36);column:changelog_id"`
	Version     string    `json:"version" gorm:"size:50;not null"` // 版本号
	Date        string    `json:"date" gorm:"size:20;not null"`    // 发布日期
	Tag         string    `json:"tag" gorm:"size:20"`              // 标签: latest, stable, beta
	Changes     string    `json:"changes" gorm:"type:text"`        // JSON 格式的变更列表
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// BeforeCreate 创建前的钩子：生成 UUID
func (c *Changelog) BeforeCreate(tx *gorm.DB) (err error) {
	if c.ChangelogID == "" {
		c.ChangelogID = uuid.New().String()
	}
	return
}

// ChangeItem 变更项
type ChangeItem struct {
	Type string `json:"type"` // feature, fix, improve, breaking
	Desc string `json:"desc"` // 变更描述
}
