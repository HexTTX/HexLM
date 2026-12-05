package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

type wholesaleFixture struct {
	*orderFixture
	wholesale *WholesaleService
}

// setupWholesale is the order fixture with a month card and a three-pack of rebind codes sold
// wholesale on line-1, coins sold only in the store, a second line of the owner, and agents:
// ws-1, an active wholesaler on line-1 at 80% from ten cards, and others who cannot buy.
func setupWholesale(t *testing.T) *wholesaleFixture {
	t.Helper()
	f := setupOrders(t)
	require.NoError(t, f.db.AutoMigrate(&models.Agent{}, &models.AgentTerms{}, &models.CardFetchRecord{}))
	// The store fixture already sells the month card, the three-pack and the coins.
	for code, channels := range map[string]string{models.TimeTierMonth: "Store,InApp,Wholesale", "ReBind:3": "Store,Wholesale"} {
		require.NoError(t, f.db.Model(&models.Pricing{}).Where("app_id = ? AND item_code = ? AND edition_id = ?", "line-1", code, "").
			Update("channels", channels).Error)
	}
	require.NoError(t, f.db.Create(&models.App{AppID: "line-2", UserID: "owner-1", Name: "第二条线", Status: "active"}).Error)
	discount, minQty := int64(8000), int64(10)
	for _, agent := range []models.Agent{
		{AgentID: "ws-1", Name: "星河数码", Kind: models.AgentKindWholesaler, Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"line-1"}},
		{AgentID: "ws-pending", Name: "待审", Kind: models.AgentKindWholesaler, Status: models.AgentStatusPending, AuthorizedApps: models.StringArray{"line-1"}},
		{AgentID: "ws-bare", Name: "没折扣", Kind: models.AgentKindWholesaler, Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"line-1"}},
		{AgentID: "promoter", Name: "推广", Kind: models.AgentKindPromoter, Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"line-1"}},
	} {
		agent.UserID, agent.Username = "owner-1", agent.AgentID
		require.NoError(t, f.db.Create(&agent).Error)
	}
	for _, id := range []string{"ws-1", "ws-pending"} {
		require.NoError(t, f.db.Create(&models.AgentTerms{AgentID: id, WholesaleDiscountBps: &discount, WholesaleMinQty: &minQty, UpdatedAt: flowNow}).Error)
	}
	require.NoError(t, f.db.Create(&models.AgentTerms{AgentID: "ws-bare", UpdatedAt: flowNow}).Error)
	return &wholesaleFixture{orderFixture: f, wholesale: NewWholesaleService(f.db)}
}

func (f *wholesaleFixture) input(itemType, itemCode string, packs int64) WholesaleCreateInput {
	return WholesaleCreateInput{OwnerID: "owner-1", AgentID: "ws-1", AppID: "line-1", ItemType: itemType, ItemCode: itemCode, Packs: packs}
}

func (f *wholesaleFixture) open(t *testing.T, input WholesaleCreateInput) models.Purchase {
	t.Helper()
	purchase, err := f.wholesale.Create(input, flowNow)
	require.NoError(t, err)
	return *purchase
}

func TestWholesaleBuyersAndItems(t *testing.T) {
	f := setupWholesale(t)

	buyers, err := f.wholesale.Buyers("owner-1")
	require.NoError(t, err)
	require.Len(t, buyers, 1, "only an active wholesaler with a discount")
	require.Equal(t, "ws-1", buyers[0].ID)
	require.EqualValues(t, 8000, buyers[0].DiscountBps)
	require.EqualValues(t, 10, *buyers[0].MinQty)
	require.Equal(t, []AgentLinkLine{{AppID: "line-1", Name: f.app.Name}}, buyers[0].Lines)

	items, err := f.wholesale.Items("owner-1", "ws-1", "line-1")
	require.NoError(t, err)
	require.ElementsMatch(t, []WholesaleItem{
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, PackCards: 1, ListMinor: 2990, UnitMinor: 2392},
		{ItemType: models.ItemTypeRebind, ItemCode: "ReBind:3", PackCards: 3, ListMinor: 600, UnitMinor: 480},
	}, items, "rows sold wholesale that mint cards, at 80% rounded to the fen")

	for agentID, want := range map[string]error{"ws-pending": ErrWholesaleBuyerInvalid, "ws-bare": ErrWholesaleBuyerInvalid, "promoter": ErrWholesaleBuyerInvalid, "": ErrWholesaleBuyerInvalid} {
		_, err := f.wholesale.Items("owner-1", agentID, "line-1")
		require.ErrorIs(t, err, want, agentID)
	}
	_, err = f.wholesale.Items("owner-1", "ws-1", "line-2")
	require.ErrorIs(t, err, ErrWholesaleLineNotAuthorized)
	_, err = f.wholesale.Items("someone-else", "ws-1", "line-1")
	require.ErrorIs(t, err, ErrWholesaleBuyerInvalid)
	require.EqualValues(t, 1, WholesaleUnitMinor(1, 5000), "half a fen rounds up")
	require.EqualValues(t, 1, WholesaleUnitMinor(1, 1000), "a priced wholesale pack never rounds down to zero fen")
	require.EqualValues(t, 1, WholesaleUnitMinor(1, 4999))
	require.Zero(t, WholesaleUnitMinor(0, 8000))
}

func TestWholesaleOrdersCheckTheBuyerTheRowAndTheCount(t *testing.T) {
	f := setupWholesale(t)

	order := f.open(t, WholesaleCreateInput{OwnerID: "owner-1", AgentID: "ws-1", AppID: "line-1", ItemType: models.ItemTypeTime,
		ItemCode: models.TimeTierMonth, Packs: 20, Note: " 首批 "})
	require.Equal(t, models.PurchaseChannelWholesale, order.Channel)
	require.Equal(t, models.PurchaseStatusCreated, order.Status)
	require.EqualValues(t, 20, order.Quantity)
	require.EqualValues(t, 2392*20, order.AmountMinor)
	require.Equal(t, "ws-1", *order.BuyerAgentID)
	require.Equal(t, "owner-1", order.CreatedBy)
	require.Equal(t, "首批", order.Note)
	require.Equal(t, flowNow.Add(consoleUnpaidAfter), *order.NextAttemptAt, "a day later it is flagged like any console order")

	rebind := f.open(t, f.input(models.ItemTypeRebind, "ReBind:3", 4))
	require.EqualValues(t, 480*4, rebind.AmountMinor, "four packs of three: twelve cards")

	cases := []struct {
		name  string
		input WholesaleCreateInput
		want  error
	}{
		{"below the minimum", f.input(models.ItemTypeTime, models.TimeTierMonth, 9), ErrWholesaleBelowMinimum},
		{"above the cap in cards", f.input(models.ItemTypeRebind, "ReBind:3", 334), ErrWholesaleAboveMaximum},
		{"no packs", f.input(models.ItemTypeTime, models.TimeTierMonth, 0), ErrWholesalePacksInvalid},
		{"store only", f.input(models.ItemTypeCoin, "King:1000", 20), ErrWholesaleItemInvalid},
		{"no such row", f.input(models.ItemTypeTime, models.TimeTierYear, 20), ErrWholesaleItemInvalid},
		{"mints no cards", f.input(models.ItemTypeBizAd, "Ad:30", 20), ErrWholesaleItemInvalid},
		{"pending agent", WholesaleCreateInput{OwnerID: "owner-1", AgentID: "ws-pending", AppID: "line-1", ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, Packs: 20}, ErrWholesaleBuyerInvalid},
		{"line not authorized", WholesaleCreateInput{OwnerID: "owner-1", AgentID: "ws-1", AppID: "line-2", ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, Packs: 20}, ErrWholesaleLineNotAuthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.wholesale.Create(tc.input, flowNow)
			require.ErrorIs(t, err, tc.want)
		})
	}

	// The price is fixed on the order: a later discount does not change it.
	cheaper := int64(5000)
	require.NoError(t, f.db.Model(&models.AgentTerms{}).Where("agent_id = ?", "ws-1").Update("wholesale_discount_bps", cheaper).Error)
	var stored models.Purchase
	require.NoError(t, f.db.First(&stored, "purchase_id = ?", order.PurchaseID).Error)
	require.EqualValues(t, 2392*20, stored.AmountMinor)
}

func TestBookingAWholesaleOrderMintsItsCards(t *testing.T) {
	f := setupWholesale(t)
	order := f.open(t, f.input(models.ItemTypeRebind, "ReBind:3", 4))
	paidAt := flowNow.Add(time.Hour)

	f.markPaid(t, order, "BANK-WS-1", paidAt)

	view := f.view(t, order.PurchaseID, paidAt)
	require.Equal(t, models.PurchaseStatusFulfilled, view.Status)
	require.Equal(t, "BANK-WS-1", view.PlatformTxnID)
	require.Equal(t, "ws-1", view.BuyerAgentID)
	require.Equal(t, "星河数码", view.BuyerAgentName)
	require.EqualValues(t, 4, view.Quantity)
	require.EqualValues(t, 12, view.CardTotal)
	var cards []models.RedeemCode
	require.NoError(t, f.db.Where("purchase_id = ?", order.PurchaseID).Find(&cards).Error)
	require.Len(t, cards, 12)
	for _, card := range cards {
		require.Equal(t, models.RedeemCodeKindPaid, card.Kind)
		require.True(t, card.ExpiresAt.Equal(RedeemDeadline(models.RedeemCodeKindPaid, paidAt)), "the paid deadline counted from the booking")
	}

	// A paid wholesale order is never refunded.
	var purchase models.Purchase
	require.NoError(t, f.db.First(&purchase, "purchase_id = ?", order.PurchaseID).Error)
	require.Equal(t, RefundBlockNotPaidOnline, refundableBlock(&purchase))
}

func TestBookingWaitsWhenTheWholesalerWasDeleted(t *testing.T) {
	f := setupWholesale(t)
	order := f.open(t, f.input(models.ItemTypeTime, models.TimeTierMonth, 10))
	require.NoError(t, f.db.Delete(&models.Agent{}, "agent_id = ?", "ws-1").Error)

	err := f.orders.MarkPaid("owner-1", order.PurchaseID, "BANK-WS-2", order.DisplayCode, flowNow)
	require.ErrorIs(t, err, ErrWholesaleBuyerGone)
	view := f.view(t, order.PurchaseID, flowNow)
	require.Equal(t, models.PurchaseStatusCreated, view.Status, "nothing booked, nothing minted")
	require.Equal(t, "星河数码", view.BuyerAgentName, "a deleted wholesaler is still named")
	require.NoError(t, f.orders.Void("owner-1", order.PurchaseID, flowNow))
}

func TestWholesaleListAndAgentOrders(t *testing.T) {
	f := setupWholesale(t)
	month := f.open(t, f.input(models.ItemTypeTime, models.TimeTierMonth, 10))
	rebind := f.open(t, f.input(models.ItemTypeRebind, "ReBind:3", 4))
	f.markPaid(t, rebind, "BANK-WS-3", flowNow)

	orders, total, err := f.wholesale.List("owner-1", WholesaleFilter{}, flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	byID := map[string]WholesaleOrder{}
	for _, order := range orders {
		byID[order.PurchaseID] = order
	}
	require.EqualValues(t, 10, byID[month.PurchaseID].Cards)
	require.EqualValues(t, 0, byID[month.PurchaseID].Counts.Total, "no cards before the booking")
	require.Nil(t, byID[month.PurchaseID].ExpiresAt)
	paid := byID[rebind.PurchaseID]
	require.EqualValues(t, 4, paid.Packs)
	require.EqualValues(t, 3, paid.PackCards)
	require.EqualValues(t, 12, paid.Cards)
	require.EqualValues(t, 12, paid.Counts.Unused)
	require.NotNil(t, paid.ExpiresAt)

	for filter, want := range map[WholesaleFilter]int64{
		{Status: "created"}:         1,
		{Status: "fulfilled"}:       1,
		{Status: "closed"}:          0,
		{AppID: "line-2"}:           0,
		{Query: "星河"}:               2,
		{Query: "BANK-WS-3"}:        1,
		{Query: rebind.DisplayCode}: 1,
	} {
		_, total, err := f.wholesale.List("owner-1", filter, flowNow)
		require.NoError(t, err)
		require.Equal(t, want, total, filter)
	}
	_, _, err = f.wholesale.List("owner-1", WholesaleFilter{Status: "refunded"}, flowNow)
	require.ErrorIs(t, err, ErrOrderFilterInvalid)
	_, total, err = f.wholesale.List("someone-else", WholesaleFilter{}, flowNow)
	require.NoError(t, err)
	require.Zero(t, total)

	mine, total, err := f.wholesale.AgentOrders("ws-1", []string{"line-1"}, 1, 15, flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, mine, 2)
	_, total, err = f.wholesale.AgentOrders("promoter", []string{"line-1"}, 1, 15, flowNow)
	require.NoError(t, err)
	require.Zero(t, total)
}

func TestFetchingCardNumbersGivesLiveCardsAndRecordsTheFetch(t *testing.T) {
	f := setupWholesale(t)
	order := f.open(t, f.input(models.ItemTypeTime, models.TimeTierMonth, 10))
	var buyer, stranger models.Agent
	require.NoError(t, f.db.First(&buyer, "agent_id = ?", "ws-1").Error)
	require.NoError(t, f.db.First(&stranger, "agent_id = ?", "promoter").Error)

	_, err := f.wholesale.FetchCodes(&buyer, []string{"line-1"}, order.PurchaseID, "203.0.113.7", flowNow)
	require.ErrorIs(t, err, ErrWholesaleNotFulfilled)
	f.markPaid(t, order, "BANK-WS-4", flowNow)
	_, err = f.wholesale.FetchCodes(&stranger, []string{"line-1"}, order.PurchaseID, "203.0.113.7", flowNow)
	require.ErrorIs(t, err, ErrPurchaseNotFound, "only the buyer fetches")
	_, err = f.wholesale.FetchCodes(&buyer, []string{"line-2"}, order.PurchaseID, "203.0.113.7", flowNow)
	require.ErrorIs(t, err, ErrPurchaseNotFound, "only on his lines")

	codes, err := f.wholesale.FetchCodes(&buyer, []string{"line-1"}, order.PurchaseID, "203.0.113.7", flowNow)
	require.NoError(t, err)
	require.Len(t, codes, 10)
	again, err := f.wholesale.FetchCodes(&buyer, []string{"line-1"}, order.PurchaseID, "203.0.113.8", flowNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, codes, again, "the same cards can be fetched again until they go")

	// Redeemed and revoked cards are no longer given.
	var cards []models.RedeemCode
	require.NoError(t, f.db.Where("purchase_id = ?", order.PurchaseID).Order("created_at, redeem_code_id").Find(&cards).Error)
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("redeem_code_id = ?", cards[0].RedeemCodeID).
		Updates(map[string]any{"redeemed_at": flowNow, "redeemed_by_end_user_id": "alice"}).Error)
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("redeem_code_id = ?", cards[1].RedeemCodeID).Update("revoked_at", flowNow).Error)
	codes, err = f.wholesale.FetchCodes(&buyer, []string{"line-1"}, order.PurchaseID, "203.0.113.7", flowNow.Add(2*time.Minute))
	require.NoError(t, err)
	require.Len(t, codes, 8)

	// Past the deadline nothing is left, and an empty fetch is not recorded.
	late := RedeemDeadline(models.RedeemCodeKindPaid, flowNow).Add(time.Minute)
	codes, err = f.wholesale.FetchCodes(&buyer, []string{"line-1"}, order.PurchaseID, "203.0.113.7", late)
	require.NoError(t, err)
	require.Empty(t, codes)

	fetches, total, err := f.wholesale.Fetches("owner-1", WholesaleFilter{})
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Equal(t, 8, fetches[0].Count)
	require.Equal(t, "星河数码", fetches[0].AgentName)
	require.Equal(t, order.DisplayCode, fetches[0].OrderCode)
	require.Equal(t, "月卡 · 30 天", fetches[0].ItemWords)
	require.Equal(t, f.app.Name, fetches[0].AppName)
	for filter, want := range map[WholesaleFilter]int64{{Query: "星河"}: 3, {Query: order.DisplayCode}: 3, {Query: "nobody"}: 0, {AppID: "line-2"}: 0} {
		_, total, err := f.wholesale.Fetches("owner-1", filter)
		require.NoError(t, err)
		require.Equal(t, want, total, filter)
	}
	_, total, err = f.wholesale.Fetches("someone-else", WholesaleFilter{})
	require.NoError(t, err)
	require.Zero(t, total)
}

func TestAgentPricesFollowTheTerms(t *testing.T) {
	f := setupWholesale(t)
	load := func(id string) *models.Agent {
		var agent models.Agent
		require.NoError(t, f.db.First(&agent, "agent_id = ?", id).Error)
		return &agent
	}

	list, err := f.wholesale.AgentPrices(load("ws-1"), "line-1")
	require.NoError(t, err)
	require.EqualValues(t, 8000, *list.DiscountBps)
	require.EqualValues(t, 10, *list.MinQty)
	require.Len(t, list.Items, 2)

	for _, id := range []string{"ws-bare", "promoter"} {
		list, err := f.wholesale.AgentPrices(load(id), "line-1")
		require.NoError(t, err)
		require.Nil(t, list.DiscountBps, id)
		require.Empty(t, list.Items, id)
	}
}
