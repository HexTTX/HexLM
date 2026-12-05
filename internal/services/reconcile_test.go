package services

import (
	"errors"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/payment"

	"github.com/stretchr/testify/require"
)

// pinnedPurchase writes a purchase that picked the fixture's config on the given Beijing time.
func (f *flowFixture) pinnedPurchase(t *testing.T, outTradeNo, status string, startedAt time.Time, paidAt *time.Time, txnID string, amount int64) models.Purchase {
	t.Helper()
	purchase := f.purchase(t, models.PurchaseChannelStore, amount, "")
	updates := map[string]any{
		"merchant_config_id": f.merchant.MerchantConfigID, "pay_channel": f.merchant.PayChannel, "out_trade_no": outTradeNo,
		"pay_started_at": startedAt, "status": status, "cap_state": models.CapStateHeld,
	}
	if paidAt != nil {
		updates["paid_at"], updates["platform_txn_id"], updates["cap_state"] = *paidAt, txnID, models.CapStateSettled
	}
	require.NoError(t, f.db.Model(&models.Purchase{}).Where("purchase_id = ?", purchase.PurchaseID).Updates(updates).Error)
	return f.reload(t, purchase.PurchaseID)
}

func (f *flowFixture) recon(t *testing.T, date string) models.ReconRun {
	t.Helper()
	var run models.ReconRun
	require.NoError(t, f.db.First(&run, "merchant_config_id = ? AND bill_date = ?", f.merchant.MerchantConfigID, date).Error)
	return run
}

func setupReconcile(t *testing.T) *flowFixture {
	t.Helper()
	f := setupPaymentFlow(t)
	require.NoError(t, f.db.Model(&models.MerchantConfig{}).Where("merchant_config_id = ?", f.merchant.MerchantConfigID).
		Update("created_at", flowNow.AddDate(0, 0, -30)).Error)
	return f
}

func TestReconcileMatchesTheBillAndRecordsWhatDoesNotFit(t *testing.T) {
	f := setupReconcile(t)
	noon := time.Date(2026, 10, 1, 12, 0, 0, 0, biztime.GetBizLocation())
	paidAt := noon.Add(time.Minute)
	matched := f.pinnedPurchase(t, "ptMatched", models.PurchaseStatusFulfilled, noon, &paidAt, "4200001", 2990)
	missedCallback := f.pinnedPurchase(t, "ptMissedCallback", models.PurchaseStatusCreated, noon, nil, "", 1000)
	vanished := f.pinnedPurchase(t, "ptVanished", models.PurchaseStatusPaid, noon, &paidAt, "4200003", 500)
	nextDay := f.pinnedPurchase(t, "ptNextDay", models.PurchaseStatusPaid, noon.Add(11*time.Hour), &[]time.Time{noon.Add(11*time.Hour + 59*time.Minute)}[0], "4200004", 500)
	closed := f.pinnedPurchase(t, "ptClosed", models.PurchaseStatusClosed, noon, nil, "", 800)
	abandoned := f.pinnedPurchase(t, "ptAbandoned", models.PurchaseStatusCreated, noon, nil, "", 700)
	f.gateway.bills["2026-10-01"] = []payment.BillRecord{
		{Kind: payment.BillPayment, OutTradeNo: "ptMatched", TradeNo: "4200001", AmountMinor: 2990, At: &paidAt},
		{Kind: payment.BillPayment, OutTradeNo: "ptMissedCallback", TradeNo: "4200002", AmountMinor: 1000, At: &paidAt},
		{Kind: payment.BillPayment, OutTradeNo: "ptClosed", TradeNo: "4200005", AmountMinor: 800, At: &paidAt},
		{Kind: payment.BillPayment, OutTradeNo: "ptNotOurs", TradeNo: "4200006", AmountMinor: 100, At: &paidAt},
		{Kind: payment.BillRefund, OutTradeNo: "ptMatched", TradeNo: "50300001", AmountMinor: 2990, At: &paidAt},
	}
	f.gateway.query["ptNextDay"] = &payment.QueryOrderResponse{OrderNo: "ptNextDay", TradeNo: "4200004", AmountMinor: 500, Status: payment.PaymentStatusPaid}

	result, err := f.service.Reconcile(flowNow)
	require.NoError(t, err)
	require.Equal(t, 7, result.Done, "09-25 through 10-01")
	require.Zero(t, result.Failed)
	require.Equal(t, 4, result.CasesOpened)

	require.Equal(t, models.PurchaseStatusFulfilled, f.reload(t, matched.PurchaseID).Status)
	booked := f.reload(t, missedCallback.PurchaseID)
	require.Equal(t, models.PurchaseStatusPaid, booked.Status, "money the callback and the query both missed is booked")
	require.Equal(t, "4200002", *booked.PlatformTxnID)
	require.Equal(t, models.PurchaseStatusPaid, f.reload(t, vanished.PurchaseID).Status, "a case, never an automatic move")
	require.Equal(t, models.PurchaseStatusPaid, f.reload(t, nextDay.PurchaseID).Status)
	require.Equal(t, models.PurchaseStatusClosed, f.reload(t, closed.PurchaseID).Status)
	require.Equal(t, models.PurchaseStatusClosed, f.reload(t, abandoned.PurchaseID).Status, "the channel never had it: closed")

	var cases []models.PayCase
	require.NoError(t, f.db.Order("kind").Find(&cases).Error)
	kinds := map[string]string{}
	for _, c := range cases {
		require.Equal(t, models.PayCaseFoundByRecon, c.FoundBy)
		kinds[c.Kind] = c.OutTradeNo
	}
	require.Equal(t, map[string]string{
		models.PayCaseClosedButPaid: "ptClosed", models.PayCaseLocalMissing: "ptNotOurs",
		models.PayCaseRefundMissing: "ptMatched", models.PayCaseRemoteMissing: "ptVanished",
	}, kinds)

	run := f.recon(t, "2026-10-01")
	require.Equal(t, models.ReconStatusDone, run.Status)
	require.Equal(t, 5, run.BillRows)
	require.Equal(t, 4, run.CasesOpened)
	require.Equal(t, 1, run.Attempts)

	again, err := f.service.Reconcile(flowNow.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, ReconcileResult{}, again, "done days are not pulled again")
}

func TestReconcileRetriesAFailedDayOnALaterDayOnly(t *testing.T) {
	f := setupReconcile(t)
	f.gateway.billErr["2026-10-01"] = payment.NewPaymentError(payment.ErrCodeRequestFailed, "busy")
	f.gateway.billErr["2026-09-30"] = payment.NewPaymentError(payment.ErrCodeBillNotExist, "no trades")
	require.NoError(t, f.db.Create(&models.PayCapBucket{BizDate: "2026-09-20", Scope: models.PayCapScopeMerchant, ScopeKey: "old", UpdatedAt: flowNow}).Error)
	require.NoError(t, f.db.Create(&models.PayCapBucket{BizDate: "2026-09-28", Scope: models.PayCapScopeMerchant, ScopeKey: "kept", UpdatedAt: flowNow}).Error)

	result, err := f.service.Reconcile(flowNow)
	require.NoError(t, err)
	require.Equal(t, ReconcileResult{Done: 6, Failed: 1}, result, "a day without trades is done")
	failed := f.recon(t, "2026-10-01")
	require.Equal(t, models.ReconStatusFailed, failed.Status)
	require.Contains(t, failed.Error, "渠道没有答应")
	var buckets []string
	require.NoError(t, f.db.Model(&models.PayCapBucket{}).Pluck("scope_key", &buckets).Error)
	require.Equal(t, []string{"kept"}, buckets, "cap buckets are kept for seven days")

	result, err = f.service.Reconcile(flowNow.Add(3 * time.Hour))
	require.NoError(t, err)
	require.Equal(t, ReconcileResult{}, result, "a failed day waits for the next calendar day")

	delete(f.gateway.billErr, "2026-10-01")
	result, err = f.service.Reconcile(flowNow.AddDate(0, 0, 1))
	require.NoError(t, err)
	require.Equal(t, ReconcileResult{Done: 2}, result, "10-01 again and 10-02")
	retried := f.recon(t, "2026-10-01")
	require.Equal(t, models.ReconStatusDone, retried.Status)
	require.Equal(t, 2, retried.Attempts)
	require.Empty(t, retried.Error)
}

func TestReconcileWaitsForTheMorningBillAndSkipsTheAggregator(t *testing.T) {
	f := setupReconcile(t)
	aggregator := models.MerchantConfig{MerchantConfigID: "mc-Aggr-eg01", UserID: "owner-1", Name: "云购", PayChannel: models.PayChannelAggregator,
		Wallet: models.WalletWeChat, MerchantID: "10000001", MerchantKey: "k", Status: models.MerchantStatusEnabled,
		CreatedAt: flowNow.AddDate(0, 0, -30), UpdatedAt: flowNow}
	require.NoError(t, f.db.Create(&aggregator).Error)

	early := time.Date(2026, 10, 2, 9, 0, 0, 0, biztime.GetBizLocation())
	_, err := f.service.Reconcile(early)
	require.NoError(t, err)
	var dates []string
	require.NoError(t, f.db.Model(&models.ReconRun{}).Order("bill_date").Pluck("bill_date", &dates).Error)
	require.Equal(t, "2026-09-30", dates[len(dates)-1], "before ten yesterday's bill is not out yet")
	var aggregatorRuns int64
	require.NoError(t, f.db.Model(&models.ReconRun{}).Where("merchant_config_id = ?", aggregator.MerchantConfigID).Count(&aggregatorRuns).Error)
	require.Zero(t, aggregatorRuns, "the aggregator is not reconciled")
}

func TestReconFailureTextNamesTheChannelReasonOnlyForChannelErrors(t *testing.T) {
	require.Equal(t, "渠道不认这套密钥（[SIGN_FAILED] refused）", reconFailureText(payment.NewPaymentError(payment.ErrCodeSignFailed, "refused")))
	require.Equal(t, "打不开这套配置：bad key", reconFailureText(errors.New("打不开这套配置：bad key")))
}

func TestReconcileHandlesMixedTimezoneTimestampsAndRefundedQueryStatus(t *testing.T) {
	f := setupReconcile(t)
	// 2026-10-01 01:30+08:00 stored in UTC is 2026-09-30 17:30:00Z, which falls inside the
	// 2026-10-01 Beijing bill day but compares lexicographically earlier than "2026-10-01 00:00:00+08:00".
	paidUTC := time.Date(2026, 9, 30, 17, 30, 0, 0, time.UTC)
	startedUTC := time.Date(2026, 9, 30, 17, 0, 0, 0, time.UTC)
	paidBiz := time.Date(2026, 10, 1, 2, 0, 0, 0, biztime.GetBizLocation())

	// Missing from bill and missing remotely -> must be found despite UTC storage offset.
	vanishedUTC := f.pinnedPurchase(t, "ptUtcVanished", models.PurchaseStatusPaid, startedUTC, &paidUTC, "4200010", 1200)
	// Abandoned waiting order stored in UTC -> must be closed locally.
	abandonedUTC := f.pinnedPurchase(t, "ptUtcAbandoned", models.PurchaseStatusCreated, startedUTC, nil, "", 700)
	// Paid on 10-01 but fully refunded later (Alipay TRADE_CLOSED with send_pay_date -> PaymentStatusRefunded) -> must NOT open PayCaseRemoteMissing.
	refundedRemotely := f.pinnedPurchase(t, "ptRefundedRemotely", models.PurchaseStatusPaid, paidBiz, &paidBiz, "4200011", 2990)
	f.gateway.query["ptRefundedRemotely"] = &payment.QueryOrderResponse{
		OrderNo: "ptRefundedRemotely", TradeNo: "4200011", AmountMinor: 2990, Status: payment.PaymentStatusRefunded,
	}

	result, err := f.service.Reconcile(flowNow)
	require.NoError(t, err)
	require.Equal(t, 1, result.CasesOpened, "only ptUtcVanished should open a case")
	require.Equal(t, models.PurchaseStatusClosed, f.reload(t, abandonedUTC.PurchaseID).Status)
	require.Equal(t, models.PurchaseStatusPaid, f.reload(t, refundedRemotely.PurchaseID).Status)

	var cases []models.PayCase
	require.NoError(t, f.db.Find(&cases).Error)
	require.Len(t, cases, 1)
	require.Equal(t, models.PayCaseRemoteMissing, cases[0].Kind)
	require.Equal(t, *vanishedUTC.OutTradeNo, cases[0].OutTradeNo)
}
