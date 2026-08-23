/******************************************************************************
 *  File: database/models/statistics.go
 *  Description: Data models for statistics, providing Statistics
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

// Statistics 统计报表
type Statistics struct {
	StatID string `gorm:"primaryKey;type:varchar(36);column:stat_id" json:"stat_id"`
	AppID  string `gorm:"not null;type:varchar(36);column:app_id;index" json:"app_id"`

	// 统计周期
	StatDate time.Time `gorm:"not null;column:stat_date;index" json:"stat_date"`
	StatType string    `gorm:"not null;size:20;column:stat_type;index" json:"stat_type"`

	// 用户统计
	TotalUsers   int `gorm:"default:0;column:total_users" json:"total_users"`
	NewUsers     int `gorm:"default:0;column:new_users" json:"new_users"`
	ActiveUsers  int `gorm:"default:0;column:active_users" json:"active_users"`
	ExpiredUsers int `gorm:"default:0;column:expired_users" json:"expired_users"`

	// 订单统计
	TotalOrders     int `gorm:"default:0;column:total_orders" json:"total_orders"`
	CompletedOrders int `gorm:"default:0;column:completed_orders" json:"completed_orders"`
	CancelledOrders int `gorm:"default:0;column:cancelled_orders" json:"cancelled_orders"`

	// 销售统计
	TotalSales  float64 `gorm:"type:decimal(10,2);default:0;column:total_sales" json:"total_sales"`
	TotalRefund float64 `gorm:"type:decimal(10,2);default:0;column:total_refund" json:"total_refund"`
	NetSales    float64 `gorm:"type:decimal(10,2);default:0;column:net_sales" json:"net_sales"`

	// 卡密统计
	TotalCards   int `gorm:"default:0;column:total_cards" json:"total_cards"`
	UsedCards    int `gorm:"default:0;column:used_cards" json:"used_cards"`
	UnusedCards  int `gorm:"default:0;column:unused_cards" json:"unused_cards"`
	ExpiredCards int `gorm:"default:0;column:expired_cards" json:"expired_cards"`

	// 在线统计
	PeakOnline int     `gorm:"default:0;column:peak_online" json:"peak_online"`
	AvgOnline  float64 `gorm:"type:decimal(10,2);default:0;column:avg_online" json:"avg_online"`

	// 代理商统计
	TotalAgents int     `gorm:"default:0;column:total_agents" json:"total_agents"`
	AgentSales  float64 `gorm:"type:decimal(10,2);default:0;column:agent_sales" json:"agent_sales"`

	// 时间戳
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 指定表名
func (Statistics) TableName() string {
	return "statistics"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (s *Statistics) BeforeCreate(tx *gorm.DB) (err error) {
	if s.StatID == "" {
		s.StatID = uuid.New().String()
	}
	return nil
}

// StatType 统计类型枚举
const (
	StatTypeDaily   = "daily"
	StatTypeWeekly  = "weekly"
	StatTypeMonthly = "monthly"
)
