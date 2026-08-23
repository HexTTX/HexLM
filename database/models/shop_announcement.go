/******************************************************************************
 *  File: database/models/shop_announcement.go
 *  Description: Data models for shop / announcement, providing ShopAnnouncement
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import "time"

// 商城公告联系客服模式
const (
	ShopAnnouncementContactModeUpload = "upload" // 上传扫一扫图片，落系统存储
	ShopAnnouncementContactModeDirect = "direct" // 图片直链 URL，不落系统存储
	ShopAnnouncementContactModeLink   = "link"   // 跳转链接，商城渲染为按钮
)

// ShopAnnouncement 应用级商城公告配置（每个 app 唯一一行，保存时全量覆盖）。
type ShopAnnouncement struct {
	AppID     string    `gorm:"primaryKey;size:36;column:app_id" json:"app_id"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`

	// 启用状态：关闭或无有效内容时商城保持「暂无公告」
	Enabled bool `gorm:"not null;default:false;column:enabled" json:"enabled"`

	// 公告正文（服务端清洗后的受限 HTML，可空；title 首版可空）
	Title   string `gorm:"size:200;not null;default:'';column:title" json:"title"`
	Content string `gorm:"type:text;column:content" json:"content"`

	// 联系客服：upload 存本系统相对 URL；direct 存图片 URL；link 存 https URL
	ContactEnabled bool   `gorm:"not null;default:false;column:contact_enabled" json:"contact_enabled"`
	ContactMode    string `gorm:"size:16;not null;default:'link';column:contact_mode" json:"contact_mode"`
	ContactLabel   string `gorm:"size:50;not null;default:'';column:contact_label" json:"contact_label"`
	ContactValue   string `gorm:"size:500;not null;default:'';column:contact_value" json:"contact_value"`

	// 最后编辑的管理员
	UpdatedBy string `gorm:"size:36;not null;default:'';column:updated_by" json:"updated_by"`
}

// TableName 指定表名
func (ShopAnnouncement) TableName() string {
	return "shop_announcements"
}
