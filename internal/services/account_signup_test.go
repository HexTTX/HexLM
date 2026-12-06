package services

import (
	"fmt"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSignUpTest(t *testing.T, trialCap int, policy models.SignupPolicy) (*gorm.DB, *models.App) {
	t.Helper()
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.SignupPolicy{}))
	app := &models.App{AppID: "line-1", UserID: "owner-1", Name: "Line", BillingMode: models.BillingModeTime}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(&models.App{AppID: "coin-line", UserID: "owner-1", Name: "Coins", BillingMode: models.BillingModePoints}).Error)
	policy.AppID = "line-1"
	require.NoError(t, db.Create(&policy).Error)
	coinPolicy := policy
	coinPolicy.AppID = "coin-line"
	require.NoError(t, db.Create(&coinPolicy).Error)
	previous := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.CardIssue.TrialCap = trialCap
	t.Cleanup(func() { config.ConfigData = previous })
	return db, app
}

func signUp(t *testing.T, db *gorm.DB, appID, email string, now time.Time) (*Identity, bool) {
	t.Helper()
	contact, err := NewCodeContact(kit.ContactEmail, email)
	require.NoError(t, err)
	var app models.App
	require.NoError(t, db.Take(&app, "app_id = ?", appID).Error)
	identity, gifted, err := NewIdentityService(db).SignUp(SignUpInput{App: &app, Contact: contact, Password: "Correct-Horse-9", Now: now})
	require.NoError(t, err)
	return identity, gifted
}

func TestSignUpMarksTheContactVerifiedAndGrantsTheGift(t *testing.T) {
	db, _ := setupSignUpTest(t, 10, models.SignupPolicy{GiftEnabled: true, GiftMinutes: 90, GiftCoin: 40})
	amy, gifted := signUp(t, db, "line-1", "Amy@Example.com", identityTestNow)
	require.True(t, gifted)
	require.Equal(t, models.EndUserModeAccount, amy.EndUser.Mode)
	require.NotNil(t, amy.Credential.ContactVerifiedAt)
	require.NotNil(t, amy.Credential.EmailDigest)
	require.Nil(t, amy.Credential.UserName, "the contact is the login name")
	require.True(t, amy.Entitlement.TrialGrant)
	require.True(t, identityTestNow.Add(90*time.Minute).Equal(*amy.Entitlement.ExpiresAt))
	require.Equal(t, models.TimeTierCustom, amy.Entitlement.ActiveTier)

	// A coin line gives coins instead.
	bob, gifted := signUp(t, db, "coin-line", "bob@example.com", identityTestNow)
	require.True(t, gifted)
	require.EqualValues(t, 40, bob.Entitlement.CoinBalance)
	require.Nil(t, bob.Entitlement.ExpiresAt)

	contact, err := NewCodeContact(kit.ContactEmail, "amy@example.com")
	require.NoError(t, err)
	var app models.App
	require.NoError(t, db.Take(&app, "app_id = ?", "line-1").Error)
	_, _, err = NewIdentityService(db).SignUp(SignUpInput{App: &app, Contact: contact, Password: "Correct-Horse-9", Now: identityTestNow})
	require.ErrorIs(t, err, ErrEmailTaken)
}

func TestSignUpGiftsFollowTheSwitchTheDatesAndTheTrialCap(t *testing.T) {
	db, _ := setupSignUpTest(t, 2, models.SignupPolicy{GiftEnabled: true, GiftMinutes: 60, GiftStart: "2026-09-02", GiftEnd: "2026-09-03"})
	// identityTestNow is 1 September in the business time zone: before the window.
	_, gifted := signUp(t, db, "line-1", "early@example.com", identityTestNow)
	require.False(t, gifted)
	inside := identityTestNow.Add(24 * time.Hour)
	_, gifted = signUp(t, db, "line-1", "one@example.com", inside)
	require.True(t, gifted)

	// Gifts and live trial cards share the cap: one of each fills a cap of two.
	_, err := mintRedeemCodesInTx(db, MintInput{AppID: "line-1", PurchaseID: "trial", Kind: models.RedeemCodeKindTrial, Count: 1, ExpiresAt: inside.Add(24 * time.Hour), Now: inside})
	require.NoError(t, err)
	full, gifted := signUp(t, db, "line-1", "two@example.com", inside)
	require.False(t, gifted, "a full cap means no gift")
	require.False(t, full.Entitlement.TrialGrant)
	allowance, err := NewTrialCardService(db).Allowance("line-1", inside)
	require.NoError(t, err)
	require.Equal(t, TrialCardAllowance{Live: 2, Cards: 1, Gifts: 1, Cap: 2, GrantKind: GrantTime}, *allowance)

	// A gift that ran out frees its place.
	later := inside.Add(2 * time.Hour)
	allowance, err = NewTrialCardService(db).Allowance("line-1", later)
	require.NoError(t, err)
	require.EqualValues(t, 0, allowance.Gifts)

	require.NoError(t, db.Model(&models.SignupPolicy{}).Where("app_id = ?", "line-1").Update("gift_enabled", false).Error)
	_, gifted = signUp(t, db, "line-1", "three@example.com", later)
	require.False(t, gifted, "a switched-off gift is never granted")
}

func TestLiveGiftsLeaveTheCountWhenTheHolderRedeemsATrialCard(t *testing.T) {
	db, _ := setupSignUpTest(t, 10, models.SignupPolicy{GiftEnabled: true, GiftMinutes: 60})
	amy, _ := signUp(t, db, "line-1", "amy@example.com", identityTestNow)
	gifts, err := countLiveGiftsInTx(db, "line-1", identityTestNow)
	require.NoError(t, err)
	require.EqualValues(t, 1, gifts)

	// From then on the free time is the trial card's, which the card count already covers.
	redeemedBy := amy.EndUser.EndUserID
	require.NoError(t, db.Create(&models.RedeemCode{
		RedeemCodeID: "card-1", AppID: "line-1", PurchaseID: "trial", Kind: models.RedeemCodeKindTrial, CodeHash: "hash-1",
		ExpiresAt: identityTestNow.Add(time.Hour), RedeemedAt: &identityTestNow, RedeemedByEndUserID: &redeemedBy, CreatedAt: identityTestNow,
	}).Error)
	gifts, err = countLiveGiftsInTx(db, "line-1", identityTestNow)
	require.NoError(t, err)
	require.Zero(t, gifts)
}

func TestRecoverPasswordNeedsAVerifiedContactAndRevokesEveryChain(t *testing.T) {
	db, _ := setupSignUpTest(t, 10, models.SignupPolicy{})
	amy, _ := signUp(t, db, "line-1", "amy@example.com", identityTestNow)
	carol, err := NewIdentityService(db).CreateEndUser(CreateEndUserInput{
		AppID: "line-1", Mode: models.EndUserModeAccount, Email: "carol@example.com", Password: "Correct-Horse-9", Now: identityTestNow,
	})
	require.NoError(t, err)
	require.Nil(t, carol.Credential.ContactVerifiedAt, "a contact the owner typed in is not verified")
	require.ErrorIs(t, NewIdentityService(db).RecoverPassword("line-1", carol.EndUser.EndUserID, "New-Horse-42", identityTestNow), ErrContactUnverified)

	for _, id := range []string{"chain-1", "chain-2"} {
		require.NoError(t, db.Create(&models.ReissueCredential{
			ChainID: id, AppID: "line-1", EndUserID: amy.EndUser.EndUserID, DeviceID: "device-" + id, ReissueKeyID: "key-" + id,
			ReissueKey: "sealed-" + id, ExpiresAt: identityTestNow.Add(time.Hour), CreatedAt: identityTestNow,
		}).Error)
	}
	require.NoError(t, NewIdentityService(db).RecoverPassword("line-1", amy.EndUser.EndUserID, "New-Horse-42", identityTestNow))
	var live int64
	require.NoError(t, db.Model(&models.ReissueCredential{}).Where("end_user_id = ? AND revoked_at IS NULL", amy.EndUser.EndUserID).Count(&live).Error)
	require.Zero(t, live)
	found, err := NewIdentityService(db).Get("line-1", amy.EndUser.EndUserID)
	require.NoError(t, err)
	matched, err := NewIdentityService(db).VerifyPassword(found, "New-Horse-42")
	require.NoError(t, err)
	require.True(t, matched)
}

func TestSignUpWithholdsGiftForEmailAliasAndSameDeviceWithoutBlockingRegistration(t *testing.T) {
	db, _ := setupSignUpTest(t, 10, models.SignupPolicy{GiftEnabled: true, GiftMinutes: 90})

	// Base email gets the gift; +subaddress aliases still register cleanly but receive no gift.
	first, gifted := signUp(t, db, "line-1", "amy@example.com", identityTestNow)
	require.True(t, gifted)
	require.True(t, first.Entitlement.TrialGrant)

	alias1, gifted := signUp(t, db, "line-1", "amy+farm1@example.com", identityTestNow)
	require.False(t, gifted, "+alias must not receive a second sign-up gift")
	require.False(t, alias1.Entitlement.TrialGrant)
	require.Nil(t, alias1.Entitlement.ExpiresAt)

	// Gmail dot + subaddress + googlemail.com folding also blocks repeat gifts even across restarts.
	gmail1, gifted := signUp(t, db, "line-1", "a.l.i.c.e+one@gmail.com", identityTestNow)
	require.True(t, gifted)
	require.True(t, gmail1.Entitlement.TrialGrant)

	// Clear the per-DB in-memory dedup store to simulate a process restart.
	if sqlDB, err := db.DB(); err == nil {
		signupGiftDedupByDB.Delete(sqlDB)
	}
	gmail2, gifted := signUp(t, db, "line-1", "alice+two@googlemail.com", identityTestNow)
	require.False(t, gifted, "folded Gmail alias must not receive a second gift after restart")
	require.False(t, gmail2.Entitlement.TrialGrant)

	// Same device fingerprint with a brand-new email still registers, but gets no second gift.
	var app models.App
	require.NoError(t, db.Take(&app, "app_id = ?", "line-1").Error)
	devContact1, err := NewCodeContact(kit.ContactEmail, "dev1@example.com")
	require.NoError(t, err)
	_, gifted, err = NewIdentityService(db).SignUp(SignUpInput{
		App: &app, Contact: devContact1, Password: "Correct-Horse-9", DeviceID: "device-fp-1", Now: identityTestNow,
	})
	require.NoError(t, err)
	require.True(t, gifted)

	devContact2, err := NewCodeContact(kit.ContactEmail, "dev2@example.com")
	require.NoError(t, err)
	dev2, gifted, err := NewIdentityService(db).SignUp(SignUpInput{
		App: &app, Contact: devContact2, Password: "Correct-Horse-9", DeviceID: "device-fp-1", Now: identityTestNow,
	})
	require.NoError(t, err)
	require.False(t, gifted, "same device must not farm multiple sign-up gifts")
	require.False(t, dev2.Entitlement.TrialGrant)
}

func TestOldUnspentCoinGiftsDoNotSaturateDefaultTrialCap(t *testing.T) {
	db, _ := setupSignUpTest(t, 200, models.SignupPolicy{GiftEnabled: true, GiftCoin: 50})
	require.NoError(t, db.AutoMigrate(&models.Purchase{}))

	// Seed 210 dormant coin sign-up gifts older than 30 days with unspent balances.
	oldTime := identityTestNow.AddDate(0, 0, -31)
	for i := range 210 {
		id := fmt.Sprintf("old-coin-%03d", i)
		require.NoError(t, db.Create(&models.Entitlement{
			EntitlementID: "ent-" + id, AppID: "coin-line", EndUserID: id,
			CoinBalance: 50, TrialGrant: true, CreatedAt: oldTime, UpdatedAt: oldTime,
		}).Error)
	}

	// Recent unspent coin gift (<30d) still counts, while the 210 old ones do not.
	recent, gifted := signUp(t, db, "coin-line", "recent@example.com", identityTestNow)
	require.True(t, gifted)
	require.EqualValues(t, 50, recent.Entitlement.CoinBalance)

	allowance, err := NewTrialCardService(db).Allowance("coin-line", identityTestNow)
	require.NoError(t, err)
	require.EqualValues(t, 1, allowance.Gifts, "only recent unspent coin gifts count toward the trial cap")

	// TrialCardService.Issue succeeds despite 210 old unspent coin gifts.
	issue, err := NewTrialCardService(db).Issue(IssueTrialCardsInput{
		AppID: "coin-line", ItemCode: "Coin-Cstm:20", Count: 5, Now: identityTestNow,
	})
	require.NoError(t, err)
	require.Len(t, issue.Cards, 5)
}
