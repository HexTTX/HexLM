/******************************************************************************
 *  File: database/models/agent.go
 *  Description: Data models for agent, providing StringArray and related types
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
	"database/sql/driver"
	"encoding/json"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"time"
)

// StringArray 自定义类型用于存储字符串数组
type StringArray []string

// Scan 实现 sql.Scanner 接口
func (a *StringArray) Scan(value interface{}) error {
	if value == nil {
		*a = []string{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		str, ok := value.(string)
		if !ok {
			*a = []string{}
			return nil
		}
		bytes = []byte(str)
	}
	return json.Unmarshal(bytes, a)
}

// Value 实现 driver.Valuer 接口
func (a StringArray) Value() (driver.Value, error) {
	if a == nil {
		return "[]", nil
	}
	bytes, err := json.Marshal(a)
	return string(bytes), err
}

// Agent 代理商
type Agent struct {
	AgentID   string         `gorm:"primaryKey;type:varchar(36);column:agent_id" json:"id"`
	CreatedAt time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`

	// 基本信息
	Name    string `gorm:"index:idx_agent_name;size:64;not null;column:name" json:"name"`
	Contact string `gorm:"size:64;column:contact" json:"contact"`
	Phone   string `gorm:"size:20;column:phone" json:"phone"`
	Email   string `gorm:"index:idx_agent_email;size:100;column:email" json:"email"`

	// 等级: gold, silver, bronze
	Level string `gorm:"size:20;default:'bronze';column:level" json:"level"`

	// 状态: active, inactive, pending
	Status string `gorm:"size:20;default:'pending';column:status;index" json:"status"`

	// 折扣率 (0-100，代表百分比)
	DiscountRate float64 `gorm:"type:decimal(5,2);default:100;column:discount_rate" json:"discount_rate"`

	// 余额
	Balance float64 `gorm:"type:decimal(10,2);default:0;column:balance" json:"balance"`

	// 统计
	TotalSales  float64 `gorm:"type:decimal(10,2);default:0;column:total_sales" json:"total_sales"`
	TotalOrders int     `gorm:"default:0;column:total_orders" json:"total_orders"`

	// 佣金比例 (0-100)
	CommissionRate float64 `gorm:"type:decimal(5,2);default:0;column:commission_rate" json:"commission_rate"`

	// 授权应用 (JSON 数组，存储 app_id 字符串)
	AuthorizedApps StringArray `gorm:"type:text;column:authorized_apps" json:"authorized_apps"`

	// 委托权限 (JSON 数组，存储能力格名称)：会长放给游商代做的操作，取值见 AgentGrants
	GrantedCfg StringArray `gorm:"type:text;column:granted_cfg" json:"granted_cfg"`

	// 最后活跃时间
	LastActive *time.Time `gorm:"column:last_active" json:"last_active_at"`

	// 所属管理员
	UserID string `gorm:"index;not null;type:varchar(36);column:user_id" json:"user_id"`

	// 登录凭证（如果代理商需要登录）
	Username     string `gorm:"size:64;uniqueIndex;column:username" json:"username"`
	PasswordHash string `gorm:"size:128;column:password_hash" json:"-"`

	// 备注
	Remark string `gorm:"size:500;column:remark" json:"remark"`
}

// TableName 指定表名
func (Agent) TableName() string {
	return "agents"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (a *Agent) BeforeCreate(tx *gorm.DB) (err error) {
	if a.AgentID == "" {
		a.AgentID = uuid.New().String()
	}
	return nil
}

// AgentLevel 代理等级枚举
const (
	AgentLevelGold   = "gold"
	AgentLevelSilver = "silver"
	AgentLevelBronze = "bronze"
)

// AgentStatus 代理状态枚举
const (
	AgentStatusActive   = "active"
	AgentStatusInactive = "inactive"
	AgentStatusPending  = "pending"
)

// 委托权限能力格：重置口令（含给纯第三方身份设置账密）、挂失补发与解绑第三方
const (
	AgentGrantUserPwdReset = "UserPwdReset"
	AgentGrantDogSwap      = "DogSwap"
	AgentGrantOAuthUnbind  = "OAuthUnbind"
)

// AgentGrants 列出会长可以放给游商的全部能力格
var AgentGrants = []string{AgentGrantUserPwdReset, AgentGrantDogSwap, AgentGrantOAuthUnbind}

// IsAgentGrant 判断名称是否为可委托的能力格
func IsAgentGrant(name string) bool {
	for _, grant := range AgentGrants {
		if grant == name {
			return true
		}
	}
	return false
}

// HasGrant 判断会长是否给这个游商开了某项委托权限
func (a *Agent) HasGrant(name string) bool {
	if a == nil {
		return false
	}
	for _, grant := range a.GrantedCfg {
		if grant == name {
			return true
		}
	}
	return false
}
