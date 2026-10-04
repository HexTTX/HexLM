package models

import "time"

// Kinds of coupon: an amount off, or a rate the buyer pays.
const (
	CouponKindAmount = "Amount"
	CouponKindRate   = "Rate"
)

// Statuses of a coupon an owner sets; whether it is running also depends on its term and uses.
const (
	CouponStatusActive = "Active"
	CouponStatusPaused = "Paused"
)

// Coupon is one code many buyers can use on a line's store and in-app orders.
// PriceIDs lists the price rows it takes, comma-joined; empty takes them all.
// UsedCount counts the orders holding it and those that used it: an order takes one when it is
// placed and gives it back when it is closed.
type Coupon struct {
	CouponID      string    `gorm:"primaryKey;size:36;column:coupon_id" json:"coupon_id"`
	AppID         string    `gorm:"size:36;not null;uniqueIndex:idx_coupons_app_code,priority:1;column:app_id" json:"app_id"`
	Code          string    `gorm:"size:32;not null;uniqueIndex:idx_coupons_app_code,priority:2;column:code" json:"code"`
	Name          string    `gorm:"size:64;not null;column:name" json:"name"`
	Kind          string    `gorm:"size:16;not null;column:kind" json:"kind"`
	OffMinor      *int64    `gorm:"column:off_minor" json:"off_minor"`
	RateBps       *int64    `gorm:"column:rate_bps" json:"rate_bps"`
	CapMinor      *int64    `gorm:"column:cap_minor" json:"cap_minor"`
	MinSpendMinor *int64    `gorm:"column:min_spend_minor" json:"min_spend_minor"`
	PriceIDs      string    `gorm:"type:text;column:price_ids" json:"-"`
	TotalLimit    *int64    `gorm:"column:total_limit" json:"total_limit"`
	PerUserLimit  *int64    `gorm:"column:per_user_limit" json:"per_user_limit"`
	UsedCount     int64     `gorm:"not null;default:0;column:used_count" json:"used_count"`
	Status        string    `gorm:"size:16;not null;column:status" json:"status"`
	StartAt       time.Time `gorm:"not null;column:start_at" json:"start_at"`
	EndAt         time.Time `gorm:"not null;column:end_at" json:"end_at"`
	CreatedAt     time.Time `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt     time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

func (Coupon) TableName() string {
	return "coupons"
}

// PriceSale is a limited-time sale on some price rows of a line, or all of them when PriceIDs is
// empty: between StartAt and EndAt the store and the app sell them at RateBps of the price.
type PriceSale struct {
	SaleID    string    `gorm:"primaryKey;size:36;column:sale_id" json:"sale_id"`
	AppID     string    `gorm:"size:36;not null;index:idx_price_sales_app_end,priority:1;column:app_id" json:"app_id"`
	Name      string    `gorm:"size:64;not null;column:name" json:"name"`
	RateBps   int64     `gorm:"not null;column:rate_bps" json:"rate_bps"`
	PriceIDs  string    `gorm:"type:text;column:price_ids" json:"-"`
	StartAt   time.Time `gorm:"not null;column:start_at" json:"start_at"`
	EndAt     time.Time `gorm:"not null;index:idx_price_sales_app_end,priority:2;column:end_at" json:"end_at"`
	CreatedAt time.Time `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

func (PriceSale) TableName() string {
	return "price_sales"
}
