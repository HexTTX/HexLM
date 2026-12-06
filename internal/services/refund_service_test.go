package services

import (
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit/alert"
	"hexlm/payment"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type refundEventCapture struct {
	mu     sync.Mutex
	events []alert.OutboxEvent
}

func (c *refundEventCapture) Enqueue(event alert.OutboxEvent) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, event)
	return nil
}

func (c *refundEventCapture) types() []string {
	alert.WaitForAsyncDeliveriesForTest()
	c.mu.Lock()
	defer c.mu.Unlock()
	types := make([]string, 0, len(c.events))
	for _, event := range c.events {
		types = append(types, event.Type)
	}
	return types
}

type refundFixture struct {
	*inAppFixture
	refunds *RefundService
}

// setupRefunds is the in-app fixture with refunds turned on for the line's buyers.
func setupRefunds(t *testing.T) *refundFixture {
	t.Helper()
	f := setupInApp(t)
	require.NoError(t, f.db.AutoMigrate(&models.EndUser{}, &models.EnforcementRecord{}, &models.RiskSignal{}))
	require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("market_allow_refund", true).Error)
	RegisterStoreFulfillment(nil)
	return &refundFixture{inAppFixture: f, refunds: NewRefundService(f.db)}
}

// paidStoreMonth orders a month card on the store and has it paid, so its one card is minted.
func (f *refundFixture) paidStoreMonth(t *testing.T) models.Purchase {
	t.Helper()
	purchase := f.order(t, f.ownerStore, models.ItemTypeTime, models.TimeTierMonth, "")
	f.pay(t, purchase, flowNow)
	stored := f.reload(t, purchase.PurchaseID)
	require.Equal(t, models.PurchaseStatusFulfilled, stored.Status)
	return stored
}

// redeemAs marks the purchase's cards redeemed by endUserID, who holds a month from now on.
func (f *refundFixture) redeemAs(t *testing.T, purchase models.Purchase, endUserID string) {
	t.Helper()
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("purchase_id = ?", purchase.PurchaseID).
		Updates(map[string]any{"redeemed_by_end_user_id": endUserID, "redeemed_at": flowNow}).Error)
	expires := flowNow.Add(30 * 24 * time.Hour)
	require.NoError(t, f.db.Create(&models.Entitlement{EntitlementID: uuid.NewString(), AppID: "line-1", EndUserID: endUserID,
		ExpiresAt: &expires, ActiveTier: models.TimeTierMonth, UpdatedAt: flowNow}).Error)
}

func (f *refundFixture) owner(confirm string) RefundOwnerInput {
	return RefundOwnerInput{OwnerID: "owner-1", Confirm: confirm}
}

func (f *refundFixture) askOf(t *testing.T, id string) models.RefundAsk {
	t.Helper()
	var ask models.RefundAsk
	require.NoError(t, f.db.First(&ask, "ask_id = ?", id).Error)
	return ask
}

func requireBlocked(t *testing.T, err error, block RefundBlock) {
	t.Helper()
	var blocked *RefundBlockedError
	require.ErrorAs(t, err, &blocked)
	require.Equal(t, block, blocked.Block)
}

func TestABuyerAsksAndTheOwnersApprovalRefundsTheStoreOrder(t *testing.T) {
	f := setupRefunds(t)
	purchase := f.paidStoreMonth(t)
	f.redeemAs(t, purchase, "carol")
	now := flowNow.Add(time.Hour)

	state, err := f.refunds.BuyerState(&purchase, now)
	require.NoError(t, err)
	require.True(t, state.CanAsk)
	require.Equal(t, 24, state.WindowHours)
	_, err = f.refunds.BuyerAsk(purchase.PurchaseID, "   ", now)
	require.ErrorIs(t, err, ErrRefundTextInvalid, "a reason is required")
	ask, err := f.refunds.BuyerAsk(purchase.PurchaseID, "买错了", now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskPending, ask.Status)
	require.Equal(t, models.RefundOriginBuyer, ask.Origin)
	_, err = f.refunds.BuyerAsk(purchase.PurchaseID, "再提一次", now)
	requireBlocked(t, err, RefundBlockUnderWay)
	page, err := f.checkout.Order(purchase.PurchaseID, now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskPending, page.Refund.Status, "the order page shows the ask")
	require.Equal(t, "买错了", page.Refund.Reason)
	require.False(t, page.Refund.CanAsk)
	require.Equal(t, 24, page.Refund.WindowHours)
	require.Empty(t, f.gateway.refunds, "asking refunds nothing")

	_, err = f.refunds.Approve(ask.AskID, f.owner("wrong"), now)
	require.ErrorIs(t, err, ErrRefundConfirmMismatch)
	_, err = f.refunds.Approve(ask.AskID, RefundOwnerInput{OwnerID: "someone-else", Confirm: purchase.DisplayCode}, now)
	require.ErrorIs(t, err, ErrRefundAskNotFound)
	approved, err := f.refunds.Approve(ask.AskID, f.owner(purchase.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunding, approved.Status)
	require.Len(t, f.gateway.refunds, 1)
	sent := f.gateway.refunds[0]
	require.Equal(t, *purchase.OutTradeNo, sent.OrderNo)
	require.Equal(t, *approved.OutRefundNo, sent.RefundNo)
	require.EqualValues(t, 2990, sent.AmountMinor, "the whole order goes back")
	require.Equal(t, "5030"+*approved.OutRefundNo, approved.PlatformRefundID)
	require.Equal(t, models.PurchaseStatusFulfilled, f.reload(t, purchase.PurchaseID).Status, "only a confirmed refund moves the order")
	_, err = f.refunds.Approve(ask.AskID, f.owner(purchase.DisplayCode), now)
	require.ErrorIs(t, err, ErrRefundAskStateConflict)

	// Not due yet, then the channel says the money is back.
	result, err := f.refunds.Sweep(now.Add(30 * time.Second))
	require.NoError(t, err)
	require.Zero(t, result.Asked)
	f.gateway.refundQuery[*approved.OutRefundNo] = &payment.RefundResponse{Status: payment.RefundStatusSuccess}
	result, err = f.refunds.Sweep(now.Add(2 * time.Minute))
	require.NoError(t, err)
	require.Equal(t, RefundSweepResult{Asked: 1, Refunded: 1}, result)

	done := f.askOf(t, ask.AskID)
	require.Equal(t, models.RefundAskRefunded, done.Status)
	require.NotNil(t, done.ReclaimedAt)
	refunded := f.reload(t, purchase.PurchaseID)
	require.Equal(t, models.PurchaseStatusRefunded, refunded.Status)
	require.Equal(t, models.CapStateReleased, refunded.CapState)
	require.Zero(t, f.bucket(t, models.PayCapScopeMerchant, f.merchant.MerchantConfigID).SettledMinor, "the day's room is given back")
	var card models.RedeemCode
	require.NoError(t, f.db.First(&card, "purchase_id = ?", purchase.PurchaseID).Error)
	require.NotNil(t, card.RevokedAt)
	var carol models.Entitlement
	require.NoError(t, f.db.First(&carol, "end_user_id = ?", "carol").Error)
	requireSameTime(t, now.Add(2*time.Minute), carol.ExpiresAt) // the month is taken back, never below now

	state, err = f.refunds.BuyerState(&refunded, now)
	require.NoError(t, err)
	require.False(t, state.CanAsk)
	require.Equal(t, RefundBlockRefunded, state.Block)
	require.Equal(t, models.RefundAskRefunded, state.Latest.Status)
}

func TestTheBuyerMayAskOnlyWhileTheLineAllowsItAndNotAfterThreeRejections(t *testing.T) {
	f := setupRefunds(t)
	purchase := f.paidStoreMonth(t)
	now := flowNow.Add(time.Hour)

	require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("market_allow_refund", false).Error)
	_, err := f.refunds.BuyerAsk(purchase.PurchaseID, "买错了", now)
	requireBlocked(t, err, RefundBlockDisabled)
	require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("market_allow_refund", true).Error)

	require.NoError(t, f.db.Create(&models.StorePolicy{AppID: "line-1", RefundWindowHours: 2}).Error)
	_, err = f.refunds.BuyerAsk(purchase.PurchaseID, "买错了", flowNow.Add(2*time.Hour+time.Minute))
	requireBlocked(t, err, RefundBlockWindowPassed)

	for i := range buyerRejectedAsksMax {
		ask, err := f.refunds.BuyerAsk(purchase.PurchaseID, "买错了", now)
		require.NoError(t, err, "ask %d", i+1)
		_, err = f.refunds.Reject(ask.AskID, RefundOwnerInput{OwnerID: "owner-1"}, now)
		require.ErrorIs(t, err, ErrRefundTextInvalid, "turning down needs an answer")
		rejected, err := f.refunds.Reject(ask.AskID, RefundOwnerInput{OwnerID: "owner-1", Verdict: "卡已经用过了"}, now)
		require.NoError(t, err)
		require.Equal(t, models.RefundAskRejected, rejected.Status)
		require.Equal(t, "卡已经用过了", rejected.Verdict)
	}
	_, err = f.refunds.BuyerAsk(purchase.PurchaseID, "买错了", now)
	requireBlocked(t, err, RefundBlockTooManyAsks)
	state, err := f.refunds.BuyerState(&purchase, now)
	require.NoError(t, err)
	require.Equal(t, "卡已经用过了", state.Latest.Verdict)

	inApp := f.buy(t, models.ItemTypeTime, models.TimeTierWeek)
	f.paid(t, inApp)
	_, err = f.refunds.BuyerAsk(inApp.PurchaseID, "买错了", now)
	require.ErrorIs(t, err, ErrPurchaseNotFound, "an in-app order has no order page to ask from")
}

func TestARefusedRefundWaitsForAPerson(t *testing.T) {
	f := setupRefunds(t)
	now := flowNow.Add(time.Hour)

	// The channel turns the refund down outright; resubmitting keeps the refund number.
	first := f.paidStoreMonth(t)
	f.gateway.refundErr = payment.NewPaymentError(payment.ErrCodeRefundFailed, "ACQ.SELLER_BALANCE_NOT_ENOUGH：卖家余额不足")
	ask, err := f.refunds.Start(first.PurchaseID, "客户要求", f.owner(first.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskFailed, ask.Status)
	require.Equal(t, "ACQ.SELLER_BALANCE_NOT_ENOUGH：卖家余额不足", ask.FailReason)
	require.Equal(t, models.RefundOriginOwner, ask.Origin)
	f.gateway.refundErr, f.gateway.refundAnswer = nil, &payment.RefundResponse{Status: payment.RefundStatusSuccess}
	retried, err := f.refunds.Retry(ask.AskID, f.owner(first.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunded, retried.Status)
	require.Equal(t, f.gateway.refunds[0].RefundNo, f.gateway.refunds[1].RefundNo, "the channel takes both as the same refund")
	require.Equal(t, models.PurchaseStatusRefunded, f.reload(t, first.PurchaseID).Status)

	// A submission that did not land: the channel has no such refund, so it fails with the
	// submission's words, and the owner records the money as paid back by hand.
	second := f.paidStoreMonth(t)
	f.gateway.refundAnswer, f.gateway.refundErr = nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "HTTP 403 NOT_ENOUGH: 基本账户余额不足")
	ask, err = f.refunds.Start(second.PurchaseID, "客户要求", f.owner(second.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskFailed, ask.Status)
	require.Equal(t, "HTTP 403 NOT_ENOUGH: 基本账户余额不足", ask.FailReason)
	_, err = f.refunds.Start(second.PurchaseID, "再来", f.owner(second.DisplayCode), now)
	requireBlocked(t, err, RefundBlockUnderWay)
	marked, err := f.refunds.MarkRefunded(ask.AskID, f.owner(second.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunded, marked.Status)
	require.Equal(t, models.PurchaseStatusRefunded, f.reload(t, second.PurchaseID).Status)

	// The owner decides not to refund after all: the ask is turned down and the order stays.
	third := f.paidStoreMonth(t)
	f.gateway.refundErr = payment.NewPaymentError(payment.ErrCodeRefundFailed, "交易已超过退款期限")
	ask, err = f.refunds.Start(third.PurchaseID, "客户要求", f.owner(third.DisplayCode), now)
	require.NoError(t, err)
	declined, err := f.refunds.Decline(ask.AskID, RefundOwnerInput{OwnerID: "owner-1", Verdict: "已线下协商不退"}, now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRejected, declined.Status)
	require.Equal(t, models.PurchaseStatusFulfilled, f.reload(t, third.PurchaseID).Status)
}

func TestRefundQueriesBackOffAndGiveUpAfterThreeDaysOfNoAnswer(t *testing.T) {
	f := setupRefunds(t)
	purchase := f.paidStoreMonth(t)
	ask, err := f.refunds.Start(purchase.PurchaseID, "客户要求", f.owner(purchase.DisplayCode), flowNow)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunding, ask.Status)

	// The channel keeps working on it: each question waits twice as long, up to an hour.
	f.gateway.refundQuery[*ask.OutRefundNo] = &payment.RefundResponse{Status: payment.RefundStatusProcessing}
	at := flowNow
	for _, wait := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		at = at.Add(wait)
		result, err := f.refunds.Sweep(at)
		require.NoError(t, err)
		require.Equal(t, 1, result.Asked, "asked at %s", at)
	}
	requireSameTime(t, at.Add(8*time.Minute), f.askOf(t, ask.AskID).NextAttemptAt)

	// The channel cannot be asked any more; after three days a person looks.
	delete(f.gateway.refundQuery, *ask.OutRefundNo)
	f.gateway.refundQueryErr[*ask.OutRefundNo] = payment.NewPaymentError(payment.ErrCodeRequestFailed, "timeout")
	_, err = f.refunds.Sweep(flowNow.Add(24 * time.Hour))
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunding, f.askOf(t, ask.AskID).Status)
	_, err = f.refunds.Sweep(flowNow.Add(73 * time.Hour))
	require.NoError(t, err)
	failed := f.askOf(t, ask.AskID)
	require.Equal(t, models.RefundAskFailed, failed.Status)
	require.Contains(t, failed.FailReason, "三天")
}

func TestARefundTheChannelKeepsProcessingGoesToAPersonAfterThreeDays(t *testing.T) {
	f := setupRefunds(t)
	purchase := f.paidStoreMonth(t)
	ask, err := f.refunds.Start(purchase.PurchaseID, "客户要求", f.owner(purchase.DisplayCode), flowNow)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunding, ask.Status)

	alert.ResetForTest()
	events := &refundEventCapture{}
	restoreOutbox := alert.SetOutboxForTest(events)
	t.Cleanup(func() {
		alert.WaitForAsyncDeliveriesForTest()
		restoreOutbox()
		alert.ResetForTest()
	})

	f.gateway.refundQuery[*ask.OutRefundNo] = &payment.RefundResponse{Status: payment.RefundStatusProcessing}
	_, err = f.refunds.Sweep(flowNow.Add(71 * time.Hour))
	require.NoError(t, err)
	waiting := f.askOf(t, ask.AskID)
	require.Equal(t, models.RefundAskRefunding, waiting.Status)
	require.NotNil(t, waiting.NextAttemptAt)
	require.True(t, waiting.NextAttemptAt.After(flowNow.Add(71*time.Hour)))
	require.NotContains(t, events.types(), "refund.failed")

	_, err = f.refunds.Sweep(flowNow.Add(73 * time.Hour))
	require.NoError(t, err)
	failed := f.askOf(t, ask.AskID)
	require.Equal(t, models.RefundAskFailed, failed.Status)
	require.Equal(t, "渠道三天来一直说这笔退款还在处理，请到渠道商户后台核对", failed.FailReason)
	require.Nil(t, failed.NextAttemptAt)
	require.Contains(t, events.types(), "refund.failed")
}

func TestAnInAppRefundTakesTheGrantBackFromTheBuyer(t *testing.T) {
	f := setupRefunds(t)
	f.gateway.refundAnswer = &payment.RefundResponse{Status: payment.RefundStatusSuccess}
	require.NoError(t, f.db.Create(&models.EndUser{EndUserID: "dave", AppID: "line-1"}).Error)

	week := f.buy(t, models.ItemTypeTime, models.TimeTierWeek)
	f.paid(t, week)
	stored := f.reload(t, week.PurchaseID)
	ask, err := f.refunds.Start(week.PurchaseID, "用户找客服退款", f.owner(stored.DisplayCode), flowNow.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunded, ask.Status)
	var alice models.Entitlement
	require.NoError(t, f.db.First(&alice, "end_user_id = ?", "alice").Error)
	requireSameTime(t, flowNow.Add(time.Hour), alice.ExpiresAt) // the week is gone

	// Rebind codes are revoked; whoever used one loses free switches, recorded as a refund's.
	rebind := f.buy(t, models.ItemTypeRebind, "ReBind:2")
	f.paid(t, rebind)
	stored = f.reload(t, rebind.PurchaseID)
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("purchase_id = ?", rebind.PurchaseID).Limit(1).
		Updates(map[string]any{"redeemed_by_end_user_id": "dave", "redeemed_at": flowNow}).Error)
	_, err = f.refunds.Start(rebind.PurchaseID, "用户找客服退款", f.owner(stored.DisplayCode), flowNow.Add(time.Hour))
	require.NoError(t, err)
	var live int64
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("purchase_id = ? AND revoked_at IS NULL", rebind.PurchaseID).Count(&live).Error)
	require.Zero(t, live)
	var record models.EnforcementRecord
	require.NoError(t, f.db.First(&record, "end_user_id = ?", "dave").Error)
	require.Equal(t, models.EnforceTagRefundReclaim, record.TriggeredByTag)
	require.Equal(t, models.EnforceRestrictDevice, record.Action)
}

func TestPaymentCasesRefundOrRecordTheMoneyGoingBack(t *testing.T) {
	f := setupRefunds(t)
	f.gateway.refundAnswer = &payment.RefundResponse{Status: payment.RefundStatusSuccess}
	now := flowNow.Add(time.Hour)
	openCase := func(purchase models.Purchase, kind string) models.PayCase {
		row := models.PayCase{PayCaseID: uuid.NewString(), UserID: "owner-1", MerchantConfigID: f.merchant.MerchantConfigID, AppID: &purchase.AppID,
			PurchaseID: &purchase.PurchaseID, Kind: kind, FoundBy: models.PayCaseFoundByRecon, Status: models.PayCaseStatusOpen,
			OutTradeNo: *purchase.OutTradeNo, FoundAt: flowNow}
		require.NoError(t, f.db.Create(&row).Error)
		return row
	}
	resolution := func(id string) string {
		var row models.PayCase
		require.NoError(t, f.db.First(&row, "pay_case_id = ?", id).Error)
		require.Equal(t, models.PayCaseStatusResolved, row.Status)
		return row.Resolution
	}

	// A paid order whose grant would not go out.
	stuck := f.paidStoreMonth(t)
	require.NoError(t, f.db.Model(&models.Purchase{}).Where("purchase_id = ?", stuck.PurchaseID).Update("status", models.PurchaseStatusPaid).Error)
	stuckCase := openCase(stuck, models.PayCaseFulfillStuck)
	ask, err := f.refunds.StartFromPayCase(stuckCase.PayCaseID, "发不出卡，原路退", f.owner(stuck.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunded, ask.Status)
	require.Equal(t, models.RefundOriginPayCase, ask.Origin)
	require.Equal(t, models.PurchaseStatusRefunded, f.reload(t, stuck.PurchaseID).Status)
	require.Equal(t, "已原路退款", resolution(stuckCase.PayCaseID))

	// A closed order the channel took money for stays closed once the money is back.
	closed := f.paidStoreMonth(t)
	require.NoError(t, f.db.Model(&models.Purchase{}).Where("purchase_id = ?", closed.PurchaseID).Update("status", models.PurchaseStatusClosed).Error)
	closedCase := openCase(closed, models.PayCaseClosedButPaid)
	_, err = f.refunds.StartFromPayCase(closedCase.PayCaseID, "关单后到账，原路退", f.owner(closed.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.PurchaseStatusClosed, f.reload(t, closed.PurchaseID).Status)
	require.Equal(t, "已原路退款", resolution(closedCase.PayCaseID))

	// A refund made at the merchant console is only recorded: no money is sent.
	sentBefore := len(f.gateway.refunds)
	missing := f.paidStoreMonth(t)
	missingCase := openCase(missing, models.PayCaseRefundMissing)
	_, err = f.refunds.StartFromPayCase(missingCase.PayCaseID, "原路退", f.owner(missing.DisplayCode), now)
	requireBlocked(t, err, RefundBlockCaseKind)
	recorded, err := f.refunds.RecordFromPayCase(missingCase.PayCaseID, f.owner(missing.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunded, recorded.Status)
	require.Equal(t, sentBefore, len(f.gateway.refunds))
	require.Equal(t, models.PurchaseStatusRefunded, f.reload(t, missing.PurchaseID).Status)
	require.Equal(t, "已补记退款", resolution(missingCase.PayCaseID))
	_, err = f.refunds.RecordFromPayCase(missingCase.PayCaseID, f.owner(missing.DisplayCode), now)
	require.ErrorIs(t, err, ErrPayCaseResolved)
}

func TestRefundSweepSettlesOrphanedAskWhenPurchaseIsMissing(t *testing.T) {
	f := setupRefunds(t)
	now := flowNow.Add(time.Hour)
	due := now.Add(-time.Minute)
	outRefundNo := "RF-ORPHAN-1"
	ask := models.RefundAsk{
		AskID: "ra-orphan-1", PurchaseID: "pu-deleted-1", AppID: "line-1",
		DisplayCode: "ORPHAN1", Origin: models.RefundOriginOwner, Status: models.RefundAskRefunding,
		Reason: "orphaned", OutRefundNo: &outRefundNo, SubmittedAt: flowNow, NextAttemptAt: &due,
	}
	require.NoError(t, f.db.Create(&ask).Error)

	result, err := f.refunds.Sweep(now)
	require.NoError(t, err)
	require.Equal(t, RefundSweepResult{Failed: 1}, result)

	var stored models.RefundAsk
	require.NoError(t, f.db.First(&stored, "ask_id = ?", ask.AskID).Error)
	require.Equal(t, models.RefundAskFailed, stored.Status)
	require.Nil(t, stored.NextAttemptAt)
	require.Contains(t, stored.FailReason, "原订单已不存在")

	// A subsequent sweep must not spin on the settled ask.
	again, err := f.refunds.Sweep(now.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, RefundSweepResult{}, again)
}

func TestRefundClawsBackInviteRewardCardsAndRedeemedTime(t *testing.T) {
	f := setupRefunds(t)
	require.NoError(t, f.db.AutoMigrate(&models.SignupPolicy{}, &models.ReissueCredential{}))
	require.NoError(t, f.db.Create(&models.SignupPolicy{
		AppID: "line-1", InviteEnabled: true, InviteMinutes: 120, InviteMonthlyCap: 5,
	}).Error)
	f.gateway.refundAnswer = &payment.RefundResponse{Status: payment.RefundStatusSuccess}

	// Create inviter and invitee (setupInApp only seeds alice's entitlement, not an end_users row).
	inviterID := "inviter-1"
	inviteeID := f.alice.EndUser.EndUserID
	require.NoError(t, f.db.Create(&models.EndUser{
		EndUserID: inviterID, AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: flowNow,
	}).Error)
	require.NoError(t, f.db.Create(&models.Entitlement{
		EntitlementID: uuid.NewString(), AppID: "line-1", EndUserID: inviterID, CreatedAt: flowNow, UpdatedAt: flowNow,
	}).Error)
	require.NoError(t, f.db.Create(&models.EndUser{
		EndUserID: inviteeID, AppID: "line-1", Mode: models.EndUserModeAccount, InvitedBy: &inviterID, CreatedAt: flowNow,
	}).Error)

	// In-app purchase triggers InviteReward with TriggerPurchaseID populated.
	inApp := f.buy(t, models.ItemTypeTime, models.TimeTierWeek)
	f.paid(t, inApp)
	var reward models.InviteReward
	require.NoError(t, f.db.Take(&reward, "invitee_id = ?", inviteeID).Error)
	require.Equal(t, models.InviteRewardIssued, reward.Status)
	require.NotNil(t, reward.TriggerPurchaseID)
	require.Equal(t, inApp.PurchaseID, *reward.TriggerPurchaseID)
	require.NotNil(t, reward.PurchaseID)

	// Inviter redeems the reward card before the invitee refunds, gaining 120 minutes.
	var rewardCard models.RedeemCode
	require.NoError(t, f.db.Take(&rewardCard, "purchase_id = ?", *reward.PurchaseID).Error)
	require.Nil(t, rewardCard.RevokedAt)
	rewardCodes, err := NewRedeemCodeService(nil, f.db).LiveCodesByPurchase("line-1", []string{*reward.PurchaseID}, flowNow)
	require.NoError(t, err)
	require.Len(t, rewardCodes[*reward.PurchaseID], 1)
	_, err = NewPurchaseRedeemCodeService(f.db).Redeem(RedeemInput{
		AppID: "line-1", Code: rewardCodes[*reward.PurchaseID][0], EndUserID: inviterID, Now: flowNow,
	})
	require.NoError(t, err)
	inviterBefore, err := NewEntitlementService(f.db).Get("line-1", inviterID)
	require.NoError(t, err)
	requireSameTime(t, flowNow.Add(120*time.Minute), inviterBefore.ExpiresAt)

	// Refunding the invitee's in-app order revokes the reward card and reclaims the inviter's 120m.
	now := flowNow.Add(10 * time.Minute)
	storedInApp := f.reload(t, inApp.PurchaseID)
	ask, err := f.refunds.Start(storedInApp.PurchaseID, "退款", f.owner(storedInApp.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunded, ask.Status)

	require.NoError(t, f.db.Take(&rewardCard, "redeem_code_id = ?", rewardCard.RedeemCodeID).Error)
	require.NotNil(t, rewardCard.RevokedAt, "reward card must be revoked on invitee refund")
	inviterAfter, err := NewEntitlementService(f.db).Get("line-1", inviterID)
	require.NoError(t, err)
	requireSameTime(t, now, inviterAfter.ExpiresAt)

	// Store-card referral: invitee redeems a paid store card (unredeemed reward card for inviter),
	// then store order is refunded -> unredeemed reward card is revoked.
	invitee2ID := "invitee-store-2"
	require.NoError(t, f.db.Create(&models.EndUser{
		EndUserID: invitee2ID, AppID: "line-1", Mode: models.EndUserModeAccount, InvitedBy: &inviterID, CreatedAt: flowNow,
	}).Error)
	require.NoError(t, f.db.Create(&models.Entitlement{
		EntitlementID: uuid.NewString(), AppID: "line-1", EndUserID: invitee2ID, CreatedAt: flowNow, UpdatedAt: flowNow,
	}).Error)
	storeOrder := f.paidStoreMonth(t)
	storeCodes, err := NewRedeemCodeService(nil, f.db).LiveCodesByPurchase("line-1", []string{storeOrder.PurchaseID}, flowNow)
	require.NoError(t, err)
	require.Len(t, storeCodes[storeOrder.PurchaseID], 1)
	_, err = NewPurchaseRedeemCodeService(f.db).Redeem(RedeemInput{
		AppID: "line-1", Code: storeCodes[storeOrder.PurchaseID][0], EndUserID: invitee2ID, Now: flowNow,
	})
	require.NoError(t, err)
	var storeReward models.InviteReward
	require.NoError(t, f.db.Take(&storeReward, "invitee_id = ?", invitee2ID).Error)
	require.NotNil(t, storeReward.TriggerPurchaseID)
	require.Equal(t, storeOrder.PurchaseID, *storeReward.TriggerPurchaseID)

	ask2, err := f.refunds.Start(storeOrder.PurchaseID, "退款", f.owner(storeOrder.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunded, ask2.Status)
	var storeRewardCard models.RedeemCode
	require.NoError(t, f.db.Take(&storeRewardCard, "purchase_id = ?", *storeReward.PurchaseID).Error)
	require.NotNil(t, storeRewardCard.RevokedAt, "unredeemed store referral reward card must be revoked")

	// Legacy reward (TriggerPurchaseID == nil) is also clawed back when the refunded order was the
	// invitee's only paid purchase.
	invitee3ID := "invitee-legacy-3"
	require.NoError(t, f.db.Create(&models.EndUser{
		EndUserID: invitee3ID, AppID: "line-1", Mode: models.EndUserModeAccount, InvitedBy: &inviterID, CreatedAt: flowNow,
	}).Error)
	require.NoError(t, f.db.Create(&models.Entitlement{
		EntitlementID: uuid.NewString(), AppID: "line-1", EndUserID: invitee3ID, CreatedAt: flowNow, UpdatedAt: flowNow,
	}).Error)
	legacyOrder := f.paidStoreMonth(t)
	legacyCodes, err := NewRedeemCodeService(nil, f.db).LiveCodesByPurchase("line-1", []string{legacyOrder.PurchaseID}, flowNow)
	require.NoError(t, err)
	_, err = NewPurchaseRedeemCodeService(f.db).Redeem(RedeemInput{
		AppID: "line-1", Code: legacyCodes[legacyOrder.PurchaseID][0], EndUserID: invitee3ID, Now: flowNow,
	})
	require.NoError(t, err)
	var legacyReward models.InviteReward
	require.NoError(t, f.db.Take(&legacyReward, "invitee_id = ?", invitee3ID).Error)
	require.NoError(t, f.db.Model(&models.InviteReward{}).Where("reward_id = ?", legacyReward.RewardID).Update("trigger_purchase_id", nil).Error)

	ask3, err := f.refunds.Start(legacyOrder.PurchaseID, "退款", f.owner(legacyOrder.DisplayCode), now)
	require.NoError(t, err)
	require.Equal(t, models.RefundAskRefunded, ask3.Status)
	var legacyRewardCard models.RedeemCode
	require.NoError(t, f.db.Take(&legacyRewardCard, "purchase_id = ?", *legacyReward.PurchaseID).Error)
	require.NotNil(t, legacyRewardCard.RevokedAt, "legacy nil-trigger reward card must be revoked for sole paid purchase")
}
