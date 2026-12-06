package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/payment"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var flowNow = time.Date(2026, 10, 2, 4, 0, 0, 0, time.UTC)

// fakeGateway plays a channel: orders it opened, what a query answers, how close goes.
type fakeGateway struct {
	created    []*payment.CreatePaymentRequest
	query      map[string]*payment.QueryOrderResponse
	queryErr   map[string]error
	closed     []string
	closeErr   error
	notify     *payment.PaymentNotification
	notifyErr  error
	createErr  error
	notifyURLs []string
	bills      map[string][]payment.BillRecord
	billErr    map[string]error
	// Refunds: what was sent, the answer to a submission, and answers to questions by refund number.
	refunds        []*payment.RefundRequest
	refundAnswer   *payment.RefundResponse
	refundErr      error
	refundQuery    map[string]*payment.RefundResponse
	refundQueryErr map[string]error
}

func (g *fakeGateway) Create(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	if g.createErr != nil {
		return nil, g.createErr
	}
	g.created = append(g.created, req)
	if req.PaymentType == payment.PaymentTypeH5 {
		return &payment.CreatePaymentResponse{PayURL: "https://wx.tenpay.example/h5?order=" + req.OrderNo, PaymentType: req.PaymentType, ExpireAt: req.ExpireAt}, nil
	}
	return &payment.CreatePaymentResponse{QRCode: "weixin://wxpay/" + req.OrderNo, PaymentType: req.PaymentType, ExpireAt: req.ExpireAt}, nil
}

func (g *fakeGateway) Query(outTradeNo string) (*payment.QueryOrderResponse, error) {
	if err := g.queryErr[outTradeNo]; err != nil {
		return nil, err
	}
	if order := g.query[outTradeNo]; order != nil {
		return order, nil
	}
	return nil, payment.NewPaymentError(payment.ErrCodeOrderNotFound, "no such order")
}

func (g *fakeGateway) Close(outTradeNo string) error {
	if g.closeErr != nil {
		return g.closeErr
	}
	g.closed = append(g.closed, outTradeNo)
	return nil
}

func (g *fakeGateway) VerifyNotification([]byte, map[string]string) (*payment.PaymentNotification, error) {
	return g.notify, g.notifyErr
}

func (g *fakeGateway) Bill(date string) ([]payment.BillRecord, error) {
	return g.bills[date], g.billErr[date]
}

func (g *fakeGateway) Refund(req *payment.RefundRequest) (*payment.RefundResponse, error) {
	g.refunds = append(g.refunds, req)
	if g.refundErr != nil {
		return nil, g.refundErr
	}
	if g.refundAnswer != nil {
		return g.refundAnswer, nil
	}
	return &payment.RefundResponse{RefundNo: req.RefundNo, RefundTradeNo: "5030" + req.RefundNo, Status: payment.RefundStatusProcessing}, nil
}

func (g *fakeGateway) QueryRefund(req *payment.RefundQueryRequest) (*payment.RefundResponse, error) {
	if err := g.refundQueryErr[req.RefundNo]; err != nil {
		return nil, err
	}
	if answer := g.refundQuery[req.RefundNo]; answer != nil {
		return answer, nil
	}
	return nil, payment.NewPaymentError(payment.ErrCodeOrderNotFound, "no such refund")
}

type flowFixture struct {
	db       *gorm.DB
	gateway  *fakeGateway
	service  *PaymentFlowService
	merchant models.MerchantConfig
}

func setupPaymentFlow(t *testing.T) *flowFixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.User{}, &models.MerchantConfig{}, &models.Purchase{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.PayCase{}, &models.PayCapBucket{}, &models.ReconRun{}))
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.App.PublicBaseURL = "https://hexlm.example.com/"
	gateway := &fakeGateway{query: map[string]*payment.QueryOrderResponse{}, queryErr: map[string]error{},
		bills: map[string][]payment.BillRecord{}, billErr: map[string]error{},
		refundQuery: map[string]*payment.RefundResponse{}, refundQueryErr: map[string]error{}}
	oldOpen := openMerchantGateway
	openMerchantGateway = func(_ *models.MerchantConfig, notifyURL string) (merchantGateway, error) {
		gateway.notifyURLs = append(gateway.notifyURLs, notifyURL)
		return gateway, nil
	}
	t.Cleanup(func() { config.ConfigData, openMerchantGateway = oldConfig, oldOpen })

	merchant := models.MerchantConfig{
		MerchantConfigID: "mc-Wech-at01", UserID: "owner-1", Name: "微信", PayChannel: models.PayChannelWeChat, Wallet: models.WalletWeChat,
		MerchantID: "1900000001", MerchantKey: "k", ChannelKey: "c", VerifyMode: models.VerifyModePubKey, IsDefault: true,
		Status: models.MerchantStatusEnabled, CreatedAt: flowNow, UpdatedAt: flowNow,
	}
	require.NoError(t, db.Create(&merchant).Error)
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "绘图工坊"}).Error)
	return &flowFixture{db: db, gateway: gateway, service: NewPaymentFlowService(db), merchant: merchant}
}

func (f *flowFixture) purchase(t *testing.T, channel string, amount int64, buyer string) models.Purchase {
	t.Helper()
	purchase := models.Purchase{AppID: "line-1", Channel: channel, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
		AmountMinor: amount, Status: models.PurchaseStatusCreated}
	if buyer != "" {
		purchase.EndUserID = &buyer
	}
	PreparePurchase(&purchase, flowNow)
	require.NoError(t, f.db.Create(&purchase).Error)
	return purchase
}

func (f *flowFixture) reload(t *testing.T, id string) models.Purchase {
	t.Helper()
	var purchase models.Purchase
	require.NoError(t, f.db.First(&purchase, "purchase_id = ?", id).Error)
	return purchase
}

func (f *flowFixture) bucket(t *testing.T, scope, key string) models.PayCapBucket {
	t.Helper()
	var bucket models.PayCapBucket
	require.NoError(t, f.db.First(&bucket, "scope = ? AND scope_key = ?", scope, key).Error)
	return bucket
}

func (f *flowFixture) start(t *testing.T, id string) *PayEntry {
	t.Helper()
	entry, err := f.service.Start(StartPaymentInput{PurchaseID: id, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative, Subject: "月卡"}, flowNow)
	require.NoError(t, err)
	return entry
}

func TestStartPinsTheConfigTakesRoomAndOpensTheChannelOrder(t *testing.T) {
	f := setupPaymentFlow(t)
	purchase := f.purchase(t, models.PurchaseChannelInApp, 2990, "alice")

	entry := f.start(t, purchase.PurchaseID)
	require.Regexp(t, `^pt[1-9A-HJ-NP-Za-km-z]{16}$`, entry.OutTradeNo)
	require.Equal(t, "weixin://wxpay/"+entry.OutTradeNo, entry.QRCode)
	require.True(t, entry.ExpireAt.Equal(flowNow.Add(15*time.Minute)), "the channel order expires with the payment window")
	require.Equal(t, "https://hexlm.example.com/pay/notify/mc-Wech-at01", f.gateway.created[0].NotifyURL)
	require.True(t, f.gateway.created[0].ExpireAt.Equal(entry.ExpireAt))

	stored := f.reload(t, purchase.PurchaseID)
	require.Equal(t, f.merchant.MerchantConfigID, *stored.MerchantConfigID)
	require.Equal(t, models.PayChannelWeChat, stored.PayChannel)
	require.Equal(t, models.CapStateHeld, stored.CapState)
	require.True(t, stored.PayStartedAt.Equal(flowNow))
	require.EqualValues(t, 2990, f.bucket(t, models.PayCapScopeMerchant, f.merchant.MerchantConfigID).HeldMinor)
	require.EqualValues(t, 2990, f.bucket(t, models.PayCapScopeBuyer, "line-1:alice").HeldMinor)

	_, err := f.service.Start(StartPaymentInput{PurchaseID: purchase.PurchaseID, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative}, flowNow)
	require.ErrorIs(t, err, ErrPaymentStarted, "another way to pay is another purchase")

	other := f.purchase(t, models.PurchaseChannelStore, 2990, "")
	_, err = f.service.Start(StartPaymentInput{PurchaseID: other.PurchaseID, Wallet: models.WalletAlipay, PaymentType: payment.PaymentTypeNative}, flowNow)
	require.ErrorIs(t, err, ErrPayUnavailable, "no Alipay config on this line")
	require.Nil(t, f.reload(t, other.PurchaseID).PayStartedAt, "an unavailable wallet pins nothing")

	direct := f.purchase(t, models.PurchaseChannelDirect, 2990, "")
	_, err = f.service.Start(StartPaymentInput{PurchaseID: direct.PurchaseID, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative}, flowNow)
	require.ErrorIs(t, err, ErrPurchaseStateConflict, "direct orders are booked by hand")

	config.ConfigData.App.PublicBaseURL = ""
	_, err = f.service.Start(StartPaymentInput{PurchaseID: other.PurchaseID, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative}, flowNow)
	require.ErrorIs(t, err, ErrPayUnavailable, "without a public address the channel has nowhere to call back")
}

func TestStartStopsAtTheMerchantAndBuyerCaps(t *testing.T) {
	f := setupPaymentFlow(t)
	cap := int64(5000)
	require.NoError(t, f.db.Model(&models.MerchantConfig{}).Where("merchant_config_id = ?", f.merchant.MerchantConfigID).Update("daily_cap_minor", cap).Error)
	f.start(t, f.purchase(t, models.PurchaseChannelStore, 3000, "").PurchaseID)
	_, err := f.service.Start(StartPaymentInput{PurchaseID: f.purchase(t, models.PurchaseChannelStore, 3000, "").PurchaseID,
		Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative}, flowNow)
	require.ErrorIs(t, err, ErrPayUnavailable)
	require.ErrorIs(t, err, ErrPayCapReached)
	f.start(t, f.purchase(t, models.PurchaseChannelStore, 2000, "").PurchaseID)

	require.NoError(t, f.db.Model(&models.MerchantConfig{}).Where("merchant_config_id = ?", f.merchant.MerchantConfigID).Update("daily_cap_minor", nil).Error)
	buyerCap := int64(50)
	config.ConfigData.StorePayment.BuyerDayCap = &buyerCap
	f.start(t, f.purchase(t, models.PurchaseChannelInApp, 4000, "bob").PurchaseID)
	_, err = f.service.Start(StartPaymentInput{PurchaseID: f.purchase(t, models.PurchaseChannelInApp, 2000, "bob").PurchaseID,
		Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative}, flowNow)
	require.ErrorIs(t, err, ErrPayCapReached, "bob spent 40 of his 50 yuan today")
	f.start(t, f.purchase(t, models.PurchaseChannelInApp, 2000, "carol").PurchaseID)
}

func TestNotificationsBookOnceAndOpenCasesForWhatDoesNotFit(t *testing.T) {
	f := setupPaymentFlow(t)
	fulfilled := 0
	RegisterPurchaseFulfiller(models.PurchaseChannelInApp, func(_ context.Context, _ *gorm.DB, p *models.Purchase, _ time.Time) error {
		fulfilled++
		require.Equal(t, models.PurchaseStatusPaid, p.Status)
		return nil
	})
	t.Cleanup(func() { RegisterPurchaseFulfiller(models.PurchaseChannelInApp, nil) })

	purchase := f.purchase(t, models.PurchaseChannelInApp, 2990, "alice")
	entry := f.start(t, purchase.PurchaseID)
	paidAt := flowNow.Add(time.Minute)
	f.gateway.notify = &payment.PaymentNotification{OrderNo: entry.OutTradeNo, TradeNo: "4200001", AmountMinor: 2990, Status: payment.PaymentStatusPaid, PaidAt: &paidAt}
	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, flowNow.Add(time.Minute)))
	stored := f.reload(t, purchase.PurchaseID)
	require.Equal(t, models.PurchaseStatusPaid, stored.Status)
	require.Equal(t, "4200001", *stored.PlatformTxnID)
	require.True(t, stored.PaidAt.Equal(paidAt))
	require.Equal(t, models.CapStateSettled, stored.CapState)
	bucket := f.bucket(t, models.PayCapScopeMerchant, f.merchant.MerchantConfigID)
	require.EqualValues(t, 0, bucket.HeldMinor)
	require.EqualValues(t, 2990, bucket.SettledMinor)
	require.Equal(t, 1, fulfilled)

	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, flowNow.Add(2*time.Minute)), "a replay is acknowledged")
	require.Equal(t, 1, fulfilled, "and changes nothing")

	// Even after a paid order is refunded, replaying the original paid notification stays idempotent
	// and does not open a payment discrepancy case.
	require.NoError(t, f.db.Model(&models.Purchase{}).Where("purchase_id = ?", purchase.PurchaseID).Update("status", models.PurchaseStatusRefunded).Error)
	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, flowNow.Add(3*time.Minute)))
	require.Equal(t, models.PurchaseStatusRefunded, f.reload(t, purchase.PurchaseID).Status)
	var casesAfterRefundReplay int64
	require.NoError(t, f.db.Model(&models.PayCase{}).Where("purchase_id = ?", purchase.PurchaseID).Count(&casesAfterRefundReplay).Error)
	require.Zero(t, casesAfterRefundReplay)

	other := f.purchase(t, models.PurchaseChannelStore, 2990, "")
	otherEntry := f.start(t, other.PurchaseID)
	f.gateway.notify = &payment.PaymentNotification{OrderNo: otherEntry.OutTradeNo, TradeNo: "4200002", AmountMinor: 1, Status: payment.PaymentStatusPaid}
	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, flowNow))
	require.Equal(t, models.PurchaseStatusCreated, f.reload(t, other.PurchaseID).Status, "a different amount is never booked")
	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, flowNow), "seen twice")

	require.NoError(t, f.db.Model(&models.Purchase{}).Where("purchase_id = ?", other.PurchaseID).Update("status", models.PurchaseStatusClosed).Error)
	f.gateway.notify = &payment.PaymentNotification{OrderNo: otherEntry.OutTradeNo, TradeNo: "4200003", AmountMinor: 2990, Status: payment.PaymentStatusPaid}
	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, flowNow))
	require.Equal(t, models.PurchaseStatusClosed, f.reload(t, other.PurchaseID).Status, "no edge back from Closed")

	f.gateway.notify = &payment.PaymentNotification{OrderNo: "pt-not-ours", TradeNo: "4200004", AmountMinor: 100, Status: payment.PaymentStatusPaid}
	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, flowNow))

	var kinds []string
	require.NoError(t, f.db.Model(&models.PayCase{}).Order("kind").Pluck("kind", &kinds).Error)
	require.Equal(t, []string{models.PayCaseAmountMismatch, models.PayCaseClosedButPaid, models.PayCaseLocalMissing}, kinds)

	f.gateway.notifyErr = payment.NewPaymentError(payment.ErrCodeVerifyFailed, "bad signature")
	require.ErrorIs(t, f.service.HandleNotification(&f.merchant, nil, nil, flowNow), ErrNotifyRejected)
}

func TestSweepAsksClosesAndLeavesWhatItCannotReach(t *testing.T) {
	f := setupPaymentFlow(t)
	paid := f.purchase(t, models.PurchaseChannelInApp, 2990, "alice")
	paidEntry := f.start(t, paid.PurchaseID)
	expired := f.purchase(t, models.PurchaseChannelInApp, 1000, "bob")
	expiredEntry := f.start(t, expired.PurchaseID)
	unreachable := f.purchase(t, models.PurchaseChannelStore, 1000, "")
	unreachableEntry := f.start(t, unreachable.PurchaseID)
	channelClosed := f.purchase(t, models.PurchaseChannelStore, 1000, "")
	channelClosedEntry := f.start(t, channelClosed.PurchaseID)
	unstarted := f.purchase(t, models.PurchaseChannelStore, 1000, "")
	direct := f.purchase(t, models.PurchaseChannelDirect, 1000, "")

	f.gateway.query[paidEntry.OutTradeNo] = &payment.QueryOrderResponse{OrderNo: paidEntry.OutTradeNo, TradeNo: "4200009", AmountMinor: 2990, Status: payment.PaymentStatusPaid}
	f.gateway.queryErr[unreachableEntry.OutTradeNo] = payment.NewPaymentError(payment.ErrCodeRequestFailed, "timeout")
	f.gateway.query[channelClosedEntry.OutTradeNo] = &payment.QueryOrderResponse{OrderNo: channelClosedEntry.OutTradeNo, Status: payment.PaymentStatusCancelled}

	result, err := f.service.Sweep(flowNow.Add(5 * time.Minute))
	require.NoError(t, err)
	require.Equal(t, 1, result.Paid, "past the query threshold a paid order is booked")
	require.Equal(t, 1, result.Closed, "the channel closed one order by itself")
	require.Equal(t, models.PurchaseStatusPaid, f.reload(t, paid.PurchaseID).Status)
	require.Equal(t, models.PurchaseStatusCreated, f.reload(t, expired.PurchaseID).Status, "not paid, but still inside the window")
	require.Equal(t, models.PurchaseStatusClosed, f.reload(t, channelClosed.PurchaseID).Status)
	require.Empty(t, f.gateway.closed, "an order already closed at the channel is not closed again")

	result, err = f.service.Sweep(flowNow.Add(16 * time.Minute))
	require.NoError(t, err)
	require.Equal(t, []string{expiredEntry.OutTradeNo}, f.gateway.closed, "closed at the channel before locally")
	stored := f.reload(t, expired.PurchaseID)
	require.Equal(t, models.PurchaseStatusClosed, stored.Status)
	require.Equal(t, models.CapStateReleased, stored.CapState)
	require.EqualValues(t, 0, f.bucket(t, models.PayCapScopeBuyer, "line-1:bob").HeldMinor, "its room is back")
	require.Equal(t, models.PurchaseStatusCreated, f.reload(t, unreachable.PurchaseID).Status, "a channel it cannot reach is asked again later")
	require.Equal(t, models.PurchaseStatusClosed, f.reload(t, unstarted.PurchaseID).Status, "no way to pay picked: closed locally")
	require.Equal(t, models.PurchaseStatusCreated, f.reload(t, direct.PurchaseID).Status, "direct orders only get reminded")
	require.Equal(t, 2, result.Closed)

	f.gateway.closeErr = errors.New("unreachable")
	f.gateway.queryErr[unreachableEntry.OutTradeNo] = nil
	_, err = f.service.Sweep(flowNow.Add(17 * time.Minute))
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusCreated, f.reload(t, unreachable.PurchaseID).Status, "a refused close leaves it open")
}

func TestStartImmediatelyReleasesDailyCapHoldWhenGatewayFails(t *testing.T) {
	f := setupPaymentFlow(t)
	capMinor := int64(3000)
	require.NoError(t, f.db.Model(&models.MerchantConfig{}).Where("merchant_config_id = ?", f.merchant.MerchantConfigID).Update("daily_cap_minor", capMinor).Error)

	// Gateway Create fails after pinning: held_minor must be released immediately so capacity is
	// not leaked for 15 minutes.
	f.gateway.createErr = errors.New("gateway timeout")
	failed := f.purchase(t, models.PurchaseChannelInApp, 3000, "alice")
	_, err := f.service.Start(StartPaymentInput{
		PurchaseID: failed.PurchaseID, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative, ClientIP: "203.0.113.10",
	}, flowNow)
	require.ErrorIs(t, err, ErrPayUnavailable)
	require.Equal(t, models.CapStateReleased, f.reload(t, failed.PurchaseID).CapState)
	require.Zero(t, f.bucket(t, models.PayCapScopeMerchant, f.merchant.MerchantConfigID).HeldMinor)
	require.Zero(t, f.bucket(t, models.PayCapScopeBuyer, "line-1:alice").HeldMinor)

	// Immediately retrying on a new order succeeds without waiting for the payment window to pass.
	f.gateway.createErr = nil
	next := f.purchase(t, models.PurchaseChannelInApp, 3000, "alice")
	entry, err := f.service.Start(StartPaymentInput{
		PurchaseID: next.PurchaseID, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative, ClientIP: "203.0.113.10",
	}, flowNow)
	require.NoError(t, err)
	require.NotEmpty(t, entry.OutTradeNo)
	require.EqualValues(t, 3000, f.bucket(t, models.PayCapScopeMerchant, f.merchant.MerchantConfigID).HeldMinor)
}

func TestSourceHoldCapPreventsSingleIPDailyCapBlackout(t *testing.T) {
	f := setupPaymentFlow(t)
	capMinor := int64(10000)
	require.NoError(t, f.db.Model(&models.MerchantConfig{}).Where("merchant_config_id = ?", f.merchant.MerchantConfigID).Update("daily_cap_minor", capMinor).Error)

	// Attacker IP starts one unpaid order for 3000 (allowed: first unpaid hold for this source).
	first := f.purchase(t, models.PurchaseChannelStore, 3000, "")
	entry1, err := f.service.Start(StartPaymentInput{
		PurchaseID: first.PurchaseID, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative, ClientIP: "198.51.100.50",
	}, flowNow)
	require.NoError(t, err)

	// Second concurrent unpaid order from the same IP pushes past 25% of DailyCapMinor (2500)
	// and must be refused so one IP cannot black out the merchant.
	second := f.purchase(t, models.PurchaseChannelStore, 3000, "")
	_, err = f.service.Start(StartPaymentInput{
		PurchaseID: second.PurchaseID, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative, ClientIP: "198.51.100.50",
	}, flowNow)
	require.ErrorIs(t, err, ErrPayUnavailable)
	require.ErrorIs(t, err, ErrPayCapReached)

	// A legitimate buyer from another IP can still pay.
	other := f.purchase(t, models.PurchaseChannelStore, 3000, "")
	_, err = f.service.Start(StartPaymentInput{
		PurchaseID: other.PurchaseID, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative, ClientIP: "203.0.113.77",
	}, flowNow)
	require.NoError(t, err)

	// Once the first order settles, the first IP's hold is released and it can pay again.
	paidAt := flowNow.Add(time.Minute)
	f.gateway.notify = &payment.PaymentNotification{
		OrderNo: entry1.OutTradeNo, TradeNo: "4200999", AmountMinor: 3000, Status: payment.PaymentStatusPaid, PaidAt: &paidAt,
	}
	require.NoError(t, f.service.HandleNotification(&f.merchant, nil, nil, paidAt))
	_, err = f.service.Start(StartPaymentInput{
		PurchaseID: second.PurchaseID, Wallet: models.WalletWeChat, PaymentType: payment.PaymentTypeNative, ClientIP: "198.51.100.50",
	}, paidAt)
	require.NoError(t, err)
}
