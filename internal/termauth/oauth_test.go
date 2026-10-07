package termauth_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

const publicBase = "https://hexlm.example"

// fakeExchanger answers every code with the subject it is keyed to, or refuses unknown codes.
type fakeExchanger map[string]string

func (f fakeExchanger) Exchange(_ context.Context, _ services.OAuthAppSecret, code, _ string) (string, error) {
	if subject, ok := f[code]; ok {
		return subject, nil
	}
	return "", oauthlogin.ErrExchangeRefused
}

// scanReady configures what a line needs to offer WeChat: a public address for the callback and
// the owner's enabled app. The line itself is configured by the caller.
func scanReady(t *testing.T) func(*harness) {
	return func(h *harness) {
		previous := config.ConfigData.App.PublicBaseURL
		config.ConfigData.App.PublicBaseURL = publicBase
		t.Cleanup(func() { config.ConfigData.App.PublicBaseURL = previous })
	}
}

func (h *harness) enableApp(issuer string) {
	h.t.Helper()
	secret := "secret-" + issuer
	_, err := services.NewOAuthAppService(h.db).SaveOAuthApp("owner", issuer, "app-"+issuer, &secret, true)
	require.NoError(h.t, err)
}

func (h *harness) callback(issuer, state, code string) oauthlogin.Page {
	h.t.Helper()
	cb := &oauthlogin.Callback{DB: h.db, Tickets: h.tickets, Exchange: fakeExchanger{"code-alice": "openid-alice", "code-new": "openid-new"}}
	query := url.Values{"state": {state}}
	if code != "" {
		query.Set("code", code)
	}
	return cb.Handle(context.Background(), issuer, query, h.now)
}

func scanIdentity(issuer, ticket, device string) *termv1.IdentityPlain {
	return &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Oauth{Oauth: &termv1.OAuthIdentity{ProviderId: issuer, AuthTicket: ticket, DeviceId: device}}}
}

// startScan opens a WeChat ticket for the device and returns the pending answer.
func (h *harness) startScan(device string) *termv1.RejectPayload {
	h.t.Helper()
	result, _ := h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, "", device))
	require.Equal(h.t, termv1.Status_STATUS_AUTH_PENDING, result.Status)
	return result.Reject
}

func (h *harness) bindWechat(endUserID, subject string) {
	h.t.Helper()
	app := h.app
	require.NoError(h.t, services.NewIdentityService(h.db).BindOAuth(services.BindOAuthInput{
		App: &app, EndUserID: endUserID, Issuer: models.OAuthIssuerWechat, Subject: subject, Now: h.now,
	}))
}

func TestScanSignInWaitsForTheCallbackThenSignsTheKeyHolderIn(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		scanReady(t)(h)
		h.app.OAuthSignup = models.OAuthSignupBindOnly
	})
	h.enableApp(models.OAuthIssuerWechat)
	alice := h.createAccount("alice")
	h.bindWechat(alice.EndUser.EndUserID, "openid-alice")

	pending := h.startScan("pc-1")
	require.Equal(t, models.OAuthIssuerWechat, pending.GetIssuer())
	require.Equal(t, "app-wechat", pending.GetAppId())
	require.NotEmpty(t, pending.GetAuthTicket())
	require.NotEmpty(t, pending.GetState())
	require.NotEqual(t, pending.GetAuthTicket(), pending.GetState())
	require.Equal(t, publicBase+"/api/oauth/callback/wechat", pending.GetRedirectUri())
	require.Empty(t, pending.GetNonce(), "personal providers take no nonce")
	require.Empty(t, pending.GetCodeChallenge(), "personal providers take no PKCE")
	require.Empty(t, pending.GetAgreementUrl(), "sign-up is closed, so there is nothing to agree to")
	require.EqualValues(t, h.now.Add(oauthlogin.PollInterval).UnixMilli(), pending.GetRetryAfter())
	ticket := pending.GetAuthTicket()

	result, _ := h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, ticket, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_PENDING, result.Status, "not authorized yet")

	page := h.callback(models.OAuthIssuerWechat, pending.GetState(), "code-alice")
	require.Equal(t, oauthlogin.Page{Result: oauthlogin.ResultDone, AppName: "Line"}, page)
	require.Equal(t, oauthlogin.ResultExpired, h.callback(models.OAuthIssuerQQ, pending.GetState(), "code-alice").Result, "another issuer's callback cannot use the state")

	result, _ = h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, ticket, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_AUTH_EXPIRED, result.Status, "the ticket only works on the device that asked")

	boot := h.mustSignIn(scanIdentity(models.OAuthIssuerWechat, ticket, "pc-1"))
	session, err := h.store.Get(boot.Session.ID, h.now)
	require.NoError(t, err)
	require.Equal(t, alice.EndUser.EndUserID, session.EndUserID)
	logs := h.loginLogs()
	require.Equal(t, models.OAuthIssuerWechat, logs[len(logs)-1].LoginMethod)
	require.Equal(t, "success", logs[len(logs)-1].Status)

	result, _ = h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, ticket, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_EXPIRED, result.Status, "a ticket signs in once")
}

func TestScanSignUpCreatesAPureThirdPartyIdentityWithTheGift(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		scanReady(t)(h)
		h.app.OAuthSignup = models.OAuthSignupFull
	})
	h.enableApp(models.OAuthIssuerWechat)
	require.NoError(t, h.db.Create(&models.SignupPolicy{
		AppID: lineID, SignupMode: models.SignupModeScan, ScanIssuers: "wechat,qq", AccountKinds: "email",
		GiftEnabled: true, GiftMinutes: 60, AgreementURL: "https://line.example/terms",
	}).Error)

	pending := h.startScan("pc-1")
	require.Equal(t, "https://line.example/terms", pending.GetAgreementUrl())
	require.Equal(t, oauthlogin.ResultDone, h.callback(models.OAuthIssuerWechat, pending.GetState(), "code-new").Result)
	boot := h.mustSignIn(scanIdentity(models.OAuthIssuerWechat, pending.GetAuthTicket(), "pc-1"))

	created, err := services.NewIdentityService(h.db).FindByOAuth(lineID, models.OAuthIssuerWechat, "openid-new")
	require.NoError(t, err)
	require.Equal(t, models.EndUserModeOAuthID, created.EndUser.Mode)
	require.False(t, services.HasNativeCredential(created.Credential))
	require.True(t, created.Entitlement.TrialGrant, "the sign-up gift is a free grant")
	require.NotNil(t, created.Entitlement.ExpiresAt)
	require.WithinDuration(t, h.now.Add(time.Hour), *created.Entitlement.ExpiresAt, time.Second)
	session, err := h.store.Get(boot.Session.ID, h.now)
	require.NoError(t, err)
	require.Equal(t, created.EndUser.EndUserID, session.EndUserID)
	logs := h.loginLogs()
	require.Equal(t, "signup", logs[len(logs)-1].LoginMethod)
}

func TestScanWithAnUnknownAccountOnABindOnlyLineAnswers32(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		scanReady(t)(h)
		h.app.OAuthSignup = models.OAuthSignupBindOnly
	})
	h.enableApp(models.OAuthIssuerWechat)
	pending := h.startScan("pc-1")
	h.callback(models.OAuthIssuerWechat, pending.GetState(), "code-new")
	result, _ := h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, pending.GetAuthTicket(), "pc-1"))
	require.Equal(t, termv1.Status_STATUS_SIGNUP_CLOSED, result.Status)
	var count int64
	require.NoError(t, h.db.Model(&models.EndUser{}).Count(&count).Error)
	require.Zero(t, count, "nobody was created")
}

func TestDeclinedOrFailedAuthorizationAnswers33OnTheNextPoll(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		scanReady(t)(h)
		h.app.OAuthSignup = models.OAuthSignupFull
	})
	h.enableApp(models.OAuthIssuerWechat)

	declined := h.startScan("pc-1")
	require.Equal(t, oauthlogin.Page{Result: oauthlogin.ResultDenied, AppName: "Line"}, h.callback(models.OAuthIssuerWechat, declined.GetState(), ""))
	require.Equal(t, oauthlogin.ResultDenied, h.callback(models.OAuthIssuerWechat, declined.GetState(), "code-alice").Result, "a settled ticket keeps its outcome")
	result, _ := h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, declined.GetAuthTicket(), "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)
	logs := h.loginLogs()
	require.Equal(t, oauthlogin.ReasonDenied, logs[len(logs)-1].ErrorMsg)
	result, _ = h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, declined.GetAuthTicket(), "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_EXPIRED, result.Status, "a failed ticket is gone once reported")

	refused := h.startScan("pc-1")
	require.Equal(t, oauthlogin.ResultFailed, h.callback(models.OAuthIssuerWechat, refused.GetState(), "code-unknown").Result)
	result, _ = h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, refused.GetAuthTicket(), "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)

	require.Equal(t, oauthlogin.Page{Result: oauthlogin.ResultExpired}, h.callback(models.OAuthIssuerWechat, "no-such-state", "code-alice"))
	h.cache.forget("oauth:")
	result, _ = h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, refused.GetAuthTicket(), "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_EXPIRED, result.Status, "a ticket past its window answers 28")
}

func TestScanPlatformsTheLineDoesNotOfferAnswer33(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		scanReady(t)(h)
		h.app.OAuthSignup = models.OAuthSignupFull
	})
	h.enableApp(models.OAuthIssuerWechat)
	h.enableApp(models.OAuthIssuerDouyin)
	status := func(issuer string) termv1.Status {
		result, _ := h.signIn(h.wireVersion(), scanIdentity(issuer, "", "pc-1"))
		return result.Status
	}
	require.Equal(t, termv1.Status_STATUS_AUTH_PENDING, status(models.OAuthIssuerWechat))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status(models.OAuthIssuerDouyin), "the line's scan platforms do not list Douyin")
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status(models.OAuthIssuerQQ), "the owner has no QQ app")
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status("github"), "not a provider at all")

	secret := ""
	_, err := services.NewOAuthAppService(h.db).SaveOAuthApp("owner", models.OAuthIssuerWechat, "app-wechat", &secret, false)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status(models.OAuthIssuerWechat), "a switched-off app offers nothing")
	_, err = services.NewOAuthAppService(h.db).SaveOAuthApp("owner", models.OAuthIssuerWechat, "app-wechat", &secret, true)
	require.NoError(t, err)

	config.ConfigData.App.PublicBaseURL = ""
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status(models.OAuthIssuerWechat), "no provider can call back without a public address")
	config.ConfigData.App.PublicBaseURL = publicBase

	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("oauth_signup", models.OAuthSignupOff).Error)
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status(models.OAuthIssuerWechat), "a line switched off takes no third-party sign-in")
	logs := h.loginLogs()
	require.Equal(t, "mode_closed", logs[len(logs)-1].ErrorMsg)
}

func TestFullQuotaKeepsTheTicketForAConfirmedSwitch(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		midMonth(h)
		scanReady(t)(h)
		h.app.OAuthSignup = models.OAuthSignupBindOnly
	})
	h.enableApp(models.OAuthIssuerWechat)
	alice := h.createAccount("alice")
	h.bindWechat(alice.EndUser.EndUserID, "openid-alice")
	h.mustSignIn(accountIdentity("alice", password, "pc-1"))

	pending := h.startScan("pc-2")
	h.callback(models.OAuthIssuerWechat, pending.GetState(), "code-alice")
	result, _ := h.signIn(h.wireVersion(), scanIdentity(models.OAuthIssuerWechat, pending.GetAuthTicket(), "pc-2"))
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, result.Status)
	h.mustSignIn(confirmed(scanIdentity(models.OAuthIssuerWechat, pending.GetAuthTicket(), "pc-2")))
	require.EqualValues(t, 1, h.liveChains(alice.EndUser.EndUserID))
	require.Equal(t, 1, h.entitlementOf(alice.EndUser.EndUserID).RebindFreeUsed)
}
