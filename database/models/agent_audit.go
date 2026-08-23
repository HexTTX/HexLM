/******************************************************************************
 *  File: database/models/agent_audit.go
 *  Description: Data models for agent / audit, providing AgentAuditRecord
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
	"gorm.io/gorm"
	"time"
)

// AgentAuditRecord 代理商提卡审计记录
type AgentAuditRecord struct {
	RecordID  string         `gorm:"primaryKey;type:varchar(36);column:record_id" json:"id"`
	CreatedAt time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`

	// 卡密信息
	CardID   string `gorm:"index;not null;type:varchar(36);column:card_id" json:"card_id"`
	CardCode string `gorm:"size:32;not null;column:card_code" json:"card_code"`

	// 归属应用
	AppID string `gorm:"index;not null;type:varchar(36);column:app_id" json:"app_id"`

	// 代理商
	AgentID   string `gorm:"index;not null;type:varchar(36);column:agent_id" json:"agent_id"`
	AgentName string `gorm:"size:64;column:agent_name" json:"agent_name"` // 冗余存储

	// 商品信息
	ProductName string `gorm:"size:100;column:product_name" json:"product_name"`

	// 供货订单
	SupplyOrderID string `gorm:"index;type:varchar(36);column:supply_order_id" json:"supply_order_id"`
	SupplyOrder   string `gorm:"size:32;column:supply_order" json:"supply_order"` // 订单号

	// 提取时间
	FetchTime time.Time `gorm:"column:fetch_time" json:"fetch_time"`

	// 使用信息
	UseTime *time.Time `gorm:"column:use_time" json:"use_time"`
	UseUser string     `gorm:"size:64;column:use_user" json:"use_user"` // 使用者用户名

	// 状态: unused, used, expired
	Status string `gorm:"index:idx_agent_audit_records_user_status,priority:2;size:20;default:'unused';column:status" json:"status"`

	// 所属管理员（用于权限验证）
	UserID string `gorm:"index;index:idx_agent_audit_records_user_status,priority:1;not null;type:varchar(36);column:user_id" json:"user_id"`
}

// TableName 指定表名
func (AgentAuditRecord) TableName() string {
	return "agent_audit_records"
}

// AuditRecordStatus 审计记录状态枚举
const (
	AuditRecordStatusUnused  = "unused"
	AuditRecordStatusUsed    = "used"
	AuditRecordStatusExpired = "expired"
)
