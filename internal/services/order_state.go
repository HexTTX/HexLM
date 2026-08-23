/******************************************************************************
 *  File: internal/services/order_state.go
 *  Description: Business service for order, providing RechargeStatus and related types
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

package services

import (
	"hexlm/database/models"
	"time"
)

// RechargeStatus 充值状态（派生状态）
type RechargeStatus string

const (
	RechargeStatusNotPaid     RechargeStatus = "not_paid"     // 未支付
	RechargeStatusPaidPending RechargeStatus = "paid_pending" // 已支付待充值
	RechargeStatusRecharging  RechargeStatus = "recharging"   // 充值中
	RechargeStatusSuccess     RechargeStatus = "success"      // 充值成功
	RechargeStatusFailed      RechargeStatus = "failed"       // 充值失败
	RechargeStatusClosed      RechargeStatus = "closed"       // 已关闭
)

// DerivedOrderState 派生订单状态
type DerivedOrderState struct {
	PaymentSuccess  bool           `json:"payment_success"`
	RechargeSuccess bool           `json:"recharge_success"`
	RechargeStatus  RechargeStatus `json:"recharge_status"`
	IsFinal         bool           `json:"is_final"` // 是否最终状态
}

// OrderDisplayState 订单显示状态
type OrderDisplayState struct {
	Label   string `json:"label"`   // 状态标签
	Color   string `json:"color"`   // 颜色类
	Icon    string `json:"icon"`    // 图标
	Message string `json:"message"` // 提示信息
}

// DeriveOrderState 从订单状态派生出业务状态
func DeriveOrderState(order *models.Order) DerivedOrderState {
	state := DerivedOrderState{
		PaymentSuccess:  order.PaidAt != nil,
		RechargeSuccess: order.Status == models.OrderStatusCompleted || order.DeliveredAt != nil,
	}

	switch order.Status {
	case models.OrderStatusPending:
		state.RechargeStatus = RechargeStatusNotPaid
		state.IsFinal = false

	case models.OrderStatusPaid:
		state.RechargeStatus = RechargeStatusPaidPending
		state.IsFinal = false

	case models.OrderStatusRecharging:
		state.RechargeStatus = RechargeStatusRecharging
		state.IsFinal = false

	case models.OrderStatusDelivered, models.OrderStatusCompleted:
		state.RechargeStatus = RechargeStatusSuccess
		state.RechargeSuccess = true
		state.IsFinal = true

	case models.OrderStatusRefunding:
		state.RechargeStatus = RechargeStatusFailed
		state.IsFinal = false

	case models.OrderStatusRefunded:
		state.RechargeStatus = RechargeStatusFailed
		state.IsFinal = true

	case models.OrderStatusCancelled:
		state.RechargeStatus = RechargeStatusClosed
		state.IsFinal = true

	case models.OrderStatusRefundFailed:
		// 退款失败但订单已完成
		if order.DeliveredAt != nil {
			state.RechargeStatus = RechargeStatusSuccess
			state.RechargeSuccess = true
		} else {
			state.RechargeStatus = RechargeStatusFailed
		}
		state.IsFinal = false // 可以重试退款

	default:
		state.RechargeStatus = RechargeStatusNotPaid
		state.IsFinal = false
	}

	return state
}

// GetOrderDisplayState 获取订单显示状态
func GetOrderDisplayState(order *models.Order) OrderDisplayState {
	derived := DeriveOrderState(order)

	switch derived.RechargeStatus {
	case RechargeStatusNotPaid:
		return OrderDisplayState{
			Label:   "待支付",
			Color:   "text-yellow-600",
			Icon:    "⏳",
			Message: "请完成支付",
		}

	case RechargeStatusPaidPending:
		return OrderDisplayState{
			Label:   "待充值",
			Color:   "text-blue-600",
			Icon:    "💳",
			Message: "支付成功，等待系统充值",
		}

	case RechargeStatusRecharging:
		return OrderDisplayState{
			Label:   "充值中",
			Color:   "text-blue-600",
			Icon:    "🔄",
			Message: "系统正在处理充值",
		}

	case RechargeStatusSuccess:
		return OrderDisplayState{
			Label:   "充值成功",
			Color:   "text-green-600",
			Icon:    "✓",
			Message: "余额已到账",
		}

	case RechargeStatusFailed:
		return OrderDisplayState{
			Label:   "充值失败",
			Color:   "text-red-600",
			Icon:    "✗",
			Message: "充值失败，请联系客服",
		}

	case RechargeStatusClosed:
		return OrderDisplayState{
			Label:   "已关闭",
			Color:   "text-gray-600",
			Icon:    "⊘",
			Message: "订单已关闭",
		}

	default:
		return OrderDisplayState{
			Label:   "未知状态",
			Color:   "text-gray-600",
			Icon:    "?",
			Message: "",
		}
	}
}

// CanTransitionTo 检查订单是否可以转换到目标状态
func CanTransitionTo(currentStatus, targetStatus string) bool {
	allowedTransitions := map[string][]string{
		models.OrderStatusPending:      {models.OrderStatusPaid, models.OrderStatusCancelled},
		models.OrderStatusPaid:         {models.OrderStatusRecharging, models.OrderStatusDelivered, models.OrderStatusRefunding, models.OrderStatusCancelled},
		models.OrderStatusRecharging:   {models.OrderStatusDelivered, models.OrderStatusCompleted, models.OrderStatusRefunding},
		models.OrderStatusDelivered:    {models.OrderStatusCompleted, models.OrderStatusRefunding},
		models.OrderStatusCompleted:    {},
		models.OrderStatusRefunding:    {models.OrderStatusRefunded, models.OrderStatusRefundFailed, models.OrderStatusDelivered},
		models.OrderStatusRefunded:     {},
		models.OrderStatusRefundFailed: {models.OrderStatusRefunding},
		models.OrderStatusCancelled:    {},
	}

	allowed, exists := allowedTransitions[currentStatus]
	if !exists {
		return false
	}

	for _, s := range allowed {
		if s == targetStatus {
			return true
		}
	}
	return false
}

// IsFinalStatus 检查是否为最终状态
func IsFinalStatus(status string) bool {
	finalStatuses := map[string]bool{
		models.OrderStatusCompleted: true,
		models.OrderStatusRefunded:  true,
		models.OrderStatusCancelled: true,
	}
	return finalStatuses[status]
}

// IsPaidStatus 检查是否为已支付状态
func IsPaidStatus(status string) bool {
	paidStatuses := map[string]bool{
		models.OrderStatusPaid:         true,
		models.OrderStatusRecharging:   true,
		models.OrderStatusDelivered:    true,
		models.OrderStatusCompleted:    true,
		models.OrderStatusRefunding:    true,
		models.OrderStatusRefunded:     true,
		models.OrderStatusRefundFailed: true,
	}
	return paidStatuses[status]
}

// GetPaidStatuses 获取所有已支付状态列表
func GetPaidStatuses() []string {
	return []string{
		models.OrderStatusPaid,
		models.OrderStatusRecharging,
		models.OrderStatusDelivered,
		models.OrderStatusCompleted,
		models.OrderStatusRefunding,
		models.OrderStatusRefunded,
		models.OrderStatusRefundFailed,
	}
}

// GetSuccessStatuses 获取所有成功状态列表
func GetSuccessStatuses() []string {
	return []string{
		models.OrderStatusDelivered,
		models.OrderStatusCompleted,
	}
}

// CalculateOrderDuration 计算订单处理时长
func CalculateOrderDuration(order *models.Order) time.Duration {
	if order.CreatedAt.IsZero() {
		return 0
	}

	var endTime time.Time
	if order.CompletedAt != nil {
		endTime = *order.CompletedAt
	} else if order.DeliveredAt != nil {
		endTime = *order.DeliveredAt
	} else if order.CancelledAt != nil {
		endTime = *order.CancelledAt
	} else {
		endTime = time.Now()
	}

	return endTime.Sub(order.CreatedAt)
}

// GetOrderProgress 获取订单进度百分比
func GetOrderProgress(order *models.Order) int {
	derived := DeriveOrderState(order)

	switch derived.RechargeStatus {
	case RechargeStatusNotPaid:
		return 0
	case RechargeStatusPaidPending:
		return 33
	case RechargeStatusRecharging:
		return 66
	case RechargeStatusSuccess:
		return 100
	case RechargeStatusFailed, RechargeStatusClosed:
		return 100 // 失败/关闭也视为完成
	default:
		return 0
	}
}
