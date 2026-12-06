package services

import (
	"errors"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestOpenCardIdentitySpendsTheCardOnANewIdentity(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := newRedeemTestService(db)
	minted := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	card, err := service.FindCard("line-1", minted.Code)
	require.NoError(t, err)

	identity, err := service.OpenCardIdentity(card, minted.Code, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, models.EndUserModeOneCard, identity.EndUser.Mode)
	require.Equal(t, models.TimeTierMonth, identity.Entitlement.ActiveTier)
	require.False(t, identity.Entitlement.TrialGrant)
	found, err := NewIdentityService(db).FindByCardCode("line-1", minted.Code)
	require.NoError(t, err)
	require.Equal(t, identity.EndUser.EndUserID, found.EndUser.EndUserID)
	spent, err := service.FindCard("line-1", minted.Code)
	require.NoError(t, err)
	require.Equal(t, identity.EndUser.EndUserID, *spent.RedeemedByEndUserID)

	_, err = service.OpenCardIdentity(card, minted.Code, identityTestNow)
	require.True(t, errors.Is(err, ErrCardNumberTaken) || errors.Is(err, ErrRedeemCodeRedeemed), "a second opening fails: %v", err)
	_, err = service.OpenCardIdentity(spent, minted.Code, identityTestNow)
	require.ErrorIs(t, err, ErrRedeemCodeRedeemed)

	trial := mintOne(t, service, "p-trial", models.RedeemCodeKindTrial)
	trialCard, err := service.FindCard("line-1", trial.Code)
	require.NoError(t, err)
	trialIdentity, err := service.OpenCardIdentity(trialCard, trial.Code, identityTestNow)
	require.NoError(t, err)
	require.True(t, trialIdentity.Entitlement.TrialGrant)

	var identities int64
	require.NoError(t, db.Model(&models.EndUser{}).Count(&identities).Error)
	require.EqualValues(t, 2, identities, "the failed openings left nothing behind")
}

func TestOpenCardIdentityOpensOneIdentityUnderConcurrency(t *testing.T) {
	db := openConcurrentIdentityTestDB(t)
	service := newRedeemTestService(db)
	minted := mintOne(t, service, "p-month", models.RedeemCodeKindPaid)
	card, err := service.FindCard("line-1", minted.Code)
	require.NoError(t, err)

	var wg sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.OpenCardIdentity(card, minted.Code, identityTestNow)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	opened := 0
	for err := range results {
		if err == nil {
			opened++
			continue
		}
		require.True(t, errors.Is(err, ErrCardNumberTaken) || errors.Is(err, ErrRedeemCodeRedeemed), "unexpected error: %v", err)
	}
	require.Equal(t, 1, opened)
	var identities int64
	require.NoError(t, db.Model(&models.EndUser{}).Count(&identities).Error)
	require.EqualValues(t, 1, identities)
}

func TestBootNoncesRecordOncePerLineAndPurge(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.BootNonce{}))
	nonces := NewBootNonceService(db)

	seen, err := nonces.Seen("line-1", "hash-1")
	require.NoError(t, err)
	require.False(t, seen)
	require.NoError(t, nonces.Record("line-1", "hash-1", identityTestNow))
	require.ErrorIs(t, nonces.Record("line-1", "hash-1", identityTestNow), ErrBootNonceSeen)
	require.NoError(t, nonces.Record("line-2", "hash-1", identityTestNow), "lines keep separate records")
	seen, err = nonces.Seen("line-1", "hash-1")
	require.NoError(t, err)
	require.True(t, seen)

	require.NoError(t, nonces.Record("line-1", "hash-2", identityTestNow.Add(3*time.Hour)))
	purged, err := nonces.Purge(identityTestNow.Add(time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 2, purged)
	seen, err = nonces.Seen("line-1", "hash-2")
	require.NoError(t, err)
	require.True(t, seen, "rows inside the window stay")
}

func TestOpenChainKeepsToTheDeviceQuota(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	chains := NewDeviceChainService(db)
	app := &models.App{AppID: "line-1", DeviceQuota: 1}
	open := func(device string, quota int) error {
		_, err := chains.OpenChain(OpenChainInput{App: app, EndUserID: "alice", DeviceID: device, Now: identityTestNow, Quota: quota})
		return err
	}
	require.NoError(t, open("pc-1", 1))
	require.NoError(t, open("pc-1", 1), "the same device replaces its own chain")
	require.ErrorIs(t, open("pc-2", 1), ErrDeviceQuotaFull)
	count, err := chains.CountLiveChains("alice", identityTestNow)
	require.NoError(t, err)
	require.EqualValues(t, 1, count, "a refused device writes nothing, not even the revocation of its own chain")
	require.NoError(t, open("pc-2", 2))
	require.NoError(t, open("pc-3", 0), "no quota, no check")
}

func TestTerminalRightsJoinFeaturesOfTheEditionInEffect(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.EditionBase{}, &models.Edition{}))
	require.NoError(t, db.Create(&models.EditionBase{AppID: "line-1", FeatCodes: "basic"}).Error)
	for _, edition := range []models.Edition{
		{EditionID: "ed-std", AppID: "line-1", Rank: 1, Code: "std", Name: "Std", Kind: "sale", FeatCodes: "export"},
		{EditionID: "ed-pro", AppID: "line-1", Rank: 2, Code: "pro", Name: "Pro", Kind: "sale", FeatCodes: "cloud,export", DeviceBonus: 2, SessionBonus: 1},
		{EditionID: "ed-max", AppID: "line-1", Rank: 3, Code: "max", Name: "Max", Kind: "sale", FeatCodes: "ai"},
	} {
		require.NoError(t, db.Create(&edition).Error)
	}
	policies := NewLinePolicyService(db)
	pro := "ed-pro"
	expires := identityTestNow.Add(time.Hour)
	identity := &Identity{
		EndUser:     models.EndUser{EndUserID: "alice", AppID: "line-1", Level: 3, LevelPoints: 420},
		Entitlement: models.Entitlement{ActiveEditionID: &pro, ExpiresAt: &expires, ActiveTier: models.TimeTierMonth, FeatCodes: "bought", CoinBalance: 9},
	}
	timeLine := &models.App{AppID: "line-1", BillingMode: models.BillingModeTime}

	rights, err := policies.TerminalRightsFor(timeLine, identity, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []string{"basic", "bought", "cloud", "export"}, rights.FeatCodes, "editions below the active one count, above it do not")
	require.Equal(t, 2, rights.DeviceBonus)
	require.Equal(t, 1, rights.SessionBonus)
	require.Equal(t, "pro", rights.EditionCode)
	require.Equal(t, "Pro", rights.EditionName)
	require.True(t, rights.TimeBilled)
	require.Equal(t, models.TimeTierMonth, rights.ActiveTier)
	require.True(t, rights.Personal)
	require.False(t, rights.LevelsOn, "a line without user levels carries no level")
	require.Zero(t, rights.Level)

	// With user levels on, the level comes along with the gap to the next one (gentle, cap 3000:
	// 0 · 380 · 1060 · 1950 · 3000).
	policy := DefaultLevelPolicy("line-1")
	require.NoError(t, db.Create(&policy).Error)
	rights, err = policies.TerminalRightsFor(timeLine, identity, identityTestNow)
	require.NoError(t, err)
	require.True(t, rights.LevelsOn)
	require.Equal(t, 3, rights.Level)
	require.EqualValues(t, 640, *rights.NextLevelGap)

	rights, err = policies.TerminalRightsFor(timeLine, identity, identityTestNow.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, []string{"bought"}, rights.FeatCodes, "on a time-billed line base and edition features end with the time")
	require.Zero(t, rights.DeviceBonus)
	require.Empty(t, rights.EditionCode)

	frozenUntil := identityTestNow.Add(30 * time.Minute)
	frozen := *identity
	frozen.Entitlement.FreezeUntil = &frozenUntil
	rights, err = policies.TerminalRightsFor(timeLine, &frozen, identityTestNow)
	require.NoError(t, err)
	require.False(t, rights.TimeValid)
	require.Equal(t, []string{"bought"}, rights.FeatCodes, "a self-frozen subscription drops base and edition features too")

	coinLine := &models.App{AppID: "line-1", BillingMode: models.BillingModePoints}
	rights, err = policies.TerminalRightsFor(coinLine, identity, identityTestNow.Add(2*time.Hour))
	require.NoError(t, err)
	require.Contains(t, rights.FeatCodes, "cloud", "a coin line's edition is bought outright")
	require.Contains(t, rights.FeatCodes, "basic")
	require.False(t, rights.TimeBilled)
	require.EqualValues(t, 9, rights.CoinBalance)

	zeroCoin := *identity
	zeroCoin.Entitlement.CoinBalance = 0
	rights, err = policies.TerminalRightsFor(coinLine, &zeroCoin, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []string{"bought"}, rights.FeatCodes, "a zero-coin account keeps only standalone bought features")

	unpaidCoin := zeroCoin
	unpaidCoin.Entitlement.FeatCodes = ""
	rights, err = policies.TerminalRightsFor(coinLine, &unpaidCoin, identityTestNow)
	require.NoError(t, err)
	require.Empty(t, rights.FeatCodes, "an unpaid zero-coin account gets no base or edition features")

	gone := "ed-deleted"
	identity.Entitlement.ActiveEditionID = &gone
	rights, err = policies.TerminalRightsFor(coinLine, identity, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []string{"basic", "bought"}, rights.FeatCodes, "a deleted edition counts as the main line")
}
