package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const attributionDay = 24 * time.Hour

type attributionFixture struct {
	*inAppFixture
}

// setupAttribution is the in-app fixture with three more agents of the owner: li and wang
// active, stopped inactive. zhang comes with the store fixture.
func setupAttribution(t *testing.T) *attributionFixture {
	t.Helper()
	f := setupInApp(t)
	require.NoError(t, f.db.AutoMigrate(&models.EndUser{}, &models.Credential{}))
	for _, agent := range []models.Agent{
		{AgentID: "agent-li", Name: "李四", Status: models.AgentStatusActive},
		{AgentID: "agent-wang", Name: "王五", Status: models.AgentStatusActive},
		{AgentID: "agent-stopped", Name: "停了", Status: models.AgentStatusInactive},
	} {
		agent.UserID, agent.Username = "owner-1", agent.AgentID
		require.NoError(t, f.db.Create(&agent).Error)
	}
	return &attributionFixture{inAppFixture: f}
}

// redeem has alice redeem a card of a new order of the channel at the moment given.
func (f *attributionFixture) redeem(t *testing.T, channel, soldBy, buyer string, at time.Time) models.RedeemCode {
	t.Helper()
	purchase := models.Purchase{AppID: "line-1", Channel: channel, AmountMinor: 1000}
	if channel == models.PurchaseChannelIssue {
		purchase.AmountMinor = 0
	}
	if soldBy != "" {
		purchase.SoldByAgentID = &soldBy
	}
	if buyer != "" {
		purchase.BuyerAgentID = &buyer
	}
	stored := createTestPurchase(t, f.db, purchase)
	kind := models.RedeemCodeKindPaid
	if channel == models.PurchaseChannelIssue {
		kind = models.RedeemCodeKindTrial
	}
	alice := "alice"
	card := models.RedeemCode{RedeemCodeID: uuid.NewString(), PurchaseID: stored.PurchaseID, AppID: "line-1", CodeHash: uuid.NewString(),
		Kind: kind, CreatedAt: at, ExpiresAt: at.Add(90 * attributionDay), RedeemedByEndUserID: &alice, RedeemedAt: &at}
	require.NoError(t, f.db.Create(&card).Error)
	return card
}

func (f *attributionFixture) window(t *testing.T, now time.Time) *RenewWindow {
	t.Helper()
	window, err := renewWindowOf(f.db, "line-1", "alice", now)
	require.NoError(t, err)
	return window
}

func (f *attributionFixture) agentAt(t *testing.T, now time.Time) string {
	t.Helper()
	agentID, err := InAppAgentFor(f.db, "line-1", "alice", now)
	require.NoError(t, err)
	if agentID == nil {
		return ""
	}
	return *agentID
}

func TestAPaidAgentCardOpensAWindowForTheProgramDays(t *testing.T) {
	f := setupAttribution(t)
	require.Nil(t, f.window(t, flowNow), "nobody brought her yet")

	t0 := flowNow
	f.redeem(t, models.PurchaseChannelStore, "agent-zhang", "", t0)
	window := f.window(t, t0.Add(89*attributionDay))
	require.Equal(t, "agent-zhang", window.AgentID)
	require.Equal(t, "张三", window.AgentName)
	require.True(t, window.AgentActive)
	require.Equal(t, t0, window.Since)
	require.Equal(t, t0.Add(90*attributionDay), window.Until)
	require.Equal(t, "agent-zhang", f.agentAt(t, t0.Add(89*attributionDay)))
	require.Empty(t, f.agentAt(t, t0.Add(90*attributionDay)), "the window is over after ninety days")

	// The days are the program's at the moment of the order.
	require.NoError(t, f.db.Create(&models.AgentProgram{UserID: "owner-1", Currency: models.CurrencyCNY, ZeroStreakLimit: 3, RenewWindowDays: 30, UpdatedAt: flowNow}).Error)
	require.Empty(t, f.agentAt(t, t0.Add(31*attributionDay)))
	require.NoError(t, f.db.Model(&models.AgentProgram{}).Where("user_id = ?", "owner-1").Update("renew_window_days", 120).Error)
	require.Equal(t, "agent-zhang", f.agentAt(t, t0.Add(100*attributionDay)), "a longer window reaches later orders")
}

func TestTheLatestPaidSourceWinsAndTrialCardsDoNotSteal(t *testing.T) {
	f := setupAttribution(t)
	t0 := flowNow
	f.redeem(t, models.PurchaseChannelStore, "agent-zhang", "", t0)
	f.redeem(t, models.PurchaseChannelIssue, "agent-li", "", t0.Add(5*attributionDay))
	require.Equal(t, "agent-zhang", f.agentAt(t, t0.Add(6*attributionDay)), "a trial card does not take a paying customer")

	f.redeem(t, models.PurchaseChannelWholesale, "", "agent-wang", t0.Add(10*attributionDay))
	window := f.window(t, t0.Add(11*attributionDay))
	require.Equal(t, "agent-wang", window.AgentID, "the latest paid card wins, a wholesale card included")
	require.Equal(t, t0.Add(10*attributionDay), window.Since)
}

func TestATrialCardOpensAWindowOnlyForSomeoneWhoNeverPaid(t *testing.T) {
	f := setupAttribution(t)
	t0 := flowNow
	f.redeem(t, models.PurchaseChannelIssue, "agent-li", "", t0)
	require.Equal(t, "agent-li", f.agentAt(t, t0.Add(attributionDay)))
	f.redeem(t, models.PurchaseChannelIssue, "agent-zhang", "", t0.Add(10*attributionDay))
	require.Equal(t, "agent-li", f.agentAt(t, t0.Add(11*attributionDay)), "another trial card does not take an open window")
	f.redeem(t, models.PurchaseChannelIssue, "agent-zhang", "", t0.Add(100*attributionDay))
	require.Equal(t, "agent-zhang", f.agentAt(t, t0.Add(101*attributionDay)), "after the window a trial card may open a new one")
}

// The owner's own paid card makes her a paying customer: later trial cards count for nothing.
func TestTheOwnersCardMakesHerAPayingCustomer(t *testing.T) {
	g := setupAttribution(t)
	t0 := flowNow
	g.redeem(t, models.PurchaseChannelStore, "", "", t0)
	require.Nil(t, g.window(t, t0.Add(attributionDay)), "the owner's card opens no window")
	g.redeem(t, models.PurchaseChannelIssue, "agent-li", "", t0.Add(attributionDay))
	require.Nil(t, g.window(t, t0.Add(2*attributionDay)))
}

func TestAPaidOrderMakesHerAPayingCustomer(t *testing.T) {
	f := setupAttribution(t)
	t0 := flowNow
	fulfilled := t0
	createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelInApp, AmountMinor: 990, EndUserID: ptr("alice"),
		Status: models.PurchaseStatusFulfilled, FulfilledAt: &fulfilled})
	f.redeem(t, models.PurchaseChannelIssue, "agent-li", "", t0.Add(attributionDay))
	require.Nil(t, f.window(t, t0.Add(2*attributionDay)))
}

func TestRevokedCardsAreNoSourceAndStoppedAgentsGetNothing(t *testing.T) {
	f := setupAttribution(t)
	t0 := flowNow
	card := f.redeem(t, models.PurchaseChannelStore, "agent-zhang", "", t0)
	require.NoError(t, f.db.Model(&models.RedeemCode{}).Where("redeem_code_id = ?", card.RedeemCodeID).Update("revoked_at", t0.Add(attributionDay)).Error)
	require.Nil(t, f.window(t, t0.Add(2*attributionDay)), "a revoked card is no source")

	f.redeem(t, models.PurchaseChannelStore, "agent-li", "", t0.Add(3*attributionDay))
	f.redeem(t, models.PurchaseChannelStore, "agent-stopped", "", t0.Add(4*attributionDay))
	window := f.window(t, t0.Add(5*attributionDay))
	require.Equal(t, "agent-stopped", window.AgentID)
	require.False(t, window.AgentActive)
	require.Empty(t, f.agentAt(t, t0.Add(5*attributionDay)), "nobody is recorded, and li's earlier window is not looked for")

	require.NoError(t, f.db.Model(&models.Agent{}).Where("agent_id = ?", "agent-stopped").Update("status", models.AgentStatusActive).Error)
	require.Equal(t, "agent-stopped", f.agentAt(t, t0.Add(5*attributionDay)), "back in the active state he gets the window's orders again")
	require.NoError(t, f.db.Delete(&models.Agent{}, "agent_id = ?", "agent-stopped").Error)
	require.Empty(t, f.agentAt(t, t0.Add(5*attributionDay)), "a deleted agent gets nothing")
}

func TestAnInAppOrderIsRecordedForTheWindowsAgent(t *testing.T) {
	f := setupAttribution(t)
	f.redeem(t, models.PurchaseChannelStore, "agent-zhang", "", flowNow.Add(-attributionDay))

	order := f.buy(t, models.ItemTypeTime, models.TimeTierWeek)
	stored := f.reload(t, order.PurchaseID)
	require.Equal(t, "agent-zhang", *stored.SoldByAgentID)
	view, err := NewOrderService(f.db).View("owner-1", order.PurchaseID, flowNow)
	require.NoError(t, err)
	require.Equal(t, "张三", view.SoldByAgentName)

	// Fulfilling her in-app order neither extends nor moves the window.
	f.paid(t, order)
	window := f.window(t, flowNow.Add(time.Hour))
	require.Equal(t, flowNow.Add(-attributionDay), window.Since)
}

func ptr(value string) *string {
	return &value
}
