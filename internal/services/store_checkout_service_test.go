package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/payment"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type storeFixture struct {
	*flowFixture
	checkout   *StoreCheckoutService
	ownerStore string
	agentStore string
}

func setupStore(t *testing.T) *storeFixture {
	t.Helper()
	f := setupPaymentFlow(t)
	require.NoError(t, f.db.AutoMigrate(&models.StoreLink{}, &models.Agent{}, &models.Pricing{}, &models.Coupon{}, &models.PriceSale{}, &models.TierFeatureMap{},
		&models.RedeemCode{}, &models.SenderConfig{}, &models.SystemConfig{}, &models.Edition{}, &models.RefundAsk{}, &models.StorePolicy{},
		&models.AgentTerms{}, &models.CommissionRecord{}, &models.AgentPeriod{}))
	t.Cleanup(func() {
		RegisterPurchaseFulfiller(models.PurchaseChannelStore, nil)
		RegisterStoreFulfillment(nil)
		RegisterPurchaseFulfiller(models.PurchaseChannelStore, nil)
	})
	owner, err := ensureOwnerLink(f.db, "line-1", flowNow)
	require.NoError(t, err)
	require.NoError(t, f.db.Create(&models.Agent{AgentID: "agent-zhang", UserID: "owner-1", Name: "张三", Status: models.AgentStatusActive, Username: "zhang"}).Error)
	var app models.App
	require.NoError(t, f.db.First(&app, "app_id = ?", "line-1").Error)
	agent, err := NewStoreLinkService(f.db).Open(&app, "agent-zhang", flowNow)
	require.NoError(t, err)

	for _, row := range []models.Pricing{
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, AmountMinor: 2990, Channels: "Store,InApp"},
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, AmountMinor: 990, Channels: "InApp"},
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierYear, EditionID: "ed-pro", AmountMinor: 19900, Channels: "Store"},
		{ItemType: models.ItemTypeRebind, ItemCode: "ReBind:3", AmountMinor: 600, Channels: "Store"},
		{ItemType: models.ItemTypeCoin, ItemCode: "King:1000", AmountMinor: 1000, Channels: "Store"},
	} {
		row.PriceID, row.AppID, row.Currency, row.CreatedAt, row.UpdatedAt = uuid.NewString(), "line-1", models.CurrencyCNY, flowNow, flowNow
		require.NoError(t, f.db.Create(&row).Error)
	}
	require.NoError(t, f.db.Create(&models.TierFeatureMap{MapID: uuid.NewString(), AppID: "line-1", Tier: models.TimeTierMonth,
		FeatCodes: "export,batch", UpdatedAt: flowNow}).Error)
	return &storeFixture{flowFixture: f, checkout: NewStoreCheckoutService(f.db), ownerStore: owner.StoreID, agentStore: agent.StoreID}
}

func (f *storeFixture) enableMail(t *testing.T) {
	t.Helper()
	secret := "smtp-secret"
	_, err := NewSenderConfigService(f.db).SaveSenderConfig("owner-1", "", SenderConfigInput{
		Channel: models.SenderChannelEmail, Provider: models.SenderProviderSMTP, Name: "店铺邮箱",
		Endpoint: "smtp.example.test", Port: "465", Account: "shop@example.test", Secret: &secret, Enabled: true,
	})
	require.NoError(t, err)
}

// order places an order; an item code written "code|edition" orders that edition's row.
func (f *storeFixture) order(t *testing.T, storeID, itemType, itemCode, email string) models.Purchase {
	t.Helper()
	code, edition, _ := strings.Cut(itemCode, "|")
	purchase, err := f.checkout.CreateOrder(storeID, StoreOrderInput{ItemType: itemType, ItemCode: code, Edition: edition, Email: email}, flowNow)
	require.NoError(t, err)
	return *purchase
}

// pay opens a scan order and has the channel report the money.
func (f *storeFixture) pay(t *testing.T, purchase models.Purchase, now time.Time) {
	t.Helper()
	_, err := f.checkout.Pay(StorePayInput{PurchaseID: purchase.PurchaseID, Wallet: models.WalletWeChat, Mode: StorePayModeScan}, now)
	require.NoError(t, err)
	stored := f.reload(t, purchase.PurchaseID)
	f.gateway.notify = &payment.PaymentNotification{OrderNo: *stored.OutTradeNo, TradeNo: "4200" + purchase.DisplayCode,
		AmountMinor: purchase.AmountMinor, Status: payment.PaymentStatusPaid}
	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, now))
}

func TestStoreViewListsWhatTheStoreSellsAndOnlyWhileOpen(t *testing.T) {
	f := setupStore(t)

	view, err := f.checkout.View(f.ownerStore)
	require.NoError(t, err)
	require.True(t, view.Open)
	require.Equal(t, "绘图工坊", view.LineName)
	// In-app-only rows, edition rows and coins on a time line stay out. The page groups and sorts
	// what it gets, so the order here does not matter.
	require.ElementsMatch(t, []StoreItem{
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, AmountMinor: 2990, Features: []string{"export", "batch"}},
		{ItemType: models.ItemTypeRebind, ItemCode: "ReBind:3", AmountMinor: 600, Features: []string{}},
	}, view.Items)
	require.Equal(t, []string{models.WalletWeChat}, view.Wallets, "only wallets the line can collect")
	require.False(t, view.EmailEnabled)
	f.enableMail(t)
	view, err = f.checkout.View(f.ownerStore)
	require.NoError(t, err)
	require.True(t, view.EmailEnabled)

	// The agent switch closes the agent's link only.
	require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("agent_enabled", false).Error)
	view, err = f.checkout.View(f.agentStore)
	require.NoError(t, err)
	require.False(t, view.Open)
	require.Empty(t, view.Items)
	view, err = f.checkout.View(f.ownerStore)
	require.NoError(t, err)
	require.True(t, view.Open)

	for column, value := range map[string]any{"market_enabled": false, "status": "inactive"} {
		require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Updates(map[string]any{"market_enabled": true, "status": "active", "agent_enabled": true}).Error)
		require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update(column, value).Error)
		view, err = f.checkout.View(f.ownerStore)
		require.NoError(t, err)
		require.False(t, view.Open, column)
		require.Empty(t, view.Wallets, column)
	}

	_, err = f.checkout.View("stNoSuchLink000001")
	require.ErrorIs(t, err, ErrStoreLinkNotFound)
}

func TestStoreViewOfARetiredLinkShowsTheCurrentOne(t *testing.T) {
	f := setupStore(t)
	var app models.App
	require.NoError(t, f.db.First(&app, "app_id = ?", "line-1").Error)
	rotated, err := NewStoreLinkService(f.db).Rotate(&app, f.agentStore, flowNow)
	require.NoError(t, err)

	view, err := f.checkout.View(f.agentStore)
	require.NoError(t, err)
	require.Equal(t, rotated.StoreID, view.StoreID)
	purchase := f.order(t, f.agentStore, models.ItemTypeTime, models.TimeTierMonth, "")
	require.Equal(t, "agent-zhang", *purchase.SoldByAgentID, "orders through the old address still go to the agent")
}

func TestStoreOrdersTakeThePriceAndTheAgentFromTheServer(t *testing.T) {
	f := setupStore(t)

	purchase := f.order(t, f.agentStore, models.ItemTypeTime, models.TimeTierMonth, "Amy@Example.COM")
	require.Equal(t, models.PurchaseChannelStore, purchase.Channel)
	require.EqualValues(t, 2990, purchase.AmountMinor)
	require.Equal(t, "agent-zhang", *purchase.SoldByAgentID)
	require.Equal(t, models.PurchaseStatusCreated, purchase.Status)
	require.Empty(t, purchase.BuyerEmail, "no mail service, so the email is not kept")

	f.enableMail(t)
	purchase = f.order(t, f.ownerStore, models.ItemTypeRebind, "ReBind:3", "Amy@Example.COM")
	require.Nil(t, purchase.SoldByAgentID)
	require.NotContains(t, purchase.BuyerEmail, "amy")
	email, err := openBuyerEmail(purchase.PurchaseID, purchase.BuyerEmail)
	require.NoError(t, err)
	require.Equal(t, "Amy@example.com", email)
	_, err = openBuyerEmail("puSomeOtherOrder01", purchase.BuyerEmail)
	require.Error(t, err, "the sealed email opens only for its own order")

	_, err = f.checkout.CreateOrder(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, Email: "not-an-email"}, flowNow)
	require.ErrorIs(t, err, ErrStoreEmailInvalid)
	for _, item := range [][2]string{
		{models.ItemTypeTime, models.TimeTierWeek}, {models.ItemTypeTime, models.TimeTierYear},
		{models.ItemTypeCoin, "King:1000"}, {models.ItemTypeTime, models.TimeTierLife},
	} {
		_, err = f.checkout.CreateOrder(f.ownerStore, StoreOrderInput{ItemType: item[0], ItemCode: item[1]}, flowNow)
		require.ErrorIs(t, err, ErrStoreItemUnavailable, item[1])
	}
	require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("market_enabled", false).Error)
	_, err = f.checkout.CreateOrder(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth}, flowNow)
	require.ErrorIs(t, err, ErrStoreClosed)
}

func TestStorePaymentOpensOneChannelOrderAndComesBackWithATicket(t *testing.T) {
	f := setupStore(t)
	purchase := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierMonth, "")

	// A wallet the line cannot collect leaves the order free to try the other one.
	_, err := f.checkout.Pay(StorePayInput{PurchaseID: purchase.PurchaseID, Wallet: models.WalletAlipay, Mode: StorePayModeScan}, flowNow)
	require.ErrorIs(t, err, ErrPayUnavailable)
	require.Nil(t, f.reload(t, purchase.PurchaseID).PayStartedAt)

	entry, err := f.checkout.Pay(StorePayInput{PurchaseID: purchase.PurchaseID, Wallet: models.WalletWeChat, Mode: StorePayModeMobile}, flowNow)
	require.NoError(t, err)
	require.Equal(t, StorePayEntryURL, entry.Kind)
	require.True(t, strings.HasPrefix(entry.Content, "https://wx.tenpay.example/h5?order=pt"))
	require.Equal(t, "绘图工坊 月卡 · 30 天", f.gateway.created[0].Subject)
	returnURL := f.gateway.created[0].ReturnURL
	require.True(t, strings.HasPrefix(returnURL, "https://hexlm.example.com/pay/back/"))
	require.NotContains(t, returnURL, purchase.PurchaseID, "the channel never sees the order address")

	again, err := f.checkout.Pay(StorePayInput{PurchaseID: purchase.PurchaseID, Wallet: models.WalletWeChat, Mode: StorePayModeScan}, flowNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, entry, again, "the open channel order is handed back")
	require.Len(t, f.gateway.created, 1)
	_, err = f.checkout.Pay(StorePayInput{PurchaseID: purchase.PurchaseID, Wallet: models.WalletAlipay, Mode: StorePayModeScan}, flowNow)
	require.ErrorIs(t, err, ErrPaymentStarted, "another wallet is another order")

	ticket := strings.TrimPrefix(returnURL, "https://hexlm.example.com/pay/back/")
	found, err := f.checkout.ReturnedOrder(ticket, flowNow.Add(5*time.Minute))
	require.NoError(t, err)
	require.Equal(t, purchase.PurchaseID, found)
	_, err = f.checkout.ReturnedOrder(ticket, flowNow.Add(16*time.Minute))
	require.ErrorIs(t, err, ErrReturnTicketInvalid, "only inside the payment window")
	_, err = f.checkout.ReturnedOrder("not-a-ticket", flowNow)
	require.ErrorIs(t, err, ErrReturnTicketInvalid)

	view, err := f.checkout.Order(purchase.PurchaseID, flowNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, entry, view.Pay)
	require.True(t, view.PayDeadline.Equal(flowNow.Add(15*time.Minute)))
	require.Equal(t, f.ownerStore, view.StoreID)

	_, err = f.checkout.Pay(StorePayInput{PurchaseID: purchase.PurchaseID, Wallet: "PayPal", Mode: StorePayModeScan}, flowNow)
	require.ErrorIs(t, err, ErrStoreRequestInvalid)
	_, err = f.checkout.Pay(StorePayInput{PurchaseID: "puNoSuchOrder00001", Wallet: models.WalletWeChat, Mode: StorePayModeScan}, flowNow)
	require.ErrorIs(t, err, ErrPurchaseNotFound)
}

func TestAWaitingOrderOffersTheWalletsLeft(t *testing.T) {
	f := setupStore(t)
	purchase := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierMonth, "")
	view, err := f.checkout.Order(purchase.PurchaseID, flowNow)
	require.NoError(t, err)
	require.Equal(t, []string{models.WalletWeChat}, view.Wallets)
	require.Nil(t, view.Pay)
	require.True(t, view.PayDeadline.Equal(flowNow.Add(15*time.Minute)))

	// A channel that refused after the order was pinned leaves only a new order.
	f.gateway.createErr = errors.New("channel down")
	_, err = f.checkout.Pay(StorePayInput{PurchaseID: purchase.PurchaseID, Wallet: models.WalletWeChat, Mode: StorePayModeScan}, flowNow)
	require.ErrorIs(t, err, ErrPayUnavailable)
	view, err = f.checkout.Order(purchase.PurchaseID, flowNow)
	require.NoError(t, err)
	require.True(t, view.PayLapsed)
	require.Empty(t, view.Wallets)
}

func TestPaidStoreOrdersIssueOneCardOrOnePerRebind(t *testing.T) {
	f := setupStore(t)
	RegisterStoreFulfillment(nil)

	rebinds := f.order(t, f.ownerStore, models.ItemTypeRebind, "ReBind:3", "")
	f.pay(t, rebinds, flowNow)
	stored := f.reload(t, rebinds.PurchaseID)
	require.Equal(t, models.PurchaseStatusFulfilled, stored.Status)
	require.Nil(t, stored.PayEntry, "nothing left to pay through")
	view, err := f.checkout.Order(rebinds.PurchaseID, flowNow)
	require.NoError(t, err)
	require.Len(t, view.Cards, 3)
	for _, card := range view.Cards {
		require.Equal(t, RedeemCodeStateUnused, card.State)
		require.Regexp(t, `^[0-9A-Z]{5}-[0-9A-Z]{5}-[0-9A-Z]{5}-[0-9A-Z]{5}$`, card.Code)
	}

	month := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierMonth, "")
	f.pay(t, month, flowNow)
	var cards []models.RedeemCode
	require.NoError(t, f.db.Where("purchase_id = ?", month.PurchaseID).Find(&cards).Error)
	require.Len(t, cards, 1)
	require.Equal(t, models.RedeemCodeKindPaid, cards[0].Kind)
	require.True(t, cards[0].ExpiresAt.Equal(flowNow.Add(90*24*time.Hour)))

	// A redeemed card shows its state and never its number again.
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("redeem_code_id = ?", cards[0].RedeemCodeID).Update("redeemed_at", flowNow).Error)
	view, err = f.checkout.Order(month.PurchaseID, flowNow)
	require.NoError(t, err)
	require.Equal(t, []StoreOrderCard{{State: RedeemCodeStateRedeemed, ExpiresAt: cards[0].ExpiresAt}}, view.Cards)
}

func TestAFailedGrantIsRetriedFiveTimesThenHandedToAPerson(t *testing.T) {
	f := setupStore(t)
	RegisterPurchaseFulfiller(models.PurchaseChannelStore, func(_ context.Context, _ *gorm.DB, _ *models.Purchase, _ time.Time) error {
		return errors.New("card table is down")
	})
	purchase := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierMonth, "")
	f.pay(t, purchase, flowNow)

	stored := f.reload(t, purchase.PurchaseID)
	require.Equal(t, models.PurchaseStatusPaid, stored.Status)
	require.Equal(t, 1, stored.Attempts)
	require.True(t, stored.NextAttemptAt.Equal(flowNow.Add(time.Minute)))

	at := flowNow
	for _, wait := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute} {
		result, err := f.service.Sweep(at.Add(wait - time.Second))
		require.NoError(t, err)
		require.Zero(t, result.Retried, "not due yet")
		at = at.Add(wait)
		result, err = f.service.Sweep(at)
		require.NoError(t, err)
		require.Equal(t, 1, result.Retried)
	}
	stored = f.reload(t, purchase.PurchaseID)
	require.Equal(t, 6, stored.Attempts)
	require.Nil(t, stored.NextAttemptAt, "no more automatic tries")
	require.Equal(t, models.PurchaseStatusPaid, stored.Status, "no automatic refund either")
	var stuck models.PayCase
	require.NoError(t, f.db.Where("purchase_id = ? AND kind = ?", purchase.PurchaseID, models.PayCaseFulfillStuck).Take(&stuck).Error)
	require.Equal(t, models.PayCaseFoundByFulfill, stuck.FoundBy)
	require.Contains(t, stuck.Detail, "card table is down")

	view, err := f.checkout.Order(purchase.PurchaseID, at)
	require.NoError(t, err)
	require.True(t, view.Stuck)
}

type sentMail struct{ to, subject, body string }

func TestOrderMailsGoOutOnceAndRetryUntilTheDeadline(t *testing.T) {
	f := setupStore(t)
	f.enableMail(t)
	RegisterStoreFulfillment(nil)
	purchase := f.order(t, f.ownerStore, models.ItemTypeRebind, "ReBind:3", "amy@example.com")
	f.pay(t, purchase, flowNow)
	stored := f.reload(t, purchase.PurchaseID)
	require.True(t, stored.NextAttemptAt.Equal(flowNow), "the mail is due at once")

	var sent []sentMail
	fail := errors.New("smtp refused")
	var sendErr error
	RegisterStoreFulfillment(func(configs map[string]string, to, subject, body string) error {
		require.Equal(t, "shop@example.test", configs[models.ConfigEmailUsername])
		if sendErr != nil {
			return sendErr
		}
		sent = append(sent, sentMail{to, subject, body})
		return nil
	})

	sendErr = fail
	count, err := f.checkout.DeliverOrderMails(flowNow)
	require.NoError(t, err)
	require.Zero(t, count)
	stored = f.reload(t, purchase.PurchaseID)
	require.Equal(t, 1, stored.Attempts)
	require.True(t, stored.NextAttemptAt.Equal(flowNow.Add(time.Minute)))
	count, err = f.checkout.DeliverOrderMails(flowNow.Add(30 * time.Second))
	require.NoError(t, err)
	require.Zero(t, count, "not due yet")

	sendErr = nil
	count, err = f.checkout.DeliverOrderMails(flowNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Len(t, sent, 1)
	require.Equal(t, "amy@example.com", sent[0].to)
	require.Equal(t, "【绘图工坊】订单 "+purchase.DisplayCode+" 的卡号", sent[0].subject)
	require.Contains(t, sent[0].body, "https://hexlm.example.com/order/"+purchase.PurchaseID)
	require.Contains(t, sent[0].body, "换机码 · 3 张")
	require.Contains(t, sent[0].body, "2026-12-31 12:00", "the deadline in Beijing time")
	view, err := f.checkout.Order(purchase.PurchaseID, flowNow)
	require.NoError(t, err)
	for _, card := range view.Cards {
		require.Contains(t, sent[0].body, card.Code)
	}
	stored = f.reload(t, purchase.PurchaseID)
	require.Empty(t, stored.BuyerEmail, "gone once sent")
	require.Nil(t, stored.NextAttemptAt)
	count, err = f.checkout.DeliverOrderMails(flowNow.Add(time.Hour))
	require.NoError(t, err)
	require.Zero(t, count, "sent once")
}

func TestOrderMailsAreDroppedWhenNothingIsLeftToSend(t *testing.T) {
	f := setupStore(t)
	f.enableMail(t)
	RegisterStoreFulfillment(nil)
	redeemed := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierMonth, "amy@example.com")
	f.pay(t, redeemed, flowNow)
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("purchase_id = ?", redeemed.PurchaseID).Update("redeemed_at", flowNow).Error)
	waiting := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierMonth, "bob@example.com")
	closed := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierMonth, "cat@example.com")
	require.NoError(t, f.db.Model(&models.Purchase{}).Where("purchase_id = ?", closed.PurchaseID).Update("status", models.PurchaseStatusClosed).Error)

	var sent []sentMail
	RegisterStoreFulfillment(func(_ map[string]string, to, subject, body string) error {
		sent = append(sent, sentMail{to, subject, body})
		return nil
	})
	_, err := f.checkout.DeliverOrderMails(flowNow)
	require.NoError(t, err)
	require.Empty(t, sent, "the only card was redeemed before the mail went out")
	require.Empty(t, f.reload(t, redeemed.PurchaseID).BuyerEmail)
	require.Empty(t, f.reload(t, closed.PurchaseID).BuyerEmail, "a closed order keeps no email")
	require.NotEmpty(t, f.reload(t, waiting.PurchaseID).BuyerEmail, "a waiting order keeps it")

	// No mail service any more: the mail waits and tries again later.
	sender := currentOrderMailSender()
	RegisterStoreFulfillment(nil)
	f.pay(t, waiting, flowNow)
	RegisterStoreFulfillment(sender)
	require.NoError(t, f.db.Model(&models.SenderConfig{}).Where("user_id = ?", "owner-1").Update("enabled", false).Error)
	_, err = f.checkout.DeliverOrderMails(flowNow)
	require.NoError(t, err)
	stored := f.reload(t, waiting.PurchaseID)
	require.NotEmpty(t, stored.BuyerEmail)
	require.Equal(t, 1, stored.Attempts)
}

func TestStoreItemWordsMatchThePriceList(t *testing.T) {
	for _, item := range []struct{ itemType, itemCode, words string }{
		{models.ItemTypeTime, models.TimeTierMonth, "月卡 · 30 天"},
		{models.ItemTypeTime, models.TimeTierLife, "永久"},
		{models.ItemTypeTime, "Time-Cstm:90", "自定 · 90 分钟"},
		{models.ItemTypeCoin, "King:1000", "王者 · 1000 点"},
		{models.ItemTypeRebind, "ReBind", "换机码 · 1 张"},
		{models.ItemTypeFreeze, "Freeze:7", "冻结 · 7 天"},
		{models.ItemTypeFeatCode, "Feat:export", "功能买断 · export"},
		{models.ItemTypeTime, "Nope", "Nope"},
	} {
		require.Equal(t, item.words, StoreItemWords(item.itemType, item.itemCode), item.itemCode)
	}
}

func TestTheStoreSellsSaleEditionRowsUnderTheirName(t *testing.T) {
	f := setupStore(t)
	require.NoError(t, f.db.Create(&models.Edition{EditionID: "ed-pro", AppID: "line-1", Rank: 1, Code: "pro", Name: "专业版",
		Kind: models.EditionKindSale, FeatCodes: "cloud", UpdatedAt: flowNow}).Error)

	view, err := f.checkout.View(f.ownerStore)
	require.NoError(t, err)
	require.Contains(t, view.Items, StoreItem{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierYear, Edition: "pro", EditionName: "专业版",
		AmountMinor: 19900, Features: []string{"cloud"}})

	purchase := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierYear+"|pro", "")
	require.NotNil(t, purchase.EditionID)
	require.Equal(t, "ed-pro", *purchase.EditionID)
	require.EqualValues(t, 19900, purchase.AmountMinor)
	order, err := f.checkout.Order(purchase.PurchaseID, flowNow)
	require.NoError(t, err)
	require.Equal(t, "专业版", order.EditionName)
	words, err := PurchaseItemWords(f.db, &purchase)
	require.NoError(t, err)
	require.Equal(t, "专业版 · 年卡 · 365 天", words)

	_, err = f.checkout.CreateOrder(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierYear, Edition: "max"}, flowNow)
	require.ErrorIs(t, err, ErrStoreItemUnavailable, "an edition the line does not have")
	_, err = f.checkout.CreateOrder(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierYear}, flowNow)
	require.ErrorIs(t, err, ErrStoreItemUnavailable, "the main line does not sell a year")

	// An edition taken off sale takes its rows off the store.
	require.NoError(t, f.db.Model(&models.Edition{}).Where("edition_id = ?", "ed-pro").Update("kind", models.EditionKindBeta).Error)
	view, err = f.checkout.View(f.ownerStore)
	require.NoError(t, err)
	for _, item := range view.Items {
		require.Empty(t, item.Edition)
	}
	_, err = f.checkout.CreateOrder(f.ownerStore, StoreOrderInput{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierYear, Edition: "pro"}, flowNow)
	require.ErrorIs(t, err, ErrStoreItemUnavailable)
}
