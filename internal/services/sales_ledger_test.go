package services

import (
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type ledgerFixture struct {
	*orderFixture
	ledger *SalesLedgerService
	store  models.Purchase
	season models.Purchase
}

// setupLedger has a store month paid through the channel, a console season paid offline an hour
// later and refunded offline an hour after that, an unpaid console order and a zero-amount issued
// batch, all on the line in October 2026.
func setupLedger(t *testing.T) *ledgerFixture {
	t.Helper()
	f := setupOrders(t)
	store := f.paidStoreMonth(t)
	season := f.create(t, f.forAlice(models.ItemTypeTime, models.TimeTierSeason))
	f.markPaid(t, season, "BANK-L-001", flowNow.Add(time.Hour))
	_, err := f.refunds.Start(season.PurchaseID, "客户退订", f.owner(season.DisplayCode), flowNow.Add(2*time.Hour))
	require.NoError(t, err)
	f.create(t, f.forAlice(models.ItemTypeRebind, "ReBind:5"))
	f.purchase(t, models.PurchaseChannelIssue, 0, "")
	return &ledgerFixture{orderFixture: f, ledger: NewSalesLedgerService(f.db), store: f.reload(t, store.PurchaseID), season: f.reload(t, season.PurchaseID)}
}

func (f *ledgerFixture) list(t *testing.T, filter LedgerFilter) *LedgerPage {
	t.Helper()
	page, err := f.ledger.List("owner-1", filter, flowNow)
	require.NoError(t, err)
	return page
}

func TestTheLedgerBooksReceiptsOnArrivalAndRefundsWhenTheMoneyWentBack(t *testing.T) {
	f := setupLedger(t)

	page := f.list(t, LedgerFilter{})
	require.Equal(t, "2026-10-01", page.From, "the current month by default")
	require.Equal(t, "2026-10-31", page.To)
	require.EqualValues(t, 3, page.Total, "the unpaid order and the issued batch hold no money")
	require.Len(t, page.Items, 3)

	refund := page.Items[0]
	require.Equal(t, LedgerKindRefund, refund.Kind)
	require.EqualValues(t, -6900, refund.AmountMinor)
	require.True(t, refund.At.Equal(flowNow.Add(2*time.Hour)), "booked when the money went back")
	require.Equal(t, f.season.DisplayCode, refund.OrderCode)
	require.Equal(t, "客户退订", refund.RefundReason)
	require.True(t, refund.Offline)
	require.NotEmpty(t, refund.AskID)

	receipt := page.Items[1]
	require.Equal(t, LedgerKindReceipt, receipt.Kind)
	require.EqualValues(t, 6900, receipt.AmountMinor)
	require.True(t, receipt.At.Equal(flowNow.Add(time.Hour)), "booked when the money arrived")
	require.Equal(t, "BANK-L-001", receipt.PlatformTxnID)
	require.Equal(t, CardBatchSourceDirect, receipt.Source)
	require.Equal(t, "绘图工坊", receipt.AppName)

	shop := page.Items[2]
	require.Equal(t, f.store.PurchaseID, shop.PurchaseID)
	require.Equal(t, CardBatchSourceShop, shop.Source)
	require.Equal(t, "微信", shop.MerchantName)
	require.Equal(t, models.WalletWeChat, shop.Wallet)
	require.Equal(t, *f.store.OutTradeNo, shop.OutTradeNo)
	require.False(t, shop.Offline)
	require.Equal(t, LedgerSummary{ReceiptCount: 2, ReceiptMinor: 9890, RefundCount: 1, RefundMinor: 6900, NetMinor: 2990}, page.Summary)

	page = f.list(t, LedgerFilter{Kind: LedgerKindRefund})
	require.EqualValues(t, 1, page.Total)
	require.Equal(t, LedgerSummary{ReceiptCount: 2, ReceiptMinor: 9890, RefundCount: 1, RefundMinor: 6900, NetMinor: 2990}, page.Summary,
		"the summary does not follow the kind")
	page = f.list(t, LedgerFilter{Source: CardBatchSourceDirect})
	require.EqualValues(t, 2, page.Total)
	require.Equal(t, LedgerSummary{ReceiptCount: 1, ReceiptMinor: 6900, RefundCount: 1, RefundMinor: 6900}, page.Summary)
	page = f.list(t, LedgerFilter{Merchant: LedgerMerchantOffline})
	require.EqualValues(t, 2, page.Total)
	page = f.list(t, LedgerFilter{Merchant: f.merchant.MerchantConfigID, AppID: "line-1"})
	require.EqualValues(t, 1, page.Total)
	require.Equal(t, f.store.PurchaseID, page.Items[0].PurchaseID)
	page = f.list(t, LedgerFilter{Query: f.store.DisplayCode})
	require.EqualValues(t, 1, page.Total)
	require.EqualValues(t, 2, page.Summary.ReceiptCount, "nor the search")
	page = f.list(t, LedgerFilter{PageSize: 2, Page: 2})
	require.Len(t, page.Items, 1)
	require.Equal(t, f.store.PurchaseID, page.Items[0].PurchaseID)

	page = f.list(t, LedgerFilter{From: "2026-10-02", To: "2026-10-02"})
	require.EqualValues(t, 3, page.Total)
	page = f.list(t, LedgerFilter{From: "2026-11-01", To: "2026-11-30"})
	require.Zero(t, page.Total)
	require.Empty(t, page.Items)
	require.Equal(t, LedgerSummary{}, page.Summary)

	other, err := f.ledger.List("someone-else", LedgerFilter{}, flowNow)
	require.NoError(t, err)
	require.Zero(t, other.Total)
}

func TestTheLedgerRefusesFiltersItDoesNotKnow(t *testing.T) {
	f := setupLedger(t)
	for _, filter := range []LedgerFilter{
		{Kind: "payout"}, {Source: CardBatchSourceTrial}, {Source: "nope"}, {Merchant: "mc-someone-else"},
	} {
		_, err := f.ledger.List("owner-1", filter, flowNow)
		require.ErrorIs(t, err, ErrLedgerFilterInvalid, "%+v", filter)
	}
	for _, filter := range []LedgerFilter{
		{From: "2026-10-31", To: "2026-10-01"}, {From: "2026-01-01", To: "2027-01-02"}, {From: "10/01", To: "2026-10-31"}, {From: "2026-10-01"},
	} {
		_, err := f.ledger.List("owner-1", filter, flowNow)
		require.ErrorIs(t, err, ErrLedgerRangeInvalid, "%+v", filter)
	}
	_, err := f.ledger.List("owner-1", LedgerFilter{From: "2026-01-01", To: "2026-12-31"}, flowNow)
	require.NoError(t, err, "a calendar year fits")
	_, err = f.ledger.List("owner-1", LedgerFilter{Page: 101, PageSize: 100}, flowNow)
	require.ErrorIs(t, err, ErrLedgerTooLarge)
	merchants, err := f.ledger.Merchants("owner-1")
	require.NoError(t, err)
	require.Equal(t, []LedgerMerchant{{MerchantConfigID: f.merchant.MerchantConfigID, Name: "微信", PayChannel: models.PayChannelWeChat, Wallet: models.WalletWeChat}}, merchants)
}

func TestTheLedgerExportsTheFilterAsCSV(t *testing.T) {
	f := setupLedger(t)

	export, err := f.ledger.Export("owner-1", LedgerFilter{}, flowNow)
	require.NoError(t, err)
	require.Equal(t, 3, export.Rows)
	require.Equal(t, "2026-10-01", export.From)
	require.Equal(t, "2026-10-31", export.To)
	text := string(export.Data)
	require.True(t, strings.HasPrefix(text, byteOrderMark), "spreadsheets read it as UTF-8")
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(text, byteOrderMark)), "\n")
	require.Len(t, lines, 4)
	require.Equal(t, "时刻,类型,金额（元）,软件线,订单号,商品,入口,收款渠道,商户单号,平台流水号或退款单号", strings.TrimSpace(lines[0]))
	require.Equal(t, "2026-10-02 14:00:00,退款,-69.00,绘图工坊,"+f.season.DisplayCode+",季卡 · 90 天,后台开单,线下,,", strings.TrimSpace(lines[1]))
	require.Equal(t, "2026-10-02 13:00:00,收款,69.00,绘图工坊,"+f.season.DisplayCode+",季卡 · 90 天,后台开单,线下,,BANK-L-001", strings.TrimSpace(lines[2]))
	require.Contains(t, lines[3], ",收款,29.90,绘图工坊,"+f.store.DisplayCode+",月卡 · 30 天,网店,微信 · 微信直连,"+*f.store.OutTradeNo+",")

	export, err = f.ledger.Export("owner-1", LedgerFilter{Kind: LedgerKindRefund}, flowNow)
	require.NoError(t, err)
	require.Equal(t, 1, export.Rows, "the export follows the kind and the search")
}

func TestTheLedgerBooksCommissionPayoutsOnTheDayTheyWerePaid(t *testing.T) {
	f := setupLedger(t)
	paidAt := flowNow.Add(3 * time.Hour)
	for _, amount := range []int64{100, 50} {
		require.NoError(t, f.db.Create(&models.CommissionRecord{CommissionID: uuid.NewString(), AppID: "line-1", PurchaseID: f.store.PurchaseID,
			AgentID: "agent-zhang", Tier: models.CommissionTierSeller, AmountMinor: amount, Status: models.CommissionSettled,
			AccruedAt: flowNow.AddDate(0, -2, 0), SettledAt: &paidAt, SettledBy: "owner-1", PayoutRef: "BANK-P-1"}).Error)
	}

	page := f.list(t, LedgerFilter{})
	require.EqualValues(t, 4, page.Total)
	payout := page.Items[0]
	require.Equal(t, LedgerKindCommission, payout.Kind)
	require.EqualValues(t, -150, payout.AmountMinor, "one row for the mark, out")
	require.Equal(t, "张三", payout.AgentName)
	require.Equal(t, "BANK-P-1", payout.PayoutRef)
	require.EqualValues(t, 2, payout.PayoutCount)
	require.True(t, payout.At.Equal(paidAt))
	require.Equal(t, LedgerSummary{ReceiptCount: 2, ReceiptMinor: 9890, RefundCount: 1, RefundMinor: 6900,
		CommissionCount: 1, CommissionMinor: 150, NetMinor: 2840}, page.Summary)

	page = f.list(t, LedgerFilter{Kind: LedgerKindCommission, Query: "BANK-P"})
	require.EqualValues(t, 1, page.Total)
	page = f.list(t, LedgerFilter{AppID: "line-1"})
	require.EqualValues(t, 3, page.Total, "a payout belongs to no line")
	require.Zero(t, page.Summary.CommissionMinor)
	page = f.list(t, LedgerFilter{Kind: LedgerKindCommission, Source: CardBatchSourceShop})
	require.Zero(t, page.Total)

	export, err := f.ledger.Export("owner-1", LedgerFilter{Kind: LedgerKindCommission}, flowNow)
	require.NoError(t, err)
	require.Contains(t, string(export.Data), ",佣金,-1.50,,,佣金打款 · 张三,,,,BANK-P-1")
}

func TestAnAgentsLedgerHoldsOnlyTheOrdersRecordedForHim(t *testing.T) {
	f := setupCommission(t)
	sold := f.sellAndPay(t)
	ledger := NewSalesLedgerService(f.db)

	page, err := ledger.AgentList("agent-zhang", []string{"line-1"}, LedgerFilter{}, flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 1, page.Total)
	require.Equal(t, sold.DisplayCode, page.Items[0].OrderCode)
	require.Equal(t, LedgerSummary{ReceiptCount: 1, ReceiptMinor: 2990, NetMinor: 2990}, page.Summary)
	require.Empty(t, page.Items[0].OutTradeNo, "the owner's payment details stay with him")
	require.Empty(t, page.Items[0].MerchantName)

	page, err = ledger.AgentList("agent-li", []string{"line-1"}, LedgerFilter{}, flowNow)
	require.NoError(t, err)
	require.Zero(t, page.Total, "a downline's sale is not his upline's")
	page, err = ledger.AgentList("agent-zhang", nil, LedgerFilter{}, flowNow)
	require.NoError(t, err)
	require.Zero(t, page.Total)
	_, err = ledger.AgentList("agent-zhang", []string{"line-1"}, LedgerFilter{Kind: LedgerKindCommission}, flowNow)
	require.ErrorIs(t, err, ErrLedgerFilterInvalid)
}
