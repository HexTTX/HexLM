package services

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var (
	monthGrant = Grant{Kind: GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * day}
	weekGrant  = Grant{Kind: GrantTime, Tier: models.TimeTierWeek, Seconds: 7 * day}
	lifeGrant  = Grant{Kind: GrantTime, Tier: models.TimeTierLife, Permanent: true}
)

func coinGrant(coins int64) Grant { return Grant{Kind: GrantCoin, Tier: "Gold", Coins: coins} }

func freezeGrant(days int64) Grant { return Grant{Kind: GrantFreeze, Seconds: days * day} }

func daysAfter(base time.Time, days int) time.Time {
	return base.Add(time.Duration(days) * 24 * time.Hour)
}

func requireSameTime(t *testing.T, want time.Time, got *time.Time) {
	t.Helper()
	require.NotNil(t, got)
	require.True(t, want.Equal(*got), "want %s, got %s", want, *got)
}

func TestApplyGrantAddsTimeFromTheLaterOfNowAndExpiry(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	entitlement, err := service.ApplyGrant("line-1", id, monthGrant, identityTestNow)
	require.NoError(t, err)
	requireSameTime(t, daysAfter(identityTestNow, 30), entitlement.ExpiresAt)
	require.Equal(t, models.TimeTierMonth, entitlement.ActiveTier)
	require.EqualValues(t, 1, entitlement.Revision)
	require.True(t, EntitlementTimeActive(entitlement, identityTestNow))

	// Time still running stacks onto the expiry, and a lower tier leaves the tier alone.
	entitlement, err = service.ApplyGrant("line-1", id, weekGrant, daysAfter(identityTestNow, 10))
	require.NoError(t, err)
	requireSameTime(t, daysAfter(identityTestNow, 37), entitlement.ExpiresAt)
	require.Equal(t, models.TimeTierMonth, entitlement.ActiveTier)

	// Lapsed time does not count: a new grant starts from now.
	later := daysAfter(identityTestNow, 100)
	require.False(t, EntitlementTimeActive(entitlement, later))
	entitlement, err = service.ApplyGrant("line-1", id, Grant{Kind: GrantTime, Tier: models.TimeTierYear, Seconds: 365 * day}, later)
	require.NoError(t, err)
	requireSameTime(t, daysAfter(later, 365), entitlement.ExpiresAt)
	require.Equal(t, models.TimeTierYear, entitlement.ActiveTier)
	require.EqualValues(t, 3, entitlement.Revision)

	stored, err := service.Get("line-1", id)
	require.NoError(t, err)
	requireSameTime(t, daysAfter(later, 365), stored.ExpiresAt)
	require.EqualValues(t, 3, stored.Revision)
}

func TestApplyGrantLifeIsPermanentAndCoinsAdd(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	entitlement, err := service.ApplyGrant("line-1", id, lifeGrant, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, models.TimeTierLife, entitlement.ActiveTier)
	require.Nil(t, entitlement.ExpiresAt)
	require.True(t, EntitlementTimeActive(entitlement, daysAfter(identityTestNow, 10000)))

	_, err = service.ApplyGrant("line-1", id, coinGrant(40), identityTestNow)
	require.NoError(t, err)
	entitlement, err = service.ApplyGrant("line-1", id, coinGrant(2), identityTestNow)
	require.NoError(t, err)
	require.EqualValues(t, 42, entitlement.CoinBalance)
}

func TestApplyGrantRejectsBadInput(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	_, err := service.ApplyGrant("line-1", id, Grant{Kind: GrantCoin}, identityTestNow)
	require.ErrorIs(t, err, ErrItemCodeInvalid)
	_, err = service.ApplyGrant("line-2", id, monthGrant, identityTestNow)
	require.ErrorIs(t, err, ErrEntitlementNotFound)
	_, err = service.Get("line-1", "nobody")
	require.ErrorIs(t, err, ErrEntitlementNotFound)
}

func TestTrialGrantMarksOnlyIdentitiesThatHeldNothing(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	trial := weekGrant
	trial.Trial = true

	fresh := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	entitlement, err := service.ApplyGrant("line-1", fresh, trial, identityTestNow)
	require.NoError(t, err)
	require.True(t, entitlement.TrialGrant)
	entitlement, err = service.ApplyGrant("line-1", fresh, monthGrant, identityTestNow)
	require.NoError(t, err)
	require.False(t, entitlement.TrialGrant, "a paid grant makes the entitlement paid")

	paying := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err = service.ApplyGrant("line-1", paying, monthGrant, identityTestNow)
	require.NoError(t, err)
	entitlement, err = service.ApplyGrant("line-1", paying, trial, identityTestNow)
	require.NoError(t, err)
	require.False(t, entitlement.TrialGrant, "a trial on top of paid time stays paid")
}

func TestFreezePushesExpiryAndSuspendsTime(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	_, err := service.ApplyGrant("line-1", id, freezeGrant(7), identityTestNow)
	require.ErrorIs(t, err, ErrFreezeNotApplicable, "nothing running to freeze")

	_, err = service.ApplyGrant("line-1", id, monthGrant, identityTestNow)
	require.NoError(t, err)
	entitlement, err := service.ApplyGrant("line-1", id, freezeGrant(7), identityTestNow)
	require.NoError(t, err)
	requireSameTime(t, daysAfter(identityTestNow, 7), entitlement.FreezeUntil)
	requireSameTime(t, daysAfter(identityTestNow, 37), entitlement.ExpiresAt)
	require.False(t, EntitlementTimeActive(entitlement, daysAfter(identityTestNow, 3)), "frozen time is not usable")

	// A second freeze stacks after the first one.
	entitlement, err = service.ApplyGrant("line-1", id, freezeGrant(3), daysAfter(identityTestNow, 1))
	require.NoError(t, err)
	requireSameTime(t, daysAfter(identityTestNow, 10), entitlement.FreezeUntil)
	requireSameTime(t, daysAfter(identityTestNow, 40), entitlement.ExpiresAt)
	require.True(t, EntitlementTimeActive(entitlement, daysAfter(identityTestNow, 11)))

	// Life ends a running freeze and cannot be frozen itself.
	entitlement, err = service.ApplyGrant("line-1", id, lifeGrant, daysAfter(identityTestNow, 2))
	require.NoError(t, err)
	require.Nil(t, entitlement.FreezeUntil)
	_, err = service.ApplyGrant("line-1", id, freezeGrant(3), daysAfter(identityTestNow, 2))
	require.ErrorIs(t, err, ErrFreezeNotApplicable)
}

func TestUnfreezeReturnsOnlyTheUsedFrozenDays(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	_, _, err := service.Unfreeze("line-1", id, identityTestNow)
	require.ErrorIs(t, err, ErrNotFrozen)
	_, err = service.ApplyGrant("line-1", id, monthGrant, identityTestNow)
	require.NoError(t, err)
	_, err = service.ApplyGrant("line-1", id, freezeGrant(7), identityTestNow)
	require.NoError(t, err)

	entitlement, unused, err := service.Unfreeze("line-1", id, daysAfter(identityTestNow, 2))
	require.NoError(t, err)
	require.Equal(t, 5*24*time.Hour, unused, "five of the seven frozen days were not used")
	require.Nil(t, entitlement.FreezeUntil)
	requireSameTime(t, daysAfter(identityTestNow, 32), entitlement.ExpiresAt)
	require.True(t, EntitlementTimeActive(entitlement, daysAfter(identityTestNow, 2)))
	_, _, err = service.Unfreeze("line-1", id, daysAfter(identityTestNow, 2))
	require.ErrorIs(t, err, ErrNotFrozen)
}

func TestReclaimTakesBackAndClampsAtZero(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	_, err := service.ApplyGrant("line-1", id, monthGrant, identityTestNow)
	require.NoError(t, err)
	_, err = service.ApplyGrant("line-1", id, weekGrant, identityTestNow)
	require.NoError(t, err)
	entitlement, err := service.Reclaim("line-1", id, weekGrant, identityTestNow)
	require.NoError(t, err)
	requireSameTime(t, daysAfter(identityTestNow, 30), entitlement.ExpiresAt)
	// Twenty days in, taking back a month cannot push the end before now.
	entitlement, err = service.Reclaim("line-1", id, monthGrant, daysAfter(identityTestNow, 20))
	require.NoError(t, err)
	requireSameTime(t, daysAfter(identityTestNow, 20), entitlement.ExpiresAt)
	require.False(t, EntitlementTimeActive(entitlement, daysAfter(identityTestNow, 20)))

	_, err = service.ApplyGrant("line-1", id, coinGrant(10), identityTestNow)
	require.NoError(t, err)
	entitlement, err = service.Reclaim("line-1", id, coinGrant(25), identityTestNow)
	require.NoError(t, err)
	require.Zero(t, entitlement.CoinBalance)

	_, err = service.ApplyGrant("line-1", id, lifeGrant, identityTestNow)
	require.NoError(t, err)
	entitlement, err = service.Reclaim("line-1", id, lifeGrant, identityTestNow)
	require.NoError(t, err)
	require.Empty(t, entitlement.ActiveTier)
}

func TestReclaimFreezeEndsTheFreeze(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	_, err := service.ApplyGrant("line-1", id, monthGrant, identityTestNow)
	require.NoError(t, err)
	_, err = service.ApplyGrant("line-1", id, freezeGrant(7), identityTestNow)
	require.NoError(t, err)
	entitlement, err := service.Reclaim("line-1", id, freezeGrant(7), daysAfter(identityTestNow, 1))
	require.NoError(t, err)
	require.Nil(t, entitlement.FreezeUntil)
	requireSameTime(t, daysAfter(identityTestNow, 30), entitlement.ExpiresAt)
}

func TestDeductCoinsIsConditionalAndIdempotent(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	other := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	for _, endUserID := range []string{id, other} {
		_, err := service.ApplyGrant("line-1", endUserID, coinGrant(100), identityTestNow)
		require.NoError(t, err)
	}

	result, err := service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: "op-1", Amount: 30})
	require.NoError(t, err)
	require.Equal(t, CoinDeductResult{Balance: 70}, *result)
	result, err = service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: " op-1 ", Amount: 30})
	require.NoError(t, err)
	require.Equal(t, CoinDeductResult{Balance: 70, Replayed: true}, *result)

	// Reusing an OpID with a different amount must fail with ErrCoinSpendOpIDConflict without
	// changing the coin balance or creating another CoinSpend record.
	_, err = service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: "op-1", Amount: 50})
	require.ErrorIs(t, err, ErrCoinSpendOpIDConflict)
	afterConflict, err := service.Get("line-1", id)
	require.NoError(t, err)
	require.EqualValues(t, 70, afterConflict.CoinBalance)

	_, err = service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: "op-2", Amount: 71})
	require.ErrorIs(t, err, ErrInsufficientCoins)
	result, err = service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: "op-2", Amount: 70})
	require.NoError(t, err, "a refused OpID leaves no record behind")
	require.Zero(t, result.Balance)

	result, err = service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: other, OpID: "op-1", Amount: 5})
	require.NoError(t, err)
	require.Equal(t, CoinDeductResult{Balance: 95}, *result, "OpIDs are scoped to one identity")

	for _, input := range []CoinDeductInput{
		{AppID: "line-1", EndUserID: id, OpID: "op-3", Amount: 0},
		{AppID: "line-1", EndUserID: id, OpID: "op-3", Amount: -5},
	} {
		_, err = service.DeductCoins(input)
		require.ErrorIs(t, err, ErrCoinAmountInvalid)
	}
	for _, opID := range []string{"", "  ", strings.Repeat("x", 65)} {
		_, err = service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: opID, Amount: 1})
		require.ErrorIs(t, err, ErrOpIDInvalid)
	}
	_, err = service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: "nobody", OpID: "op-9", Amount: 1})
	require.ErrorIs(t, err, ErrEntitlementNotFound)

	var spends []models.CoinSpend
	require.NoError(t, db.Order("created_at").Find(&spends).Error)
	require.Len(t, spends, 3)
	var total int64
	for _, spend := range spends {
		total += spend.Amount
	}
	require.EqualValues(t, 105, total)
}

func TestDeductCoinsHoldsUnderConcurrency(t *testing.T) {
	db := openConcurrentIdentityTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err := service.ApplyGrant("line-1", id, coinGrant(50), identityTestNow)
	require.NoError(t, err)

	outcomes := runConcurrently(10, func(i int) error {
		_, err := service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: fmt.Sprintf("op-%d", i), Amount: 10})
		return err
	})
	require.Equal(t, 5, outcomes[nil])
	require.Equal(t, 5, outcomes[ErrInsufficientCoins])
	entitlement, err := service.Get("line-1", id)
	require.NoError(t, err)
	require.Zero(t, entitlement.CoinBalance)

	_, err = service.ApplyGrant("line-1", id, coinGrant(50), identityTestNow)
	require.NoError(t, err)
	var replays sync.Map
	outcomes = runConcurrently(6, func(i int) error {
		result, err := service.DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: "same-op", Amount: 10})
		if err == nil {
			replays.Store(i, result.Replayed)
		}
		return err
	})
	require.Equal(t, 6, outcomes[nil])
	charged := 0
	replays.Range(func(_, replayed any) bool {
		if !replayed.(bool) {
			charged++
		}
		return true
	})
	require.Equal(t, 1, charged, "one OpID is charged once")
	entitlement, err = service.Get("line-1", id)
	require.NoError(t, err)
	require.EqualValues(t, 40, entitlement.CoinBalance)
}

// runConcurrently starts n calls at once and counts their outcomes by error.
func runConcurrently(n int, call func(i int) error) map[error]int {
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		start    = make(chan struct{})
		outcomes = map[error]int{}
	)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			err := call(i)
			mu.Lock()
			outcomes[err]++
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	return outcomes
}

func TestMutateEntitlementRefusesAStaleRevision(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	err := db.Transaction(func(tx *gorm.DB) error {
		_, err := mutateEntitlement(tx, "line-1", id, identityTestNow, func(entitlement *models.Entitlement) error {
			// Someone else writes between the read and the conditional update.
			return tx.Model(&models.Entitlement{}).Where("end_user_id = ?", id).Update("revision", 7).Error
		})
		return err
	})
	require.ErrorIs(t, err, ErrEntitlementConflict)
}
