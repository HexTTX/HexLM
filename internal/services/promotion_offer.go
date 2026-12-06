package services

import (
	"errors"
	"slices"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrCouponInvalid is a coupon code a buyer cannot use: unknown, paused, out of its term, used up,
// over the buyer's own limit, under its minimum spend, not taken by the item, or given for an item
// already on sale. One answer covers them all; the terminal answers 59.
var ErrCouponInvalid = errors.New("coupon cannot be used")

// Offer is what one order of a price row costs through the store or the app now: the row's price,
// what a level perk, a sale or a coupon took off and what is left to pay. Perk is the kind of the
// level perk taken, empty for none.
type Offer struct {
	ListMinor     int64
	DiscountMinor int64
	AmountMinor   int64
	Perk          string
	Sale          *models.PriceSale
	Coupon        *models.Coupon
}

// apply writes the offer onto a purchase about to be placed.
func (o Offer) apply(purchase *models.Purchase) {
	purchase.AmountMinor, purchase.DiscountMinor = o.AmountMinor, o.DiscountMinor
	purchase.CouponID, purchase.SaleID, purchase.PerkKind = nil, nil, nil
	if o.Perk != "" {
		perk := o.Perk
		purchase.PerkKind = &perk
	}
	if o.Coupon != nil {
		couponID := o.Coupon.CouponID
		purchase.CouponID = &couponID
	}
	if o.Sale != nil {
		saleID := o.Sale.SaleID
		purchase.SaleID = &saleID
	}
}

// normalizeCouponCode reads a code the way it is stored: trimmed and upper case.
func normalizeCouponCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// priceIDList splits a stored list of price rows; empty stands for every row of the line.
func priceIDList(text string) []string {
	if strings.TrimSpace(text) == "" {
		return []string{}
	}
	return strings.Split(text, ",")
}

func takesRow(priceIDs, priceID string) bool {
	ids := priceIDList(priceIDs)
	return len(ids) == 0 || slices.Contains(ids, priceID)
}

// rateOf takes a rate in basis points of an amount, half up to the fen and never below one fen.
func rateOf(amountMinor, bps int64) int64 {
	return max((amountMinor*bps+5000)/10000, 1)
}

// runningSales reads the sales running on a line now.
func runningSales(db *gorm.DB, appID string, now time.Time) ([]models.PriceSale, error) {
	started, startAt := instantCondition(db, "start_at", "<=", now)
	open, endAt := instantCondition(db, "end_at", ">", now)
	var sales []models.PriceSale
	err := db.Where("app_id = ?", appID).Where(started, startAt).Where(open, endAt).Find(&sales).Error
	return sales, err
}

// saleOnRow finds the running sale a row is in; sales of one row never overlap.
func saleOnRow(sales []models.PriceSale, priceID string) *models.PriceSale {
	for i := range sales {
		if takesRow(sales[i].PriceIDs, priceID) {
			return &sales[i]
		}
	}
	return nil
}

// couponDiscount is what a coupon takes off an amount: its amount or what its rate leaves out,
// held to its cap and to one fen left to pay.
func couponDiscount(coupon *models.Coupon, amountMinor int64) int64 {
	off := int64(0)
	switch coupon.Kind {
	case models.CouponKindAmount:
		if coupon.OffMinor != nil {
			off = *coupon.OffMinor
		}
	case models.CouponKindRate:
		if coupon.RateBps != nil {
			off = amountMinor - rateOf(amountMinor, *coupon.RateBps)
		}
	}
	if coupon.CapMinor != nil {
		off = min(off, *coupon.CapMinor)
	}
	return max(min(off, amountMinor-1), 0)
}

// priceOffer prices one order of a row through the store or the app: an in-app buyer's level perk
// takes the row down first; a running sale takes it down instead when that is cheaper, and the row
// then takes no coupon; otherwise a code given is tried on what the perk left. A line with
// promotions off takes no code. endUserID is empty for an anonymous store buyer, whom only the
// coupon's total limits, and who never has a perk.
func priceOffer(db *gorm.DB, app *models.App, row *models.Pricing, couponCode, endUserID string, perk levelPerk, now time.Time) (Offer, error) {
	offer := Offer{ListMinor: row.AmountMinor, AmountMinor: row.AmountMinor}
	if perk.kind != "" {
		offer.Perk, offer.AmountMinor = perk.kind, rateOf(row.AmountMinor, perk.bps)
		offer.DiscountMinor = row.AmountMinor - offer.AmountMinor
	}
	code := normalizeCouponCode(couponCode)
	if !app.PromotionEnabled {
		if code != "" {
			return offer, ErrCouponInvalid
		}
		return offer, nil
	}
	sales, err := runningSales(db, app.AppID, now)
	if err != nil {
		return offer, err
	}
	if sale := saleOnRow(sales, row.PriceID); sale != nil {
		if code != "" {
			return offer, ErrCouponInvalid
		}
		if price := rateOf(row.AmountMinor, sale.RateBps); offer.Perk == "" || price < offer.AmountMinor {
			offer.Sale, offer.Perk, offer.AmountMinor = sale, "", price
			offer.DiscountMinor = row.AmountMinor - offer.AmountMinor
		}
		return offer, nil
	}
	if code == "" {
		return offer, nil
	}
	var coupon models.Coupon
	err = db.Where("app_id = ? AND code = ?", app.AppID, code).Take(&coupon).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return offer, ErrCouponInvalid
	}
	if err != nil {
		return offer, err
	}
	if coupon.Status != models.CouponStatusActive || now.Before(coupon.StartAt) || !now.Before(coupon.EndAt) ||
		!takesRow(coupon.PriceIDs, row.PriceID) || (coupon.MinSpendMinor != nil && row.AmountMinor < *coupon.MinSpendMinor) ||
		(coupon.TotalLimit != nil && coupon.UsedCount >= *coupon.TotalLimit) {
		return offer, ErrCouponInvalid
	}
	if coupon.PerUserLimit != nil && *coupon.PerUserLimit > 0 {
		if endUserID == "" {
			// Per-user limits cannot be enforced on anonymous web store orders.
			return offer, ErrCouponInvalid
		}
		var used int64
		if err := db.Model(&models.Purchase{}).Where("coupon_id = ? AND end_user_id = ? AND status <> ?", coupon.CouponID, endUserID, models.PurchaseStatusClosed).
			Count(&used).Error; err != nil {
			return offer, err
		}
		if used >= *coupon.PerUserLimit {
			return offer, ErrCouponInvalid
		}
	}
	offer.Coupon, offer.AmountMinor = &coupon, offer.AmountMinor-couponDiscount(&coupon, offer.AmountMinor)
	offer.DiscountMinor = row.AmountMinor - offer.AmountMinor
	return offer, nil
}

// reserveCouponInTx takes one use of a purchase's coupon as the purchase is written; locking
// the identity and coupon rows prevents concurrent orders from slipping past PerUserLimit,
// TotalLimit, pause state, or expiry.
func reserveCouponInTx(tx *gorm.DB, purchase *models.Purchase, now time.Time) error {
	if purchase.CouponID == nil {
		return nil
	}
	if now.IsZero() {
		now = purchase.PurchasedAt
	}
	if now.IsZero() {
		now = time.Now()
	}
	if purchase.EndUserID != nil && *purchase.EndUserID != "" {
		if err := lockEndUserInTx(tx, purchase.AppID, *purchase.EndUserID); err != nil {
			return err
		}
	}
	var coupon models.Coupon
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("coupon_id = ?", *purchase.CouponID).Take(&coupon).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrCouponInvalid
	}
	if err != nil {
		return err
	}
	if coupon.Status != models.CouponStatusActive || now.Before(coupon.StartAt) || !now.Before(coupon.EndAt) ||
		(coupon.TotalLimit != nil && coupon.UsedCount >= *coupon.TotalLimit) {
		return ErrCouponInvalid
	}
	if coupon.PerUserLimit != nil && *coupon.PerUserLimit > 0 {
		if purchase.EndUserID == nil || *purchase.EndUserID == "" {
			return ErrCouponInvalid
		}
		var used int64
		if err := tx.Model(&models.Purchase{}).
			Where("coupon_id = ? AND end_user_id = ? AND status <> ?", coupon.CouponID, *purchase.EndUserID, models.PurchaseStatusClosed).
			Count(&used).Error; err != nil {
			return err
		}
		if used >= *coupon.PerUserLimit {
			return ErrCouponInvalid
		}
	}
	result := tx.Model(&models.Coupon{}).
		Where("coupon_id = ? AND status = ? AND (total_limit IS NULL OR used_count < total_limit)", coupon.CouponID, models.CouponStatusActive).
		UpdateColumn("used_count", gorm.Expr("used_count + 1"))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrCouponInvalid
	}
	return nil
}

// releaseCouponOfInTx gives a closed purchase's use of its coupon back. Paid and refunded orders
// keep theirs.
func releaseCouponOfInTx(tx *gorm.DB, purchaseID string) error {
	var purchase models.Purchase
	if err := tx.Select("coupon_id").Where("purchase_id = ?", purchaseID).Take(&purchase).Error; err != nil {
		return err
	}
	if purchase.CouponID == nil {
		return nil
	}
	return tx.Model(&models.Coupon{}).Where("coupon_id = ? AND used_count > 0", *purchase.CouponID).
		UpdateColumn("used_count", gorm.Expr("used_count - 1")).Error
}

// placeWithOffer writes a purchase and takes its coupon's use in one transaction.
func placeWithOffer(db *gorm.DB, purchase *models.Purchase, now time.Time) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := reserveCouponInTx(tx, purchase, now); err != nil {
			return err
		}
		return tx.Create(purchase).Error
	})
}

// withOffers prices the items of a store or in-app listing the way an order of each would be priced
// now: an in-app buyer's level perk first, the sale running on the row instead when that is
// cheaper. An item keeps the price it came down from; only a sale says its rate and when it ends.
// perks is nil for a store listing.
func withOffers(db *gorm.DB, app *models.App, items []StoreItem, perks *levelPerks, now time.Time) ([]StoreItem, error) {
	if len(items) == 0 {
		return items, nil
	}
	var sales []models.PriceSale
	if app.PromotionEnabled {
		var err error
		if sales, err = runningSales(db, app.AppID, now); err != nil {
			return nil, err
		}
	}
	if len(sales) == 0 && perks == nil {
		return items, nil
	}
	var rows []models.Pricing
	if err := db.Where("app_id = ?", app.AppID).Find(&rows).Error; err != nil {
		return nil, err
	}
	editions, err := saleEditionsOf(db, app.AppID)
	if err != nil {
		return nil, err
	}
	byItem := make(map[string]*models.Pricing, len(rows))
	for i := range rows {
		byItem[rows[i].ItemType+"|"+rows[i].ItemCode+"|"+editions[rows[i].EditionID].Code] = &rows[i]
	}
	for i := range items {
		item := &items[i]
		row := byItem[item.ItemType+"|"+item.ItemCode+"|"+item.Edition]
		if row == nil {
			continue
		}
		price := row.AmountMinor
		perk := perks.on(row)
		if perk.kind != "" {
			price = rateOf(row.AmountMinor, perk.bps)
		}
		if sale := saleOnRow(sales, row.PriceID); sale != nil {
			if salePrice := rateOf(row.AmountMinor, sale.RateBps); perk.kind == "" || salePrice < price {
				ends := sale.EndAt
				price, item.SaleRateBps, item.SaleEndsAt = salePrice, sale.RateBps, &ends
			}
		}
		if price != row.AmountMinor {
			item.ListMinor, item.AmountMinor = row.AmountMinor, price
		}
	}
	return items, nil
}

// promotionNames reads the codes of coupons and the names of sales by their identifiers, for the
// order pages; deleted ones are left out.
func promotionNames(db *gorm.DB, couponIDs, saleIDs []string) (map[string]string, error) {
	names := map[string]string{}
	if len(couponIDs) > 0 {
		var coupons []models.Coupon
		if err := db.Select("coupon_id", "code").Where("coupon_id IN ?", couponIDs).Find(&coupons).Error; err != nil {
			return nil, err
		}
		for _, coupon := range coupons {
			names[coupon.CouponID] = coupon.Code
		}
	}
	if len(saleIDs) > 0 {
		var sales []models.PriceSale
		if err := db.Select("sale_id", "name").Where("sale_id IN ?", saleIDs).Find(&sales).Error; err != nil {
			return nil, err
		}
		for _, sale := range sales {
			names[sale.SaleID] = sale.Name
		}
	}
	return names, nil
}

// couponsRunning reports whether a line takes coupon codes now: promotions on and at least one
// coupon active within its term, so the store shows the coupon field only when it can be used.
func couponsRunning(db *gorm.DB, app *models.App, now time.Time) (bool, error) {
	if !app.PromotionEnabled {
		return false, nil
	}
	started, startAt := instantCondition(db, "start_at", "<=", now)
	open, endAt := instantCondition(db, "end_at", ">", now)
	var count int64
	err := db.Model(&models.Coupon{}).Where("app_id = ? AND status = ?", app.AppID, models.CouponStatusActive).
		Where(started, startAt).Where(open, endAt).Count(&count).Error
	return count > 0, err
}
