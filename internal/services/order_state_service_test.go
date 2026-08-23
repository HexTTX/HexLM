/******************************************************************************
 *  File: internal/services/order_state_service_test.go
 *  Description: Unit tests for order_state_service module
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func orderStateTimePtr(t time.Time) *time.Time {
	return &t
}

func TestDeriveOrderStateByStatus(t *testing.T) {
	now := time.Date(2026, 5, 22, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name            string
		order           models.Order
		rechargeStatus  RechargeStatus
		paymentSuccess  bool
		rechargeSuccess bool
		final           bool
	}{
		{name: "pending", order: models.Order{Status: models.OrderStatusPending}, rechargeStatus: RechargeStatusNotPaid},
		{name: "paid", order: models.Order{Status: models.OrderStatusPaid, PaidAt: orderStateTimePtr(now)}, rechargeStatus: RechargeStatusPaidPending, paymentSuccess: true},
		{name: "recharging", order: models.Order{Status: models.OrderStatusRecharging, PaidAt: orderStateTimePtr(now)}, rechargeStatus: RechargeStatusRecharging, paymentSuccess: true},
		{name: "delivered", order: models.Order{Status: models.OrderStatusDelivered, PaidAt: orderStateTimePtr(now), DeliveredAt: orderStateTimePtr(now)}, rechargeStatus: RechargeStatusSuccess, paymentSuccess: true, rechargeSuccess: true, final: true},
		{name: "completed", order: models.Order{Status: models.OrderStatusCompleted, PaidAt: orderStateTimePtr(now)}, rechargeStatus: RechargeStatusSuccess, paymentSuccess: true, rechargeSuccess: true, final: true},
		{name: "refunding", order: models.Order{Status: models.OrderStatusRefunding, PaidAt: orderStateTimePtr(now)}, rechargeStatus: RechargeStatusFailed, paymentSuccess: true, final: false},
		{name: "refunded", order: models.Order{Status: models.OrderStatusRefunded, PaidAt: orderStateTimePtr(now)}, rechargeStatus: RechargeStatusFailed, paymentSuccess: true, final: true},
		{name: "cancelled", order: models.Order{Status: models.OrderStatusCancelled}, rechargeStatus: RechargeStatusClosed, final: true},
		{name: "refund failed after delivery", order: models.Order{Status: models.OrderStatusRefundFailed, PaidAt: orderStateTimePtr(now), DeliveredAt: orderStateTimePtr(now)}, rechargeStatus: RechargeStatusSuccess, paymentSuccess: true, rechargeSuccess: true},
		{name: "refund failed before delivery", order: models.Order{Status: models.OrderStatusRefundFailed, PaidAt: orderStateTimePtr(now)}, rechargeStatus: RechargeStatusFailed, paymentSuccess: true},
		{name: "unknown", order: models.Order{Status: "unknown"}, rechargeStatus: RechargeStatusNotPaid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := DeriveOrderState(&tt.order)
			require.Equal(t, tt.rechargeStatus, state.RechargeStatus)
			require.Equal(t, tt.paymentSuccess, state.PaymentSuccess)
			require.Equal(t, tt.rechargeSuccess, state.RechargeSuccess)
			require.Equal(t, tt.final, state.IsFinal)
		})
	}
}

func TestOrderDisplayStateAndProgress(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		label    string
		color    string
		icon     string
		message  string
		progress int
	}{
		{name: "pending", status: models.OrderStatusPending, label: "待支付", color: "text-yellow-600", icon: "⏳", message: "请完成支付", progress: 0},
		{name: "paid", status: models.OrderStatusPaid, label: "待充值", color: "text-blue-600", icon: "💳", message: "支付成功，等待系统充值", progress: 33},
		{name: "recharging", status: models.OrderStatusRecharging, label: "充值中", color: "text-blue-600", icon: "🔄", message: "系统正在处理充值", progress: 66},
		{name: "completed", status: models.OrderStatusCompleted, label: "充值成功", color: "text-green-600", icon: "✓", message: "余额已到账", progress: 100},
		{name: "refunded", status: models.OrderStatusRefunded, label: "充值失败", color: "text-red-600", icon: "✗", message: "充值失败，请联系客服", progress: 100},
		{name: "cancelled", status: models.OrderStatusCancelled, label: "已关闭", color: "text-gray-600", icon: "⊘", message: "订单已关闭", progress: 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := &models.Order{Status: tt.status}
			display := GetOrderDisplayState(order)

			require.Equal(t, tt.label, display.Label)
			require.Equal(t, tt.color, display.Color)
			require.Equal(t, tt.icon, display.Icon)
			require.Equal(t, tt.message, display.Message)
			require.Equal(t, tt.progress, GetOrderProgress(order))
		})
	}
}

func TestOrderTransitionAndStatusSets(t *testing.T) {
	require.True(t, CanTransitionTo(models.OrderStatusPending, models.OrderStatusPaid))
	require.True(t, CanTransitionTo(models.OrderStatusPaid, models.OrderStatusDelivered))
	require.True(t, CanTransitionTo(models.OrderStatusRefunding, models.OrderStatusRefundFailed))
	require.True(t, CanTransitionTo(models.OrderStatusRefundFailed, models.OrderStatusRefunding))

	require.False(t, CanTransitionTo(models.OrderStatusCompleted, models.OrderStatusRefunding))
	require.False(t, CanTransitionTo(models.OrderStatusCancelled, models.OrderStatusPaid))
	require.False(t, CanTransitionTo("unknown", models.OrderStatusPaid))

	require.True(t, IsFinalStatus(models.OrderStatusCompleted))
	require.True(t, IsFinalStatus(models.OrderStatusRefunded))
	require.True(t, IsFinalStatus(models.OrderStatusCancelled))
	require.False(t, IsFinalStatus(models.OrderStatusRefundFailed))

	require.True(t, IsPaidStatus(models.OrderStatusPaid))
	require.True(t, IsPaidStatus(models.OrderStatusRefundFailed))
	require.False(t, IsPaidStatus(models.OrderStatusPending))

	require.ElementsMatch(t, []string{
		models.OrderStatusPaid,
		models.OrderStatusRecharging,
		models.OrderStatusDelivered,
		models.OrderStatusCompleted,
		models.OrderStatusRefunding,
		models.OrderStatusRefunded,
		models.OrderStatusRefundFailed,
	}, GetPaidStatuses())

	require.ElementsMatch(t, []string{
		models.OrderStatusDelivered,
		models.OrderStatusCompleted,
	}, GetSuccessStatuses())
}

func TestCalculateOrderDurationUsesBestEndTime(t *testing.T) {
	created := time.Date(2026, 5, 22, 10, 0, 0, 0, time.UTC)
	completed := created.Add(30 * time.Minute)
	delivered := created.Add(20 * time.Minute)
	cancelled := created.Add(10 * time.Minute)

	require.Equal(t, time.Duration(0), CalculateOrderDuration(&models.Order{}))
	require.Equal(t, 30*time.Minute, CalculateOrderDuration(&models.Order{CreatedAt: created, CompletedAt: &completed, DeliveredAt: &delivered, CancelledAt: &cancelled}))
	require.Equal(t, 20*time.Minute, CalculateOrderDuration(&models.Order{CreatedAt: created, DeliveredAt: &delivered, CancelledAt: &cancelled}))
	require.Equal(t, 10*time.Minute, CalculateOrderDuration(&models.Order{CreatedAt: created, CancelledAt: &cancelled}))

	openDuration := CalculateOrderDuration(&models.Order{CreatedAt: time.Now().Add(-time.Minute)})
	require.GreaterOrEqual(t, openDuration, time.Minute)
	require.Less(t, openDuration, 2*time.Minute)
}
