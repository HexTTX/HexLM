package services

import (
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// agentScopeFixture holds the identities of the attribution scenarios on line-1 unless named.
type agentScopeFixture struct {
	trial, wholesale, otherAgent, store, nobody, mixed, secondLine string
	trialCard, storeCard, otherAgentCard, mixedTrialCard           string
}

// seedAgentScope builds one batch per source: a trial batch agent-a issued, a wholesale batch he
// bought, a trial batch of agent-b, a shop order of the owner's store (no agent), and a trial batch
// of agent-a on line-2. Each identity redeems cards from the batches its name says.
func seedAgentScope(t *testing.T, db *gorm.DB) agentScopeFixture {
	t.Helper()
	agentA, agentB := "agent-a", "agent-b"
	orders := []models.Order{
		{OrderID: "trial-a", OrderNo: "TRIAL-A", AppID: "line-1", Source: models.OrderSourceTrialIssue, AgentID: &agentA, ProductType: models.ProductTypeTime, TimeValue: 1440},
		{OrderID: "wholesale-a", OrderNo: "WHOLESALE-A", AppID: "line-1", Source: models.OrderSourceWholesale, AgentID: &agentA, ProductType: models.ProductTypeTime, TimeValue: 43200},
		{OrderID: "trial-b", OrderNo: "TRIAL-B", AppID: "line-1", Source: models.OrderSourceTrialIssue, AgentID: &agentB, ProductType: models.ProductTypeTime, TimeValue: 1440},
		{OrderID: "store", OrderNo: "STORE", AppID: "line-1", Source: "shop", ProductType: models.ProductTypeTime, TimeValue: 43200},
		{OrderID: "trial-a-line-2", OrderNo: "TRIAL-A-2", AppID: "line-2", Source: models.OrderSourceTrialIssue, AgentID: &agentA, ProductType: models.ProductTypeTime, TimeValue: 1440},
	}
	require.NoError(t, db.Create(&orders).Error)

	account := func(appID, name string) string {
		return endUserFixture(t, db, CreateEndUserInput{AppID: appID, Mode: models.EndUserModeAccount, UserName: name, Password: "Correct-Horse-9"}, nil)
	}
	f := agentScopeFixture{
		trial: account("line-1", "trial"), wholesale: account("line-1", "wholesale"), otherAgent: account("line-1", "other"),
		store: account("line-1", "store"), nobody: account("line-1", "nobody"), mixed: account("line-1", "mixed"),
		secondLine: account("line-2", "second"),
		trialCard:  testCardCode(t, "scope-trial"), storeCard: testCardCode(t, "scope-store"),
		otherAgentCard: testCardCode(t, "scope-other"), mixedTrialCard: testCardCode(t, "scope-mixed"),
	}
	redeem := func(id, purchaseID, appID, code, endUserID string, at time.Time) {
		t.Helper()
		hash, err := kit.HashCardCode(code)
		require.NoError(t, err)
		require.NoError(t, db.Create(&models.RedeemCode{
			RedeemCodeID: id, PurchaseID: purchaseID, AppID: appID, CodeHash: hash, Kind: models.RedeemCodeKindTrial,
			CreatedAt: at.Add(-time.Hour), ExpiresAt: at.Add(time.Hour), RedeemedByEndUserID: &endUserID, RedeemedAt: &at,
		}).Error)
	}
	now := identityTestNow
	redeem("card-trial", "trial-a", "line-1", f.trialCard, f.trial, now)
	redeem("card-wholesale", "wholesale-a", "line-1", testCardCode(t, "scope-wholesale"), f.wholesale, now)
	redeem("card-other", "trial-b", "line-1", f.otherAgentCard, f.otherAgent, now)
	redeem("card-store", "store", "line-1", f.storeCard, f.store, now)
	redeem("card-mixed-store", "store", "line-1", testCardCode(t, "scope-mixed-store"), f.mixed, now.Add(-time.Minute))
	redeem("card-mixed-trial", "trial-a", "line-1", f.mixedTrialCard, f.mixed, now)
	redeem("card-second-line", "trial-a-line-2", "line-2", testCardCode(t, "scope-second"), f.secondLine, now)
	return f
}

func agentScopeList(t *testing.T, service *EndUserAdminService, agentID string, appIDs []string, filter EndUserListFilter) []string {
	t.Helper()
	filter.AppIDs, filter.AgentID, filter.Now = appIDs, agentID, identityTestNow
	items, total, err := service.List(filter)
	require.NoError(t, err)
	require.EqualValues(t, len(items), total)
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return ids
}

func TestAgentScopeListsOnlyTheAgentsCustomers(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	f := seedAgentScope(t, db)
	service := NewEndUserAdminService(db)
	line1 := []string{"line-1"}

	require.ElementsMatch(t, []string{f.trial, f.wholesale, f.mixed}, agentScopeList(t, service, "agent-a", line1, EndUserListFilter{}),
		"his trial batch and his wholesale batch count; another agent's batch and the owner's store do not")
	require.Equal(t, []string{f.otherAgent}, agentScopeList(t, service, "agent-b", line1, EndUserListFilter{}))
	require.Empty(t, agentScopeList(t, service, "agent-c", line1, EndUserListFilter{}), "an agent without batches has no customers")
	require.ElementsMatch(t, []string{f.trial, f.wholesale, f.mixed, f.secondLine}, agentScopeList(t, service, "agent-a", []string{"line-1", "line-2"}, EndUserListFilter{}))
	require.Equal(t, []string{f.secondLine}, agentScopeList(t, service, "agent-a", []string{"line-2"}, EndUserListFilter{}))

	all, _, err := service.List(EndUserListFilter{AppIDs: line1, Now: identityTestNow})
	require.NoError(t, err)
	require.Len(t, all, 6, "without an agent the owner still sees every identity of the line")

	require.Equal(t, []string{f.trial}, agentScopeList(t, service, "agent-a", line1, EndUserListFilter{Field: EndUserSearchUserName, Keyword: "tri"}))
	require.Empty(t, agentScopeList(t, service, "agent-a", line1, EndUserListFilter{Field: EndUserSearchUserName, Keyword: "store"}))
	require.Empty(t, agentScopeList(t, service, "agent-a", line1, EndUserListFilter{Mode: models.EndUserModeHardKey}))
	require.Empty(t, agentScopeList(t, service, "agent-a", line1, EndUserListFilter{Field: EndUserSearchID, Keyword: f.store}),
		"searching someone else's customer by ID finds nothing")
	_, _, err = service.List(EndUserListFilter{AppIDs: line1, AgentID: "agent-a", Status: "banned"})
	require.ErrorIs(t, err, ErrEndUserFilterInvalid)
}

func TestAgentScopeCardSearchOnlyFindsTheAgentsCards(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	f := seedAgentScope(t, db)
	service := NewEndUserAdminService(db)
	line1 := []string{"line-1"}
	search := func(agentID, code string) []string {
		return agentScopeList(t, service, agentID, line1, EndUserListFilter{Field: EndUserSearchCard, Keyword: code})
	}

	require.Equal(t, []string{f.trial}, search("agent-a", f.trialCard))
	require.Equal(t, []string{f.mixed}, search("agent-a", f.mixedTrialCard))
	require.Empty(t, search("agent-a", f.storeCard), "a store card finds nobody, even though the store's buyer exists")
	require.Empty(t, search("agent-a", f.otherAgentCard), "another agent's card finds nobody")
	require.Equal(t, []string{f.otherAgent}, search("agent-b", f.otherAgentCard))
	require.Empty(t, search("agent-a", "not-a-card"))
}

func TestAgentScopeCardSearchFindsOnecardCustomersByTheirLoginCard(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewEndUserAdminService(db)
	agentID := "agent-a"
	require.NoError(t, db.Create(&models.Order{OrderID: "trial-a", OrderNo: "TRIAL-A", AppID: "line-1", Source: models.OrderSourceTrialIssue, AgentID: &agentID}).Error)
	code := testCardCode(t, "scope-onecard")
	onecard := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeOneCard, CardCode: code}, nil)
	hash, err := kit.HashCardCode(code)
	require.NoError(t, err)
	// The login card is his card but nobody redeemed it: the credential alone matches.
	require.NoError(t, db.Create(&models.RedeemCode{
		RedeemCodeID: "card-onecard", PurchaseID: "trial-a", AppID: "line-1", CodeHash: hash, Kind: models.RedeemCodeKindTrial,
		CreatedAt: identityTestNow, ExpiresAt: identityTestNow.Add(time.Hour),
	}).Error)
	// Both identities are his customers through a redemption; only the first signs in with his card.
	other := testCardCode(t, "scope-other-login")
	otherID := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeOneCard, CardCode: other}, nil)
	for id, redeemer := range map[string]string{"card-onecard-redeemed": onecard, "card-other-redeemed": otherID} {
		redeemer := redeemer
		require.NoError(t, db.Create(&models.RedeemCode{
			RedeemCodeID: id, PurchaseID: "trial-a", AppID: "line-1", CodeHash: "unrelated-" + id, Kind: models.RedeemCodeKindTrial,
			CreatedAt: identityTestNow, ExpiresAt: identityTestNow.Add(time.Hour), RedeemedByEndUserID: &redeemer, RedeemedAt: &identityTestNow,
		}).Error)
	}

	search := func(keyword string) []string {
		return agentScopeList(t, service, agentID, []string{"line-1"}, EndUserListFilter{Field: EndUserSearchCard, Keyword: keyword})
	}
	require.Equal(t, []string{onecard}, search(code))
	require.Empty(t, search(other), "a login card that is not his finds nobody")
}

func TestAgentCustomerAppIDHidesEveryoneElse(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	f := seedAgentScope(t, db)
	service := NewEndUserAdminService(db)
	line1 := []string{"line-1"}

	for _, id := range []string{f.trial, f.wholesale, f.mixed} {
		appID, err := service.AgentCustomerAppID("agent-a", line1, id)
		require.NoError(t, err)
		require.Equal(t, "line-1", appID)
	}
	for _, id := range []string{f.otherAgent, f.store, f.nobody, f.secondLine, "missing"} {
		_, err := service.AgentCustomerAppID("agent-a", line1, id)
		require.ErrorIs(t, err, ErrEndUserNotFound, id)
	}
	appID, err := service.AgentCustomerAppID("agent-a", []string{"line-1", "line-2"}, f.secondLine)
	require.NoError(t, err)
	require.Equal(t, "line-2", appID)
	_, err = service.AgentCustomerAppID("agent-a", nil, f.trial)
	require.ErrorIs(t, err, ErrEndUserNotFound, "no authorized line, no customers")
	_, err = service.AgentCustomerAppID("", line1, f.trial)
	require.ErrorIs(t, err, ErrEndUserNotFound)
}

func TestAgentRedemptionsLeaveOutOtherBatches(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	f := seedAgentScope(t, db)
	service := NewEndUserAdminService(db)

	owner, err := service.Redemptions("line-1", f.mixed)
	require.NoError(t, err)
	require.Len(t, owner, 2, "the owner sees the store card and the agent's card")

	agent, err := service.AgentRedemptions("agent-a", "line-1", f.mixed)
	require.NoError(t, err)
	require.Len(t, agent, 1)
	require.Equal(t, "card-mixed-trial", agent[0].RedeemCodeID)
	require.Equal(t, "TRIAL-A", agent[0].OrderNo)
	require.Equal(t, models.OrderSourceTrialIssue, agent[0].Source)
	require.NotNil(t, agent[0].Grant)

	none, err := service.AgentRedemptions("agent-b", "line-1", f.mixed)
	require.NoError(t, err)
	require.Empty(t, none)
	none, err = service.AgentRedemptions("", "line-1", f.mixed)
	require.NoError(t, err)
	require.Empty(t, none)
}
