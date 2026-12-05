package services

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var errUnknownPurchase = errors.New("unknown purchase")

// stubGrantResolver answers from a fixed table of purchases.
type stubGrantResolver map[string]Grant

func (r stubGrantResolver) GrantFor(_ context.Context, purchaseID string) (Grant, error) {
	grant, ok := r[purchaseID]
	if !ok {
		return Grant{}, errUnknownPurchase
	}
	return grant, nil
}

var cardCodePattern = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{5}(-[0-9A-HJKMNP-TV-Z]{5}){3}$`)

func newRedeemTestService(db *gorm.DB) *RedeemCodeService {
	return NewRedeemCodeService(stubGrantResolver{
		"p-month":  monthGrant,
		"p-coins":  coinGrant(500),
		"p-freeze": freezeGrant(7),
		"p-trial":  weekGrant,
	}, db)
}

func mintOne(t *testing.T, service *RedeemCodeService, purchaseID, kind string) MintedCard {
	t.Helper()
	cards, err := service.Mint(MintInput{
		AppID: "line-1", PurchaseID: purchaseID, Kind: kind, Count: 1, ExpiresAt: daysAfter(identityTestNow, 90), Now: identityTestNow,
	})
	require.NoError(t, err)
	require.Len(t, cards, 1)
	return cards[0]
}

func TestMintStoresOnlyTheCodeHash(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	cards, err := service.Mint(MintInput{
		AppID: "line-1", PurchaseID: "p-month", Kind: models.RedeemCodeKindPaid, Count: 3, ExpiresAt: daysAfter(identityTestNow, 90), Now: identityTestNow,
	})
	require.NoError(t, err)
	require.Len(t, cards, 3)
	seen := map[string]bool{}
	for _, card := range cards {
		require.Regexp(t, cardCodePattern, card.Code)
		require.False(t, seen[card.Code], "card numbers are distinct")
		seen[card.Code] = true

		var stored models.RedeemCode
		require.NoError(t, db.Where("redeem_code_id = ?", card.RedeemCodeID).Take(&stored).Error)
		hash, err := kit.HashCardCode(card.Code)
		require.NoError(t, err)
		require.Equal(t, hash, stored.CodeHash)
		require.NotContains(t, stored.CodeHash, strings.ReplaceAll(card.Code, "-", ""))
		require.Equal(t, "p-month", stored.PurchaseID)
		require.Nil(t, stored.RedeemedAt)

		derived, err := kit.DeriveCardCode(card.RedeemCodeID)
		require.NoError(t, err)
		require.Equal(t, card.Code, derived, "an order page can derive the number again")
	}
	_, err = service.FindInPurchase("line-2", "p-month", cards[0].RedeemCodeID)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)
}

func TestMintRejectsBadRequests(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	valid := MintInput{AppID: "line-1", PurchaseID: "p-month", Kind: models.RedeemCodeKindPaid, Count: 1, ExpiresAt: daysAfter(identityTestNow, 1), Now: identityTestNow}
	for name, edit := range map[string]func(*MintInput){
		"no line":        func(in *MintInput) { in.AppID = " " },
		"no purchase":    func(in *MintInput) { in.PurchaseID = "" },
		"unknown kind":   func(in *MintInput) { in.Kind = "gift" },
		"zero cards":     func(in *MintInput) { in.Count = 0 },
		"too many cards": func(in *MintInput) { in.Count = maxMintCount + 1 },
		"no deadline":    func(in *MintInput) { in.ExpiresAt = time.Time{} },
		"past deadline":  func(in *MintInput) { in.ExpiresAt = identityTestNow },
	} {
		input := valid
		edit(&input)
		_, err := service.Mint(input)
		require.ErrorIs(t, err, ErrMintInvalid, name)
	}
	var count int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestRedeemGrantsOnceAndOnlyOnce(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	card := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	alice := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	bob := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	typed := strings.NewReplacer("-", " ", "0", "O").Replace(strings.ToLower(card.Code))
	result, err := service.Redeem(RedeemInput{AppID: "line-1", Code: typed, EndUserID: alice, Now: identityTestNow})
	require.NoError(t, err)
	require.Equal(t, monthGrant, result.Grant)
	require.Equal(t, alice, *result.Card.RedeemedByEndUserID)
	requireSameTime(t, daysAfter(identityTestNow, 30), result.Entitlement.ExpiresAt)
	require.False(t, result.Entitlement.TrialGrant)

	var stored models.RedeemCode
	require.NoError(t, db.Where("redeem_code_id = ?", card.RedeemCodeID).Take(&stored).Error)
	require.Equal(t, alice, *stored.RedeemedByEndUserID)
	requireSameTime(t, identityTestNow, stored.RedeemedAt)

	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: bob, Now: identityTestNow})
	require.ErrorIs(t, err, ErrRedeemCodeRedeemed)
	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: alice, Now: identityTestNow})
	require.ErrorIs(t, err, ErrRedeemCodeRedeemed)
	require.NoError(t, db.Where("redeem_code_id = ?", card.RedeemCodeID).Take(&stored).Error)
	require.Equal(t, RedeemCodeStateRedeemed, RedeemCodeState(&stored, identityTestNow))

	entitlement, err := NewEntitlementService(db).Get("line-1", bob)
	require.NoError(t, err)
	require.Nil(t, entitlement.ExpiresAt)
}

func TestRedeemRefusesCardsThatCannotBeSpent(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	for _, code := range []string{"", "not a card", testCardCode(t, "never-minted")} {
		_, err := service.Redeem(RedeemInput{AppID: "line-1", Code: code, EndUserID: user, Now: identityTestNow})
		require.ErrorIs(t, err, ErrRedeemCodeNotFound, code)
	}

	card := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	_, err := service.Redeem(RedeemInput{AppID: "line-2", Code: card.Code, EndUserID: user, Now: identityTestNow})
	require.ErrorIs(t, err, ErrRedeemCodeNotFound, "a card only works on its own line")
	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: user, Now: daysAfter(identityTestNow, 90)})
	require.ErrorIs(t, err, ErrRedeemCodeExpired)

	revoked := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	_, err = service.RevokeByCode("line-1", revoked.Code, identityTestNow)
	require.NoError(t, err)
	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: revoked.Code, EndUserID: user, Now: identityTestNow})
	require.ErrorIs(t, err, ErrRedeemCodeRevoked)

	orphan := mintOne(t, service, "p-unknown", models.RedeemCodeKindPaid)
	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: orphan.Code, EndUserID: user, Now: identityTestNow})
	require.ErrorIs(t, err, errUnknownPurchase)

	stranger := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: stranger.Code, EndUserID: "nobody", Now: identityTestNow})
	require.ErrorIs(t, err, ErrEntitlementNotFound)
	requireCardUnspent(t, db, stranger.RedeemCodeID)
}

func requireCardUnspent(t *testing.T, db *gorm.DB, redeemCodeID string) {
	t.Helper()
	var stored models.RedeemCode
	require.NoError(t, db.Where("redeem_code_id = ?", redeemCodeID).Take(&stored).Error)
	require.Nil(t, stored.RedeemedAt, "a failed grant must not spend the card")
	require.Nil(t, stored.RedeemedByEndUserID)
}

func TestRedeemFreezeCardThatCannotApplyStaysUnspent(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	card := mintOne(t, service, "p-freeze", models.RedeemCodeKindPaid)

	_, err := service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: user, Now: identityTestNow})
	require.ErrorIs(t, err, ErrFreezeNotApplicable)
	requireCardUnspent(t, db, card.RedeemCodeID)

	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: mintOne(t, service, "p-month", models.RedeemCodeKindPaid).Code, EndUserID: user, Now: identityTestNow})
	require.NoError(t, err)
	result, err := service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: user, Now: identityTestNow})
	require.NoError(t, err)
	requireSameTime(t, daysAfter(identityTestNow, 7), result.Entitlement.FreezeUntil)
}

func TestRedeemTrialCardMarksTheEntitlement(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	card := mintOne(t, service, "p-trial", models.RedeemCodeKindTrial)

	result, err := service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: user, Now: identityTestNow})
	require.NoError(t, err)
	require.True(t, result.Grant.Trial)
	require.True(t, result.Entitlement.TrialGrant)
}

func TestRevokeTakesBackWhatRedeemedCardsGranted(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	entitlements := NewEntitlementService(db)
	cards, err := service.Mint(MintInput{
		AppID: "line-1", PurchaseID: "p-coins", Kind: models.RedeemCodeKindPaid, Count: 3, ExpiresAt: daysAfter(identityTestNow, 90), Now: identityTestNow,
	})
	require.NoError(t, err)
	spender := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	saver := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	for i, user := range []string{spender, saver} {
		_, err := service.Redeem(RedeemInput{AppID: "line-1", Code: cards[i].Code, EndUserID: user, Now: identityTestNow})
		require.NoError(t, err)
	}
	_, err = entitlements.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: spender, OpID: "op-1", Amount: 300})
	require.NoError(t, err)
	_, err = entitlements.ApplyGrant("line-1", saver, coinGrant(100), identityTestNow)
	require.NoError(t, err)

	result, err := service.RevokeBatch("line-1", "p-coins", daysAfter(identityTestNow, 1))
	require.NoError(t, err)
	require.Equal(t, RevokeResult{Revoked: 3, Reclaimed: 2}, *result)
	spent, err := entitlements.Get("line-1", spender)
	require.NoError(t, err)
	require.Zero(t, spent.CoinBalance, "reclaiming clamps at zero")
	saved, err := entitlements.Get("line-1", saver)
	require.NoError(t, err)
	require.EqualValues(t, 100, saved.CoinBalance, "coins from elsewhere stay")

	var revoked int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Where("revoked_at IS NOT NULL").Count(&revoked).Error)
	require.EqualValues(t, 3, revoked)

	result, err = service.RevokeBatch("line-1", "p-coins", daysAfter(identityTestNow, 2))
	require.NoError(t, err)
	require.Equal(t, RevokeResult{}, *result, "revoking twice takes nothing twice")
	result, err = service.RevokeByCode("line-1", cards[0].Code, daysAfter(identityTestNow, 2))
	require.NoError(t, err)
	require.Equal(t, RevokeResult{}, *result)
	_, err = service.RevokeByCode("line-1", "garbage", identityTestNow)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)
}

func TestRevokeSkipsIdentitiesThatNoLongerExist(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	card := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	_, err := service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: user, Now: identityTestNow})
	require.NoError(t, err)
	require.NoError(t, db.Where("end_user_id = ?", user).Delete(&models.Entitlement{}).Error)

	result, err := service.RevokeByCode("line-1", card.Code, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, RevokeResult{Revoked: 1}, *result)
}

func TestRedeemHoldsUnderConcurrency(t *testing.T) {
	db := openConcurrentIdentityTestDB(t)
	service := newRedeemTestService(db)
	card := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	users := make([]string, 8)
	for i := range users {
		users[i] = newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	}

	outcomes := runConcurrently(len(users), func(i int) error {
		_, err := service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: users[i], Now: identityTestNow})
		return err
	})
	require.Equal(t, 1, outcomes[nil])
	require.Equal(t, len(users)-1, outcomes[ErrRedeemCodeRedeemed])

	var granted int64
	require.NoError(t, db.Model(&models.Entitlement{}).Where("expires_at IS NOT NULL").Count(&granted).Error)
	require.EqualValues(t, 1, granted, "exactly one identity got the time")
}

func TestRedeemCodeStateAndLiveCodesFollowTheCard(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	live := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	redeemed := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	revoked := mintOne(t, service, "p-coins", models.RedeemCodeKindPaid)
	_, err := service.Redeem(RedeemInput{AppID: "line-1", Code: redeemed.Code, EndUserID: user, Now: identityTestNow})
	require.NoError(t, err)
	_, err = service.RevokeByCode("line-1", revoked.Code, identityTestNow)
	require.NoError(t, err)

	for id, want := range map[string]string{
		live.RedeemCodeID: RedeemCodeStateUnused, redeemed.RedeemCodeID: RedeemCodeStateRedeemed, revoked.RedeemCodeID: RedeemCodeStateRevoked,
	} {
		card, err := service.Get(id)
		require.NoError(t, err)
		require.Equal(t, want, RedeemCodeState(card, identityTestNow))
	}
	card, err := service.FindInPurchase("line-1", "p-month", live.RedeemCodeID)
	require.NoError(t, err)
	require.Equal(t, RedeemCodeStateExpired, RedeemCodeState(card, daysAfter(identityTestNow, 90)))
	_, err = service.FindInPurchase("line-1", "p-coins", live.RedeemCodeID)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound, "a card is only found under its own order")
	_, err = service.Get("missing")
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)

	codes, err := service.LiveCodesByPurchase("line-1", []string{"p-month", "p-coins"}, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, map[string][]string{"p-month": {live.Code}}, codes)
	codes, err = service.LiveCodesByPurchase("line-2", []string{"p-month"}, identityTestNow)
	require.NoError(t, err)
	require.Empty(t, codes)
}

func TestRevokeUnredeemedCardsNeedsNoGrant(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	orphan := mintOne(t, service, "p-unknown", models.RedeemCodeKindPaid)

	result, err := service.RevokeBatch("line-1", "p-unknown", identityTestNow)
	require.NoError(t, err, "nothing was redeemed, so there is nothing to take back")
	require.Equal(t, RevokeResult{Revoked: 1}, *result)
	stored, err := service.FindInPurchase("line-1", "p-unknown", orphan.RedeemCodeID)
	require.NoError(t, err)
	require.Equal(t, RedeemCodeStateRevoked, RedeemCodeState(stored, identityTestNow))
}

func TestAnEditionCardTakesItsEditionAndAPermanentHolderKeepsItUnspent(t *testing.T) {
	db, _, user := setupEditionLine(t)
	service := NewRedeemCodeService(stubGrantResolver{
		"p-pro-month": editionGrant(monthGrant, "ed-pro"),
		"p-life":      lifeGrant,
	}, db)

	result, err := service.Redeem(RedeemInput{AppID: "line-1", Code: mintOne(t, service, "p-pro-month", models.RedeemCodeKindPaid).Code, EndUserID: user, Now: identityTestNow})
	require.NoError(t, err)
	requireEdition(t, "ed-pro", &result.Entitlement)

	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: mintOne(t, service, "p-life", models.RedeemCodeKindPaid).Code, EndUserID: user, Now: identityTestNow})
	require.ErrorIs(t, err, ErrEditionNotApplicable, "main-line permanent time cannot replace a running higher edition")

	card := mintOne(t, service, "p-pro-month", models.RedeemCodeKindPaid)
	require.NoError(t, db.Model(&models.Entitlement{}).Where("end_user_id = ?", user).Update("active_tier", models.TimeTierLife).Error)
	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: user, Now: identityTestNow})
	require.ErrorIs(t, err, ErrEditionNotApplicable)
	requireCardUnspent(t, db, card.RedeemCodeID)
}

func recordUpdateLocks(t *testing.T, db *gorm.DB) func() []string {
	t.Helper()
	var mu sync.Mutex
	var locked []string
	name := "test:record_update_locks:" + t.Name()
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(name, func(tx *gorm.DB) {
		if c, ok := tx.Statement.Clauses["FOR"]; ok {
			if lock, ok := c.Expression.(clause.Locking); ok && strings.EqualFold(lock.Strength, "UPDATE") {
				table := tx.Statement.Table
				if table == "" && tx.Statement.Schema != nil {
					table = tx.Statement.Schema.Table
				}
				mu.Lock()
				locked = append(locked, table)
				mu.Unlock()
			}
		}
	}))
	t.Cleanup(func() { _ = db.Callback().Query().Remove(name) })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), locked...)
	}
}

func TestRevokeCardsLocksRowAndReclaimsRedemptionCommittedBeforeRevokeUpdate(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewRedeemCodeService(stubGrantResolver{"p-life": lifeGrant}, db)
	user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	card := mintOne(t, service, "p-life", models.RedeemCodeKindPaid)
	locks := recordUpdateLocks(t, db)

	// Simulate a concurrent redemption committing right before revokeCardsInTx updates revoked_at:
	// the initial read observed redeemed_by_end_user_id == NULL, then the redemption lands before
	// the revoke update executes. Re-reading after the write lock must still reclaim the grant.
	injected := false
	hookName := "test:inject_concurrent_redemption"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(hookName, func(tx *gorm.DB) {
		if injected || tx.Statement.Table != (models.RedeemCode{}).TableName() {
			return
		}
		injected = true
		sub := tx.Session(&gorm.Session{NewDB: true})
		require.NoError(t, sub.Exec(
			"UPDATE redeem_codes SET redeemed_by_end_user_id = ?, redeemed_at = ? WHERE redeem_code_id = ?",
			user, identityTestNow, card.RedeemCodeID,
		).Error)
		_, err := applyGrantInTx(sub, "line-1", user, lifeGrant, identityTestNow)
		require.NoError(t, err)
	}))
	t.Cleanup(func() { _ = db.Callback().Update().Remove(hookName) })

	result, err := service.RevokeCard("line-1", "p-life", card.RedeemCodeID, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, RevokeResult{Revoked: 1, Reclaimed: 1}, *result)
	require.Contains(t, locks(), (models.RedeemCode{}).TableName())

	entitlement, err := NewEntitlementService(db).Get("line-1", user)
	require.NoError(t, err)
	require.Empty(t, entitlement.ActiveTier, "permanent tier granted right before revoke must be reclaimed")
}

func TestConcurrentRedeemAndRevokeNeverLeaveRevokedCardWithActiveEntitlement(t *testing.T) {
	db := openConcurrentIdentityTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	service := NewRedeemCodeService(stubGrantResolver{"p-month": monthGrant}, db)

	for range 12 {
		user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
		card := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = service.Redeem(RedeemInput{AppID: "line-1", Code: card.Code, EndUserID: user, Now: identityTestNow})
		}()
		go func() {
			defer wg.Done()
			_, _ = service.RevokeCard("line-1", "p-month", card.RedeemCodeID, identityTestNow)
		}()
		wg.Wait()

		stored, err := service.Get(card.RedeemCodeID)
		require.NoError(t, err)
		require.NotNil(t, stored.RevokedAt)
		entitlement, err := NewEntitlementService(db).Get("line-1", user)
		require.NoError(t, err)
		require.False(t, EntitlementTimeActive(entitlement, identityTestNow),
			"a revoked card must never leave an active entitlement behind")
	}
}