package services

import (
	"context"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// createTestPurchase writes a purchase with its identifiers filled in. Unset fields default to a
// fulfilled one-month issue, so a test names only what it cares about.
func createTestPurchase(t *testing.T, db *gorm.DB, purchase models.Purchase) models.Purchase {
	t.Helper()
	if purchase.Channel == "" {
		purchase.Channel = models.PurchaseChannelIssue
	}
	if purchase.ItemType == "" {
		purchase.ItemType = models.ItemTypeTime
	}
	if purchase.ItemCode == "" {
		purchase.ItemCode = models.TimeTierMonth
	}
	if purchase.Status == "" {
		purchase.Status = models.PurchaseStatusFulfilled
	}
	PreparePurchase(&purchase, identityTestNow)
	require.NoError(t, db.Create(&purchase).Error)
	return purchase
}

func setupPurchaseTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Purchase{}))
	return db
}

func storedPurchase(t *testing.T, db *gorm.DB, purchaseID string) models.Purchase {
	t.Helper()
	var purchase models.Purchase
	require.NoError(t, db.Where("purchase_id = ?", purchaseID).Take(&purchase).Error)
	return purchase
}

func TestPreparePurchaseFillsIdentifiersAndDefaults(t *testing.T) {
	purchase := models.Purchase{AppID: "line-1", DisplayCode: "stale"}
	PreparePurchase(&purchase, identityTestNow)

	require.Regexp(t, `^pu[1-9A-HJ-NP-Za-km-z]{16}$`, purchase.PurchaseID)
	require.Len(t, purchase.PurchaseID, 18, "the identifier fits its column")
	require.Equal(t, kit.DisplayCodeOf(purchase.PurchaseID), purchase.DisplayCode, "the display code is always derived from the identifier")
	require.Len(t, purchase.DisplayCode, 8)
	require.True(t, identityTestNow.Equal(purchase.PurchasedAt))
	require.Equal(t, models.CurrencyCNY, purchase.Currency)

	other := models.Purchase{AppID: "line-1"}
	PreparePurchase(&other, identityTestNow)
	require.NotEqual(t, purchase.PurchaseID, other.PurchaseID)
}

func TestPreparePurchaseKeepsWhatIsAlreadySet(t *testing.T) {
	earlier := identityTestNow.Add(-time.Hour)
	purchase := models.Purchase{PurchaseID: "pu1111111111111111", PurchasedAt: earlier, Currency: "USD"}
	PreparePurchase(&purchase, identityTestNow)

	require.Equal(t, "pu1111111111111111", purchase.PurchaseID)
	require.Equal(t, kit.DisplayCodeOf("pu1111111111111111"), purchase.DisplayCode)
	require.True(t, earlier.Equal(purchase.PurchasedAt))
	require.Equal(t, "USD", purchase.Currency)
}

func TestPurchaseServiceGet(t *testing.T) {
	db := setupPurchaseTestDB(t)
	created := createTestPurchase(t, db, models.Purchase{AppID: "line-1", Note: "launch week"})

	found, err := NewPurchaseService(db).WithContext(context.Background()).Get(created.PurchaseID)
	require.NoError(t, err)
	require.Equal(t, created.PurchaseID, found.PurchaseID)
	require.Equal(t, created.DisplayCode, found.DisplayCode)
	require.Equal(t, "launch week", found.Note)

	_, err = NewPurchaseService(db).Get("pu9999999999999999")
	require.ErrorIs(t, err, ErrPurchaseNotFound)
}

func TestAdvancePurchaseWalksPaidFulfilledThenRefunded(t *testing.T) {
	db := setupPurchaseTestDB(t)
	service := NewPurchaseService(db)
	purchase := createTestPurchase(t, db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 2990, Status: models.PurchaseStatusCreated})
	paidAt, fulfilledAt := identityTestNow.Add(time.Minute), identityTestNow.Add(2*time.Minute)

	moved, err := service.Advance(purchase.PurchaseID, models.PurchaseStatusPaid, paidAt)
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusPaid, moved.Status)
	require.Nil(t, moved.FulfilledAt, "money arriving is not the grant going out")

	moved, err = service.Advance(purchase.PurchaseID, models.PurchaseStatusFulfilled, fulfilledAt)
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusFulfilled, moved.Status)
	requireSameTime(t, fulfilledAt, moved.FulfilledAt)

	// Fulfilling again is a conflict and leaves the first fulfilment time alone.
	_, err = service.Advance(purchase.PurchaseID, models.PurchaseStatusFulfilled, identityTestNow.Add(3*time.Minute))
	require.ErrorIs(t, err, ErrPurchaseStateConflict)
	requireSameTime(t, fulfilledAt, storedPurchase(t, db, purchase.PurchaseID).FulfilledAt)

	moved, err = service.Advance(purchase.PurchaseID, models.PurchaseStatusRefunded, identityTestNow.Add(4*time.Minute))
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusRefunded, moved.Status)
	requireSameTime(t, fulfilledAt, moved.FulfilledAt)

	stored := storedPurchase(t, db, purchase.PurchaseID)
	require.Equal(t, models.PurchaseStatusRefunded, stored.Status)
	require.EqualValues(t, 2990, stored.AmountMinor, "moving a purchase never touches what it sold for")
}

func TestAdvancePurchaseFulfilsStraightFromCreated(t *testing.T) {
	db := setupPurchaseTestDB(t)
	purchase := createTestPurchase(t, db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelInApp, AmountMinor: 600, Status: models.PurchaseStatusCreated})

	moved, err := NewPurchaseService(db).Advance(purchase.PurchaseID, models.PurchaseStatusFulfilled, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusFulfilled, moved.Status)
	requireSameTime(t, identityTestNow, moved.FulfilledAt)
}

func TestAdvancePurchaseRefusesMovesItsStateDoesNotAllow(t *testing.T) {
	for _, move := range []struct{ from, to string }{
		{models.PurchaseStatusClosed, models.PurchaseStatusPaid},
		{models.PurchaseStatusFulfilled, models.PurchaseStatusPaid},
		{models.PurchaseStatusRefunded, models.PurchaseStatusFulfilled},
		{models.PurchaseStatusRefunded, models.PurchaseStatusPaid},
		{models.PurchaseStatusCreated, models.PurchaseStatusRefunded},
		{models.PurchaseStatusPaid, models.PurchaseStatusClosed},
		{models.PurchaseStatusFulfilled, models.PurchaseStatusClosed},
		{models.PurchaseStatusPaid, models.PurchaseStatusCreated},
	} {
		t.Run(move.from+"_to_"+move.to, func(t *testing.T) {
			db := setupPurchaseTestDB(t)
			purchase := createTestPurchase(t, db, models.Purchase{AppID: "line-1", Status: move.from})

			moved, err := NewPurchaseService(db).Advance(purchase.PurchaseID, move.to, identityTestNow)
			require.ErrorIs(t, err, ErrPurchaseStateConflict)
			require.Nil(t, moved)
			stored := storedPurchase(t, db, purchase.PurchaseID)
			require.Equal(t, move.from, stored.Status)
			require.Nil(t, stored.FulfilledAt)
		})
	}
}

func TestAdvanceReportsAMissingPurchase(t *testing.T) {
	db := setupPurchaseTestDB(t)

	moved, err := NewPurchaseService(db).Advance("pu9999999999999999", models.PurchaseStatusPaid, identityTestNow)
	require.ErrorIs(t, err, ErrPurchaseNotFound)
	require.Nil(t, moved)
}

func TestAdvancePurchaseMovesItOnlyOnceWhenTwoPathsRace(t *testing.T) {
	db := setupPurchaseTestDB(t)
	service := NewPurchaseService(db)
	purchase := createTestPurchase(t, db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 990, Status: models.PurchaseStatusCreated})

	// A payment callback and an active query both see the money arrive; the second must stand down.
	_, err := service.Advance(purchase.PurchaseID, models.PurchaseStatusPaid, identityTestNow)
	require.NoError(t, err)
	_, err = service.Advance(purchase.PurchaseID, models.PurchaseStatusPaid, identityTestNow.Add(time.Second))
	require.ErrorIs(t, err, ErrPurchaseStateConflict)
}

func TestAdvancePurchaseHoldsUnderConcurrency(t *testing.T) {
	db := openConcurrentIdentityTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Purchase{}))
	service := NewPurchaseService(db)
	purchase := createTestPurchase(t, db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 990, Status: models.PurchaseStatusCreated})

	outcomes := runConcurrently(8, func(int) error {
		_, err := service.Advance(purchase.PurchaseID, models.PurchaseStatusFulfilled, identityTestNow)
		return err
	})
	require.Equal(t, 1, outcomes[nil], "exactly one path fulfils the purchase")
	require.Equal(t, 7, outcomes[ErrPurchaseStateConflict])
	require.Equal(t, models.PurchaseStatusFulfilled, storedPurchase(t, db, purchase.PurchaseID).Status)
}

func TestPurchaseGrantReadsTheItemTypeAndCode(t *testing.T) {
	edition, blank := "edition-pro", ""
	for name, test := range map[string]struct {
		purchase models.Purchase
		want     Grant
		err      error
	}{
		"a month of time":         {purchase: models.Purchase{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth}, want: monthGrant},
		"lifetime":                {purchase: models.Purchase{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierLife}, want: lifeGrant},
		"custom minutes":          {purchase: models.Purchase{ItemType: models.ItemTypeTime, ItemCode: "Time-Cstm:90"}, want: Grant{Kind: GrantTime, Tier: models.TimeTierCustom, Seconds: 90 * 60}},
		"coins":                   {purchase: models.Purchase{ItemType: models.ItemTypeCoin, ItemCode: "Gold:500"}, want: coinGrant(500)},
		"a blank edition is none": {purchase: models.Purchase{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, EditionID: &blank}, want: monthGrant},
		"coins sold as time":      {purchase: models.Purchase{ItemType: models.ItemTypeTime, ItemCode: "Gold:500"}, err: ErrItemCodeInvalid},
		"time sold as coins":      {purchase: models.Purchase{ItemType: models.ItemTypeCoin, ItemCode: models.TimeTierMonth}, err: ErrItemCodeInvalid},
		"an unknown tier":         {purchase: models.Purchase{ItemType: models.ItemTypeTime, ItemCode: "Fortnight"}, err: ErrItemCodeInvalid},
		"rebind cards":            {purchase: models.Purchase{ItemType: models.ItemTypeRebind, ItemCode: "ReBind"}, err: ErrItemCodeNotRedeemable},
		"seat packs":              {purchase: models.Purchase{ItemType: models.ItemTypeSeatPack, ItemCode: "Seat:5"}, err: ErrItemCodeNotRedeemable},
		"a bought feature":        {purchase: models.Purchase{ItemType: models.ItemTypeFeatCode, ItemCode: "Feat:export_pdf"}, want: Grant{Kind: GrantFeat, Feat: "export_pdf"}},
		"a freeze":                {purchase: models.Purchase{ItemType: models.ItemTypeFreeze, ItemCode: "Freeze:15"}, want: freezeGrant(15)},
		"a malformed feature":     {purchase: models.Purchase{ItemType: models.ItemTypeFeatCode, ItemCode: "Export"}, err: ErrItemCodeInvalid},
		"a freeze sold as time":   {purchase: models.Purchase{ItemType: models.ItemTypeTime, ItemCode: "Freeze:15"}, err: ErrItemCodeInvalid},
		"time sold as a freeze":   {purchase: models.Purchase{ItemType: models.ItemTypeFreeze, ItemCode: models.TimeTierDays}, err: ErrItemCodeInvalid},
		"ads":                     {purchase: models.Purchase{ItemType: models.ItemTypeBizAd, ItemCode: "Banner"}, err: ErrItemCodeNotRedeemable},
		"physical goods":          {purchase: models.Purchase{ItemType: models.ItemTypePhysGoods, ItemCode: "Dongle"}, err: ErrItemCodeNotRedeemable},
		"an edition":              {purchase: models.Purchase{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, EditionID: &edition}, want: Grant{Kind: GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * day, EditionID: edition}},
	} {
		purchase := test.purchase
		grant, err := PurchaseGrant(&purchase)
		if test.err != nil {
			require.ErrorIs(t, err, test.err, name)
			require.Zero(t, grant, name)
			continue
		}
		require.NoError(t, err, name)
		require.Equal(t, test.want, grant, name)
	}
}

func TestPurchaseGrantResolverLoadsThePurchase(t *testing.T) {
	db := setupPurchaseTestDB(t)
	resolver := NewPurchaseGrantResolver(db)
	coins := createTestPurchase(t, db, models.Purchase{AppID: "coin-line", Channel: models.PurchaseChannelWholesale, ItemType: models.ItemTypeCoin, ItemCode: "Gold:200", Quantity: 10, AmountMinor: 10000})
	rebind := createTestPurchase(t, db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeRebind, ItemCode: "ReBind", AmountMinor: 500})

	grant, err := resolver.GrantFor(context.Background(), coins.PurchaseID)
	require.NoError(t, err)
	require.Equal(t, coinGrant(200), grant)

	_, err = resolver.GrantFor(context.Background(), rebind.PurchaseID)
	require.ErrorIs(t, err, ErrItemCodeNotRedeemable)

	_, err = resolver.GrantFor(context.Background(), "pu9999999999999999")
	require.ErrorIs(t, err, ErrPurchaseNotFound)
}
