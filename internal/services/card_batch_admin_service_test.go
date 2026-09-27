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
	db          *gorm.DB
	shopCodes   []MintedCard
	trialOrder  string
	redeemer    string
	revokedCard string
}

// setupCardBatchFixture builds one line with a shop batch (one card redeemed, one revoked), a
// wholesale batch credited to an agent, a trial batch, and an order without cards; a second line
// holds a batch the first line's owner must not see.
func setupCardBatchFixture(t *testing.T) *cardBatchFixture {
	t.Helper()
	db := setupEndUserAdminTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.OrderAuditLog{}, &models.Agent{}))
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "Line one"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "line-2", UserID: "owner-2", Name: "Line two"}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", Name: "老王", Username: "wang"}).Error)
	previous := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	t.Cleanup(func() { config.ConfigData = previous })

	agentID := "agent-1"
	orders := []models.Order{
		{OrderID: "shop-order", OrderNo: "ORD-SHOP-1", AppID: "line-1", Source: "shop", ProductName: "月卡",
			ProductType: models.ProductTypeTime, TimeValue: 30 * 24 * 60, Status: models.OrderStatusDelivered,
			CreatedAt: identityTestNow.Add(-3 * time.Hour)},
		{OrderID: "wholesale-order", OrderNo: "ORD-WHOLESALE-1", AppID: "line-1", Source: models.OrderSourceWholesale,
			ProductName: "季卡", ProductType: models.ProductTypeTime, TimeValue: 90 * 24 * 60, AgentID: &agentID,
			Status: models.OrderStatusDelivered, CreatedAt: identityTestNow.Add(-2 * time.Hour)},
		{OrderID: "no-cards", OrderNo: "ORD-EMPTY-1", AppID: "line-1", Source: "shop", ProductName: "月卡",
			Status: models.OrderStatusPending, CreatedAt: identityTestNow},
		{OrderID: "other-line-order", OrderNo: "ORD-OTHER-1", AppID: "line-2", Source: "shop", ProductName: "月卡",
			ProductType: models.ProductTypeTime, TimeValue: 30 * 24 * 60, Status: models.OrderStatusDelivered,
			CreatedAt: identityTestNow},
	}
	require.NoError(t, db.Create(&orders).Error)
	codes := NewOrderRedeemCodeService(db)
	mint := func(appID, purchaseID string, count int) []MintedCard {
		cards, err := codes.Mint(MintInput{
			AppID: appID, PurchaseID: purchaseID, Kind: models.RedeemCodeKindPaid, Count: count,
			ExpiresAt: daysAfter(identityTestNow, 90), Now: identityTestNow.Add(-time.Hour),
		})
		require.NoError(t, err)
		return cards
	}
	fixture := &cardBatchFixture{db: db, shopCodes: mint("line-1", "shop-order", 3)}
	mint("line-1", "wholesale-order", 2)
	mint("line-2", "other-line-order", 1)

	issue, err := NewTrialCardService(db).Issue(IssueTrialCardsInput{
		AppID: "line-1", ItemCode: "Days", Count: 2, Remark: "补偿停服", OperatorID: "owner-1",
		OperatorName: "Owner", OperatorType: "admin", Now: identityTestNow.Add(-time.Hour),
	})
	require.NoError(t, err)
	fixture.trialOrder = issue.Order.OrderID

	fixture.redeemer = endUserFixture(t, db, CreateEndUserInput{
		Mode: models.EndUserModeAccount, UserName: "alice", Email: "alice@example.com", Password: "Str0ng!Pass",
	}, nil)
	_, err = codes.Redeem(RedeemInput{AppID: "line-1", Code: fixture.shopCodes[0].Code, EndUserID: fixture.redeemer, Now: identityTestNow})
	require.NoError(t, err)
	fixture.revokedCard = fixture.shopCodes[1].RedeemCodeID
	_, err = codes.RevokeCard("line-1", "shop-order", fixture.revokedCard, identityTestNow)
	require.NoError(t, err)
	return fixture
}

func TestCardBatchListCountsCardsByStateAndNamesHandlers(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	service := NewCardBatchAdminService(fixture.db)

	batches, total, err := service.List(CardBatchListFilter{AppIDs: []string{"line-1"}, Now: identityTestNow})
	require.NoError(t, err)
	require.EqualValues(t, 3, total, "the order without cards is not a batch")
	require.Equal(t, []string{fixture.trialOrder, "wholesale-order", "shop-order"},
		[]string{batches[0].ID, batches[1].ID, batches[2].ID}, "newest first")

	trial, wholesale, shop := batches[0], batches[1], batches[2]
	require.Equal(t, CardBatchSourceTrial, trial.Source)
	require.Equal(t, models.RedeemCodeKindTrial, trial.Kind)
	require.Equal(t, CardBatchHandlerOperator, trial.HandlerKind)
	require.Equal(t, "Owner", trial.HandlerName)
	require.Equal(t, "补偿停服", trial.Remark)
	require.Equal(t, &CardBatchGrant{Kind: GrantTime, Tier: models.TimeTierDays, Minutes: 24 * 60}, trial.Grant)
	require.Equal(t, CardBatchCounts{Total: 2, Unused: 2}, trial.Counts)
	require.True(t, trial.ExpiresAt.Equal(identityTestNow.Add(-time.Hour).Add(config.GetRedeemTTL(true))))

	require.Equal(t, CardBatchSourceWholesale, wholesale.Source)
	require.Equal(t, CardBatchHandlerAgent, wholesale.HandlerKind)
	require.Equal(t, "老王", wholesale.HandlerName)
	require.Equal(t, models.TimeTierSeason, wholesale.Grant.Tier)

	require.Equal(t, CardBatchSourceShop, shop.Source)
	require.Equal(t, models.RedeemCodeKindPaid, shop.Kind)
	require.Empty(t, shop.HandlerKind, "a shop buyer is anonymous")
	require.Equal(t, CardBatchCounts{Total: 3, Unused: 1, Redeemed: 1, Revoked: 1}, shop.Counts)
	require.Equal(t, int64(30*24*60), shop.Grant.Minutes)

	// Once the trial deadline passes its unredeemed cards count as expired.
	later, _, err := service.List(CardBatchListFilter{AppIDs: []string{"line-1"}, Source: CardBatchSourceTrial, Now: identityTestNow.Add(8 * 24 * time.Hour)})
	require.NoError(t, err)
	require.Equal(t, CardBatchCounts{Total: 2, Expired: 2}, later[0].Counts)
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
		found := []string{}
		for _, batch := range batches {
			found = append(found, batch.ID)
		}
		return found
	}

	require.Equal(t, []string{"shop-order"}, ids(CardBatchListFilter{Source: CardBatchSourceShop}))
	require.Equal(t, []string{"wholesale-order"}, ids(CardBatchListFilter{Source: CardBatchSourceWholesale}))
	require.Equal(t, []string{fixture.trialOrder}, ids(CardBatchListFilter{Source: CardBatchSourceTrial}))
	require.Equal(t, []string{fixture.trialOrder}, ids(CardBatchListFilter{Keyword: "停服"}), "remarks match")
	require.Equal(t, []string{"shop-order"}, ids(CardBatchListFilter{Keyword: "SHOP-1"}), "order numbers match")
	require.Empty(t, ids(CardBatchListFilter{Keyword: "OTHER"}), "another line's batches never show")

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

	cards, err := service.Cards("line-1", "shop-order", "", identityTestNow)
	require.NoError(t, err)
	require.Len(t, cards, 3)
	states := map[string]int{}
	for index, card := range cards {
		require.Equal(t, index+1, card.Index)
		states[card.State]++
	}
	require.Equal(t, map[string]int{RedeemCodeStateUnused: 1, RedeemCodeStateRedeemed: 1, RedeemCodeStateRevoked: 1}, states)

	redeemed, err := service.Cards("line-1", "shop-order", RedeemCodeStateRedeemed, identityTestNow)
	require.NoError(t, err)
	require.Len(t, redeemed, 1)
	require.NotNil(t, redeemed[0].RedeemedAt)
	require.Equal(t, fixture.redeemer, redeemed[0].RedeemedBy.ID)
	require.Equal(t, "alice", *redeemed[0].RedeemedBy.UserName)
	require.NotEmpty(t, redeemed[0].RedeemedBy.EmailMasked)
	require.NotEqual(t, "alice@example.com", redeemed[0].RedeemedBy.EmailMasked)

	revoked, err := service.Cards("line-1", "shop-order", RedeemCodeStateRevoked, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, fixture.revokedCard, revoked[0].ID)
	require.NotNil(t, revoked[0].RevokedAt)
	require.Nil(t, revoked[0].RedeemedBy)

	_, err = service.Cards("line-1", "shop-order", "lost", identityTestNow)
	require.ErrorIs(t, err, ErrCardBatchFilterInvalid)
	_, err = service.Cards("line-2", "shop-order", "", identityTestNow)
	require.ErrorIs(t, err, ErrCardBatchNotFound)
}

func TestCardBatchLookupAndOwnership(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	service := NewCardBatchAdminService(fixture.db)

	appID, err := service.AppIDOf("shop-order")
	require.NoError(t, err)
	require.Equal(t, "line-1", appID)
	_, err = service.AppIDOf("no-cards")
	require.ErrorIs(t, err, ErrCardBatchNotFound)
	_, err = service.Batch("line-2", "shop-order", identityTestNow)
	require.ErrorIs(t, err, ErrCardBatchNotFound)
	_, err = service.Batch("line-1", "no-cards", identityTestNow)
	require.ErrorIs(t, err, ErrCardBatchNotFound)

	cards, err := service.Cards("line-1", "shop-order", "", identityTestNow)
	require.NoError(t, err)
	lookup, err := service.LookupByCode([]string{"line-1"}, fixture.shopCodes[0].Code, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, RedeemCodeStateRedeemed, lookup.Card.State)
	require.Equal(t, "shop-order", lookup.Batch.ID)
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

func TestRevokeCardOnlyTouchesTheBatchItBelongsTo(t *testing.T) {
	fixture := setupCardBatchFixture(t)
	codes := NewOrderRedeemCodeService(fixture.db)

	_, err := codes.RevokeCard("line-1", "wholesale-order", fixture.shopCodes[2].RedeemCodeID, identityTestNow)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)
	result, err := codes.RevokeCard("line-1", "shop-order", fixture.shopCodes[0].RedeemCodeID, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, RevokeResult{Revoked: 1, Reclaimed: 1}, *result, "a redeemed card takes back its time")
	entitlement, err := NewEntitlementService(fixture.db).Get("line-1", fixture.redeemer)
	require.NoError(t, err)
	require.True(t, entitlement.ExpiresAt.Equal(identityTestNow), "the month is deducted down to now")

	again, err := codes.RevokeCard("line-1", "shop-order", fixture.shopCodes[0].RedeemCodeID, identityTestNow)
	require.NoError(t, err)
	require.Zero(t, again.Revoked, "a revoked card is not revoked twice")
}
