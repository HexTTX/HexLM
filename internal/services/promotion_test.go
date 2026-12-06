package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func int64p(value int64) *int64 { return &value }

// priceID reads the store fixture's row of an item code without an edition.
func (f *storeFixture) priceID(t *testing.T, itemCode string) string {
	t.Helper()
	var row models.Pricing
	require.NoError(t, f.db.Where("app_id = ? AND item_code = ? AND edition_id = ?", "line-1", itemCode, "").Take(&row).Error)
	return row.PriceID
}

func (f *storeFixture) coupon(t *testing.T, input CouponInput) *CouponView {
	t.Helper()
	if input.StartAt.IsZero() {
		input.StartAt, input.EndAt = flowNow.Add(-time.Hour), flowNow.Add(24*time.Hour)
	}
	coupon, err := NewPromotionService(f.db).CreateCoupon("line-1", input, flowNow.Add(-2*time.Hour))
	require.NoError(t, err)
	return coupon
}

func (f *storeFixture) orderWith(storeID, itemCode, couponCode string, now time.Time) (*models.Purchase, error) {
	return f.checkout.CreateOrder(storeID, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: itemCode, CouponCode: couponCode}, now)
}

func (f *storeFixture) usedCount(t *testing.T, couponID string) int64 {
	t.Helper()
	var coupon models.Coupon
	require.NoError(t, f.db.First(&coupon, "coupon_id = ?", couponID).Error)
	return coupon.UsedCount
}

func TestACouponTakesItsAmountOrRateOffAStoreOrderAndCountsItsUses(t *testing.T) {
	f := setupStore(t)
	off := f.coupon(t, CouponInput{Code: " save5 ", Name: "国庆减五元", Kind: models.CouponKindAmount, OffMinor: int64p(500), TotalLimit: int64p(2)})
	require.Equal(t, "SAVE5", off.Code, "codes are kept upper case")
	view, err := f.checkout.ViewAt(f.ownerStore, flowNow)
	require.NoError(t, err)
	require.True(t, view.Coupons, "the store shows the coupon field while one runs")

	quote, err := f.checkout.Quote(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, CouponCode: "save5"}, flowNow)
	require.NoError(t, err)
	require.Equal(t, StoreQuote{ListMinor: 2990, DiscountMinor: 500, AmountMinor: 2490}, *quote)
	require.Zero(t, f.usedCount(t, off.CouponID), "a quote takes nothing")

	first, err := f.orderWith(f.ownerStore, models.TimeTierMonth, "Save5", flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 2490, first.AmountMinor)
	require.EqualValues(t, 500, first.DiscountMinor)
	require.Equal(t, off.CouponID, *first.CouponID)
	_, err = f.orderWith(f.agentStore, models.TimeTierMonth, "SAVE5", flowNow)
	require.NoError(t, err, "agents' links take the owner's coupons")
	require.EqualValues(t, 2, f.usedCount(t, off.CouponID))
	_, err = f.orderWith(f.ownerStore, models.TimeTierMonth, "SAVE5", flowNow)
	require.ErrorIs(t, err, ErrCouponInvalid, "used up")

	// A closed order gives its use back; the coupon takes the next order.
	_, err = NewPurchaseService(f.db).Advance(first.PurchaseID, models.PurchaseStatusClosed, flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 1, f.usedCount(t, off.CouponID))
	_, err = f.orderWith(f.ownerStore, models.TimeTierMonth, "SAVE5", flowNow)
	require.NoError(t, err)

	rate := f.coupon(t, CouponInput{Code: "HALF", Name: "五折", Kind: models.CouponKindRate, RateBps: int64p(5000), CapMinor: int64p(1000),
		MinSpendMinor: int64p(1000), PriceIDs: []string{f.priceID(t, models.TimeTierMonth)}})
	purchase, err := f.orderWith(f.ownerStore, models.TimeTierMonth, "half", flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 1990, purchase.AmountMinor, "half off held to the cap of 10 yuan")
	require.Equal(t, rate.CouponID, *purchase.CouponID)
	_, err = f.checkout.CreateOrder(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeRebind, ItemCode: "ReBind:3", CouponCode: "HALF"}, flowNow)
	require.ErrorIs(t, err, ErrCouponInvalid, "a row the coupon does not take")

	for name, code := range map[string]string{"unknown": "NOPE1234", "out of term": "SAVE5", "paused": "HALF"} {
		at := flowNow
		switch name {
		case "out of term":
			at = flowNow.Add(48 * time.Hour)
		case "paused":
			_, err := NewPromotionService(f.db).SetCouponStatus("line-1", rate.CouponID, models.CouponStatusPaused, flowNow)
			require.NoError(t, err)
		}
		_, err = f.checkout.Quote(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, CouponCode: code}, at)
		require.ErrorIs(t, err, ErrCouponInvalid, name)
	}
	require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("promotion_enabled", false).Error)
	_, err = f.checkout.Quote(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, CouponCode: "SAVE5"}, flowNow)
	require.ErrorIs(t, err, ErrCouponInvalid, "a line with promotions off takes no code")
	view, err = f.checkout.ViewAt(f.ownerStore, flowNow)
	require.NoError(t, err)
	require.False(t, view.Coupons)
}

func TestASaleSellsItsRowsAtTheRateAndTakesNoCoupon(t *testing.T) {
	f := setupStore(t)
	promotions := NewPromotionService(f.db)
	f.coupon(t, CouponInput{Code: "SAVE5", Name: "减五元", Kind: models.CouponKindAmount, OffMinor: int64p(500)})
	sale, err := promotions.CreateSale("line-1", SaleInput{Name: "国庆八折", RateBps: 8000, PriceIDs: []string{f.priceID(t, models.TimeTierMonth)},
		StartAt: flowNow.Add(-time.Hour), EndAt: flowNow.Add(time.Hour)}, flowNow.Add(-2*time.Hour))
	require.NoError(t, err)

	view, err := f.checkout.ViewAt(f.ownerStore, flowNow)
	require.NoError(t, err)
	var month StoreItem
	for _, item := range view.Items {
		if item.ItemCode == models.TimeTierMonth {
			month = item
		}
	}
	require.EqualValues(t, 2392, month.AmountMinor, "29.90 at 80% is 23.92")
	require.EqualValues(t, 2990, month.ListMinor)
	require.EqualValues(t, 8000, month.SaleRateBps)
	require.True(t, month.SaleEndsAt.Equal(flowNow.Add(time.Hour)))

	purchase, err := f.orderWith(f.ownerStore, models.TimeTierMonth, "", flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 2392, purchase.AmountMinor)
	require.EqualValues(t, 598, purchase.DiscountMinor)
	require.Equal(t, sale.SaleID, *purchase.SaleID)
	_, err = f.orderWith(f.ownerStore, models.TimeTierMonth, "SAVE5", flowNow)
	require.ErrorIs(t, err, ErrCouponInvalid, "one promotion per order")

	// Overlapping sales, and changing a sale that began, are refused; ending it brings the price back.
	_, err = promotions.CreateSale("line-1", SaleInput{Name: "全场九折", RateBps: 9000, StartAt: flowNow, EndAt: flowNow.Add(2 * time.Hour)}, flowNow)
	require.ErrorIs(t, err, ErrSaleOverlap)
	var overlap *SaleOverlapError
	require.ErrorAs(t, err, &overlap)
	require.Equal(t, "国庆八折", overlap.Name)
	_, err = promotions.UpdateSale("line-1", sale.SaleID, SaleInput{Name: "改名", RateBps: 7000, StartAt: flowNow, EndAt: flowNow.Add(time.Hour)}, flowNow)
	require.ErrorIs(t, err, ErrSaleStarted)
	_, err = promotions.DeleteSale("line-1", sale.SaleID, flowNow)
	require.ErrorIs(t, err, ErrSaleStarted)
	ended, err := promotions.EndSale("line-1", sale.SaleID, flowNow)
	require.NoError(t, err)
	require.Equal(t, PromotionStateEnded, ended.State)
	purchase, err = f.orderWith(f.ownerStore, models.TimeTierMonth, "", flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 2990, purchase.AmountMinor)
	_, err = promotions.CreateSale("line-1", SaleInput{Name: "全场九折", RateBps: 9000, StartAt: flowNow.Add(time.Hour), EndAt: flowNow.Add(2 * time.Hour)}, flowNow)
	require.NoError(t, err, "no overlap once the first ended")
}

func TestTheConsoleKeepsCouponsAndSalesInShape(t *testing.T) {
	f := setupStore(t)
	promotions := NewPromotionService(f.db)
	term := func(input CouponInput) CouponInput {
		input.StartAt, input.EndAt = flowNow, flowNow.Add(time.Hour)
		return input
	}
	for name, input := range map[string]CouponInput{
		"short code":        term(CouponInput{Code: "AB", Name: "x", Kind: models.CouponKindAmount, OffMinor: int64p(100)}),
		"odd code":          term(CouponInput{Code: "AB-CD", Name: "x", Kind: models.CouponKindAmount, OffMinor: int64p(100)}),
		"no name":           term(CouponInput{Code: "ABCD", Name: " ", Kind: models.CouponKindAmount, OffMinor: int64p(100)}),
		"amount and rate":   term(CouponInput{Code: "ABCD", Name: "x", Kind: models.CouponKindAmount, OffMinor: int64p(100), RateBps: int64p(8000)}),
		"rate out of range": term(CouponInput{Code: "ABCD", Name: "x", Kind: models.CouponKindRate, RateBps: int64p(10000)}),
		"backwards term":    {Code: "ABCD", Name: "x", Kind: models.CouponKindAmount, OffMinor: int64p(100), StartAt: flowNow, EndAt: flowNow},
		"foreign row":       term(CouponInput{Code: "ABCD", Name: "x", Kind: models.CouponKindAmount, OffMinor: int64p(100), PriceIDs: []string{"pr-elsewhere"}}),
		"in-app limit 0":    term(CouponInput{Code: "ABCD", Name: "x", Kind: models.CouponKindAmount, OffMinor: int64p(100), PerUserLimit: int64p(0)}),
	} {
		_, err := promotions.CreateCoupon("line-1", input, flowNow)
		require.ErrorIs(t, err, ErrPromotionInvalid, name)
	}
	coupon := f.coupon(t, CouponInput{Code: "ABCD", Name: "测试", Kind: models.CouponKindAmount, OffMinor: int64p(100)})
	_, err := promotions.CreateCoupon("line-1", term(CouponInput{Code: "abcd", Name: "重复", Kind: models.CouponKindAmount, OffMinor: int64p(100)}), flowNow)
	require.ErrorIs(t, err, ErrCouponCodeTaken)

	updated, err := promotions.UpdateCoupon("line-1", coupon.CouponID, term(CouponInput{Name: "改成打折", Kind: models.CouponKindRate, RateBps: int64p(9000)}), flowNow)
	require.NoError(t, err)
	require.Nil(t, updated.OffMinor, "switching to a rate drops the amount")
	require.Equal(t, "ABCD", updated.Code)

	_, err = f.orderWith(f.ownerStore, models.TimeTierMonth, "ABCD", flowNow)
	require.NoError(t, err)
	_, err = promotions.DeleteCoupon("line-1", coupon.CouponID, flowNow)
	require.ErrorIs(t, err, ErrCouponUsed)
	list, err := promotions.Coupons("line-1", PromotionStateActive, "ab", flowNow)
	require.NoError(t, err)
	require.Len(t, list, 1)
	_, err = promotions.Coupon("line-2", coupon.CouponID, flowNow)
	require.ErrorIs(t, err, ErrPromotionNotFound, "another line's coupon")

	_, err = promotions.CreateSale("line-1", SaleInput{Name: "过去的", RateBps: 9000, StartAt: flowNow.Add(-2 * time.Hour), EndAt: flowNow.Add(-time.Hour)}, flowNow)
	require.ErrorIs(t, err, ErrPromotionInvalid, "a sale already over")
	upcoming, err := promotions.CreateSale("line-1", SaleInput{Name: "下周", RateBps: 9000, StartAt: flowNow.Add(time.Hour), EndAt: flowNow.Add(2 * time.Hour)}, flowNow)
	require.NoError(t, err)
	_, err = promotions.EndSale("line-1", upcoming.SaleID, flowNow)
	require.ErrorIs(t, err, ErrSaleNotRunning)
	_, err = promotions.DeleteSale("line-1", upcoming.SaleID, flowNow)
	require.NoError(t, err)
}

func TestAnInAppCouponHoldsEachIdentityToItsLimit(t *testing.T) {
	f := setupInApp(t)
	coupon, err := NewPromotionService(f.db).CreateCoupon("line-1", CouponInput{Code: "ONCE", Name: "每人一次", Kind: models.CouponKindAmount,
		OffMinor: int64p(100), PerUserLimit: int64p(1), StartAt: flowNow.Add(-time.Hour), EndAt: flowNow.Add(time.Hour)}, flowNow)
	require.NoError(t, err)
	buy := func(code string) (*InAppOrder, error) {
		return f.shop.Buy(InAppBuyInput{App: &f.app, Identity: f.alice, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
			Wallet: models.WalletWeChat, CouponCode: code}, flowNow)
	}
	order, err := buy("once")
	require.NoError(t, err)
	require.EqualValues(t, 100, order.DiscountMinor)
	_, err = buy("ONCE")
	require.ErrorIs(t, err, ErrCouponInvalid, "the identity used its one")
	require.NoError(t, f.db.Model(&models.Purchase{}).Where("purchase_id = ?", order.PurchaseID).Update("status", models.PurchaseStatusClosed).Error)
	_, err = buy("ONCE")
	require.NoError(t, err, "a closed order does not count against the identity")
	var stored models.Coupon
	require.NoError(t, f.db.First(&stored, "coupon_id = ?", coupon.CouponID).Error)
	require.EqualValues(t, 2, stored.UsedCount, "the order closed behind the service's back kept its count")
}

func TestCommissionsOnACouponOrderFollowTheAmountPaid(t *testing.T) {
	f := setupCommission(t)
	_, err := NewPromotionService(f.db).CreateCoupon("line-1", CouponInput{Code: "SAVE5", Name: "减五元", Kind: models.CouponKindAmount,
		OffMinor: int64p(500), StartAt: flowNow.Add(-time.Hour), EndAt: flowNow.Add(time.Hour)}, flowNow)
	require.NoError(t, err)
	purchase, err := f.checkout.CreateOrder(f.agentStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, CouponCode: "SAVE5"}, flowNow)
	require.NoError(t, err)
	f.pay(t, *purchase, flowNow)

	var total int64
	require.NoError(t, f.db.Model(&models.CommissionRecord{}).Where("purchase_id = ?", purchase.PurchaseID).Select("COALESCE(SUM(amount_minor), 0)").Scan(&total).Error)
	require.EqualValues(t, 249, total, "the chain's top rate of 10% on the 24.90 paid, not on the 29.90 listed")
}

func TestPlaceWithOfferLocksAndReverifiesPerUserLimitStatusAndWindow(t *testing.T) {
	f := setupInApp(t)
	sqlDB, err := f.db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	coupon, err := NewPromotionService(f.db).CreateCoupon("line-1", CouponInput{
		Code: "LIMIT1", Name: "限领一次", Kind: models.CouponKindAmount,
		OffMinor: int64p(100), PerUserLimit: int64p(1),
		StartAt: flowNow.Add(-time.Hour), EndAt: flowNow.Add(time.Hour),
	}, flowNow)
	require.NoError(t, err)
	locks := recordUpdateLocks(t, f.db)

	// Two concurrent placeWithOffer calls using the same coupon for the same user must allow only one.
	outcomes := runConcurrently(4, func(int) error {
		uid := f.alice.EndUser.EndUserID
		cid := coupon.CouponID
		p := models.Purchase{
			AppID: "line-1", Channel: models.PurchaseChannelInApp, EndUserID: &uid,
			ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
			AmountMinor: 2890, DiscountMinor: 100, CouponID: &cid, Status: models.PurchaseStatusCreated,
		}
		PreparePurchase(&p, flowNow)
		return placeWithOffer(f.db, &p, flowNow)
	})
	require.Equal(t, 1, outcomes[nil])
	require.Equal(t, 3, outcomes[ErrCouponInvalid])
	require.Contains(t, locks(), (models.EndUser{}).TableName())
	require.Contains(t, locks(), (models.Coupon{}).TableName())

	// Pausing or passing the validity window between pricing and placing must also fail inside the tx.
	coupon2, err := NewPromotionService(f.db).CreateCoupon("line-1", CouponInput{
		Code: "WINDOW", Name: "限时券", Kind: models.CouponKindAmount,
		OffMinor: int64p(100), StartAt: flowNow.Add(-time.Hour), EndAt: flowNow.Add(time.Hour),
	}, flowNow)
	require.NoError(t, err)
	_, err = NewPromotionService(f.db).SetCouponStatus("line-1", coupon2.CouponID, models.CouponStatusPaused, flowNow)
	require.NoError(t, err)
	paused := models.Purchase{
		AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeTime,
		ItemCode: models.TimeTierMonth, AmountMinor: 2890, DiscountMinor: 100, CouponID: &coupon2.CouponID,
		Status: models.PurchaseStatusCreated,
	}
	PreparePurchase(&paused, flowNow)
	require.ErrorIs(t, placeWithOffer(f.db, &paused, flowNow), ErrCouponInvalid)

	_, err = NewPromotionService(f.db).SetCouponStatus("line-1", coupon2.CouponID, models.CouponStatusActive, flowNow)
	require.NoError(t, err)
	expired := models.Purchase{
		AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeTime,
		ItemCode: models.TimeTierMonth, AmountMinor: 2890, DiscountMinor: 100, CouponID: &coupon2.CouponID,
		Status: models.PurchaseStatusCreated,
	}
	PreparePurchase(&expired, flowNow.Add(2*time.Hour))
	require.ErrorIs(t, placeWithOffer(f.db, &expired, flowNow.Add(2*time.Hour)), ErrCouponInvalid)
}

func TestPerUserLimitCouponIsRejectedOnAnonymousWebStoreOrders(t *testing.T) {
	f := setupStore(t)
	coupon := f.coupon(t, CouponInput{
		Code: "USERONLY", Name: "限每人一次", Kind: models.CouponKindAmount,
		OffMinor: int64p(300), PerUserLimit: int64p(1),
	})

	_, err := f.checkout.Quote(f.ownerStore, StoreOrderInput{
		ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, CouponCode: "USERONLY",
	}, flowNow)
	require.ErrorIs(t, err, ErrCouponInvalid, "anonymous quote cannot enforce per-user limit")

	_, err = f.orderWith(f.ownerStore, models.TimeTierMonth, "USERONLY", flowNow)
	require.ErrorIs(t, err, ErrCouponInvalid, "anonymous store order cannot enforce per-user limit")

	// Direct reservation without EndUserID must also be rejected inside the transaction.
	anon := models.Purchase{
		AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeTime,
		ItemCode: models.TimeTierMonth, AmountMinor: 2690, DiscountMinor: 300, CouponID: &coupon.CouponID,
		Status: models.PurchaseStatusCreated,
	}
	PreparePurchase(&anon, flowNow)
	require.ErrorIs(t, placeWithOffer(f.db, &anon, flowNow), ErrCouponInvalid)
	require.Zero(t, f.usedCount(t, coupon.CouponID))
}
