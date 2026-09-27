package services

import (
	"context"
	"errors"
	"fmt"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// ErrPurchaseNotFound is returned when a card points at an order that no longer exists.
var ErrPurchaseNotFound = errors.New("purchase not found")

// OrderGrantResolver reads what a card grants from the order it was issued under. Orders stand in
// for purchases until the shop is rebuilt around item codes, so the grant comes from the product
// snapshot the order froze at checkout.
type OrderGrantResolver struct {
	db *gorm.DB
}

// NewOrderGrantResolver creates a resolver over the orders table.
func NewOrderGrantResolver(db ...*gorm.DB) *OrderGrantResolver {
	return &OrderGrantResolver{db: selectServiceDB(db...)}
}

// NewOrderRedeemCodeService creates a card store whose grants come from orders.
func NewOrderRedeemCodeService(db ...*gorm.DB) *RedeemCodeService {
	selected := selectServiceDB(db...)
	return NewRedeemCodeService(NewOrderGrantResolver(selected), selected)
}

// GrantFor implements GrantResolver.
func (r *OrderGrantResolver) GrantFor(ctx context.Context, purchaseID string) (Grant, error) {
	var order models.Order
	err := r.db.WithContext(ctx).Where("order_id = ?", purchaseID).Take(&order).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Grant{}, ErrPurchaseNotFound
	}
	if err != nil {
		return Grant{}, err
	}
	return orderSnapshotGrant(orderSnapshot(&order))
}

// productSnapshot is the part of a product an order or supply order freezes that decides a grant.
type productSnapshot struct {
	productType     string
	usageType       string
	minutes         int
	points          int
	permanent       bool
	unlimitedPoints bool
}

// fixedTiersByMinutes maps a snapshot length back to the fixed tier of the same length.
var fixedTiersByMinutes = map[int64]string{
	day / 60:       models.TimeTierDays,
	7 * day / 60:   models.TimeTierWeek,
	30 * day / 60:  models.TimeTierMonth,
	90 * day / 60:  models.TimeTierSeason,
	365 * day / 60: models.TimeTierYear,
}

// orderSnapshotGrant maps a legacy product snapshot onto one grant. Rebind cards are real cards
// but spent during first authentication, never redeemed onto an entitlement. A product that
// grants time and coins together, or unlimited coins, has no single grant: the design sells
// permanent time as Life and gives coins no unlimited tier.
func orderSnapshotGrant(snapshot productSnapshot) (Grant, error) {
	if snapshot.usageType == models.CardUsageUnbind || snapshot.productType == models.ProductTypeUnbind {
		return Grant{}, ErrItemCodeNotRedeemable
	}
	if snapshot.unlimitedPoints {
		return Grant{}, fmt.Errorf("%w: unlimited coins are not granted", ErrItemCodeInvalid)
	}
	hasTime := snapshot.permanent || snapshot.minutes > 0
	hasCoins := snapshot.points > 0
	var grant Grant
	switch {
	case hasTime && hasCoins:
		return Grant{}, fmt.Errorf("%w: one card grants either time or coins", ErrItemCodeInvalid)
	case snapshot.permanent:
		grant = Grant{Kind: GrantTime, Tier: models.TimeTierLife, Permanent: true}
	case snapshot.minutes > 0:
		minutes := int64(snapshot.minutes)
		tier, fixed := fixedTiersByMinutes[minutes]
		if !fixed {
			tier = models.TimeTierCustom
		}
		grant = Grant{Kind: GrantTime, Tier: tier, Seconds: minutes * 60}
	case hasCoins:
		grant = Grant{Kind: GrantCoin, Tier: coinTierCustom, Coins: int64(snapshot.points)}
	default:
		return Grant{}, fmt.Errorf("%w: the order grants nothing", ErrItemCodeInvalid)
	}
	return grant, grant.validate()
}

// requireMintableSnapshot refuses to issue cards that could never be redeemed or spent.
func requireMintableSnapshot(snapshot productSnapshot) error {
	if _, err := orderSnapshotGrant(snapshot); err != nil && !errors.Is(err, ErrItemCodeNotRedeemable) {
		return err
	}
	return nil
}

// orderSnapshot returns the grant-deciding part of an order.
func orderSnapshot(order *models.Order) productSnapshot {
	return productSnapshot{
		productType: order.ProductType, usageType: order.CardUsageType, minutes: order.TimeValue,
		points: order.PointsValue, permanent: order.IsPermanent, unlimitedPoints: order.IsUnlimitedPoints,
	}
}
