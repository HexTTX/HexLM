/******************************************************************************
 *  File: database/models/supply_order.go
 *  Description: Data models for order, providing SupplyOrder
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
	"fmt"
	"gorm.io/gorm"
	"time"
)

// SupplyOrder 代理商供货订单
type SupplyOrder struct {
	ID        uint           `gorm:"primaryKey;autoIncrement;column:supply_order_id" json:"id"` // 数据库主键是 supply_order_id
	CreatedAt time.Time      `gorm:"index:idx_supply_orders_user_agent_app_created,priority:4,sort:desc;index:idx_supply_orders_user_agent_created,priority:3,sort:desc" json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 订单号
	OrderNo string `gorm:"column:order_id;uniqueIndex;size:36;not null" json:"order_no"`

	// 归属应用
	AppID string `gorm:"index;index:idx_supply_orders_user_agent_app_created,priority:3;index:idx_supply_orders_user_agent_app_status,priority:3;not null;type:varchar(36)" json:"app_id"`

	// 代理商
	AgentID   string `gorm:"index;index:idx_supply_orders_user_agent_app_created,priority:2;index:idx_supply_orders_user_agent_app_status,priority:2;index:idx_supply_orders_user_agent_created,priority:2;not null;type:varchar(36)" json:"agent_id"`
	AgentName string `gorm:"size:64" json:"agent_name"` // 冗余存储

	// 商品信息
	ProductID         string `gorm:"index;type:varchar(36)" json:"product_id"`
	ProductName       string `gorm:"size:100" json:"product_name"`
	ProductType       string `gorm:"size:20" json:"product_type"` // time, points, combo, unbind
	TimeValue         int    `gorm:"default:0" json:"time_value"`
	PointsValue       int    `gorm:"default:0" json:"points_value"`
	IsPermanent       bool   `gorm:"default:false" json:"is_permanent"`
	IsUnlimitedPoints bool   `gorm:"default:false" json:"is_unlimited_points"`
	CardUsageType     string `gorm:"size:20;not null;default:'login';column:card_usage_type" json:"card_usage_type"`
	UnbindQuota       int    `gorm:"not null;default:0;column:unbind_quota" json:"unbind_quota"`
	SnapshotStatus    string `gorm:"size:20;not null;default:'ready';column:snapshot_status" json:"snapshot_status"`
	SnapshotSource    string `gorm:"size:32;not null;default:'self';column:snapshot_source" json:"snapshot_source"`

	// 数量和价格
	Quantity   int     `gorm:"default:1" json:"quantity"`
	UnitPrice  float64 `json:"unit_price"`  // 单价（已折扣）
	TotalPrice float64 `json:"total_price"` // 总价

	// 状态: pending, processing, completed, failed
	Status string `gorm:"index:idx_supply_orders_user_agent_app_status,priority:4;size:20;default:'pending'" json:"status"`

	// 旧流程存过的卡密 (JSON 数组)，列随 C6 删除；卡号不再出现在任何供货单响应里，由游商按单取卡号
	Cards StringArray `gorm:"type:text" json:"-"`

	// 完成时间
	CompletedAt *time.Time `json:"completed_at"`

	// 备注
	Remark      string `gorm:"size:255" json:"remark"`
	AdminRemark string `gorm:"size:255" json:"admin_remark"`

	// 所属管理员（用于权限验证）
	UserID string `gorm:"index;index:idx_supply_orders_user_agent_app_created,priority:1;index:idx_supply_orders_user_agent_app_status,priority:1;index:idx_supply_orders_user_agent_created,priority:1;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (SupplyOrder) TableName() string {
	return "supply_orders"
}

// SupplyOrderStatus 供货订单状态枚举
const (
	SupplyOrderStatusPending    = "pending"
	SupplyOrderStatusProcessing = "processing"
	SupplyOrderStatusCompleted  = "completed"
	SupplyOrderStatusFailed     = "failed"
)

const (
	SupplyOrderSnapshotReady        = "ready"
	SupplyOrderSnapshotManualReview = "manual_review"

	SupplyOrderSnapshotSourceSelf                  = "self"
	SupplyOrderSnapshotSourceLegacyProductBackfill = "legacy_product_backfill"
	SupplyOrderSnapshotSourceAdminProduct          = "admin_product"
)

// GenerateSupplyOrderNo 生成供货订单号
func GenerateSupplyOrderNo() string {
	return fmt.Sprintf("SUP%s%04d", time.Now().Format("20060102150405"), time.Now().Nanosecond()%10000)
}

// BeforeCreate 创建前生成订单号
func (o *SupplyOrder) BeforeCreate(tx *gorm.DB) error {
	if o.OrderNo == "" {
		o.OrderNo = GenerateSupplyOrderNo()
	}
	return nil
}
