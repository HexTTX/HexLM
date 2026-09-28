/******************************************************************************
 *  File: database/models/product.go
 *  Description: Data models for product, providing Product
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

// Product 商品
type Product struct {
	ProductID string         `gorm:"primaryKey;type:varchar(36);column:product_id" json:"id"`
	CreatedAt time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`

	// 归属应用
	AppID string `gorm:"index;not null;type:varchar(36);column:app_id" json:"app_id"`

	// 商品信息
	Name          string  `gorm:"index:idx_product_name;size:100;not null;column:name" json:"name"`
	Description   string  `gorm:"size:500;column:description" json:"description"`
	Type          string  `gorm:"size:20;not null;column:type" json:"type"`
	Price         float64 `gorm:"type:decimal(10,2);not null;column:price" json:"price"`
	OriginalPrice float64 `gorm:"type:decimal(10,2);default:0;column:original_price" json:"original_price"`

	// 充值值
	TimeValue         int    `gorm:"default:0;column:time_value" json:"time_value"`
	PointsValue       int    `gorm:"default:0;column:points_value" json:"points_value"`
	IsPermanent       bool   `gorm:"default:false;column:is_permanent" json:"is_permanent"`
	IsUnlimitedPoints bool   `gorm:"default:false;column:is_unlimited_points" json:"is_unlimited_points"`
	CardUsageType     string `gorm:"size:20;not null;default:'login';column:card_usage_type" json:"card_usage_type"`
	UnbindQuota       int    `gorm:"not null;default:0;column:unbind_quota" json:"unbind_quota"`

	// 库存
	Stock int `gorm:"default:-1;column:stock" json:"stock"`
	Sold  int `gorm:"default:0;column:sold" json:"sold"`

	// 状态: active, inactive, soldout
	Status string `gorm:"size:20;default:'active';column:status;index" json:"status"`

	// 排序
	SortOrder int `gorm:"default:0;column:sort_order" json:"sort_order"`

	// 单笔购买数量上限。它不标识或累计游客身份。
	MaxQuantityPerOrder int `gorm:"not null;default:1;column:max_quantity_per_order" json:"max_quantity_per_order"`
}

// TableName 指定表名
func (Product) TableName() string {
	return "products"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (p *Product) BeforeCreate(tx *gorm.DB) (err error) {
	if p.ProductID == "" {
		p.ProductID = uuid.New().String()
	}
	return nil
}

// ProductStatus 商品状态枚举
const (
	ProductStatusActive   = "active"
	ProductStatusInactive = "inactive"
	ProductStatusSoldout  = "soldout"
)

// ProductType 商品类型枚举
const (
	ProductTypeTime   = "time"
	ProductTypePoints = "points"
	ProductTypeCombo  = "combo"
	ProductTypeUnbind = "unbind"
)

// CardUsageType 卡密用途类型
const (
	CardUsageLogin    = "login"    // 登录卡：允许登录，首次登录绑定用户后可二次登录
	CardUsageRecharge = "recharge" // 充值卡：仅允许充值，不可登录
	CardUsageUnbind   = "unbind"   // 解绑卡：用于设备转绑
)
