package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupTrialCardTestDB(t *testing.T, db *gorm.DB, trialCap int) *TrialCardService {
	t.Helper()
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Purchase{}))
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "Line"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "coin-line", UserID: "owner-1", Name: "Coin line", BillingMode: models.BillingModePoints}).Error)
	previous := config.ConfigData
	cfg := config.DefaultConfig()
	cfg.CardIssue.TrialCap = trialCap
	config.ConfigData = cfg
	t.Cleanup(func() { config.ConfigData = previous })
	return NewTrialCardService(db)
}

func TestIssueTrialCardsBatchesThemUnderAZeroAmountPurchase(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := setupTrialCardTestDB(t, db, 10)

	issue, err := service.Issue(IssueTrialCardsInput{
		AppID: "line-1", ItemCode: " Mont ", Count: 3, Remark: "compensation for the outage",
		OperatorID: "owner-1", Now: identityTestNow,
	})
	require.NoError(t, err)
	require.Len(t, issue.Cards, 3)

	var purchase models.Purchase
	require.NoError(t, db.Where("purchase_id = ?", issue.Purchase.PurchaseID).Take(&purchase).Error)
	require.Regexp(t, `^pu[1-9A-HJ-NP-Za-km-z]{16}$`, purchase.PurchaseID)
	require.Equal(t, kit.DisplayCodeOf(purchase.PurchaseID), purchase.DisplayCode)
	require.Equal(t, "line-1", purchase.AppID)
	require.Equal(t, models.PurchaseChannelIssue, purchase.Channel)
	require.Equal(t, models.ItemTypeTime, purchase.ItemType)
	require.Equal(t, models.TimeTierMonth, purchase.ItemCode, "the item code is stored trimmed")
	require.EqualValues(t, 3, purchase.Quantity)
	require.Zero(t, purchase.AmountMinor)
	require.Equal(t, models.CurrencyCNY, purchase.Currency)
	require.Empty(t, purchase.PayChannel, "a trial issue never goes through payment")
	require.Nil(t, purchase.PlatformTxnID)
	require.Equal(t, models.PurchaseStatusFulfilled, purchase.Status)
	require.NotNil(t, purchase.FulfilledAt)
	require.True(t, identityTestNow.Equal(*purchase.FulfilledAt))
	require.True(t, identityTestNow.Equal(purchase.PurchasedAt))
	require.Equal(t, "compensation for the outage", purchase.Note)
	require.Equal(t, "owner-1", purchase.CreatedBy)
	require.Nil(t, purchase.SoldByAgentID)
	require.Nil(t, purchase.BuyerAgentID)
	require.Equal(t, purchase.PurchaseID, issue.Purchase.PurchaseID)
	grant, err := NewPurchaseGrantResolver(db).GrantFor(context.Background(), purchase.PurchaseID)
	require.NoError(t, err)
	require.Equal(t, monthGrant, grant)

	var cards []models.RedeemCode
	require.NoError(t, db.Where("purchase_id = ?", purchase.PurchaseID).Find(&cards).Error)
	require.Len(t, cards, 3)
	for _, card := range cards {
		require.Equal(t, models.RedeemCodeKindTrial, card.Kind)
		require.True(t, identityTestNow.Add(config.GetRedeemTTL(true)).Equal(card.ExpiresAt))
	}
	for _, minted := range issue.Cards {
		hash, err := kit.HashCardCode(minted.Code)
		require.NoError(t, err)
		var count int64
		require.NoError(t, db.Model(&models.RedeemCode{}).Where("code_hash = ?", hash).Count(&count).Error)
		require.EqualValues(t, 1, count)
	}
}

func TestIssueTrialCardsKeepsWhatEachItemCodeGrants(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := setupTrialCardTestDB(t, db, 10)
	resolver := NewPurchaseGrantResolver(db)
	for code, want := range map[string]Grant{
		"Days":         {Kind: GrantTime, Tier: models.TimeTierDays, Seconds: day},
		"Time-Cstm:90": {Kind: GrantTime, Tier: models.TimeTierCustom, Seconds: 90 * 60},
		"Coin-Cstm:50": {Kind: GrantCoin, Tier: coinTierCustom, Coins: 50},
	} {
		line := "line-1"
		if want.Kind == GrantCoin {
			line = "coin-line"
		}
		issue, err := service.Issue(IssueTrialCardsInput{AppID: line, ItemCode: code, Count: 1, AgentID: "agent-7", OperatorID: "agent-user-7", Now: identityTestNow})
		require.NoError(t, err, code)
		var purchase models.Purchase
		require.NoError(t, db.Where("purchase_id = ?", issue.Purchase.PurchaseID).Take(&purchase).Error, code)
		require.NotNil(t, purchase.SoldByAgentID, code)
		require.Equal(t, "agent-7", *purchase.SoldByAgentID, "an agent's issue is credited to them")
		require.Nil(t, purchase.BuyerAgentID, code)
		require.Equal(t, "agent-user-7", purchase.CreatedBy, code)
		require.Equal(t, code, purchase.ItemCode)
		wantType := models.ItemTypeTime
		if want.Kind == GrantCoin {
			wantType = models.ItemTypeCoin
		}
		require.Equal(t, wantType, purchase.ItemType, code)
		grant, err := resolver.GrantFor(context.Background(), purchase.PurchaseID)
		require.NoError(t, err, code)
		require.Equal(t, want, grant, code)
	}
}

func TestIssueTrialCardsStaysUnderTheCap(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := setupTrialCardTestDB(t, db, 5)
	issue := func(count int) (*TrialCardIssue, error) {
		return service.Issue(IssueTrialCardsInput{AppID: "line-1", ItemCode: "Days", Count: count, Now: identityTestNow})
	}

	first, err := issue(3)
	require.NoError(t, err)
	_, err = issue(3)
	require.ErrorIs(t, err, ErrTrialCapReached)
	var purchases int64
	require.NoError(t, db.Model(&models.Purchase{}).Count(&purchases).Error)
	require.EqualValues(t, 1, purchases, "a refused issue leaves no purchase behind")

	// Revoked cards are no longer out there, so they free their place.
	_, err = NewPurchaseRedeemCodeService(db).RevokeByCode("line-1", first.Cards[0].Code, identityTestNow)
	require.NoError(t, err)
	_, err = issue(3)
	require.NoError(t, err)
	allowance, err := service.Allowance("line-1", identityTestNow)
	require.NoError(t, err)
	require.Equal(t, TrialCardAllowance{Live: 5, Cards: 5, Cap: 5, GrantKind: GrantTime}, *allowance)
	coinAllowance, err := service.Allowance("coin-line", identityTestNow)
	require.NoError(t, err)
	require.Equal(t, GrantCoin, coinAllowance.GrantKind, "a coin line's trial cards grant coins")

	// So are cards past their deadline; paid cards never count.
	later := identityTestNow.Add(config.GetRedeemTTL(true))
	allowance, err = service.Allowance("line-1", later)
	require.NoError(t, err)
	require.Zero(t, allowance.Live)
	_, err = mintRedeemCodesInTx(db, MintInput{AppID: "line-1", PurchaseID: "paid", Kind: models.RedeemCodeKindPaid, Count: 5, ExpiresAt: later.Add(24 * time.Hour), Now: later})
	require.NoError(t, err)
	_, err = service.Issue(IssueTrialCardsInput{AppID: "line-1", ItemCode: "Days", Count: 5, Now: later})
	require.NoError(t, err)
}

func TestIssueTrialCardsRejectsBadRequests(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := setupTrialCardTestDB(t, db, 10)
	valid := IssueTrialCardsInput{AppID: "line-1", ItemCode: "Days", Count: 1, Now: identityTestNow}
	for name, edit := range map[string]func(*IssueTrialCardsInput){
		"unknown item code":     func(in *IssueTrialCardsInput) { in.ItemCode = "Fortnight" },
		"rebind codes":          func(in *IssueTrialCardsInput) { in.ItemCode = "ReBind:2" },
		"no cards":              func(in *IssueTrialCardsInput) { in.Count = 0 },
		"too many cards":        func(in *IssueTrialCardsInput) { in.Count = maxMintCount + 1 },
		"no line":               func(in *IssueTrialCardsInput) { in.AppID = " " },
		"unknown line":          func(in *IssueTrialCardsInput) { in.AppID = "line-9" },
		"overlong remark":       func(in *IssueTrialCardsInput) { in.Remark = strings.Repeat("备", maxTrialRemarkLength+1) },
		"permanent time":        func(in *IssueTrialCardsInput) { in.ItemCode = "Life" },
		"coins on a timed line": func(in *IssueTrialCardsInput) { in.ItemCode = "Coin-Cstm:100" },
		"time on a coin line":   func(in *IssueTrialCardsInput) { in.AppID = "coin-line" },
	} {
		input := valid
		edit(&input)
		_, err := service.Issue(input)
		require.ErrorIs(t, err, ErrTrialIssueInvalid, name)
		switch name {
		case "permanent time":
			require.ErrorIs(t, err, ErrTrialPermanent)
		case "coins on a timed line", "time on a coin line":
			require.ErrorIs(t, err, ErrTrialGrantMismatch)
		}
	}
	var purchases, cards int64
	require.NoError(t, db.Model(&models.Purchase{}).Count(&purchases).Error)
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cards).Error)
	require.Zero(t, purchases)
	require.Zero(t, cards)
}

func TestIssueTrialCardsHoldsTheCapUnderConcurrency(t *testing.T) {
	db := openConcurrentIdentityTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	// Production SQLite runs on one connection; MySQL and PostgreSQL lock the line row instead.
	sqlDB.SetMaxOpenConns(1)
	service := setupTrialCardTestDB(t, db, 5)

	outcomes := runConcurrently(8, func(int) error {
		_, err := service.Issue(IssueTrialCardsInput{AppID: "line-1", ItemCode: "Days", Count: 1, Now: identityTestNow})
		return err
	})
	require.Equal(t, 5, outcomes[nil])
	var capped int
	for err, count := range outcomes {
		if err != nil {
			require.ErrorIs(t, err, ErrTrialCapReached)
			capped += count
		}
	}
	require.Equal(t, 3, capped)
	allowance, err := service.Allowance("line-1", identityTestNow)
	require.NoError(t, err)
	require.EqualValues(t, 5, allowance.Live)
}

func TestIssueTrialCardsEnforcesCustomDurationAndCoinUpperBounds(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := setupTrialCardTestDB(t, db, 10)

	// Exceeding bounds must be rejected before minting.
	_, err := service.Issue(IssueTrialCardsInput{AppID: "line-1", ItemCode: "Time-Cstm:5256001", Count: 1, Now: identityTestNow})
	require.ErrorIs(t, err, ErrTrialIssueInvalid)
	_, err = service.Issue(IssueTrialCardsInput{AppID: "line-1", ItemCode: "Time-Cstm:153722868", Count: 1, Now: identityTestNow})
	require.ErrorIs(t, err, ErrTrialIssueInvalid)
	_, err = service.Issue(IssueTrialCardsInput{AppID: "coin-line", ItemCode: "Coin-Cstm:1000000001", Count: 1, Now: identityTestNow})
	require.ErrorIs(t, err, ErrTrialIssueInvalid)

	// Exact upper bounds are accepted.
	_, err = service.Issue(IssueTrialCardsInput{AppID: "line-1", ItemCode: "Time-Cstm:5256000", Count: 1, Now: identityTestNow})
	require.NoError(t, err)
	_, err = service.Issue(IssueTrialCardsInput{AppID: "coin-line", ItemCode: "Coin-Cstm:1000000000", Count: 1, Now: identityTestNow})
	require.NoError(t, err)
}
