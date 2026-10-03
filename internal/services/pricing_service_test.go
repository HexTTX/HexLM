package services

import (
	"fmt"
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	pricingTimeLine = "price-time"
	pricingCoinLine = "price-coin"
)

func setupPricingTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.EditionBase{}, &models.Edition{}, &models.Pricing{}, &models.TierFeatureMap{}, &models.CloudVarEntry{}))
	for _, app := range []models.App{
		{AppID: pricingTimeLine, UserID: "owner-1", Name: "Time", BillingMode: models.BillingModeTime},
		{AppID: pricingCoinLine, UserID: "owner-1", Name: "Coin", BillingMode: models.BillingModePoints},
	} {
		require.NoError(t, db.Create(&app).Error)
	}
	for _, edition := range []models.Edition{
		{EditionID: "ed-std", AppID: pricingTimeLine, Rank: 1, Code: "std", Name: "标准版", Kind: models.EditionKindSale, FeatCodes: "export"},
		{EditionID: "ed-beta", AppID: pricingTimeLine, Rank: 2, Code: "beta", Name: "内测版", Kind: models.EditionKindBeta},
		{EditionID: "ed-coin", AppID: pricingCoinLine, Rank: 1, Code: "pro", Name: "专业版", Kind: models.EditionKindSale},
	} {
		require.NoError(t, db.Create(&edition).Error)
	}
	require.NoError(t, db.Create(&models.EditionBase{AppID: pricingTimeLine, FeatCodes: "basic"}).Error)
	return db
}

func storeAndApp(itemType, itemCode string) PriceInput {
	return PriceInput{ItemType: itemType, ItemCode: itemCode, AmountMinor: 2990, Channels: []string{models.PurchaseChannelStore, models.PurchaseChannelInApp}}
}

func TestPricingCreateTakesTheItemsTheLineMaySell(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	for _, test := range []struct {
		appID, itemType, itemCode, stored string
	}{
		{pricingTimeLine, models.ItemTypeTime, models.TimeTierMonth, models.TimeTierMonth},
		{pricingTimeLine, models.ItemTypeTime, " Time-Cstm:90 ", "Time-Cstm:90"},
		{pricingTimeLine, models.ItemTypeTime, models.TimeTierLife, models.TimeTierLife},
		{pricingTimeLine, models.ItemTypeRebind, "ReBind:1", "ReBind"},
		{pricingTimeLine, models.ItemTypeRebind, "ReBind:10", "ReBind:10"},
		{pricingTimeLine, models.ItemTypeFreeze, "Freeze:15", "Freeze:15"},
		{pricingTimeLine, models.ItemTypeFeatCode, "Feat:export_pdf", "Feat:export_pdf"},
		{pricingCoinLine, models.ItemTypeCoin, "King:1000", "King:1000"},
		{pricingCoinLine, models.ItemTypeFeatCode, "Feat:ocr", "Feat:ocr"},
	} {
		row, err := prices.Create(test.appID, storeAndApp(test.itemType, test.itemCode), identityTestNow)
		require.NoError(t, err, test.itemCode)
		require.Equal(t, test.stored, row.ItemCode, "one written form per item")
		require.Equal(t, models.CurrencyCNY, row.Currency)
		require.Equal(t, "Store,InApp", row.Channels)
	}
}

func TestPricingCreateRefusesWhatTheLineCannotSell(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	for name, test := range map[string]struct {
		appID string
		input PriceInput
		err   error
	}{
		"coins on a time line":         {pricingTimeLine, storeAndApp(models.ItemTypeCoin, "King:10"), ErrPriceTypeClosed},
		"time on a coin line":          {pricingCoinLine, storeAndApp(models.ItemTypeTime, models.TimeTierMonth), ErrPriceTypeClosed},
		"a freeze on a coin line":      {pricingCoinLine, storeAndApp(models.ItemTypeFreeze, "Freeze:5"), ErrPriceTypeClosed},
		"seat packs not open yet":      {pricingTimeLine, storeAndApp(models.ItemTypeSeatPack, "Seat:5"), ErrPriceTypeClosed},
		"coins written as time":        {pricingTimeLine, storeAndApp(models.ItemTypeTime, "Gold:5"), ErrPriceItemInvalid},
		"more than ten years":          {pricingTimeLine, storeAndApp(models.ItemTypeTime, "Time-Cstm:5256001"), ErrPriceItemInvalid},
		"too many coins":               {pricingCoinLine, storeAndApp(models.ItemTypeCoin, "Gold:1000000001"), ErrPriceItemInvalid},
		"too many rebind codes":        {pricingTimeLine, storeAndApp(models.ItemTypeRebind, "ReBind:101"), ErrPriceItemInvalid},
		"a freeze over a year":         {pricingTimeLine, storeAndApp(models.ItemTypeFreeze, "Freeze:366"), ErrPriceItemInvalid},
		"an ad over ten years":         {pricingTimeLine, PriceInput{ItemType: models.ItemTypeBizAd, ItemCode: "Ad:3651", AmountMinor: 990, Channels: []string{"Direct"}}, ErrPriceItemInvalid},
		"an ad without days":           {pricingTimeLine, PriceInput{ItemType: models.ItemTypeBizAd, ItemCode: "Ad", AmountMinor: 990, Channels: []string{"Direct"}}, ErrPriceItemInvalid},
		"an ad on the store":           {pricingTimeLine, PriceInput{ItemType: models.ItemTypeBizAd, ItemCode: "Ad:30", AmountMinor: 990, Channels: []string{"Store", "Direct"}}, ErrPriceChannelInvalid},
		"a malformed feature":          {pricingTimeLine, storeAndApp(models.ItemTypeFeatCode, "Feat:Export"), ErrPriceItemInvalid},
		"a feature without the prefix": {pricingTimeLine, storeAndApp(models.ItemTypeFeatCode, "export"), ErrPriceItemInvalid},
		"a free row":                   {pricingTimeLine, PriceInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek}, ErrPriceAmountInvalid},
		"above a million yuan":         {pricingTimeLine, PriceInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, AmountMinor: PriceAmountMaxMinor + 1}, ErrPriceAmountInvalid},
		"an unknown sale entry": {pricingTimeLine, PriceInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, AmountMinor: 990,
			Channels: []string{"Store", "Mall"}}, ErrPriceChannelInvalid},
		"a beta edition": {pricingTimeLine, PriceInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, EditionID: "ed-beta", AmountMinor: 990},
			ErrPriceEditionInvalid},
		"another line's edition": {pricingTimeLine, PriceInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, EditionID: "ed-coin", AmountMinor: 990},
			ErrPriceEditionInvalid},
		"an edition on a rebind row": {pricingTimeLine, PriceInput{ItemType: models.ItemTypeRebind, ItemCode: "ReBind", EditionID: "ed-std", AmountMinor: 990},
			ErrPriceEditionInvalid},
	} {
		_, err := prices.Create(test.appID, test.input, identityTestNow)
		require.ErrorIs(t, err, test.err, name)
	}
	var count int64
	require.NoError(t, db.Model(&models.Pricing{}).Count(&count).Error)
	require.Zero(t, count, "nothing refused is written")
}

func TestAdsArePricedByDaysOnEitherLineAndSoldOnlyOnOwnerOrders(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	for _, line := range []string{pricingTimeLine, pricingCoinLine} {
		row, err := prices.Create(line, PriceInput{ItemType: models.ItemTypeBizAd, ItemCode: " Ad:30 ", AmountMinor: 50000, Channels: []string{"Direct"}}, identityTestNow)
		require.NoError(t, err, line)
		require.Equal(t, "Ad:30", row.ItemCode)
		require.Equal(t, "Direct", row.Channels)
		_, err = prices.Update(row.PriceID, 60000, []string{"Direct", "InApp"}, identityTestNow)
		require.ErrorIs(t, err, ErrPriceChannelInvalid, "an ad stays off the store and the app")
		updated, err := prices.Update(row.PriceID, 60000, nil, identityTestNow)
		require.NoError(t, err)
		require.Empty(t, updated.Channels, "an ad may be taken off sale")
	}
	require.Equal(t, "企业广告 · 30 天", StoreItemWords(models.ItemTypeBizAd, "Ad:30"))
}
func TestPricingKeyIsTypeCodeAndEdition(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	_, err := prices.Create(pricingTimeLine, storeAndApp(models.ItemTypeTime, models.TimeTierMonth), identityTestNow)
	require.NoError(t, err)
	_, err = prices.Create(pricingTimeLine, storeAndApp(models.ItemTypeTime, models.TimeTierMonth), identityTestNow)
	require.ErrorIs(t, err, ErrPriceTaken)
	_, err = prices.Create(pricingTimeLine, storeAndApp(models.ItemTypeRebind, "ReBind"), identityTestNow)
	require.NoError(t, err)
	_, err = prices.Create(pricingTimeLine, storeAndApp(models.ItemTypeRebind, "ReBind:1"), identityTestNow)
	require.ErrorIs(t, err, ErrPriceTaken, "one rebind code written two ways is the same item")

	edition := storeAndApp(models.ItemTypeTime, models.TimeTierMonth)
	edition.EditionID = "ed-std"
	row, err := prices.Create(pricingTimeLine, edition, identityTestNow)
	require.NoError(t, err, "the same tier sells once per edition")
	require.Equal(t, "ed-std", row.EditionID)
	_, err = prices.Create(pricingCoinLine, PriceInput{ItemType: models.ItemTypeCoin, ItemCode: "Gold:10", EditionID: "ed-coin", AmountMinor: 100}, identityTestNow)
	require.NoError(t, err, "coins may carry an edition too")
}

func TestPricingListHoldsAtMostAHundredRows(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	for minutes := 1; minutes <= PriceListMaxRows; minutes++ {
		_, err := prices.Create(pricingTimeLine, storeAndApp(models.ItemTypeTime, fmt.Sprintf("Time-Cstm:%d", minutes)), identityTestNow)
		require.NoError(t, err)
	}
	_, err := prices.Create(pricingTimeLine, storeAndApp(models.ItemTypeTime, models.TimeTierYear), identityTestNow)
	require.ErrorIs(t, err, ErrPriceListFull)
	_, err = prices.Create(pricingCoinLine, storeAndApp(models.ItemTypeCoin, "Gold:10"), identityTestNow)
	require.NoError(t, err, "the bound is per line")
}

func TestPricingUpdateChangesOnlyAmountAndEntries(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	row, err := prices.Create(pricingTimeLine, storeAndApp(models.ItemTypeTime, models.TimeTierMonth), identityTestNow)
	require.NoError(t, err)

	updated, err := prices.Update(row.PriceID, 1990, []string{models.PurchaseChannelWholesale, models.PurchaseChannelStore, models.PurchaseChannelStore}, identityTestNow)
	require.NoError(t, err)
	require.EqualValues(t, 1990, updated.AmountMinor)
	require.Equal(t, "Store,Wholesale", updated.Channels, "entries keep their fixed order, once each")
	require.Equal(t, models.TimeTierMonth, updated.ItemCode)

	offSale, err := prices.Update(row.PriceID, 1990, nil, identityTestNow)
	require.NoError(t, err)
	require.Empty(t, offSale.Channels, "no entry means not on sale anywhere")

	_, err = prices.Update(row.PriceID, 0, nil, identityTestNow)
	require.ErrorIs(t, err, ErrPriceAmountInvalid)
	_, err = prices.Update("missing", 100, nil, identityTestNow)
	require.ErrorIs(t, err, ErrPriceNotFound)

	deleted, err := prices.Delete(row.PriceID)
	require.NoError(t, err)
	require.Equal(t, row.PriceID, deleted.PriceID)
	_, err = prices.Delete(row.PriceID)
	require.ErrorIs(t, err, ErrPriceNotFound)
}

func TestPricingListTellsWhatANewRowMayUse(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	_, err := prices.Create(pricingTimeLine, storeAndApp(models.ItemTypeFeatCode, "Feat:ocr"), identityTestNow)
	require.NoError(t, err)

	list, err := prices.List(pricingTimeLine)
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	require.Equal(t, models.BillingModeTime, list.BillingMode)
	require.Equal(t, []string{models.ItemTypeTime, models.ItemTypeRebind, models.ItemTypeFreeze, models.ItemTypeFeatCode, models.ItemTypeBizAd}, list.ItemTypes)
	require.Equal(t, []PriceEdition{{EditionID: "ed-std", Code: "std", Name: "标准版", Rank: 1}}, list.Editions, "beta editions are not sold")
	require.Equal(t, []string{"basic", "export", "ocr"}, list.FeatCodes)

	coins, err := prices.List(pricingCoinLine)
	require.NoError(t, err)
	require.Equal(t, []string{models.ItemTypeCoin, models.ItemTypeRebind, models.ItemTypeFeatCode, models.ItemTypeBizAd}, coins.ItemTypes)
	require.Empty(t, coins.Items)
}

func TestTierFeaturesBundleCodesPerTimeTier(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	tiers, err := prices.TierFeatures(pricingTimeLine)
	require.NoError(t, err)
	require.Len(t, tiers, len(TimeTiers))
	for _, tier := range TimeTiers {
		require.Empty(t, tiers[tier], tier)
	}

	saved, err := prices.SaveTierFeatures(pricingTimeLine, map[string][]string{
		models.TimeTierMonth: {"vip", " vip ", "cloud"},
		models.TimeTierYear:  {"vip", "cloud", "ai"},
		models.TimeTierDays:  {},
	}, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []string{"vip", "cloud"}, saved[models.TimeTierMonth], "each code once, in the order given")
	require.Equal(t, []string{"vip", "cloud", "ai"}, saved[models.TimeTierYear])
	require.Empty(t, saved[models.TimeTierDays])
	var rows int64
	require.NoError(t, db.Model(&models.TierFeatureMap{}).Count(&rows).Error)
	require.EqualValues(t, 2, rows, "a tier without features has no row")

	saved, err = prices.SaveTierFeatures(pricingTimeLine, map[string][]string{models.TimeTierYear: {"ai"}}, identityTestNow)
	require.NoError(t, err)
	require.Empty(t, saved[models.TimeTierMonth], "a tier left out loses its features")
	require.Equal(t, []string{"ai"}, saved[models.TimeTierYear])

	codes, err := LineFeatCodes(db, pricingTimeLine)
	require.NoError(t, err)
	require.Equal(t, []string{"ai", "basic", "export"}, codes, "bundled codes count as codes the line uses")
}

func TestTierFeaturesRefuseBadInput(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	_, err := prices.SaveTierFeatures(pricingCoinLine, map[string][]string{models.TimeTierMonth: {"vip"}}, identityTestNow)
	require.ErrorIs(t, err, ErrTierFeaturesTimeOnly, "a coin line ranks features by single sales, not tiers")
	_, err = prices.SaveTierFeatures(pricingTimeLine, map[string][]string{"Fortnight": {"vip"}}, identityTestNow)
	require.ErrorIs(t, err, ErrTierFeaturesInvalid)
	_, err = prices.SaveTierFeatures(pricingTimeLine, map[string][]string{models.TimeTierMonth: {"VIP"}}, identityTestNow)
	require.ErrorIs(t, err, ErrTierFeaturesInvalid)
	tooMany := make([]string, 0, TierFeatureMaxCodes+1)
	for i := 0; i <= TierFeatureMaxCodes; i++ {
		tooMany = append(tooMany, fmt.Sprintf("f%d", i))
	}
	_, err = prices.SaveTierFeatures(pricingTimeLine, map[string][]string{models.TimeTierMonth: tooMany}, identityTestNow)
	require.ErrorIs(t, err, ErrTierFeaturesInvalid)
}

func TestCloudLocksAcceptBundledAndSoldFeatureCodes(t *testing.T) {
	db := setupPricingTestDB(t)
	prices := NewPricingService(db)
	_, err := prices.SaveTierFeatures(pricingTimeLine, map[string][]string{models.TimeTierYear: {"vip"}}, identityTestNow)
	require.NoError(t, err)
	_, err = prices.Create(pricingTimeLine, storeAndApp(models.ItemTypeFeatCode, "Feat:ocr"), identityTestNow)
	require.NoError(t, err)

	cloud := NewCloudPrimitiveService(db)
	for _, lock := range []string{"basic", "export", "vip", "ocr"} {
		require.NoError(t, cloud.checkCloudLock(pricingTimeLine, lock, ""), lock)
	}
	require.ErrorIs(t, cloud.checkCloudLock(pricingTimeLine, "unknown", ""), ErrCloudFeatureUnknown)
}
