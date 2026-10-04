package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestTheRevenueBreakSplitsTheLedgersReceiptsAndRefundsByItem(t *testing.T) {
	f := setupLedger(t)

	result, err := f.ledger.Revenue("owner-1", "", "", "", flowNow)
	require.NoError(t, err)
	require.Equal(t, "2026-10-01", result.From)
	require.Equal(t, "2026-10-31", result.To)
	require.Equal(t, RevenueSummary{ReceiptCount: 2, ReceiptMinor: 9890, RefundCount: 1, RefundMinor: 6900, NetMinor: 2990}, result.Summary)
	ledger := f.list(t, LedgerFilter{})
	require.Equal(t, ledger.Summary.ReceiptMinor-ledger.Summary.RefundMinor, result.Summary.NetMinor, "the same money as the sales ledger")

	require.Len(t, result.Groups, 1)
	group := result.Groups[0]
	require.Equal(t, models.ItemTypeTime, group.ItemType)
	require.EqualValues(t, 2990, group.NetMinor)
	require.Len(t, group.Items, 2)
	month, season := group.Items[0], group.Items[1]
	require.Equal(t, "月卡 · 30 天", month.Words, "highest net first")
	require.Equal(t, "绘图工坊", month.AppName)
	require.Equal(t, RevenueSummary{ReceiptCount: 1, ReceiptMinor: 2990, NetMinor: 2990}, month.RevenueSummary)
	require.Equal(t, "季卡 · 90 天", season.Words)
	require.Equal(t, RevenueSummary{ReceiptCount: 1, ReceiptMinor: 6900, RefundCount: 1, RefundMinor: 6900}, season.RevenueSummary,
		"the refund counts against the item it undoes")

	for _, filter := range []struct{ owner, line, from, to string }{
		{"owner-1", "line-2", "", ""}, {"someone-else", "", "", ""}, {"owner-1", "", "2026-11-01", "2026-11-30"},
	} {
		other, err := f.ledger.Revenue(filter.owner, filter.line, filter.from, filter.to, flowNow)
		require.NoError(t, err)
		require.Empty(t, other.Groups, "%+v", filter)
		require.Equal(t, RevenueSummary{}, other.Summary)
	}
	_, err = f.ledger.Revenue("owner-1", "", "2026-10-31", "2026-10-01", flowNow)
	require.ErrorIs(t, err, ErrLedgerRangeInvalid)
}

func TestTheRevenueBreakCountsSeatOrdersOfOnePeriodOnOneRow(t *testing.T) {
	f := setupSeats(t)
	opening := f.create(t, forOrg(SeatActionRenew, "Seat:365", 5))
	f.markPaid(t, opening, "BANK-SEAT-1", flowNow.Add(time.Hour))
	addOn, err := f.orders.Create(forOrg(SeatActionAdd, "Seat:365", 2), flowNow.Add(2*time.Hour))
	require.NoError(t, err)
	f.markPaid(t, *addOn, "BANK-SEAT-2", flowNow.Add(2*time.Hour))
	monthly := f.create(t, forOrg(SeatActionRenew, "Seat:30", 0))
	f.markPaid(t, monthly, "BANK-SEAT-3", flowNow.Add(3*time.Hour))

	result, err := NewSalesLedgerService(f.db).Revenue("owner-1", "line-1", "", "", flowNow)
	require.NoError(t, err)
	require.Len(t, result.Groups, 1)
	group := result.Groups[0]
	require.Equal(t, models.ItemTypeSeatPack, group.ItemType)
	require.Len(t, group.Items, 2)
	require.Equal(t, "席位包 · 365 天", group.Items[0].Words, "a renewal and an add-on of one period share a row")
	require.Equal(t, "Seat:365", group.Items[0].ItemCode)
	require.EqualValues(t, 2, group.Items[0].ReceiptCount)
	require.Equal(t, opening.AmountMinor+addOn.AmountMinor, group.Items[0].ReceiptMinor)
	require.Equal(t, "席位包 · 30 天", group.Items[1].Words)
}

func TestAnAgentsRevenueIsHisSalesAndTheWholesaleHeBought(t *testing.T) {
	f := setupCommission(t)
	sold := f.sellAndPay(t)
	agentID, otherID := "agent-zhang", "agent-li"
	paidAt := flowNow.Add(time.Hour)
	for _, buyer := range []*string{&agentID, &otherID} {
		createTestPurchase(t, f.db, models.Purchase{
			AppID: "line-1", Channel: models.PurchaseChannelWholesale, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierSeason,
			Quantity: 2, AmountMinor: 12000, BuyerAgentID: buyer, Status: models.PurchaseStatusFulfilled, PurchasedAt: flowNow, PaidAt: &paidAt,
		})
	}
	ledger := NewSalesLedgerService(f.db)

	result, err := ledger.AgentRevenue(agentID, []string{"line-1"}, "", "", flowNow)
	require.NoError(t, err)
	require.Equal(t, RevenueSummary{ReceiptCount: 2, ReceiptMinor: sold.AmountMinor + 12000, NetMinor: sold.AmountMinor + 12000}, result.Summary)
	require.Len(t, result.Groups, 1)
	require.Equal(t, []string{"季卡 · 90 天", "月卡 · 30 天"}, []string{result.Groups[0].Items[0].Words, result.Groups[0].Items[1].Words})

	page, err := ledger.AgentList(agentID, []string{"line-1"}, LedgerFilter{}, flowNow)
	require.NoError(t, err)
	require.EqualValues(t, 1, page.Total, "his sales ledger still holds only the orders recorded for him")

	result, err = ledger.AgentRevenue(agentID, nil, "", "", flowNow)
	require.NoError(t, err)
	require.Empty(t, result.Groups, "no lines, nothing to show")
}

func TestTheOwnerSummaryTotalsLockedCommissionsAndThisMonthsPayouts(t *testing.T) {
	f := setupCommission(t)
	f.sellAndPay(t)
	commissions := NewCommissionService(f.db)

	summary, err := commissions.OwnerSummary("owner-1", flowNow)
	require.NoError(t, err)
	require.Positive(t, summary.LockedMinor, "a fresh sale is still in its guard period")
	require.Zero(t, summary.PaidCount)

	locked := summary.LockedMinor
	paidAt := flowNow.Add(time.Hour)
	require.NoError(t, f.db.Model(&models.CommissionRecord{}).Where("agent_id = ?", "agent-zhang").
		Updates(map[string]any{"status": models.CommissionSettled, "settled_at": paidAt, "settled_by": "owner-1", "payout_ref": "BANK-P-9"}).Error)
	summary, err = commissions.OwnerSummary("owner-1", flowNow.Add(2*time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 1, summary.PaidCount, "one payout mark")
	require.Positive(t, summary.PaidMinor)
	require.Equal(t, locked, summary.LockedMinor+summary.PaidMinor)

	summary, err = commissions.OwnerSummary("owner-1", flowNow.AddDate(0, 1, 0))
	require.NoError(t, err)
	require.Zero(t, summary.PaidCount, "a payout of last month")
	other, err := commissions.OwnerSummary("someone-else", flowNow)
	require.NoError(t, err)
	require.Equal(t, OwnerCommissionSummary{}, *other)
}
