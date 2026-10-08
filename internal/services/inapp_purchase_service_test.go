package services

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/payment"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type inAppFixture struct {
	*storeFixture
	shop  *InAppService
	app   models.App
	alice *Identity
}

// setupInApp gives the store fixture's line an identity that buys in the app, alice, and in-app
// rows for two rebind codes and a bought feature next to the fixture's month and week.
func setupInApp(t *testing.T) *inAppFixture {
	t.Helper()
	f := setupStore(t)
	require.NoError(t, f.db.AutoMigrate(&models.Entitlement{}, &models.AgentProgram{}, &models.EndUser{}, &models.SignupPolicy{}))
	RegisterInAppFulfillment()
	t.Cleanup(func() { RegisterPurchaseFulfiller(models.PurchaseChannelInApp, nil) })
	for _, row := range []models.Pricing{
		{ItemType: models.ItemTypeRebind, ItemCode: "ReBind:2", AmountMinor: 500, Channels: "InApp"},
		{ItemType: models.ItemTypeFeatCode, ItemCode: "Feat:export", AmountMinor: 900, Channels: "InApp"},
	} {
		row.PriceID, row.AppID, row.Currency, row.CreatedAt, row.UpdatedAt = uuid.NewString(), "line-1", models.CurrencyCNY, flowNow, flowNow
		require.NoError(t, f.db.Create(&row).Error)
	}
	require.NoError(t, f.db.Create(&models.Entitlement{EntitlementID: uuid.NewString(), AppID: "line-1", EndUserID: "alice", UpdatedAt: flowNow}).Error)
	var app models.App
	require.NoError(t, f.db.First(&app, "app_id = ?", "line-1").Error)
	alice := &Identity{EndUser: models.EndUser{EndUserID: "alice", AppID: "line-1"}}
	return &inAppFixture{storeFixture: f, shop: NewInAppService(f.db), app: app, alice: alice}
}

func (f *inAppFixture) buy(t *testing.T, itemType, itemCode string) *InAppOrder {
	t.Helper()
	order, err := f.shop.Buy(InAppBuyInput{App: &f.app, Identity: f.alice, ItemType: itemType, ItemCode: itemCode, Wallet: models.WalletWeChat}, flowNow)
	require.NoError(t, err)
	return order
}

// paid has the channel report the money for an in-app order.
func (f *inAppFixture) paid(t *testing.T, order *InAppOrder) {
	t.Helper()
	stored := f.reload(t, order.PurchaseID)
	f.gateway.notify = &payment.PaymentNotification{OrderNo: *stored.OutTradeNo, TradeNo: "4200" + order.DisplayCode,
		AmountMinor: order.AmountMinor, Status: payment.PaymentStatusPaid}
	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, flowNow.Add(time.Minute)))
}

func TestThePriceListShowsWhatSellsInTheAppWhileTheStoreIsOpen(t *testing.T) {
	f := setupInApp(t)

	list, err := f.shop.PriceList(&f.app, f.alice, flowNow)
	require.NoError(t, err)
	require.ElementsMatch(t, []StoreItem{
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, AmountMinor: 2990, Features: []string{"export", "batch"}},
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, AmountMinor: 990, Features: []string{}},
		{ItemType: models.ItemTypeRebind, ItemCode: "ReBind:2", AmountMinor: 500, Features: []string{}},
		{ItemType: models.ItemTypeFeatCode, ItemCode: "Feat:export", AmountMinor: 900, Features: []string{}},
	}, list.Items, "rows open to the store only stay out")
	require.Equal(t, []string{models.WalletWeChat}, list.Wallets)

	organization := "org-1"
	member := &Identity{EndUser: models.EndUser{EndUserID: "member"}, Credential: models.Credential{OrganizationID: &organization}}
	list, err = f.shop.PriceList(&f.app, member, flowNow)
	require.NoError(t, err)
	require.Empty(t, list.Items, "an enterprise identity's time is its organization's")

	f.app.MarketEnabled = false
	list, err = f.shop.PriceList(&f.app, f.alice, flowNow)
	require.NoError(t, err)
	require.Empty(t, list.Items)
	require.Empty(t, list.Wallets)
}

func TestAnInAppOrderOpensAtTheChannelAndGrantsWithoutACard(t *testing.T) {
	f := setupInApp(t)

	order := f.buy(t, models.ItemTypeTime, models.TimeTierWeek)
	require.EqualValues(t, 990, order.AmountMinor)
	require.Equal(t, models.CurrencyCNY, order.Currency)
	stored := f.reload(t, order.PurchaseID)
	require.Equal(t, models.PurchaseChannelInApp, stored.Channel)
	require.Equal(t, "alice", *stored.EndUserID)
	require.Equal(t, "weixin://wxpay/"+*stored.OutTradeNo, order.PayParam)
	require.True(t, order.PayDeadline.Equal(flowNow.Add(15*time.Minute)))

	// A client that restarts gets the same payment again.
	state, err := f.shop.Order("line-1", "alice", order.PurchaseID, flowNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusCreated, state.Status)
	require.Equal(t, order.PayParam, state.PayParam)
	_, err = f.shop.Order("line-1", "bob", order.PurchaseID, flowNow)
	require.ErrorIs(t, err, ErrPurchaseNotFound, "another identity's order reads as missing")

	f.paid(t, order)
	state, err = f.shop.Order("line-1", "alice", order.PurchaseID, flowNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusFulfilled, state.Status)
	require.Empty(t, state.PayParam)
	var entitlement models.Entitlement
	require.NoError(t, f.db.First(&entitlement, "end_user_id = ?", "alice").Error)
	requireSameTime(t, flowNow.Add(time.Minute).Add(7*24*time.Hour), entitlement.ExpiresAt)
	var cards int64
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("purchase_id = ?", order.PurchaseID).Count(&cards).Error)
	require.Zero(t, cards)
}

func TestInAppRebindCodesAreMintedAndShownOnTheOrder(t *testing.T) {
	f := setupInApp(t)
	order := f.buy(t, models.ItemTypeRebind, "ReBind:2")
	f.paid(t, order)

	state, err := f.shop.Order("line-1", "alice", order.PurchaseID, flowNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusFulfilled, state.Status)
	require.Len(t, state.RebindCodes, 2)
	for _, code := range state.RebindCodes {
		require.Regexp(t, `^[0-9A-Z]{5}-[0-9A-Z]{5}-[0-9A-Z]{5}-[0-9A-Z]{5}$`, code)
	}
	require.Equal(t, CardBatchSourceInApp, CardBatchSourceOf(f.reload(t, order.PurchaseID).Channel))
}

func TestAFulfilledInAppOrderQueuesPurchaseFulfilledOnce(t *testing.T) {
	f := setupInApp(t)
	events := NewWebhookEventService(f.db)
	events.checkTarget = func(string) error { return nil }
	saveEventEndpoint(t, events, "line-1", "https://hooks.example.com/a", models.EventPurchaseFulfilled)
	fulfilled := func() []models.WebhookDelivery {
		var rows []models.WebhookDelivery
		require.NoError(t, f.db.Where("event_type = ?", models.EventPurchaseFulfilled).Find(&rows).Error)
		return rows
	}

	order := f.buy(t, models.ItemTypeTime, models.TimeTierWeek)
	require.Empty(t, fulfilled(), "an order not yet paid is not fulfilled")
	f.paid(t, order)
	rows := fulfilled()
	require.Len(t, rows, 1)
	require.Equal(t, "line-1", rows[0].AppID)
	var payload map[string]any
	require.NoError(t, json.Unmarshal([]byte(rows[0].Payload), &payload))
	require.Equal(t, map[string]any{
		"DisplayCode": order.DisplayCode, "BuyerRef": "alice", "ItemType": models.ItemTypeTime, "ItemCode": models.TimeTierWeek, "SchemaVer": "1",
	}, payload)

	// The channel reporting the money again, or the grant being run again, queues nothing more.
	f.paid(t, order)
	stored := f.reload(t, order.PurchaseID)
	err := fulfillInAppPurchase(context.Background(), f.db, &stored, flowNow.Add(2*time.Minute))
	require.ErrorIs(t, err, ErrPurchaseStateConflict)
	require.Len(t, fulfilled(), 1)

	// A line that no longer subscribes gets no event for the next order.
	_, _, err = events.SaveConfig("line-1", WebhookConfigInput{
		EndpointURL: "https://hooks.example.com/a", Events: []string{models.EventSessionOpened}, Enabled: true,
	}, flowNow)
	require.NoError(t, err)
	next := f.buy(t, models.ItemTypeRebind, "ReBind:2")
	f.paid(t, next)
	require.Equal(t, models.PurchaseStatusFulfilled, f.reload(t, next.PurchaseID).Status)
	require.Len(t, fulfilled(), 1)
}

func TestInAppOrdersRefusedLeaveNothingToPay(t *testing.T) {
	f := setupInApp(t)
	count := func() int64 {
		var n int64
		require.NoError(t, f.db.Model(&models.Purchase{}).Where("channel = ? AND status = ?", models.PurchaseChannelInApp, models.PurchaseStatusCreated).Count(&n).Error)
		return n
	}
	buy := func(itemType, itemCode, wallet string) error {
		_, err := f.shop.Buy(InAppBuyInput{App: &f.app, Identity: f.alice, ItemType: itemType, ItemCode: itemCode, Wallet: wallet}, flowNow)
		return err
	}

	require.ErrorIs(t, buy(models.ItemTypeTime, models.TimeTierYear, models.WalletWeChat), ErrStoreItemUnavailable, "only on the web store")
	require.ErrorIs(t, buy(models.ItemTypeTime, models.TimeTierWeek, "UnionPay"), ErrStoreRequestInvalid)
	require.ErrorIs(t, buy(models.ItemTypeFreeze, "Freeze:7", models.WalletWeChat), ErrStoreItemUnavailable)

	require.NoError(t, f.db.Model(&models.Entitlement{}).Where("end_user_id = ?", "alice").Update("feat_codes", "export").Error)
	require.ErrorIs(t, buy(models.ItemTypeFeatCode, "Feat:export", models.WalletWeChat), ErrFeatAlreadyOwned, "checked before any money is taken")

	err := buy(models.ItemTypeTime, models.TimeTierWeek, models.WalletAlipay)
	require.ErrorIs(t, err, ErrPayUnavailable, "no Alipay config on this line")
	var closed int64
	require.NoError(t, f.db.Model(&models.Purchase{}).Where("channel = ? AND status = ?", models.PurchaseChannelInApp, models.PurchaseStatusClosed).Count(&closed).Error)
	require.EqualValues(t, 1, closed, "an order the channel never saw is closed at once")
	require.Zero(t, count())

	organization := "org-1"
	member := &Identity{EndUser: models.EndUser{EndUserID: "member"}, Credential: models.Credential{OrganizationID: &organization}}
	_, err = f.shop.Buy(InAppBuyInput{App: &f.app, Identity: member, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, Wallet: models.WalletWeChat}, flowNow)
	require.ErrorIs(t, err, ErrInAppNotForIdentity)
	f.app.MarketEnabled = false
	require.ErrorIs(t, buy(models.ItemTypeTime, models.TimeTierWeek, models.WalletWeChat), ErrInAppClosed)
}
