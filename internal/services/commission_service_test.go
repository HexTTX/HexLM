package services

import (
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const commissionDay = 24 * time.Hour

type commissionFixture struct {
	*inAppFixture
	commissions *CommissionService
}

// setupCommission puts the store fixture's agent zhang (5%) under li (8%), who is under wang (10%).
func setupCommission(t *testing.T) *commissionFixture {
	t.Helper()
	f := setupInApp(t)
	RegisterStoreFulfillment(nil)
	for _, agent := range []models.Agent{
		{AgentID: "agent-wang", Name: "王五", Status: models.AgentStatusActive},
		{AgentID: "agent-li", Name: "李四", Status: models.AgentStatusActive, ParentAgentID: ptr("agent-wang")},
	} {
		agent.UserID, agent.Username = "owner-1", agent.AgentID
		require.NoError(t, f.db.Create(&agent).Error)
	}
	require.NoError(t, f.db.Model(&models.Agent{}).Where("agent_id = ?", "agent-zhang").Update("parent_agent_id", "agent-li").Error)
	for agentID, rate := range map[string]int64{"agent-zhang": 500, "agent-li": 800, "agent-wang": 1000} {
		require.NoError(t, f.db.Create(&models.AgentTerms{AgentID: agentID, UpdatedAt: flowNow, RateLadder: models.AgentRateLadder{
			{RateBps: rate}, {ThresholdMinor: 1000000, RateBps: rate + 500, KeepMinor: 500000},
		}}).Error)
	}
	return &commissionFixture{inAppFixture: f, commissions: NewCommissionService(f.db)}
}

// sellAndPay sells a month through zhang's link and has the channel report the money.
func (f *commissionFixture) sellAndPay(t *testing.T) models.Purchase {
	t.Helper()
	purchase := f.order(t, f.agentStore, models.ItemTypeTime, models.TimeTierMonth, "")
	f.pay(t, purchase, flowNow)
	return f.reload(t, purchase.PurchaseID)
}

func (f *commissionFixture) rowsOf(t *testing.T, purchaseID string) map[string]models.CommissionRecord {
	t.Helper()
	var records []models.CommissionRecord
	require.NoError(t, f.db.Where("purchase_id = ?", purchaseID).Order("amount_minor").Find(&records).Error)
	rows := map[string]models.CommissionRecord{}
	for _, record := range records {
		key := record.Tier
		if record.AmountMinor < 0 {
			key += "-"
		}
		rows[key] = record
	}
	return rows
}

func TestCommissionSharesSplitTheTopRateByDifferences(t *testing.T) {
	// 29.90 at 5%/8%/10%: 2.99 in all, 0.89 and 0.59 to the uplines rounded down, the rest to the seller.
	require.Equal(t, []int64{151, 89, 59}, commissionShares(2990, []int64{500, 800, 1000}))
	// A seller above his upline is capped by him and the upline gets no difference.
	require.Equal(t, []int64{240, 0, 59}, commissionShares(2990, []int64{1200, 800, 1000}))
	// An upline above his own upline is capped too: everyone gets at most the top rate in all.
	require.Equal(t, []int64{150, 0, 0}, commissionShares(2990, []int64{500, 1500, 500}))
	require.Equal(t, []int64{150}, commissionShares(2990, []int64{500}), "half a fen rounds up")
	require.Equal(t, []int64{0, 239}, commissionShares(2990, []int64{0, 800}), "a seller without a ladder earns nothing")
	require.Equal(t, []int64{0, 150}, commissionShares(2990, []int64{0, 500}), "rounding remainder never goes to a 0%-rate seller")
	require.Equal(t, []int64{0, 0, 150}, commissionShares(2990, []int64{0, 0, 500}))
	require.Equal(t, []int64{0, 150, 89}, commissionShares(2990, []int64{0, 500, 800}))
	require.Equal(t, []int64{0, 0}, commissionShares(2990, []int64{0, 0}))
	require.Empty(t, commissionShares(2990, nil))
}

func TestAFulfilledAgentOrderAccruesLockedCommissionsAlongTheChain(t *testing.T) {
	f := setupCommission(t)
	sold := f.sellAndPay(t)
	require.Equal(t, models.PurchaseStatusFulfilled, sold.Status)

	rows := f.rowsOf(t, sold.PurchaseID)
	require.Len(t, rows, 3)
	for tier, want := range map[string]struct {
		agentID string
		amount  int64
	}{
		models.CommissionTierSeller: {"agent-zhang", 151}, models.CommissionTierUpline1: {"agent-li", 89}, models.CommissionTierUpline2: {"agent-wang", 59},
	} {
		require.Equal(t, want.agentID, rows[tier].AgentID, tier)
		require.Equal(t, want.amount, rows[tier].AmountMinor, tier)
		require.Equal(t, models.CommissionLocked, rows[tier].Status, "accrued is locked at once")
		require.True(t, rows[tier].AccruedAt.Equal(*sold.FulfilledAt))
		require.Equal(t, "line-1", rows[tier].AppID)
	}

	// The owner's own link earns nobody anything.
	own := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierMonth, "")
	f.pay(t, own, flowNow)
	require.Empty(t, f.rowsOf(t, own.PurchaseID))
}

func TestAnInAppOrderOfAWindowEarnsAndAStoppedUplineGetsNothing(t *testing.T) {
	f := setupCommission(t)
	require.NoError(t, f.db.Model(&models.Agent{}).Where("agent_id = ?", "agent-li").Update("status", models.AgentStatusInactive).Error)
	// Alice came through zhang's link; her in-app week is his.
	purchase := createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 1000, SoldByAgentID: ptr("agent-zhang")})
	at := flowNow.Add(-commissionDay)
	require.NoError(t, f.db.Create(&models.RedeemCode{RedeemCodeID: uuid.NewString(), PurchaseID: purchase.PurchaseID, AppID: "line-1", CodeHash: uuid.NewString(),
		Kind: models.RedeemCodeKindPaid, CreatedAt: at, ExpiresAt: at.Add(90 * commissionDay), RedeemedByEndUserID: ptr("alice"), RedeemedAt: &at}).Error)
	order := f.buy(t, models.ItemTypeTime, models.TimeTierWeek)
	f.paid(t, order)

	rows := f.rowsOf(t, order.PurchaseID)
	require.Len(t, rows, 2, "li is stopped: his share stays with the owner")
	// 9.90 at 5%/8%/10%: 0.99 in all; wang still gets his difference to li, 0.19.
	require.EqualValues(t, 99-29-19, rows[models.CommissionTierSeller].AmountMinor)
	require.EqualValues(t, 19, rows[models.CommissionTierUpline2].AmountMinor)
}

func TestARefundRevokesUnpaidCommissionsAndClawsBackPaidOnes(t *testing.T) {
	f := setupCommission(t)
	purchases := NewPurchaseService(f.db)
	unpaid := f.sellAndPay(t)
	_, err := purchases.Advance(unpaid.PurchaseID, models.PurchaseStatusRefunded, flowNow.Add(commissionDay))
	require.NoError(t, err)
	for tier, row := range f.rowsOf(t, unpaid.PurchaseID) {
		require.Equal(t, models.CommissionRevoked, row.Status, tier)
	}

	paid := f.sellAndPay(t)
	require.NoError(t, f.db.Model(&models.CommissionRecord{}).Where("purchase_id = ? AND agent_id = ?", paid.PurchaseID, "agent-zhang").
		Updates(map[string]any{"status": models.CommissionSettled, "payout_ref": "BANK-1"}).Error)
	refundedAt := flowNow.Add(40 * commissionDay)
	_, err = purchases.Advance(paid.PurchaseID, models.PurchaseStatusRefunded, refundedAt)
	require.NoError(t, err)
	rows := f.rowsOf(t, paid.PurchaseID)
	require.Equal(t, models.CommissionSettled, rows[models.CommissionTierSeller].Status, "a paid commission stays paid")
	clawback := rows[models.CommissionTierSeller+"-"]
	require.EqualValues(t, -151, clawback.AmountMinor)
	require.Equal(t, "agent-zhang", clawback.AgentID)
	require.Equal(t, models.CommissionSettlable, clawback.Status, "a clawback is due at once")
	require.True(t, clawback.AccruedAt.Equal(refundedAt))
	require.Equal(t, models.CommissionRevoked, rows[models.CommissionTierUpline1].Status)
	require.Len(t, rows, 4)
}

// record writes a commission of zhang's directly.
func (f *commissionFixture) record(t *testing.T, agentID string, amount int64, status string, accrued time.Time) models.CommissionRecord {
	t.Helper()
	purchase := createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 2990,
		SoldByAgentID: ptr(agentID), Status: models.PurchaseStatusFulfilled, FulfilledAt: &accrued})
	record := models.CommissionRecord{CommissionID: uuid.NewString(), AppID: "line-1", PurchaseID: purchase.PurchaseID, AgentID: agentID,
		Tier: models.CommissionTierSeller, AmountMinor: amount, Status: status, AccruedAt: accrued}
	require.NoError(t, f.db.Create(&record).Error)
	return record
}

func TestThePayoutQueueTakesWhatTurnedSettlableBeforeTheMonthAndMarksItPaid(t *testing.T) {
	f := setupCommission(t)
	now := time.Date(2026, 11, 3, 10, 0, 0, 0, biztime.GetBizLocation())
	f.record(t, "agent-zhang", 300, models.CommissionLocked, time.Date(2026, 9, 20, 9, 0, 0, 0, biztime.GetBizLocation()))
	f.record(t, "agent-zhang", 200, models.CommissionSettlable, time.Date(2026, 8, 5, 9, 0, 0, 0, biztime.GetBizLocation()))
	f.record(t, "agent-zhang", -50, models.CommissionSettlable, time.Date(2026, 10, 31, 23, 0, 0, 0, biztime.GetBizLocation()))
	f.record(t, "agent-zhang", 400, models.CommissionLocked, time.Date(2026, 10, 2, 9, 0, 0, 0, biztime.GetBizLocation()))
	f.record(t, "agent-zhang", -70, models.CommissionSettlable, time.Date(2026, 11, 2, 9, 0, 0, 0, biztime.GetBizLocation()))
	f.record(t, "agent-li", 100, models.CommissionSettlable, time.Date(2026, 8, 5, 9, 0, 0, 0, biztime.GetBizLocation()))
	f.record(t, "agent-li", -120, models.CommissionSettlable, time.Date(2026, 10, 5, 9, 0, 0, 0, biztime.GetBizLocation()))

	queue, err := f.commissions.Queue("owner-1", now)
	require.NoError(t, err)
	require.True(t, queue.Cutoff.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, biztime.GetBizLocation())))
	require.Len(t, queue.Items, 1, "li owes more than he is owed and waits")
	due := queue.Items[0]
	require.Equal(t, "agent-zhang", due.AgentID)
	require.Equal(t, "张三", due.AgentName)
	// Settlable before November: the September 20 row turned on October 20, August's long ago and
	// the October 31 clawback; the October 2 row turns on November 1 and November's clawback waits.
	require.EqualValues(t, 3, due.Count)
	require.EqualValues(t, 450, due.AmountMinor)
	require.EqualValues(t, 1, due.ClawbackCount)
	require.EqualValues(t, -50, due.ClawbackMinor)

	_, err = f.commissions.MarkPayout(PayoutMarkInput{OwnerID: "owner-1", UserID: "owner-1", AgentID: "agent-zhang", PayoutRef: " ", Count: 3, AmountMinor: 450}, now)
	require.ErrorIs(t, err, ErrPayoutRefInvalid)
	_, err = f.commissions.MarkPayout(PayoutMarkInput{OwnerID: "owner-1", UserID: "owner-1", AgentID: "agent-zhang", PayoutRef: "BANK-11", Count: 3, AmountMinor: 500}, now)
	require.ErrorIs(t, err, ErrPayoutChanged)
	_, err = f.commissions.MarkPayout(PayoutMarkInput{OwnerID: "owner-2", UserID: "owner-2", AgentID: "agent-zhang", PayoutRef: "BANK-11", Count: 3, AmountMinor: 450}, now)
	require.ErrorIs(t, err, ErrPayoutNotDue, "another owner's agent")
	_, err = f.commissions.MarkPayout(PayoutMarkInput{OwnerID: "owner-1", UserID: "owner-1", AgentID: "agent-li", PayoutRef: "BANK-11", Count: 2, AmountMinor: -20}, now)
	require.ErrorIs(t, err, ErrPayoutNotDue)

	marked, err := f.commissions.MarkPayout(PayoutMarkInput{OwnerID: "owner-1", UserID: "owner-1", AgentID: "agent-zhang", PayoutRef: " BANK-11 ", Count: 3, AmountMinor: 450}, now)
	require.NoError(t, err)
	require.Equal(t, PayoutMarked{AgentID: "agent-zhang", AgentName: "张三", PayoutRef: "BANK-11", Count: 3, AmountMinor: 450, SettledAt: now}, *marked)
	queue, err = f.commissions.Queue("owner-1", now)
	require.NoError(t, err)
	require.Empty(t, queue.Items)

	payouts, total, err := f.commissions.Payouts("owner-1", PayoutFilter{Query: "张"})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "BANK-11", payouts[0].PayoutRef)
	require.EqualValues(t, 3, payouts[0].Count)
	require.EqualValues(t, 450, payouts[0].AmountMinor)
	require.Equal(t, "张三", payouts[0].AgentName)
	require.True(t, payouts[0].SettledAt.Equal(now))
	mine, total, err := f.commissions.AgentPayouts("agent-zhang", 1, 15)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Empty(t, mine[0].SettledBy, "an agent does not see who marked it")

	// December's queue takes the October 2 row and November's clawback.
	queue, err = f.commissions.Queue("owner-1", now.AddDate(0, 1, 0))
	require.NoError(t, err)
	require.EqualValues(t, 330, queue.Items[0].AmountMinor)
}

func TestTheListReadsStatesByTheClockAndAgentsSeeOnlyTheirShareOfADownlineOrder(t *testing.T) {
	f := setupCommission(t)
	sold := f.sellAndPay(t)
	now := flowNow.Add(10 * commissionDay)

	items, total, err := f.commissions.List("owner-1", CommissionFilter{Status: CommissionFilterLocked}, now)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Equal(t, sold.DisplayCode, items[0].OrderCode)
	require.Equal(t, "绘图工坊", items[0].AppName)
	require.EqualValues(t, 2990, items[0].OrderAmountMinor)
	require.True(t, items[0].SettlableAt.Equal(sold.FulfilledAt.Add(30*commissionDay)))

	later := flowNow.Add(31 * commissionDay)
	items, total, err = f.commissions.List("owner-1", CommissionFilter{Status: CommissionFilterSettlable, AgentID: "agent-li", Query: sold.DisplayCode}, later)
	require.NoError(t, err)
	require.EqualValues(t, 1, total, "past the guard period a locked row reads settlable")
	require.Equal(t, models.CommissionSettlable, items[0].Status)
	require.Equal(t, "李四", items[0].AgentName)
	_, total, err = f.commissions.List("owner-1", CommissionFilter{Status: CommissionFilterLocked}, later)
	require.NoError(t, err)
	require.Zero(t, total)
	_, _, err = f.commissions.List("owner-1", CommissionFilter{Status: "paid"}, later)
	require.ErrorIs(t, err, ErrCommissionFilterInvalid)
	_, total, err = f.commissions.List("owner-2", CommissionFilter{}, later)
	require.NoError(t, err)
	require.Zero(t, total, "another owner sees none")

	own, _, err := f.commissions.AgentList("agent-zhang", CommissionFilter{}, now)
	require.NoError(t, err)
	require.Equal(t, sold.DisplayCode, own[0].OrderCode, "his own sale shows the order")
	upline, _, err := f.commissions.AgentList("agent-li", CommissionFilter{}, now)
	require.NoError(t, err)
	require.Len(t, upline, 1)
	require.Equal(t, models.CommissionTierUpline1, upline[0].Tier)
	require.Empty(t, upline[0].OrderCode)
	require.Empty(t, upline[0].ItemWords)
	require.Empty(t, upline[0].PurchaseID)
	require.Zero(t, upline[0].OrderAmountMinor)
	require.Equal(t, "绘图工坊", upline[0].AppName)

	summary, err := f.commissions.AgentSummary("agent-zhang", now)
	require.NoError(t, err)
	require.Equal(t, CommissionSummary{LockedMinor: 151}, *summary)
	summary, err = f.commissions.AgentSummary("agent-zhang", later)
	require.NoError(t, err)
	require.Equal(t, CommissionSummary{DueMinor: 151}, *summary)

	promoted, err := f.commissions.Promote(later)
	require.NoError(t, err)
	require.EqualValues(t, 3, promoted)
	require.Equal(t, models.CommissionSettlable, f.rowsOf(t, sold.PurchaseID)[models.CommissionTierSeller].Status)
}
