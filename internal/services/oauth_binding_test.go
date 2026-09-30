package services

import (
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupOAuthBindingTestDB(t *testing.T, loginMode string) (*gorm.DB, *models.App) {
	t.Helper()
	useFastIdentityKdf(t, 8)
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.SignupPolicy{}, &models.OAuthApp{}, &models.LoginLog{}))
	app := &models.App{AppID: "line-1", UserID: "owner-1", Name: "Line", LoginMode: loginMode, BillingMode: models.BillingModeTime,
		Status: models.AppStatusActive, OAuthSignup: models.OAuthSignupFull}
	require.NoError(t, db.Create(app).Error)
	return db, app
}

func TestKeysPointAtOneIdentityAndOneKeyPerIssuer(t *testing.T) {
	db, app := setupOAuthBindingTestDB(t, "account")
	identities := NewIdentityService(db)
	alice := newOAuthIdentity(t, db, app.AppID)
	bob := newOAuthIdentity(t, db, app.AppID)
	bind := func(endUserID, issuer, subject string) error {
		return identities.BindOAuth(BindOAuthInput{App: app, EndUserID: endUserID, Issuer: issuer, Subject: subject, Now: identityTestNow})
	}
	require.NoError(t, bind(alice.EndUser.EndUserID, models.OAuthIssuerQQ, "qq-1"))
	require.NoError(t, bind(alice.EndUser.EndUserID, models.OAuthIssuerWechat, "wx-1"))
	require.ErrorIs(t, bind(bob.EndUser.EndUserID, models.OAuthIssuerWechat, "wx-1"), ErrOAuthSubjectTaken)
	require.ErrorIs(t, bind(alice.EndUser.EndUserID, models.OAuthIssuerWechat, "wx-2"), ErrOAuthAlreadyBound)
	require.NoError(t, bind(bob.EndUser.EndUserID, models.OAuthIssuerQQ, "wx-1"), "the same ID on another platform is another person")

	found, err := identities.FindByOAuth(app.AppID, models.OAuthIssuerWechat, "wx-1")
	require.NoError(t, err)
	require.Equal(t, alice.EndUser.EndUserID, found.EndUser.EndUserID)
	_, err = identities.FindByOAuth(app.AppID, models.OAuthIssuerWechat, "wx-9")
	require.ErrorIs(t, err, ErrEndUserNotFound)

	views, err := identities.OAuthBindings(app.AppID, alice.EndUser.EndUserID)
	require.NoError(t, err)
	require.Equal(t, []OAuthBindingView{
		{Issuer: models.OAuthIssuerWechat, BoundAt: identityTestNow}, {Issuer: models.OAuthIssuerQQ, BoundAt: identityTestNow},
	}, views, "listed in the order the issuers are shown")

	counts, err := NewOAuthAppService(db).OAuthBindingCounts(app.UserID)
	require.NoError(t, err)
	require.Equal(t, map[string]int64{models.OAuthIssuerWechat: 1, models.OAuthIssuerQQ: 2}, counts)
}

func TestUnbindKeepsTheLastWayIn(t *testing.T) {
	db, app := setupOAuthBindingTestDB(t, "account")
	identities := NewIdentityService(db)
	pure := newOAuthIdentity(t, db, app.AppID)
	id := pure.EndUser.EndUserID
	for issuer, subject := range map[string]string{models.OAuthIssuerWechat: "wx-1", models.OAuthIssuerQQ: "qq-1"} {
		require.NoError(t, identities.BindOAuth(BindOAuthInput{App: app, EndUserID: id, Issuer: issuer, Subject: subject, Now: identityTestNow}))
	}
	require.ErrorIs(t, identities.UnbindOAuth(app.AppID, id, models.OAuthIssuerDouyin), ErrOAuthBindingNotFound)
	require.NoError(t, identities.UnbindOAuth(app.AppID, id, models.OAuthIssuerQQ), "another key remains")
	require.ErrorIs(t, identities.UnbindOAuth(app.AppID, id, models.OAuthIssuerWechat), ErrOAuthLastKey)

	require.NoError(t, identities.SetAccount(app.AppID, id, "alice", "Correct-Horse-9", identityTestNow))
	require.NoError(t, identities.UnbindOAuth(app.AppID, id, models.OAuthIssuerWechat), "an account is a way in")
	views, err := identities.OAuthBindings(app.AppID, id)
	require.NoError(t, err)
	require.Empty(t, views)
}

func TestSetAccountTurnsAPureThirdPartyIdentityIntoAnAccount(t *testing.T) {
	db, app := setupOAuthBindingTestDB(t, "account,card")
	identities := NewIdentityService(db)
	pure := newOAuthIdentity(t, db, app.AppID)
	id := pure.EndUser.EndUserID

	require.ErrorIs(t, identities.SetAccount(app.AppID, id, " ", "Correct-Horse-9", identityTestNow), ErrCredentialIncomplete)
	require.Error(t, identities.SetAccount(app.AppID, id, "alice", "weak", identityTestNow), "the password policy applies")
	require.NoError(t, identities.SetAccount(app.AppID, id, "alice", "Correct-Horse-9", identityTestNow))
	updated, err := identities.FindByUserName(app.AppID, "alice")
	require.NoError(t, err)
	require.Equal(t, id, updated.EndUser.EndUserID)
	require.Equal(t, models.EndUserModeAccount, updated.EndUser.Mode)
	matched, err := identities.VerifyPassword(updated, "Correct-Horse-9")
	require.NoError(t, err)
	require.True(t, matched)
	require.ErrorIs(t, identities.SetAccount(app.AppID, id, "alice2", "Correct-Horse-9", identityTestNow), ErrAccountNotApplicable, "only once")

	other := newOAuthIdentity(t, db, app.AppID)
	require.ErrorIs(t, identities.SetAccount(app.AppID, other.EndUser.EndUserID, "alice", "Correct-Horse-9", identityTestNow), ErrUserNameTaken)

	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Update("login_mode", "card").Error)
	require.ErrorIs(t, identities.SetAccount(app.AppID, other.EndUser.EndUserID, "carol", "Correct-Horse-9", identityTestNow), ErrAccountLoginClosed)
}

func TestScanSignUpGrantsTheGiftUnderTheTrialCap(t *testing.T) {
	db, app := setupOAuthBindingTestDB(t, "account")
	require.NoError(t, db.AutoMigrate(&models.RedeemCode{}))
	require.NoError(t, db.Create(&models.SignupPolicy{AppID: app.AppID, SignupMode: models.SignupModeScan, ScanIssuers: "wechat",
		AccountKinds: "email", GiftEnabled: true, GiftMinutes: 30}).Error)
	previous := config.ConfigData
	cfg := *config.ConfigData
	cfg.CardIssue.TrialCap = 1
	config.ConfigData = &cfg
	t.Cleanup(func() { config.ConfigData = previous })

	identities := NewIdentityService(db)
	first, gifted, err := identities.ScanSignUp(ScanSignUpInput{App: app, Issuer: models.OAuthIssuerWechat, Subject: "wx-1", Now: identityTestNow})
	require.NoError(t, err)
	require.True(t, gifted)
	require.Equal(t, models.EndUserModeOAuthID, first.EndUser.Mode)
	require.True(t, first.Entitlement.TrialGrant)
	require.WithinDuration(t, identityTestNow.Add(30*time.Minute), *first.Entitlement.ExpiresAt, time.Second)

	second, gifted, err := identities.ScanSignUp(ScanSignUpInput{App: app, Issuer: models.OAuthIssuerWechat, Subject: "wx-2", Now: identityTestNow})
	require.NoError(t, err)
	require.False(t, gifted, "the cap is full, so the sign-up gets no gift")
	require.False(t, second.Entitlement.TrialGrant)

	_, _, err = identities.ScanSignUp(ScanSignUpInput{App: app, Issuer: models.OAuthIssuerWechat, Subject: "wx-1", Now: identityTestNow})
	require.ErrorIs(t, err, ErrOAuthSubjectTaken)
	var count int64
	require.NoError(t, db.Model(&models.EndUser{}).Count(&count).Error)
	require.EqualValues(t, 2, count, "a lost race leaves no identity behind")
}

func TestErasingAnIdentityFreesItsKeys(t *testing.T) {
	db, app := setupOAuthBindingTestDB(t, "account")
	identities := NewIdentityService(db)
	pure := newOAuthIdentity(t, db, app.AppID)
	require.NoError(t, identities.BindOAuth(BindOAuthInput{App: app, EndUserID: pure.EndUser.EndUserID, Issuer: models.OAuthIssuerWechat, Subject: "wx-1", Now: identityTestNow}))
	require.NoError(t, identities.Erase(app.AppID, pure.EndUser.EndUserID, identityTestNow))
	var count int64
	require.NoError(t, db.Model(&models.OAuthBinding{}).Count(&count).Error)
	require.Zero(t, count)
	next := newOAuthIdentity(t, db, app.AppID)
	require.NoError(t, identities.BindOAuth(BindOAuthInput{App: app, EndUserID: next.EndUser.EndUserID, Issuer: models.OAuthIssuerWechat, Subject: "wx-1", Now: identityTestNow}),
		"the account is free for someone else once its identity is gone")
}

func TestCallbackAddressesAreFixedPerIssuerAndOffersNeedThem(t *testing.T) {
	db, app := setupOAuthBindingTestDB(t, "account")
	previous := config.ConfigData
	cfg := *config.ConfigData
	cfg.App.PublicBaseURL = "https://hexlm.example/"
	config.ConfigData = &cfg
	t.Cleanup(func() { config.ConfigData = previous })
	require.Equal(t, "https://hexlm.example/api/oauth/callback/qq", OAuthCallbackURL(models.OAuthIssuerQQ))

	secret := "secret"
	service := NewOAuthAppService(db)
	view, err := service.SaveOAuthApp(app.UserID, models.OAuthIssuerWechat, "wx-app-1", &secret, true)
	require.NoError(t, err)
	require.Equal(t, "https://hexlm.example/api/oauth/callback/wechat", view.CallbackURL)
	_, err = service.DeleteOAuthApp(app.UserID, models.OAuthIssuerWechat)
	require.NoError(t, err)
	view, err = service.SaveOAuthApp(app.UserID, models.OAuthIssuerWechat, "wx-app-1", &secret, true)
	require.NoError(t, err)
	require.Equal(t, "https://hexlm.example/api/oauth/callback/wechat", view.CallbackURL, "setting the app up again keeps the address")

	offer, _, err := NewLinePolicyService(db).ScanOffer(app, models.OAuthIssuerWechat)
	require.NoError(t, err)
	require.Equal(t, &OAuthAppSecret{Issuer: models.OAuthIssuerWechat, AppID: "wx-app-1", Secret: "secret"}, offer, "the default scan platforms list WeChat")
	offer, _, err = NewLinePolicyService(db).ScanOffer(app, models.OAuthIssuerDouyin)
	require.NoError(t, err)
	require.Nil(t, offer)
}
