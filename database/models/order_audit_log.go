/******************************************************************************
 *  File: database/models/order_audit_log.go
 *  Description: Data models for order / audit / logging, providing OrderAuditLog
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

// OrderAuditLog 订单审计日志
type OrderAuditLog struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 订单信息
	OrderID string `gorm:"index;not null;type:varchar(36)" json:"order_id"`
	OrderNo string `gorm:"index;size:32;not null" json:"order_no"`

	// 操作类型
	Action string `gorm:"size:50;not null" json:"action"` // ORDER_CREATED, ORDER_PAID, ORDER_DELIVERED, ORDER_CANCELLED, REFUND_REQUESTED, REFUND_COMPLETED

	// 操作详情
	Detail string `gorm:"type:text" json:"detail"` // JSON 格式的详情

	// 操作前后状态
	BeforeStatus string `gorm:"size:20" json:"before_status"`
	AfterStatus  string `gorm:"size:20" json:"after_status"`

	// 操作人
	OperatorID   string `gorm:"size:36" json:"operator_id"`   // 操作人ID
	OperatorName string `gorm:"size:64" json:"operator_name"` // 操作人名称
	OperatorType string `gorm:"size:20" json:"operator_type"` // user, admin, system, callback

	// 来源信息
	Source string `gorm:"size:50" json:"source"` // web, api, callback, cron
	IP     string `gorm:"size:45" json:"ip"`

	// 关联信息
	AppID string `gorm:"index;type:varchar(36)" json:"app_id"`
}

// TableName 指定表名
func (OrderAuditLog) TableName() string {
	return "order_audit_logs"
}

// BeforeCreate 创建前的钩子
func (l *OrderAuditLog) BeforeCreate(tx *gorm.DB) error {
	if l.ID == "" {
		l.ID = uuid.New().String()
	}
	return nil
}

// OrderAuditAction 审计操作类型
const (
	OrderAuditCreated           = "ORDER_CREATED"        // 订单创建
	OrderAuditPaid              = "ORDER_PAID"           // 订单支付
	OrderAuditRecharging        = "ORDER_RECHARGING"     // 开始充值
	OrderAuditDelivered         = "ORDER_DELIVERED"      // 订单发货
	OrderAuditCompleted         = "ORDER_COMPLETED"      // 订单完成
	OrderAuditCancelled         = "ORDER_CANCELLED"      // 订单取消
	OrderAuditExpired           = "ORDER_EXPIRED"        // 订单过期
	OrderAuditRefundRequested   = "REFUND_REQUESTED"     // 退款申请
	OrderAuditRefundProcessing  = "REFUND_PROCESSING"    // 退款处理中
	OrderAuditRefundCompleted   = "REFUND_COMPLETED"     // 退款完成
	OrderAuditRefundFailed      = "REFUND_FAILED"        // 退款失败
	OrderAuditStatusChanged     = "ORDER_STATUS_CHANGED" // 状态变更
	OrderAuditPaymentRejected   = "PAYMENT_REJECTED"     // 支付回调已拒绝
	OrderAuditFulfillmentFailed = "FULFILLMENT_FAILED"   // 支付履约失败
)

// OrderAuditLogInput names the fields used to create an order audit record.
// Keeping the database handle in the input makes the write contract explicit
// without exposing a long positional argument list to callers.
type OrderAuditLogInput struct {
	DB           *gorm.DB
	Order        *Order
	Action       string
	Detail       string
	BeforeStatus string
	AfterStatus  string
	OperatorID   string
	OperatorName string
	OperatorType string
	Source       string
	IP           string
}

// CreateOrderAuditLog creates an audit record without a status transition.
func CreateOrderAuditLog(input OrderAuditLogInput) error {
	input.BeforeStatus = input.Order.Status
	input.AfterStatus = input.Order.Status
	return input.DB.Create(newOrderAuditLog(input)).Error
}

// CreateOrderAuditLogWithStatusChange creates an audit record with a status transition.
func CreateOrderAuditLogWithStatusChange(input OrderAuditLogInput) error {
	return input.DB.Create(newOrderAuditLog(input)).Error
}

func newOrderAuditLog(input OrderAuditLogInput) *OrderAuditLog {
	return &OrderAuditLog{
		OrderID:      input.Order.OrderID,
		OrderNo:      input.Order.OrderNo,
		Action:       input.Action,
		Detail:       input.Detail,
		BeforeStatus: input.BeforeStatus,
		AfterStatus:  input.AfterStatus,
		OperatorID:   input.OperatorID,
		OperatorName: input.OperatorName,
		OperatorType: input.OperatorType,
		Source:       input.Source,
		IP:           input.IP,
		AppID:        input.Order.AppID,
	}
}
