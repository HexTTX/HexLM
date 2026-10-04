package services

import (
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type orderFixture struct {
	*refundFixture
	orders *OrderService
}

// setupOrders is the refund fixture with console rows for a season, five rebind codes, a bought
// feature and a month of ads, alice as a personal identity with an email, and member as an
// enterprise identity, both on the line.
func setupOrders(t *testing.T) *orderFixture {
	t.Helper()
	f := setupRefunds(t)
	require.NoError(t, f.db.AutoMigrate(&models.Credential{}))
	for _, row := range []models.Pricing{
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierSeason, AmountMinor: 6900, Channels: "Direct"},
		{ItemType: models.ItemTypeRebind, ItemCode: "ReBind:5", AmountMinor: 900, Channels: "Direct"},
		{ItemType: models.ItemTypeFeatCode, ItemCode: "Feat:batch", AmountMinor: 1500, Channels: "Direct"},
		{ItemType: models.ItemTypeBizAd, ItemCode: "Ad:30", AmountMinor: 50000, Channels: "Direct"},
	} {
		row.PriceID, row.AppID, row.Currency, row.CreatedAt, row.UpdatedAt = uuid.NewString(), "line-1", models.CurrencyCNY, flowNow, flowNow
		require.NoError(t, f.db.Create(&row).Error)
	}
	email, digest, err := kit.SealContact(kit.ContactEmail, "alice@example.test")
	require.NoError(t, err)
	aliceName, memberName, organization := "alice", "member", "org-1"
	for _, id := range []string{"alice", "member"} {
		require.NoError(t, f.db.Create(&models.EndUser{EndUserID: id, AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: flowNow}).Error)
	}
	require.NoError(t, f.db.Create(&models.Credential{CredentialID: uuid.NewString(), AppID: "line-1", EndUserID: "alice", UserName: &aliceName,
		Email: &email, EmailDigest: &digest, CreatedAt: flowNow, UpdatedAt: flowNow}).Error)
	require.NoError(t, f.db.Create(&models.Credential{CredentialID: uuid.NewString(), AppID: "line-1", EndUserID: "member", UserName: &memberName,
		OrganizationID: &organization, CreatedAt: flowNow, UpdatedAt: flowNow}).Error)
	require.NoError(t, f.db.Create(&models.User{UserID: "owner-1", Username: "boss", DisplayName: "老板"}).Error)
	return &orderFixture{refundFixture: f, orders: NewOrderService(f.db)}
}

func (f *orderFixture) forAlice(itemType, itemCode string) OrderCreateInput {
	return OrderCreateInput{OwnerID: "owner-1", AppID: "line-1", Buyer: OrderBuyerUser, EndUserID: "alice", ItemType: itemType, ItemCode: itemCode}
}

func (f *orderFixture) create(t *testing.T, input OrderCreateInput) models.Purchase {
	t.Helper()
	purchase, err := f.orders.Create(input, flowNow)
	require.NoError(t, err)
	return *purchase
}

func (f *orderFixture) markPaid(t *testing.T, purchase models.Purchase, ref string, now time.Time) {
	t.Helper()
	require.NoError(t, f.orders.MarkPaid("owner-1", purchase.PurchaseID, ref, purchase.DisplayCode, now))
}

func (f *orderFixture) view(t *testing.T, purchaseID string, now time.Time) *OrderView {
	t.Helper()
	view, err := f.orders.View("owner-1", purchaseID, now)
	require.NoError(t, err)
	return view
}

func (f *orderFixture) entitlement(t *testing.T) models.Entitlement {
	t.Helper()
	var entitlement models.Entitlement
	require.NoError(t, f.db.First(&entitlement, "end_user_id = ?", "alice").Error)
	return entitlement
}

func TestConsoleOrderItemsAndBuyersComeFromTheOwnersLine(t *testing.T) {
	f := setupOrders(t)

	items, err := f.orders.Items("owner-1", "line-1")
	require.NoError(t, err)
	require.ElementsMatch(t, []StoreItem{
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierSeason, AmountMinor: 6900, Features: []string{}},
		{ItemType: models.ItemTypeRebind, ItemCode: "ReBind:5", AmountMinor: 900, Features: []string{}},
		{ItemType: models.ItemTypeFeatCode, ItemCode: "Feat:batch", AmountMinor: 1500, Features: []string{}},
		{ItemType: models.ItemTypeBizAd, ItemCode: "Ad:30", AmountMinor: 50000, Features: []string{}},
	}, items, "only rows open to console orders")
	_, err = f.orders.Items("someone-else", "line-1")
	require.ErrorIs(t, err, ErrOrderLineNotFound)

	for _, keyword := range []string{"ali", "alice@example.test", " Alice@Example.test "} {
		buyers, err := f.orders.Buyers("owner-1", "line-1", keyword)
		require.NoError(t, err)
		require.Len(t, buyers, 1, keyword)
		require.Equal(t, "alice", buyers[0].ID)
		require.Equal(t, "alice", *buyers[0].UserName)
		require.NotEmpty(t, buyers[0].EmailMasked)
	}
	for _, keyword := range []string{"", "mem", "nobody"} {
		buyers, err := f.orders.Buyers("owner-1", "line-1", keyword)
		require.NoError(t, err)
		require.Empty(t, buyers, "an enterprise identity is not offered: %q", keyword)
	}
	_, err = f.orders.Buyers("someone-else", "line-1", "ali")
	require.ErrorIs(t, err, ErrOrderLineNotFound)
}

func TestAPersonalConsoleOrderGrantsOnceTheOfflinePaymentIsBooked(t *testing.T) {
	f := setupOrders(t)
	season := f.create(t, f.forAlice(models.ItemTypeTime, models.TimeTierSeason))
	require.Equal(t, models.PurchaseChannelDirect, season.Channel)
	require.Equal(t, models.PurchaseStatusCreated, season.Status)
	require.EqualValues(t, 6900, season.AmountMinor, "the list price")
	require.Equal(t, "owner-1", season.CreatedBy)
	requireSameTime(t, flowNow.Add(24*time.Hour), season.NextAttemptAt)
	require.Nil(t, f.entitlement(t).ExpiresAt, "nothing goes out before the money")

	view := f.view(t, season.PurchaseID, flowNow)
	require.Equal(t, CardBatchSourceDirect, view.Source)
	require.Equal(t, "老板", view.CreatedByName)
	require.Equal(t, "alice", view.Buyer.ID)
	require.False(t, view.Overdue)
	require.True(t, f.view(t, season.PurchaseID, flowNow.Add(24*time.Hour)).Overdue, "a day without the money")

	paidAt := flowNow.Add(time.Hour)
	require.ErrorIs(t, f.orders.MarkPaid("owner-1", season.PurchaseID, "  ", season.DisplayCode, paidAt), ErrOfflineRefInvalid)
	require.ErrorIs(t, f.orders.MarkPaid("owner-1", season.PurchaseID, strings.Repeat("9", 65), season.DisplayCode, paidAt), ErrOfflineRefInvalid)
	require.ErrorIs(t, f.orders.MarkPaid("owner-1", season.PurchaseID, "BANK-001", "wrong", paidAt), ErrRefundConfirmMismatch)
	require.ErrorIs(t, f.orders.MarkPaid("someone-else", season.PurchaseID, "BANK-001", season.DisplayCode, paidAt), ErrPurchaseNotFound)
	f.markPaid(t, season, "BANK-001", paidAt)

	stored := f.reload(t, season.PurchaseID)
	require.Equal(t, models.PurchaseStatusFulfilled, stored.Status)
	require.Equal(t, "BANK-001", *stored.PlatformTxnID)
	requireSameTime(t, paidAt, stored.PaidAt)
	requireSameTime(t, paidAt, stored.FulfilledAt)
	require.Nil(t, stored.NextAttemptAt, "no reminder for a paid order")
	grant, err := ParseItemCode(models.TimeTierSeason)
	require.NoError(t, err)
	entitlement := f.entitlement(t)
	require.Equal(t, models.TimeTierSeason, entitlement.ActiveTier)
	requireSameTime(t, paidAt.Add(time.Duration(grant.Seconds)*time.Second), entitlement.ExpiresAt)
	require.ErrorIs(t, f.orders.MarkPaid("owner-1", season.PurchaseID, "BANK-009", season.DisplayCode, paidAt), ErrPurchaseStateConflict)

	codes := f.create(t, f.forAlice(models.ItemTypeRebind, "ReBind:5"))
	require.ErrorIs(t, f.orders.MarkPaid("owner-1", codes.PurchaseID, "BANK-001", codes.DisplayCode, paidAt), ErrOfflineRefTaken,
		"one reference books one order")
	require.Equal(t, models.PurchaseStatusCreated, f.reload(t, codes.PurchaseID).Status)
	f.markPaid(t, codes, "BANK-002", paidAt)
	view = f.view(t, codes.PurchaseID, paidAt)
	require.Equal(t, models.PurchaseStatusFulfilled, view.Status)
	require.EqualValues(t, 5, view.CardTotal, "rebind codes are minted as the store does")
	require.Equal(t, "BANK-002", view.PlatformTxnID)
}

func TestConsoleOrdersRefuseWhatWouldNotApply(t *testing.T) {
	f := setupOrders(t)
	create := func(input OrderCreateInput) error {
		_, err := f.orders.Create(input, flowNow)
		return err
	}
	ad := func(advertiser, note string) OrderCreateInput {
		return OrderCreateInput{OwnerID: "owner-1", AppID: "line-1", Buyer: OrderBuyerAd, Advertiser: advertiser, ItemType: models.ItemTypeBizAd,
			ItemCode: "Ad:30", Note: note}
	}

	feat := f.create(t, f.forAlice(models.ItemTypeFeatCode, "Feat:batch"))
	require.NoError(t, f.db.Model(&models.Entitlement{}).Where("end_user_id = ?", "alice").Update("feat_codes", "batch").Error)
	require.ErrorIs(t, create(f.forAlice(models.ItemTypeFeatCode, "Feat:batch")), ErrFeatAlreadyOwned, "tried before the order is made")
	err := f.orders.MarkPaid("owner-1", feat.PurchaseID, "BANK-003", feat.DisplayCode, flowNow)
	require.ErrorIs(t, err, ErrFeatAlreadyOwned, "what would not go out is not booked")
	stored := f.reload(t, feat.PurchaseID)
	require.Equal(t, models.PurchaseStatusCreated, stored.Status)
	require.Nil(t, stored.PlatformTxnID)

	member := f.forAlice(models.ItemTypeTime, models.TimeTierSeason)
	member.EndUserID = "member"
	require.ErrorIs(t, create(member), ErrOrderBuyerInvalid, "an enterprise identity's time is its organization's")
	member.EndUserID = "nobody"
	require.ErrorIs(t, create(member), ErrOrderBuyerInvalid)
	member.EndUserID, member.Buyer = "alice", "school"
	require.ErrorIs(t, create(member), ErrOrderBuyerInvalid)
	require.ErrorIs(t, create(f.forAlice(models.ItemTypeTime, models.TimeTierMonth)), ErrStoreItemUnavailable, "not open to console orders")
	require.ErrorIs(t, create(f.forAlice(models.ItemTypeBizAd, "Ad:30")), ErrOrderItemNotForBuyer)
	wrong := ad("星辰传媒", "")
	wrong.ItemType, wrong.ItemCode = models.ItemTypeTime, models.TimeTierSeason
	require.ErrorIs(t, create(wrong), ErrOrderItemNotForBuyer)
	for _, name := range []string{"  ", strings.Repeat("广", 51), "星辰\n传媒"} {
		require.ErrorIs(t, create(ad(name, "")), ErrOrderAdvertiserInvalid, name)
	}
	require.ErrorIs(t, create(ad("星辰传媒", strings.Repeat("备", 151))), ErrOrderNoteInvalid)
	_, err = f.orders.Create(OrderCreateInput{OwnerID: "someone-else", AppID: "line-1", Buyer: OrderBuyerUser, EndUserID: "alice",
		ItemType: models.ItemTypeTime, ItemCode: models.TimeTierSeason}, flowNow)
	require.ErrorIs(t, err, ErrOrderLineNotFound)
}

func TestAdOrdersOnlyBookTheMoneyAndUnpaidOrdersAreRemindedOnceOrVoided(t *testing.T) {
	f := setupOrders(t)
	ad := f.create(t, OrderCreateInput{OwnerID: "owner-1", AppID: "line-1", Buyer: OrderBuyerAd, Advertiser: " 星辰传媒 ",
		ItemType: models.ItemTypeBizAd, ItemCode: "Ad:30", Note: "首页横幅"})
	require.Nil(t, ad.EndUserID)
	require.Equal(t, "广告主：星辰传媒\n首页横幅", ad.Note)
	view := f.view(t, ad.PurchaseID, flowNow)
	require.Equal(t, "星辰传媒", view.Advertiser)
	require.Equal(t, "首页横幅", view.Note)
	require.Nil(t, view.Buyer)
	require.Equal(t, "企业广告 · 30 天", view.ItemWords)

	season := f.create(t, f.forAlice(models.ItemTypeTime, models.TimeTierSeason))
	sent, err := f.orders.RemindUnpaid(flowNow.Add(23 * time.Hour))
	require.NoError(t, err)
	require.Zero(t, sent)
	sent, err = f.orders.RemindUnpaid(flowNow.Add(24 * time.Hour))
	require.NoError(t, err)
	require.Equal(t, 2, sent)
	sent, err = f.orders.RemindUnpaid(flowNow.Add(48 * time.Hour))
	require.NoError(t, err)
	require.Zero(t, sent, "once each")
	require.True(t, f.view(t, ad.PurchaseID, flowNow.Add(48*time.Hour)).Overdue, "still flagged after the reminder")

	f.markPaid(t, ad, "BANK-AD-1", flowNow.Add(48*time.Hour))
	require.Equal(t, models.PurchaseStatusFulfilled, f.reload(t, ad.PurchaseID).Status)
	require.Nil(t, f.entitlement(t).ExpiresAt, "an ad grants nothing")

	require.NoError(t, f.orders.Void("owner-1", season.PurchaseID, flowNow.Add(48*time.Hour)))
	require.Equal(t, models.PurchaseStatusClosed, f.reload(t, season.PurchaseID).Status)
	require.ErrorIs(t, f.orders.Void("owner-1", season.PurchaseID, flowNow), ErrPurchaseStateConflict)
	require.ErrorIs(t, f.orders.MarkPaid("owner-1", season.PurchaseID, "BANK-004", season.DisplayCode, flowNow), ErrPurchaseStateConflict)
	require.ErrorIs(t, f.orders.Void("owner-1", ad.PurchaseID, flowNow), ErrPurchaseStateConflict, "a paid order is refunded, not voided")
	require.ErrorIs(t, f.orders.Void("someone-else", season.PurchaseID, flowNow), ErrPurchaseNotFound)

	store := f.paidStoreMonth(t)
	require.ErrorIs(t, f.orders.Void("owner-1", store.PurchaseID, flowNow), ErrOrderNotConsole)
	require.ErrorIs(t, f.orders.MarkPaid("owner-1", store.PurchaseID, "BANK-005", store.DisplayCode, flowNow), ErrOrderNotConsole)
}

func TestTheOrderListCoversTheFourEntriesThatTakeMoney(t *testing.T) {
	f := setupOrders(t)
	store := f.paidStoreMonth(t)
	inApp := f.buy(t, models.ItemTypeTime, models.TimeTierWeek)
	direct := f.create(t, f.forAlice(models.ItemTypeTime, models.TimeTierSeason))
	f.purchase(t, models.PurchaseChannelIssue, 0, "")
	list := func(filter OrderFilter) ([]OrderView, int64) {
		t.Helper()
		views, total, err := f.orders.List("owner-1", filter, flowNow)
		require.NoError(t, err)
		return views, total
	}

	views, total := list(OrderFilter{})
	require.EqualValues(t, 3, total, "issued trial batches stay on the card page")
	byID := map[string]OrderView{}
	for _, view := range views {
		byID[view.PurchaseID] = view
	}
	shop := byID[store.PurchaseID]
	require.Equal(t, CardBatchSourceShop, shop.Source)
	require.Equal(t, "绘图工坊", shop.AppName)
	require.Equal(t, models.WalletWeChat, shop.Wallet)
	require.Equal(t, *store.OutTradeNo, shop.OutTradeNo)
	require.Nil(t, shop.Buyer, "a store order is anonymous")
	require.EqualValues(t, 1, shop.CardTotal)
	require.Equal(t, "alice", byID[inApp.PurchaseID].Buyer.ID)
	require.Equal(t, CardBatchSourceInApp, byID[inApp.PurchaseID].Source)
	require.Equal(t, CardBatchSourceDirect, byID[direct.PurchaseID].Source)

	_, total = list(OrderFilter{Status: "created"})
	require.EqualValues(t, 2, total)
	views, total = list(OrderFilter{Source: CardBatchSourceDirect, AppID: "line-1"})
	require.EqualValues(t, 1, total)
	require.Equal(t, direct.PurchaseID, views[0].PurchaseID)
	for _, query := range []string{store.DisplayCode, (*store.OutTradeNo)[3:12], "4200" + store.DisplayCode} {
		views, total = list(OrderFilter{Query: query})
		require.EqualValues(t, 1, total, query)
		require.Equal(t, store.PurchaseID, views[0].PurchaseID)
	}
	views, total = list(OrderFilter{PageSize: 2, Page: 2})
	require.EqualValues(t, 3, total)
	require.Len(t, views, 1)

	for _, filter := range []OrderFilter{{Status: "nope"}, {Source: CardBatchSourceTrial}, {Source: "nope"}} {
		_, _, err := f.orders.List("owner-1", filter, flowNow)
		require.ErrorIs(t, err, ErrOrderFilterInvalid)
	}
	views, total, err := f.orders.List("someone-else", OrderFilter{}, flowNow)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, views)
	_, err = f.orders.View("someone-else", store.PurchaseID, flowNow)
	require.ErrorIs(t, err, ErrPurchaseNotFound)
}

func TestConsoleOrdersAreRefundedOfflineAndTakeTheGrantBack(t *testing.T) {
	f := setupOrders(t)
	paidAt := flowNow.Add(time.Hour)
	season := f.create(t, f.forAlice(models.ItemTypeTime, models.TimeTierSeason))
	f.markPaid(t, season, "BANK-010", paidAt)
	codes := f.create(t, f.forAlice(models.ItemTypeRebind, "ReBind:5"))
	f.markPaid(t, codes, "BANK-011", paidAt)
	ad := f.create(t, OrderCreateInput{OwnerID: "owner-1", AppID: "line-1", Buyer: OrderBuyerAd, Advertiser: "星辰传媒",
		ItemType: models.ItemTypeBizAd, ItemCode: "Ad:30"})
	f.markPaid(t, ad, "BANK-012", paidAt)
	unpaid := f.create(t, f.forAlice(models.ItemTypeTime, models.TimeTierSeason))
	now := paidAt.Add(time.Hour)

	candidates, err := f.refunds.Orders("owner-1", season.DisplayCode)
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.True(t, candidates[0].CanRefund)
	require.Equal(t, models.PurchaseChannelDirect, candidates[0].Channel)
	_, err = f.refunds.Start(unpaid.PurchaseID, "没付款", f.owner(unpaid.DisplayCode), now)
	requireBlocked(t, err, RefundBlockNotFulfilled)

	ask, err := f.refunds.Start(season.PurchaseID, "客户退订，钱已转回", f.owner(season.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunded, ask.Status, "booked at once")
	require.Equal(t, models.RefundOriginOwner, ask.Origin)
	require.Nil(t, ask.OutRefundNo, "no channel refund number")
	require.NotNil(t, ask.ReclaimedAt)
	require.Empty(t, f.gateway.refunds, "nothing goes to a channel")
	require.Equal(t, models.PurchaseStatusRefunded, f.reload(t, season.PurchaseID).Status)
	// The season taken back ends the time at the refund, never in the past.
	requireSameTime(t, now, f.entitlement(t).ExpiresAt)
	view := f.view(t, season.PurchaseID, now)
	require.Equal(t, models.RefundAskRefunded, view.RefundStatus)
	require.Equal(t, ask.AskID, view.RefundAskID)
	refundView, err := f.refunds.View("owner-1", ask.AskID)
	require.NoError(t, err)
	require.Equal(t, "alice", refundView.Buyer.ID)

	_, err = f.refunds.Start(codes.PurchaseID, "多买了", f.owner(codes.DisplayCode), now)
	require.NoError(t, err)
	var revoked int64
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("purchase_id = ? AND revoked_at IS NOT NULL", codes.PurchaseID).Count(&revoked).Error)
	require.EqualValues(t, 5, revoked)

	_, err = f.refunds.Start(ad.PurchaseID, "广告撤下", f.owner(ad.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusRefunded, f.reload(t, ad.PurchaseID).Status)
	_, err = f.refunds.Start(ad.PurchaseID, "再退一次", f.owner(ad.DisplayCode), now)
	requireBlocked(t, err, RefundBlockRefunded)
}
