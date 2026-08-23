/******************************************************************************
 *  File: database/models/logs.go
 *  Description: Data models for logs, providing OperationLog and related types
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

// OperationLog 操作日志
type OperationLog struct {
	LogID     string    `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	CreatedAt time.Time `gorm:"index:idx_operation_logs_user_app_created,priority:3,sort:desc;index:idx_operation_logs_user_created,priority:2,sort:desc" json:"created_at"`

	// 归属
	AppID  string `gorm:"index;index:idx_operation_logs_user_app_created,priority:2;type:varchar(36)" json:"app_id"`                                                            // 可为空字符串表示全局操作
	UserID string `gorm:"index;index:idx_operation_logs_user_app_created,priority:1;index:idx_operation_logs_user_created,priority:1;not null;type:varchar(36)" json:"user_id"` // 操作人（管理员）

	// 操作信息
	Module   string `gorm:"size:50;not null" json:"module"`          // 模块: user, card, order, agent...
	Action   string `gorm:"size:50;not null" json:"action"`          // 动作: create, update, delete, batch...
	TargetID string `gorm:"index;type:varchar(36)" json:"target_id"` // 操作目标ID
	Detail   string `gorm:"type:text" json:"detail"`                 // 详情JSON

	// 请求信息
	IP        string `gorm:"size:45" json:"ip"`
	UserAgent string `gorm:"size:255" json:"user_agent"`

	// 结果
	Success bool   `gorm:"default:true" json:"success"`
	Error   string `gorm:"size:500" json:"error"`
}

// TableName 指定表名
func (OperationLog) TableName() string {
	return "operation_logs"
}

// ActivationLog 激活日志（卡密使用记录）
type ActivationLog struct {
	LogID     string    `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	CreatedAt time.Time `gorm:"index:idx_activation_logs_user_app_created,priority:3,sort:desc;index:idx_activation_logs_user_created,priority:2,sort:desc" json:"created_at"`

	// 归属
	AppID string `gorm:"index;index:idx_activation_logs_user_app_created,priority:2;not null;type:varchar(36)" json:"app_id"`

	// 卡密信息
	CardID   string `gorm:"index;not null;type:varchar(36)" json:"card_id"`
	CardCode string `gorm:"size:32;not null" json:"card_code"`
	CardType string `gorm:"size:32" json:"card_type"`

	// 用户信息
	LicenseUserID string `gorm:"index;not null;type:varchar(36)" json:"license_user_id"`
	Username      string `gorm:"index:idx_activation_log_username;size:64" json:"username"`

	// 充值内容
	TimeValue   int `gorm:"default:0" json:"time_value"`
	PointsValue int `gorm:"default:0" json:"points_value"`

	// 激活前后余额
	BeforeTime   int `gorm:"default:0" json:"before_time"`
	BeforePoints int `gorm:"default:0" json:"before_points"`
	AfterTime    int `gorm:"default:0" json:"after_time"`
	AfterPoints  int `gorm:"default:0" json:"after_points"`

	// 来源
	Source string `gorm:"size:50" json:"source"` // client, admin, agent
	IP     string `gorm:"size:45" json:"ip"`

	// 所属管理员
	UserID string `gorm:"index;index:idx_activation_logs_user_app_created,priority:1;index:idx_activation_logs_user_created,priority:1;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (ActivationLog) TableName() string {
	return "activation_logs"
}

// BalanceLog 余额变动记录
type BalanceLog struct {
	LogID     string    `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	CreatedAt time.Time `gorm:"index:idx_balance_logs_user_app_created,priority:3,sort:desc;index:idx_balance_logs_user_created,priority:2,sort:desc" json:"created_at"`

	// 归属
	AppID string `gorm:"index;index:idx_balance_logs_user_app_created,priority:2;not null;type:varchar(36)" json:"app_id"`

	// 用户
	LicenseUserID string `gorm:"index;not null;type:varchar(36)" json:"license_user_id"`
	Username      string `gorm:"index:idx_balance_log_username;size:64" json:"username"`

	// 变动类型: recharge(充值), consume(消费), deduct(扣除), compensate(补偿), expire(过期清零), admin(管理员调整)
	Type string `gorm:"size:20;not null" json:"type"`

	// 变动内容
	TimeChange   int     `gorm:"default:0" json:"time_change"` // 正数增加，负数减少
	PointsChange int     `gorm:"default:0" json:"points_change"`
	MoneyChange  float64 `gorm:"default:0" json:"money_change"` // 金额变动（代理商充值等）

	// 变动前后
	BeforeTime   int     `gorm:"default:0" json:"before_time"`
	BeforePoints int     `gorm:"default:0" json:"before_points"`
	BeforeMoney  float64 `gorm:"default:0" json:"before_money"`
	AfterTime    int     `gorm:"default:0" json:"after_time"`
	AfterPoints  int     `gorm:"default:0" json:"after_points"`
	AfterMoney   float64 `gorm:"default:0" json:"after_money"`

	// 关联
	RelatedType string `gorm:"size:50" json:"related_type"` // card, order, heartbeat, admin
	RelatedID   string `gorm:"index;type:varchar(36)" json:"related_id"`

	// 备注
	Remark string `gorm:"size:255" json:"remark"`

	// 所属管理员
	UserID string `gorm:"index;index:idx_balance_logs_user_app_created,priority:1;index:idx_balance_logs_user_created,priority:1;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (BalanceLog) TableName() string {
	return "balance_logs"
}

func (l *BalanceLog) BeforeCreate(tx *gorm.DB) error {
	if l.LogID == "" {
		l.LogID = uuid.New().String()
	}
	return nil
}

// BalanceLogType 余额变动类型枚举
const (
	BalanceLogTypeRecharge   = "recharge"
	BalanceLogTypeConsume    = "consume"
	BalanceLogTypeDeduct     = "deduct"
	BalanceLogTypeCompensate = "compensate"
	BalanceLogTypeExpire     = "expire"
	BalanceLogTypeAdmin      = "admin"
)

// UnbindLog 解绑记录/换机申请
type UnbindLog struct {
	UnbindLogID string    `gorm:"primaryKey;type:varchar(36);column:unbind_log_id" json:"unbind_log_id"`
	CreatedAt   time.Time `gorm:"index:idx_unbind_logs_user_app_created,priority:3,sort:desc;index:idx_unbind_logs_user_created,priority:2,sort:desc" json:"created_at"`

	// 归属
	AppID string `gorm:"index;index:idx_unbind_logs_user_app_created,priority:2;not null;type:varchar(36)" json:"app_id"`

	// 用户
	LicenseUserID string `gorm:"index;not null;type:varchar(36)" json:"license_user_id"`
	Username      string `gorm:"index:idx_unbind_log_username;size:64" json:"username"`

	// 设备信息
	OldDeviceID   string `gorm:"size:128" json:"old_device_id"`
	OldDeviceType string `gorm:"size:20" json:"old_device_type"` // mobile, desktop, laptop
	NewDeviceID   string `gorm:"size:128" json:"new_device_id"`  // 解绑后绑定的新设备
	NewDeviceType string `gorm:"size:20" json:"new_device_type"`

	// 解绑方式: self(自助), admin(管理员)
	Method string `gorm:"size:20" json:"method"`

	// 申请原因
	Reason string `gorm:"size:500" json:"reason"`

	// 审批状态: pending, approved, rejected
	Status      string     `gorm:"size:20;default:'pending'" json:"status"`
	ProcessedAt *time.Time `json:"processed_at"`
	ProcessedBy string     `gorm:"size:64" json:"processed_by"`

	// 费用
	Cost int `gorm:"default:0" json:"cost"` // 扣除的时间

	// 请求信息
	IP string `gorm:"size:45" json:"ip"`

	// 所属管理员
	UserID string `gorm:"index;index:idx_unbind_logs_user_app_created,priority:1;index:idx_unbind_logs_user_created,priority:1;not null;type:varchar(36)" json:"user_id"`
}

// UnbindLog 状态常量
const (
	UnbindLogStatusPending  = "pending"
	UnbindLogStatusApproved = "approved"
	UnbindLogStatusRejected = "rejected"
)

// TableName 指定表名
func (UnbindLog) TableName() string {
	return "unbind_logs"
}

// CompensationRecord 补偿记录
type CompensationRecord struct {
	RecordID  string    `gorm:"primaryKey;type:varchar(36);column:record_id" json:"record_id"`
	CreatedAt time.Time `gorm:"index:idx_compensation_records_user_app_created,priority:3,sort:desc;index:idx_compensation_records_user_created,priority:2,sort:desc" json:"created_at"`

	// 归属
	AppID string `gorm:"index;index:idx_compensation_records_user_app_created,priority:2;not null;type:varchar(36)" json:"app_id"`

	// 用户
	LicenseUserID string `gorm:"index;not null;type:varchar(36)" json:"license_user_id"`
	Username      string `gorm:"size:64" json:"username"`

	// 补偿类型：time, points, card, refund
	Type string `gorm:"size:20;default:'time'" json:"type"`

	// 补偿内容
	TimeValue   int `gorm:"default:0" json:"time_value"`
	PointsValue int `gorm:"default:0" json:"points_value"`

	// 补偿原因
	Reason string `gorm:"size:500" json:"reason"`

	// 审批状态: pending, approved, rejected
	Status      string     `gorm:"size:20;default:'pending'" json:"status"`
	ProcessedAt *time.Time `json:"processed_at"`

	// 操作人
	OperatorID   string `gorm:"index;type:varchar(36)" json:"operator_id"`
	OperatorName string `gorm:"size:64" json:"operator_name"`

	// 所属管理员
	UserID string `gorm:"index;index:idx_compensation_records_user_app_created,priority:1;index:idx_compensation_records_user_created,priority:1;not null;type:varchar(36)" json:"user_id"`
}

// CompensationRecord 状态常量
const (
	CompensationStatusPending  = "pending"
	CompensationStatusApproved = "approved"
	CompensationStatusRejected = "rejected"
)

// TableName 指定表名
func (CompensationRecord) TableName() string {
	return "compensation_records"
}

// SalesRecord 销售流水
type SalesRecord struct {
	RecordID  string    `gorm:"primaryKey;type:varchar(36);column:record_id" json:"record_id"`
	CreatedAt time.Time `gorm:"index:idx_sales_records_user_app_created,priority:3,sort:desc;index:idx_sales_records_user_created,priority:2,sort:desc" json:"created_at"`

	// 归属
	AppID string `gorm:"index;index:idx_sales_records_user_app_created,priority:2;not null;type:varchar(36)" json:"app_id"`

	// 订单信息
	OrderID   string `gorm:"index;type:varchar(36)" json:"order_id"`
	OrderNo   string `gorm:"size:32" json:"order_no"`
	OrderType string `gorm:"size:20" json:"order_type"` // product(商品), card(卡密), agent(代理)

	// 金额
	Amount         float64 `json:"amount"`          // 订单金额
	Cost           float64 `json:"cost"`            // 成本
	Profit         float64 `json:"profit"`          // 利润
	CommissionRate float64 `json:"commission_rate"` // 佣金比例
	Commission     float64 `json:"commission"`      // 佣金

	// 支付
	PaymentMethod  string     `gorm:"size:20" json:"payment_method"`
	PaymentChannel string     `gorm:"size:50" json:"payment_channel"`
	PaidAt         *time.Time `json:"paid_at"`

	// 买家信息
	BuyerType string `gorm:"size:20" json:"buyer_type"` // user, agent
	BuyerID   string `gorm:"index;type:varchar(36)" json:"buyer_id"`
	BuyerName string `gorm:"size:64" json:"buyer_name"`

	// 状态
	Status string `gorm:"size:20;default:'completed'" json:"status"`

	// 所属管理员
	UserID string `gorm:"index;index:idx_sales_records_user_app_created,priority:1;index:idx_sales_records_user_created,priority:1;not null;type:varchar(36)" json:"user_id"`
}

// TableName 指定表名
func (SalesRecord) TableName() string {
	return "sales_records"
}
