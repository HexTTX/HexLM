package termops_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/storeguard"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// sellInApp prices a week for the app and a month for the web store only, and gives the owner a
// WeChat config, so WeChat can be paid with and Alipay cannot.
func (h *harness) sellInApp() {
	h.t.Helper()
	for _, row := range []models.Pricing{
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, AmountMinor: 990, Channels: "InApp"},
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, AmountMinor: 2990, Channels: "Store"},
	} {
		row.PriceID, row.AppID, row.Currency, row.CreatedAt, row.UpdatedAt = uuid.NewString(), lineID, models.CurrencyCNY, h.now, h.now
		require.NoError(h.t, h.db.Create(&row).Error)
	}
	require.NoError(h.t, h.db.Create(&models.MerchantConfig{
		MerchantConfigID: "mc-Wech-at01", UserID: "owner", Name: "微信", PayChannel: models.PayChannelWeChat, Wallet: models.WalletWeChat,
		MerchantID: "1900000001", MerchantKey: "k", ChannelKey: "c", VerifyMode: models.VerifyModePubKey, IsDefault: true,
		Status: models.MerchantStatusEnabled, CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)
}

func priceList() *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_PRICE_LIST, Body: &termv1.DailyPlain_PriceList{PriceList: &termv1.PriceListReq{}}}
}

func buyInApp(opID, itemCode, wallet string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_BUY_IN_APP, OpId: opID, Body: &termv1.DailyPlain_BuyInApp{BuyInApp: &termv1.BuyInAppReq{
		ItemType: models.ItemTypeTime, ItemCode: itemCode, Wallet: wallet,
	}}}
}

func orderState(purchaseID string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_ORDER_STATE, Body: &termv1.DailyPlain_OrderState{OrderState: &termv1.OrderStateReq{PurchaseId: purchaseID}}}
}

func TestThePriceListAnswersWhatTheAppSellsAndTheWallets(t *testing.T) {
	h := newHarness(t)
	h.sellInApp()
	session := h.signIn(h.createAccount("alice", ""))

	result, body := h.act(session, priceList())
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	items := body.GetPriceList().GetItems()
	require.Len(t, items, 1, "rows open to the web store only stay out")
	require.Equal(t, models.TimeTierWeek, items[0].GetItemCode())
	require.EqualValues(t, 990, items[0].GetAmountMinor())
	require.Equal(t, models.CurrencyCNY, items[0].GetCurrency())
	require.Equal(t, []string{models.WalletWeChat}, body.GetPriceList().GetWallets())

	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("market_enabled", false).Error)
	_, body = h.act(session, priceList())
	require.Empty(t, body.GetPriceList().GetItems(), "a closed store sells nothing in the app either")
}

func TestBuyInAppRefusesBeforeAnythingIsPaid(t *testing.T) {
	h := newHarness(t)
	h.sellInApp()
	config.ConfigData.App.PublicBaseURL = "https://hexlm.example.com"
	t.Cleanup(func() { config.ConfigData.App.PublicBaseURL = "" })
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)

	result, _ := h.act(session, buyInApp("op-1", models.TimeTierMonth, models.WalletWeChat))
	require.Equal(t, termv1.Status_STATUS_ITEM_UNAVAILABLE, result.Status, "sold on the web store only")
	result, _ = h.act(session, buyInApp("op-2", "", models.WalletWeChat))
	require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, result.Status)

	result, _ = h.act(session, buyInApp("op-3", models.TimeTierWeek, models.WalletAlipay))
	require.Equal(t, termv1.Status_STATUS_PAY_UNAVAILABLE, result.Status, "no Alipay config")
	result, _ = h.act(session, buyInApp("op-3", models.TimeTierWeek, models.WalletAlipay))
	require.Equal(t, termv1.Status_STATUS_PAY_UNAVAILABLE, result.Status, "the OpID keeps the answer; trying again takes a new one")
	var open int64
	require.NoError(t, h.db.Model(&models.Purchase{}).Where("status = ?", models.PurchaseStatusCreated).Count(&open).Error)
	require.Zero(t, open, "nothing is left to pay")

	withCoupon := buyInApp("op-5", models.TimeTierWeek, models.WalletWeChat)
	withCoupon.GetBuyInApp().CouponCode = "NOPE1234"
	result, _ = h.act(session, withCoupon)
	require.Equal(t, termv1.Status_STATUS_COUPON_INVALID, result.Status, "a coupon the line does not have")

	result, _ = h.act(h.signIn(h.createAccount("lab", "org-1")), buyInApp("op-1", models.TimeTierWeek, models.WalletWeChat))
	require.Equal(t, termv1.Status_STATUS_ITEM_UNAVAILABLE, result.Status, "an enterprise identity buys nothing in the app")

	// Six orders a minute fill the identity's limit; the seventh is told when to come back.
	storeguard.SetDefault(storeguard.New(storeguard.Options{}))
	t.Cleanup(func() { storeguard.SetDefault(nil) })
	for range 6 {
		storeguard.Default().InAppOrdered(context.Background(), lineID, alice.EndUser.EndUserID)
	}
	result, _ = h.act(session, buyInApp("op-4", models.TimeTierWeek, models.WalletWeChat))
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, result.Status)
	require.NotZero(t, result.Reject.GetRetryAfter())
}

func TestOrderStateAnswersTheIdentitysOwnOrders(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)
	buyer := alice.EndUser.EndUserID

	deadline := h.now.Add(15 * time.Minute)
	entry, err := json.Marshal(services.StorePayEntry{Wallet: models.WalletWeChat, Kind: services.StorePayEntryQR, Content: "weixin://wxpay/pt1", ExpiresAt: deadline})
	require.NoError(t, err)
	payEntry := string(entry)
	waiting := models.Purchase{AppID: lineID, Channel: models.PurchaseChannelInApp, EndUserID: &buyer, ItemType: models.ItemTypeTime,
		ItemCode: models.TimeTierWeek, AmountMinor: 990, Status: models.PurchaseStatusCreated, PayStartedAt: &h.now, PayEntry: &payEntry}
	services.PreparePurchase(&waiting, h.now)
	require.NoError(t, h.db.Create(&waiting).Error)

	result, body := h.act(session, orderState(waiting.PurchaseID))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	state := body.GetOrderState()
	require.Equal(t, termv1.OrderStatus_ORDER_STATUS_CREATED, state.GetStatus())
	require.Equal(t, []byte("weixin://wxpay/pt1"), state.GetPayParam(), "a restarted client can still pay")
	require.Equal(t, uint64(deadline.UnixMilli()), state.GetPayDeadline())
	require.NotNil(t, state.GetRights())

	fulfilledAt := h.now
	rebinds := models.Purchase{AppID: lineID, Channel: models.PurchaseChannelInApp, EndUserID: &buyer, ItemType: models.ItemTypeRebind,
		ItemCode: "ReBind:2", AmountMinor: 500, Status: models.PurchaseStatusFulfilled, FulfilledAt: &fulfilledAt}
	services.PreparePurchase(&rebinds, h.now)
	require.NoError(t, h.db.Create(&rebinds).Error)
	minted, err := services.NewPurchaseRedeemCodeService(h.db).Mint(services.MintInput{
		AppID: lineID, PurchaseID: rebinds.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: 2, ExpiresAt: h.now.Add(24 * time.Hour), Now: h.now,
	})
	require.NoError(t, err)
	_, body = h.act(session, orderState(rebinds.PurchaseID))
	require.Equal(t, termv1.OrderStatus_ORDER_STATUS_FULFILLED, body.GetOrderState().GetStatus())
	require.ElementsMatch(t, []string{minted[0].Code, minted[1].Code}, body.GetOrderState().GetRebindCodes())
	require.Empty(t, body.GetOrderState().GetPayParam())

	result, _ = h.act(h.signIn(h.createAccount("bob", "")), orderState(waiting.PurchaseID))
	require.Equal(t, termv1.Status_STATUS_RESOURCE_NOT_FOUND, result.Status, "another identity's order reads as missing")
	result, _ = h.act(session, orderState(""))
	require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, result.Status)
}
