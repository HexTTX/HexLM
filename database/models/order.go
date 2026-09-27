/******************************************************************************
 *  File: database/models/order.go
 *  Description: Data models for order, providing Order and related types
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
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Order 订单
type Order struct {
	OrderID   string         `gorm:"primaryKey;type:varchar(36);column:order_id" json:"id"`
	CreatedAt time.Time      `gorm:"column:created_at;index:idx_orders_status_created_at,priority:2;index:idx_orders_payment_channel_created_status,priority:2" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`

	// 归属应用
	AppID string `gorm:"index;not null;type:varchar(36);column:app_id" json:"app_id"`

	// 订单号
	OrderNo string `gorm:"uniqueIndex;size:32;not null;column:order_no" json:"order_no"`

	// 用户信息
	UserID   string `gorm:"index;type:varchar(36);column:user_id" json:"user_id"`
	Username string `gorm:"index:idx_order_username;size:64;column:username" json:"username"`

	// 商品信息（冗余存储，防止商品修改影响历史订单）
	ProductID         string `gorm:"index;type:varchar(36);column:product_id" json:"product_id"`
	ProductName       string `gorm:"size:100;column:product_name" json:"product_name"`
	ProductType       string `gorm:"size:20;column:product_type" json:"product_type"`
	TimeValue         int    `gorm:"column:time_value" json:"time_value"`
	PointsValue       int    `gorm:"column:points_value" json:"points_value"`
	IsPermanent       bool   `gorm:"default:false;column:is_permanent" json:"is_permanent"`
	IsUnlimitedPoints bool   `gorm:"default:false;column:is_unlimited_points" json:"is_unlimited_points"`
	CardUsageType     string `gorm:"size:20;not null;default:'login';column:card_usage_type" json:"card_usage_type"`
	UnbindQuota       int    `gorm:"not null;default:0;column:unbind_quota" json:"unbind_quota"`

	// 金额
	Quantity       float64 `gorm:"default:1;column:quantity" json:"quantity"`
	UnitPrice      float64 `gorm:"type:decimal(10,2);column:unit_price" json:"unit_price"`
	TotalAmount    float64 `gorm:"type:decimal(10,2);column:total_amount" json:"total_amount"`
	DiscountAmount float64 `gorm:"type:decimal(10,2);default:0;column:discount_amount" json:"discount_amount"`

	// 支付
	PaymentMethod    string  `gorm:"size:20;column:payment_method" json:"payment_method"`
	PaymentChannelID *string `gorm:"index:idx_orders_payment_channel_created_status,priority:1;type:varchar(36);column:payment_channel_id" json:"payment_channel_id,omitempty"`
	PaymentNo        string  `gorm:"size:64;column:payment_no" json:"payment_no"`

	// Public shop contract and canonical payment facts. These fields stay empty
	// for historical/non-shop orders and are never accepted from admin input.
	ShopContractVersion               int        `gorm:"not null;default:0;column:shop_contract_version;index:idx_orders_shop_contract_version" json:"shop_contract_version"`
	ExpiresAt                         *time.Time `gorm:"column:expires_at;index:idx_orders_expires_at" json:"expires_at,omitempty"`
	Currency                          string     `gorm:"size:3;not null;default:'';column:currency" json:"currency,omitempty"`
	TotalAmountMinor                  int64      `gorm:"not null;default:0;column:total_amount_minor" json:"total_amount_minor"`
	PaymentProvider                   string     `gorm:"size:32;not null;default:'';column:payment_provider" json:"payment_provider,omitempty"`
	PaymentChannelSnapshotEncrypted   string     `gorm:"type:text;not null;column:payment_channel_snapshot_encrypted" json:"-"`
	PaymentChannelSnapshotFingerprint string     `gorm:"size:64;not null;default:'';column:payment_channel_snapshot_fingerprint" json:"-"`
	CancelReason                      string     `gorm:"size:64;not null;default:'';column:cancel_reason" json:"cancel_reason,omitempty"`
	PaymentInitStatus                 string     `gorm:"size:20;not null;default:'';column:payment_init_status;index:idx_orders_payment_init_status" json:"payment_init_status,omitempty"`
	PaymentPayloadEncrypted           string     `gorm:"type:text;not null;column:payment_payload_encrypted" json:"-"`
	PaymentInitAttempts               int        `gorm:"not null;default:0;column:payment_init_attempts" json:"payment_init_attempts"`
	PaymentNextCheckAt                *time.Time `gorm:"column:payment_next_check_at;index:idx_orders_payment_next_check_at" json:"-"`
	PaymentClaimToken                 string     `gorm:"size:64;not null;default:'';column:payment_claim_token;index:idx_orders_payment_claim_token" json:"-"`
	PaymentClaimedAt                  *time.Time `gorm:"column:payment_claimed_at" json:"-"`
	PaymentClaimExpiresAt             *time.Time `gorm:"column:payment_claim_expires_at;index:idx_orders_payment_claim_expires_at" json:"-"`
	PaymentInitError                  string     `gorm:"type:text;not null;column:payment_init_error" json:"-"`
	LifecycleFence                    int64      `gorm:"not null;default:0;column:lifecycle_fence" json:"-"`

	// 状态: pending, paid, delivered, completed, refunding, refunded, cancelled
	Status string `gorm:"size:20;default:'pending';column:status;index;index:idx_orders_status_created_at,priority:1;index:idx_orders_payment_channel_created_status,priority:3" json:"status"`

	// 时间戳
	PaidAt       *time.Time `gorm:"column:paid_at" json:"paid_at"`
	PaidAtUnixMS *int64     `gorm:"column:paid_at_unix_ms" json:"-"`
	DeliveredAt  *time.Time `gorm:"column:delivered_at" json:"delivered_at"`
	CompletedAt  *time.Time `gorm:"column:completed_at" json:"completed_at"`
	RefundedAt   *time.Time `gorm:"column:refunded_at" json:"refunded_at"`
	CancelledAt  *time.Time `gorm:"column:cancelled_at" json:"cancelled_at"`

	// 来源
	Source string `gorm:"size:50;column:source" json:"source"`
	IP     string `gorm:"size:45;column:ip" json:"ip"`

	// 备注
	Remark      string `gorm:"size:255;column:remark" json:"remark"`
	AdminRemark string `gorm:"size:255;column:admin_remark" json:"admin_remark"`

	// 代理商（如有）
	AgentID *string `gorm:"index;type:varchar(36);column:agent_id" json:"agent_id"`
}

// NormalizePaymentTime keeps the legacy display timestamp and the canonical
// UTC Unix-millisecond instant aligned for every new paid transition.
func NormalizePaymentTime(paidAt time.Time) time.Time {
	if paidAt.IsZero() {
		return time.Now().UTC()
	}
	return paidAt
}

// PaymentTimeFields returns the columns that must be written together when an
// order becomes paid. The Unix value is independent of the database timezone.
func PaymentTimeFields(paidAt time.Time) map[string]interface{} {
	normalized := NormalizePaymentTime(paidAt)
	return map[string]interface{}{
		"paid_at":         normalized,
		"paid_at_unix_ms": normalized.UTC().UnixMilli(),
	}
}

// TableName 指定表名
func (Order) TableName() string {
	return "orders"
}

// BeforeCreate 创建前的钩子：生成 UUID 和订单号
func (o *Order) BeforeCreate(tx *gorm.DB) error {
	if o.OrderID == "" {
		o.OrderID = uuid.New().String()
	}
	if o.OrderNo == "" {
		o.OrderNo = GenerateOrderNo()
	}
	if o.ShopContractVersion > 0 && o.PaymentInitStatus == "" {
		o.PaymentInitStatus = "initializing"
	}
	return nil
}

// OrderStatus 订单状态枚举
const (
	OrderStatusPending      = "pending"
	OrderStatusPaid         = "paid"
	OrderStatusRecharging   = "recharging" // 充值处理中（防止并发）
	OrderStatusDelivered    = "delivered"
	OrderStatusCompleted    = "completed"
	OrderStatusRefunding    = "refunding"
	OrderStatusRefunded     = "refunded"
	OrderStatusRefundFailed = "refund_failed" // 退款失败
	OrderStatusCancelled    = "cancelled"
)

// Order sources written by card issuing. A trial issue is a zero-amount order that gives a batch
// of trial cards its purchase; a wholesale order records the cards an agent bought from the owner.
const (
	OrderSourceTrialIssue = "trial_issue"
	OrderSourceWholesale  = "wholesale"
)

// PaymentMethod 支付方式枚举
const (
	PaymentMethodAlipay  = "alipay"
	PaymentMethodWechat  = "wechat"
	PaymentMethodBalance = "balance"
	PaymentMethodCard    = "card"
)

const orderNumberSequenceLimit uint32 = 1_000_000

type orderNumberGenerator struct {
	mu              sync.Mutex
	lastMillisecond int64
	sequence        uint32
}

func (g *orderNumberGenerator) next(now time.Time) string {
	g.mu.Lock()
	defer g.mu.Unlock()

	millisecond := now.UTC().UnixMilli()
	if millisecond > g.lastMillisecond {
		g.lastMillisecond = millisecond
		g.sequence = 0
	} else {
		g.sequence++
		if g.sequence == orderNumberSequenceLimit {
			g.lastMillisecond++
			g.sequence = 0
		}
	}

	logicalTime := time.UnixMilli(g.lastMillisecond).UTC()
	return fmt.Sprintf("ORD%s%03d%06d", logicalTime.Format("20060102150405"), logicalTime.Nanosecond()/int(time.Millisecond), g.sequence)
}

var defaultOrderNumberGenerator orderNumberGenerator

// GenerateOrderNo returns a process-local unique candidate order number. The
// database unique index remains the final collision boundary across processes.
func GenerateOrderNo() string {
	return defaultOrderNumberGenerator.next(time.Now())
}
