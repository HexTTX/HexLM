package services

import (
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type cardBatchFixture struct {
	db             *gorm.DB
	shop           models.Purchase
	wholesale      models.Purchase
	empty          models.Purchase
	otherLine      models.Purchase
	trial          models.Purchase
	shopCodes      []MintedCard
	wholesaleCodes []MintedCard
	redeemer       string
	revokedCard    string
}

// setupCardBatchFixture builds one line with a store batch (one card redeemed, one revoked), a
// wholesale batch an agent bought, a trial batch the owner issued, and a purchase without cards;
// a second line holds a batch the first line's owner must not see.
func setupCardBatchFixture(t *testing.T) *cardBatchFixture {
	t.Helper()
	db := setupEndUserAdminTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.User{}))
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "Line one"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "line-2", UserID: "owner-2", Name: "Line two"}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", Name: "老王", Username: "wang"}).Error)
	require.NoError(t, db.Create(&models.User{UserID: "owner-1", Username: "owner_one", PasswordHash: "hash", Role: models.UserRoleAdmin}).Error)
	previous := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	t.Cleanup(func() { config.ConfigData = previous })

	agentID := "agent-1"
	fixture := &cardBatchFixture{db: db}
	fixture.shop = createTestPurchase(t, db, models.Purchase{
		AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
		Quantity: 3, AmountMinor: 8970, PurchasedAt: identityTestNow.Add(-3 * time.Hour),
	})
	fixture.wholesale = createTestPurchase(t, db, models.Purchase{
		AppID: "line-1", Channel: models.PurchaseChannelWholesale, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierSeason,
		Quantity: 2, AmountMinor: 12000, BuyerAgentID: &agentID, PurchasedAt: identityTestNow.Add(-2 * time.Hour),
	})
	fixture.empty = createTestPurchase(t, db, models.Purchase{
		AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 2990, Status: models.PurchaseStatusCreated, PurchasedAt: identityTestNow,
	})
	fixture.otherLine = createTestPurchase(t, db, models.Purchase{
		AppID: "line-2", Channel: models.PurchaseChannelStore, AmountMinor: 2990, PurchasedAt: identityTestNow,
	})
	codes := NewPurchaseRedeemCodeService(db)
	mint := func(appID, purchaseID string, count int) []MintedCard {
		cards, err := codes.Mint(MintInput{
			AppID: appID, PurchaseID: purchaseID, Kind: models.RedeemCodeKindPaid, Count: count,
			ExpiresAt: daysAfter(identityTestNow, 90), Now: identityTestNow.Add(-time.Hour),
		})
		require.NoError(t, err)
		return cards
	}
	fixture.shopCodes = mint("line-1", fixture.shop.PurchaseID, 3)
	fixture.wholesaleCodes = mint("line-1", fixture.wholesale.PurchaseID, 2)
	mint("line-2", fixture.otherLine.PurchaseID, 1)

	issue, err := NewTrialCardService(db).Issue(IssueTrialCardsInput{
		AppID: "line-1", ItemCode: "Days", Count: 2, Remark: "补偿停服", OperatorID: "owner-1", Now: identityTestNow.Add(-time.Hour),
	})
	require.NoError(t, err)
	fixture.trial = issue.Purchase

	fixture.redeemer = endUserFixture(t, db, CreateEndUserInput{
		Mode: models.EndUserModeAccount, UserName: "alice", Email: "alice@example.com", Password: "Str0ng!Pass",
	}, nil)
	_, err = codes.Redeem(RedeemInput{AppID: "line-1", Code: fixture.shopCodes[0].Code, EndUserID: fixture.redeemer, Now: identityTestNow})
	require.NoError(t, err)
	fixture.revokedCard = fixture.shopCodes[1].RedeemCodeID
	_, err = codes.RevokeCard("line-1", fixture.shop.PurchaseID, fixture.revokedCard, identityTestNow)
	require.NoError(t, err)
	return fixture
}

func batchIDs(batches []CardBatch) []string {
	ids := make([]string, len(batches))
	for i, batch := range batches {
		ids[i] = batch.ID
	}
	return ids
}

func TestCardBatchSourceOfNamesEachPurchaseChannel(t *testing.T) {
	for channel, source := range map[string]string{
		models.PurchaseChannelStore:     CardBatchSourceShop,
		models.PurchaseChannelWholesale: CardBatchSourceWholesale,
		models.PurchaseChannelIssue:     CardBatchSourceTrial,
		models.PurchaseChannelDirect:    CardBatchSourceDirect,
		models.PurchaseChannelInApp:     CardBatchSourceInApp,
	} {
		require.Equal(t, source, CardBatchSourceOf(channel), channel)
	}
	require.Equal(t, "Barter", CardBatchSourceOf("Barter"), "an unknown channel is shown as it is")
}

func TestCardBatchListCountsCardsByStateAndNamesHandlers(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	service := NewCardBatchAdminService(fixture.db)

	batches, total, err := service.List(CardBatchListFilter{AppIDs: []string{"line-1"}, Now: identityTestNow})
	require.NoError(t, err)
	require.EqualValues(t, 3, total, "the purchase without cards is not a batch")
	require.Equal(t, []string{fixture.trial.PurchaseID, fixture.wholesale.PurchaseID, fixture.shop.PurchaseID}, batchIDs(batches), "newest first")

	trial, wholesale, shop := batches[0], batches[1], batches[2]
	require.Equal(t, fixture.trial.DisplayCode, trial.OrderNo)
	require.Equal(t, CardBatchSourceTrial, trial.Source)
	require.Equal(t, models.RedeemCodeKindTrial, trial.Kind)
	require.Equal(t, models.ItemTypeTime, trial.ItemType)
	require.Equal(t, models.TimeTierDays, trial.ItemCode)
	require.Equal(t, CardBatchHandlerOperator, trial.HandlerKind)
	require.Equal(t, "owner_one", trial.HandlerName, "the console account that issued it")
	require.Equal(t, "补偿停服", trial.Remark)
	require.Equal(t, &CardBatchGrant{Kind: GrantTime, Tier: models.TimeTierDays, Minutes: 24 * 60}, trial.Grant)
	require.Equal(t, CardBatchCounts{Total: 2, Unused: 2}, trial.Counts)
	require.True(t, trial.ExpiresAt.Equal(identityTestNow.Add(-time.Hour).Add(config.GetRedeemTTL(true))))
	require.True(t, trial.CreatedAt.Equal(identityTestNow.Add(-time.Hour)), "a batch dates from its purchase")

	require.Equal(t, fixture.wholesale.DisplayCode, wholesale.OrderNo)
	require.Equal(t, CardBatchSourceWholesale, wholesale.Source)
	require.Equal(t, CardBatchHandlerAgent, wholesale.HandlerKind)
	require.Equal(t, "老王", wholesale.HandlerName)
	require.Equal(t, models.TimeTierSeason, wholesale.ItemCode)
	require.Equal(t, models.TimeTierSeason, wholesale.Grant.Tier)
	require.Empty(t, wholesale.Remark)

	require.Equal(t, fixture.shop.DisplayCode, shop.OrderNo)
	require.Equal(t, CardBatchSourceShop, shop.Source)
	require.Equal(t, models.RedeemCodeKindPaid, shop.Kind)
	require.Empty(t, shop.HandlerKind, "a store buyer is anonymous")
	require.Empty(t, shop.HandlerName)
	require.Equal(t, CardBatchCounts{Total: 3, Unused: 1, Redeemed: 1, Revoked: 1}, shop.Counts)
	require.Equal(t, int64(30*24*60), shop.Grant.Minutes)

	// Once the trial deadline passes its unredeemed cards count as expired.
	later, _, err := service.List(CardBatchListFilter{AppIDs: []string{"line-1"}, Source: CardBatchSourceTrial, Now: identityTestNow.Add(8 * 24 * time.Hour)})
	require.NoError(t, err)
	require.Equal(t, CardBatchCounts{Total: 2, Expired: 2}, later[0].Counts)
}

func TestCardBatchShowsWhatABatchWithoutAGrantSold(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	rebind := createTestPurchase(t, fixture.db, models.Purchase{
		AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeRebind, ItemCode: "ReBind", AmountMinor: 500,
	})
	_, err := mintRedeemCodesInTx(fixture.db, MintInput{AppID: "line-1", PurchaseID: rebind.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: 1, ExpiresAt: daysAfter(identityTestNow, 90), Now: identityTestNow})
	require.NoError(t, err)

	batch, err := NewCardBatchAdminService(fixture.db).Batch("line-1", rebind.PurchaseID, identityTestNow)
	require.NoError(t, err)
	require.Nil(t, batch.Grant, "a rebind card is spent on a device switch, not redeemed onto a grant")
	require.Equal(t, models.ItemTypeRebind, batch.ItemType)
	require.Equal(t, "ReBind", batch.ItemCode)
	require.Equal(t, CardBatchCounts{Total: 1, Unused: 1}, batch.Counts)
}

func TestCardBatchListFiltersBySourceAndKeyword(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	service := NewCardBatchAdminService(fixture.db)
	ids := func(filter CardBatchListFilter) []string {
		t.Helper()
		filter.AppIDs, filter.Now = []string{"line-1"}, identityTestNow
		batches, total, err := service.List(filter)
		require.NoError(t, err)
		require.EqualValues(t, len(batches), total)
		return batchIDs(batches)
	}

	require.Equal(t, []string{fixture.shop.PurchaseID}, ids(CardBatchListFilter{Source: CardBatchSourceShop}))
	require.Equal(t, []string{fixture.wholesale.PurchaseID}, ids(CardBatchListFilter{Source: CardBatchSourceWholesale}))
	require.Equal(t, []string{fixture.trial.PurchaseID}, ids(CardBatchListFilter{Source: CardBatchSourceTrial}))
	require.Empty(t, ids(CardBatchListFilter{Source: CardBatchSourceDirect}))
	require.Empty(t, ids(CardBatchListFilter{Source: CardBatchSourceInApp}))
	require.Len(t, ids(CardBatchListFilter{Source: "all"}), 3)
	require.Equal(t, []string{fixture.trial.PurchaseID}, ids(CardBatchListFilter{Keyword: "停服"}), "notes match")
	require.Equal(t, []string{fixture.shop.PurchaseID}, ids(CardBatchListFilter{Keyword: fixture.shop.DisplayCode}), "display codes match")
	require.Empty(t, ids(CardBatchListFilter{Keyword: fixture.otherLine.DisplayCode}), "another line's batches never show")

	_, _, err := service.List(CardBatchListFilter{AppIDs: []string{"line-1"}, Source: "gift"})
	require.ErrorIs(t, err, ErrCardBatchFilterInvalid)
	batches, total, err := service.List(CardBatchListFilter{})
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, batches)
}

func TestCardBatchCardsListStatesAndRedeemersWithoutNumbers(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	service := NewCardBatchAdminService(fixture.db)
	shopID := fixture.shop.PurchaseID

	cards, err := service.Cards("line-1", shopID, "", identityTestNow)
	require.NoError(t, err)
	require.Len(t, cards, 3)
	states := map[string]int{}
	for index, card := range cards {
		require.Equal(t, index+1, card.Index)
		states[card.State]++
	}
	require.Equal(t, map[string]int{RedeemCodeStateUnused: 1, RedeemCodeStateRedeemed: 1, RedeemCodeStateRevoked: 1}, states)

	redeemed, err := service.Cards("line-1", shopID, RedeemCodeStateRedeemed, identityTestNow)
	require.NoError(t, err)
	require.Len(t, redeemed, 1)
	require.NotNil(t, redeemed[0].RedeemedAt)
	require.Equal(t, fixture.redeemer, redeemed[0].RedeemedBy.ID)
	require.Equal(t, "alice", *redeemed[0].RedeemedBy.UserName)
	require.NotEmpty(t, redeemed[0].RedeemedBy.EmailMasked)
	require.NotEqual(t, "alice@example.com", redeemed[0].RedeemedBy.EmailMasked)

	revoked, err := service.Cards("line-1", shopID, RedeemCodeStateRevoked, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, fixture.revokedCard, revoked[0].ID)
	require.NotNil(t, revoked[0].RevokedAt)
	require.Nil(t, revoked[0].RedeemedBy)

	_, err = service.Cards("line-1", shopID, "lost", identityTestNow)
	require.ErrorIs(t, err, ErrCardBatchFilterInvalid)
	_, err = service.Cards("line-2", shopID, "", identityTestNow)
	require.ErrorIs(t, err, ErrCardBatchNotFound)
}

func TestCardBatchLookupAndOwnership(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	service := NewCardBatchAdminService(fixture.db)
	shopID := fixture.shop.PurchaseID

	appID, err := service.AppIDOf(shopID)
	require.NoError(t, err)
	require.Equal(t, "line-1", appID)
	_, err = service.AppIDOf(fixture.empty.PurchaseID)
	require.ErrorIs(t, err, ErrCardBatchNotFound)
	_, err = service.Batch("line-2", shopID, identityTestNow)
	require.ErrorIs(t, err, ErrCardBatchNotFound)
	_, err = service.Batch("line-1", fixture.empty.PurchaseID, identityTestNow)
	require.ErrorIs(t, err, ErrCardBatchNotFound)

	cards, err := service.Cards("line-1", shopID, "", identityTestNow)
	require.NoError(t, err)
	lookup, err := service.LookupByCode([]string{"line-1"}, fixture.shopCodes[0].Code, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, RedeemCodeStateRedeemed, lookup.Card.State)
	require.Equal(t, shopID, lookup.Batch.ID)
	require.Equal(t, fixture.shop.DisplayCode, lookup.Batch.OrderNo)
	require.Equal(t, fixture.redeemer, lookup.Card.RedeemedBy.ID)
	for _, card := range cards {
		if card.ID == lookup.Card.ID {
			require.Equal(t, card.Index, lookup.Card.Index, "the lookup names the same position as the batch page")
		}
	}

	_, err = service.LookupByCode([]string{"line-2"}, fixture.shopCodes[0].Code, identityTestNow)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound, "another line's owner cannot find the card")
	_, err = service.LookupByCode([]string{"line-1"}, "not a card", identityTestNow)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)

	owned, err := service.OwnerAppIDs("owner-1")
	require.NoError(t, err)
	require.Equal(t, []string{"line-1"}, owned)
}

func TestCardBatchAgentViewsSeeOnlyTheAgentsPurchases(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	service := NewCardBatchAdminService(fixture.db)
	// The agent issues trial cards of its own; the purchase credits the agent as the seller.
	issue, err := NewTrialCardService(fixture.db).Issue(IssueTrialCardsInput{
		AppID: "line-1", ItemCode: "Days", Count: 2, AgentID: "agent-1", OperatorID: "agent-account-1", Now: identityTestNow.Add(-30 * time.Minute),
	})
	require.NoError(t, err)
	agentTrial := issue.Purchase.PurchaseID

	batches, total, err := service.List(CardBatchListFilter{AppIDs: []string{"line-1"}, AgentID: "agent-1", Now: identityTestNow})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, []string{agentTrial, fixture.wholesale.PurchaseID}, batchIDs(batches), "issued as seller and bought wholesale")
	require.Equal(t, CardBatchHandlerAgent, batches[0].HandlerKind, "the agent, not its console account, handled the issue")
	require.Equal(t, "老王", batches[0].HandlerName)
	_, total, err = service.List(CardBatchListFilter{AppIDs: []string{"line-1"}, AgentID: "agent-2", Now: identityTestNow})
	require.NoError(t, err)
	require.Zero(t, total)

	appID, err := service.AgentBatchAppID("agent-1", []string{"line-1"}, fixture.wholesale.PurchaseID)
	require.NoError(t, err)
	require.Equal(t, "line-1", appID)
	for _, batchID := range []string{fixture.shop.PurchaseID, fixture.trial.PurchaseID, fixture.empty.PurchaseID} {
		_, err = service.AgentBatchAppID("agent-1", []string{"line-1"}, batchID)
		require.ErrorIs(t, err, ErrCardBatchNotFound, "the owner's batches read as missing to the agent")
	}
	_, err = service.AgentBatchAppID("agent-1", []string{"line-2"}, fixture.wholesale.PurchaseID)
	require.ErrorIs(t, err, ErrCardBatchNotFound)

	lookup, err := service.AgentLookupByCode("agent-1", []string{"line-1"}, fixture.wholesaleCodes[0].Code, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, fixture.wholesale.PurchaseID, lookup.Batch.ID)
	_, err = service.AgentLookupByCode("agent-1", []string{"line-1"}, fixture.shopCodes[2].Code, identityTestNow)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)
	_, err = service.AgentLookupByCode("", []string{"line-1"}, fixture.wholesaleCodes[0].Code, identityTestNow)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)

	agentCounts, err := service.StateCounts([]string{"line-1"}, "agent-1", identityTestNow)
	require.NoError(t, err)
	require.Equal(t, CardBatchCounts{Total: 4, Unused: 4}, agentCounts)
	ownerCounts, err := service.StateCounts([]string{"line-1"}, "", identityTestNow)
	require.NoError(t, err)
	require.Equal(t, CardBatchCounts{Total: 9, Unused: 7, Redeemed: 1, Revoked: 1}, ownerCounts)
}

func TestRevokeCardOnlyTouchesTheBatchItBelongsTo(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	codes := NewPurchaseRedeemCodeService(fixture.db)
	shopID := fixture.shop.PurchaseID

	_, err := codes.RevokeCard("line-1", fixture.wholesale.PurchaseID, fixture.shopCodes[2].RedeemCodeID, identityTestNow)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)
	result, err := codes.RevokeCard("line-1", shopID, fixture.shopCodes[0].RedeemCodeID, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, RevokeResult{Revoked: 1, Reclaimed: 1}, *result, "a redeemed card takes back its time")
	entitlement, err := NewEntitlementService(fixture.db).Get("line-1", fixture.redeemer)
	require.NoError(t, err)
	require.True(t, entitlement.ExpiresAt.Equal(identityTestNow), "the month is deducted down to now")

	again, err := codes.RevokeCard("line-1", shopID, fixture.shopCodes[0].RedeemCodeID, identityTestNow)
	require.NoError(t, err)
	require.Zero(t, again.Revoked, "a revoked card is not revoked twice")
}
