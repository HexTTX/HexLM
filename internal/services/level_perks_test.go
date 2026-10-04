package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// setupLevelPerks gives the in-app line user levels with a 90% main line discount from level 3, a
// pro edition (95% from level 2, upgrades at 80% from level 1) and a max edition (85% from level 3,
// upgrades at 60% from level 5), each with an in-app year. Alice is at level 3 on the main line
// with her time running.
func setupLevelPerks(t *testing.T) *inAppFixture {
	t.Helper()
	f := setupInApp(t)
	require.NoError(t, f.db.AutoMigrate(&models.LevelPolicy{}))
	policy := DefaultLevelPolicy("line-1")
	policy.MainDiscountLevel, policy.MainDiscountRate = 3, 90
	require.NoError(t, f.db.Create(&policy).Error)
	for _, edition := range []models.Edition{
		{EditionID: "ed-pro", Rank: 1, Code: "pro", Name: "专业版", DiscountLevel: 2, DiscountRate: 95, UpgradeLevel: 1, UpgradeRate: 80},
		{EditionID: "ed-max", Rank: 2, Code: "max", Name: "旗舰版", DiscountLevel: 3, DiscountRate: 85, UpgradeLevel: 5, UpgradeRate: 60},
	} {
		edition.AppID, edition.Kind, edition.UpdatedAt = "line-1", models.EditionKindSale, flowNow
		require.NoError(t, f.db.Create(&edition).Error)
	}
	require.NoError(t, f.db.Model(&models.Pricing{}).Where("edition_id = ?", "ed-pro").Update("channels", "Store,InApp").Error)
	require.NoError(t, f.db.Create(&models.Pricing{PriceID: uuid.NewString(), AppID: "line-1", ItemType: models.ItemTypeTime, ItemCode: models.TimeTierYear,
		EditionID: "ed-max", AmountMinor: 29900, Currency: models.CurrencyCNY, Channels: "InApp", CreatedAt: flowNow, UpdatedAt: flowNow}).Error)
	expires := flowNow.Add(10 * 24 * time.Hour)
	require.NoError(t, f.db.Model(&models.Entitlement{}).Where("end_user_id = ?", "alice").
		Updates(map[string]any{"expires_at": expires, "active_tier": models.TimeTierMonth}).Error)
	require.NoError(t, f.db.Where("end_user_id = ?", "alice").Take(&f.alice.Entitlement).Error)
	f.alice.EndUser.Level = 3
	return f
}

// priced reads the in-app price list into price and list price by "code|edition".
func (f *inAppFixture) priced(t *testing.T) map[string]StoreItem {
	t.Helper()
	list, err := f.shop.PriceList(&f.app, f.alice, flowNow)
	require.NoError(t, err)
	items := map[string]StoreItem{}
	for _, item := range list.Items {
		items[item.ItemCode+"|"+item.Edition] = item
	}
	return items
}

func (f *inAppFixture) buyEdition(itemType, itemCode, edition, coupon string) (*InAppOrder, error) {
	return f.shop.Buy(InAppBuyInput{App: &f.app, Identity: f.alice, ItemType: itemType, ItemCode: itemCode, Edition: edition,
		Wallet: models.WalletWeChat, CouponCode: coupon}, flowNow)
}

func TestTheInAppPriceListTakesTheCheaperOfTheLevelAndUpgradeDiscounts(t *testing.T) {
	f := setupLevelPerks(t)
	items := f.priced(t)
	for key, want := range map[string][2]int64{
		"Mont|":        {2691, 2990},
		"Week|":        {891, 990},
		"ReBind:2|":    {450, 500},
		"Feat:export|": {810, 900},
		"Year|pro":     {15920, 19900},
		"Year|max":     {25415, 29900},
	} {
		require.Equal(t, want[0], items[key].AmountMinor, key)
		require.Equal(t, want[1], items[key].ListMinor, key)
		require.Nil(t, items[key].SaleEndsAt, key)
	}

	// Without running time there is no upgrade, only the level discount.
	f.alice.Entitlement.ExpiresAt = nil
	require.EqualValues(t, 18905, f.priced(t)["Year|pro"].AmountMinor)
	// Holding pro, pro is no upgrade; max still needs level 5 for its own.
	expires, pro := flowNow.Add(time.Hour), "ed-pro"
	f.alice.Entitlement.ExpiresAt, f.alice.Entitlement.ActiveEditionID = &expires, &pro
	items = f.priced(t)
	require.EqualValues(t, 18905, items["Year|pro"].AmountMinor)
	f.alice.EndUser.Level = 5
	require.EqualValues(t, 17940, f.priced(t)["Year|max"].AmountMinor, "60% of 299 once level 5 is reached")

	// Below every threshold, or on a line that keeps no levels, everything sells at its price.
	f.alice.EndUser.Level = 1
	items = f.priced(t)
	require.EqualValues(t, 2990, items["Mont|"].AmountMinor)
	require.Zero(t, items["Mont|"].ListMinor)
	f.alice.EndUser.Level = 3
	require.NoError(t, f.db.Where("app_id = ?", "line-1").Delete(&models.LevelPolicy{}).Error)
	items = f.priced(t)
	require.EqualValues(t, 2990, items["Mont|"].AmountMinor)
	require.EqualValues(t, 29900, items["Year|max"].AmountMinor)
}

func TestALevelPerkGoesAgainstASaleAndBeforeACoupon(t *testing.T) {
	f := setupLevelPerks(t)
	promotions := NewPromotionService(f.db)
	for _, sale := range []SaleInput{
		{Name: "月卡八折", RateBps: 8000, PriceIDs: []string{f.priceID(t, models.TimeTierMonth)}},
		{Name: "周卡九五折", RateBps: 9500, PriceIDs: []string{f.priceID(t, models.TimeTierWeek)}},
	} {
		sale.StartAt, sale.EndAt = flowNow.Add(-time.Hour), flowNow.Add(time.Hour)
		_, err := promotions.CreateSale("line-1", sale, flowNow.Add(-2*time.Hour))
		require.NoError(t, err)
	}
	f.coupon(t, CouponInput{Code: "SAVE1", Name: "减一元", Kind: models.CouponKindAmount, OffMinor: int64p(100), MinSpendMinor: int64p(900)})

	items := f.priced(t)
	require.EqualValues(t, 2392, items["Mont|"].AmountMinor, "the sale's 80% beats the level's 90%")
	require.EqualValues(t, 8000, items["Mont|"].SaleRateBps)
	require.NotNil(t, items["Mont|"].SaleEndsAt)
	require.EqualValues(t, 891, items["Week|"].AmountMinor, "the level's 90% beats the sale's 95%")
	require.Zero(t, items["Week|"].SaleRateBps)
	require.Nil(t, items["Week|"].SaleEndsAt, "a sale that lost says nothing of its end")

	month, err := f.buyEdition(models.ItemTypeTime, models.TimeTierMonth, "", "")
	require.NoError(t, err)
	stored := f.reload(t, month.PurchaseID)
	require.EqualValues(t, 2392, stored.AmountMinor)
	require.NotNil(t, stored.SaleID)
	require.Nil(t, stored.PerkKind)

	week, err := f.buyEdition(models.ItemTypeTime, models.TimeTierWeek, "", "")
	require.NoError(t, err)
	stored = f.reload(t, week.PurchaseID)
	require.EqualValues(t, 891, stored.AmountMinor)
	require.EqualValues(t, 99, stored.DiscountMinor)
	require.Nil(t, stored.SaleID)
	require.Equal(t, models.PurchasePerkLevel, *stored.PerkKind)
	_, err = f.buyEdition(models.ItemTypeTime, models.TimeTierWeek, "", "SAVE1")
	require.ErrorIs(t, err, ErrCouponInvalid, "a row in a sale takes no coupon, whichever price won")

	feature, err := f.buyEdition(models.ItemTypeFeatCode, "Feat:export", "", "SAVE1")
	require.NoError(t, err)
	stored = f.reload(t, feature.PurchaseID)
	require.EqualValues(t, 710, stored.AmountMinor, "one yuan off the 8.10 the level left, the minimum held to the 9.00 listed")
	require.EqualValues(t, 190, stored.DiscountMinor)
	require.Equal(t, models.PurchasePerkLevel, *stored.PerkKind)
	require.NotNil(t, stored.CouponID)

	pro, err := f.buyEdition(models.ItemTypeTime, models.TimeTierYear, "pro", "")
	require.NoError(t, err)
	stored = f.reload(t, pro.PurchaseID)
	require.EqualValues(t, 15920, stored.AmountMinor)
	require.Equal(t, models.PurchasePerkUpgrade, *stored.PerkKind)

	// The store sells to no one in particular: its price and quote stay as listed.
	quote, err := f.checkout.Quote(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierYear, Edition: "pro"}, flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 19900, quote.AmountMinor)
}
