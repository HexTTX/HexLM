package termops_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

type fakeExchanger map[string]string

func (f fakeExchanger) Exchange(_ context.Context, _ services.OAuthAppSecret, code, _ string) (string, error) {
	if subject, ok := f[code]; ok {
		return subject, nil
	}
	return "", oauthlogin.ErrExchangeRefused
}

// offerWechat gives the line a public callback and the owner an enabled WeChat app.
func (h *harness) offerWechat() {
	h.t.Helper()
	previous := config.ConfigData.App.PublicBaseURL
	config.ConfigData.App.PublicBaseURL = "https://hexlm.example"
	h.t.Cleanup(func() { config.ConfigData.App.PublicBaseURL = previous })
	secret := "secret"
	_, err := services.NewOAuthAppService(h.db).SaveOAuthApp("owner", models.OAuthIssuerWechat, "app-wechat", &secret, true)
	require.NoError(h.t, err)
}

func (h *harness) settle(state, code string) {
	h.t.Helper()
	cb := &oauthlogin.Callback{DB: h.db, Tickets: h.tickets, Exchange: fakeExchanger{"code-1": "openid-1", "code-2": "openid-2"}}
	cb.Handle(context.Background(), models.OAuthIssuerWechat, url.Values{"state": {state}, "code": {code}}, h.now)
}

func bindReq(opID, ticket string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_OAUTH_BIND, OpId: opID,
		Body: &termv1.DailyPlain_OauthBind{OauthBind: &termv1.OAuthBindReq{ProviderId: models.OAuthIssuerWechat, AuthTicket: ticket}}}
}

func unbindReq(opID, proof string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_OAUTH_UNBIND, OpId: opID,
		Body: &termv1.DailyPlain_OauthUnbind{OauthUnbind: &termv1.OAuthUnbindReq{ProviderId: models.OAuthIssuerWechat, NativeProof: proof}}}
}

func listReq() *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_OAUTH_LIST, Body: &termv1.DailyPlain_OauthList{OauthList: &termv1.OAuthListReq{}}}
}

// bind runs a whole binding: start, callback, final poll, all under one OpID.
func (h *harness) bind(session *termclient.Session, opID, code string) (*termclient.Result, *termv1.DailyResult) {
	h.t.Helper()
	started, _ := h.act(session, bindReq(opID, ""))
	require.Equal(h.t, termv1.Status_STATUS_AUTH_PENDING, started.Status)
	h.settle(started.Reject.GetState(), code)
	return h.act(session, bindReq(opID, started.Reject.GetAuthTicket()))
}

func TestBindingPollsLikeASignInAndKeepsOnlyTheFinalAnswer(t *testing.T) {
	h := newHarness(t)
	h.offerWechat()
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)

	started, _ := h.act(session, bindReq("op-bind", ""))
	require.Equal(t, termv1.Status_STATUS_AUTH_PENDING, started.Status)
	require.Equal(t, "app-wechat", started.Reject.GetAppId())
	require.Equal(t, "https://hexlm.example/api/oauth/callback/wechat", started.Reject.GetRedirectUri())
	ticket := started.Reject.GetAuthTicket()
	polled, _ := h.act(session, bindReq("op-bind", ticket))
	require.Equal(t, termv1.Status_STATUS_AUTH_PENDING, polled.Status, "a pending answer is not remembered under the OpID")

	other := h.signIn(h.createAccount("bob", ""))
	h.settle(started.Reject.GetState(), "code-1")
	stolen, _ := h.act(other, bindReq("op-steal", ticket))
	require.Equal(t, termv1.Status_STATUS_AUTH_EXPIRED, stolen.Status, "the ticket belongs to the session that asked")

	done, body := h.act(session, bindReq("op-bind", ticket))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, done.Status)
	require.False(t, body.GetOauthBind().GetAlreadyBound())
	replayed, body := h.act(session, bindReq("op-bind", ticket))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, replayed.Status, "the final answer is replayed")
	require.False(t, body.GetOauthBind().GetAlreadyBound())

	again, body := h.act(session, bindReq("op-again", ""))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, again.Status, "a second WeChat is refused before any scan")
	require.True(t, body.GetOauthBind().GetAlreadyBound())

	listed, body := h.act(session, listReq())
	require.Equal(t, termv1.Status_STATUS_SUCCESS, listed.Status)
	require.Len(t, body.GetOauthList().GetBindings(), 1)
	require.Equal(t, models.OAuthIssuerWechat, body.GetOauthList().GetBindings()[0].GetProviderId())
	require.EqualValues(t, h.now.UnixMilli(), body.GetOauthList().GetBindings()[0].GetBoundAt())

	taken, _ := h.bind(other, "op-bob", "code-1")
	require.Equal(t, termv1.Status_STATUS_SUBJECT_TAKEN, taken.Status, "one WeChat account points at one identity")
}

func TestHardKeysAndSharedAccountsTakeNoPersonalKey(t *testing.T) {
	h := newHarness(t)
	h.offerWechat()
	shared := h.signIn(h.createAccount("desk", "org-1"))
	refused, _ := h.act(shared, bindReq("op-1", ""))
	require.Equal(t, termv1.Status_STATUS_SHARED_CRED_LOCKED, refused.Status)

	dog, err := services.NewIdentityService(h.db).CreateEndUser(services.CreateEndUserInput{
		AppID: lineID, Mode: models.EndUserModeHardKey, DogSerial: "DOG-1", DogKeyVer: "ed25519",
		DogID: "3b6a27bcceb6a42d62a3a8d02a6f0d73653215771de243a63ac048a18b59da29", Now: h.now,
	})
	require.NoError(t, err)
	refused, _ = h.act(h.signIn(dog), bindReq("op-2", ""))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, refused.Status)
}

func TestUnbindingNeedsTheNativeCredentialAndKeepsTheLastKey(t *testing.T) {
	h := newHarness(t)
	h.offerWechat()
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)
	done, _ := h.bind(session, "op-bind", "code-1")
	require.Equal(t, termv1.Status_STATUS_SUCCESS, done.Status)

	wrong, _ := h.act(session, unbindReq("op-u1", "not-it"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, wrong.Status, "an account proves its password first")
	right, _ := h.act(session, unbindReq("op-u2", password))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, right.Status)
	_, body := h.act(session, listReq())
	require.Empty(t, body.GetOauthList().GetBindings())
	nothing, _ := h.act(session, unbindReq("op-u3", ""))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, nothing.Status, "no key of that provider is nothing to remove")

	// A pure third-party identity has no credential of its own: its only key stays.
	app := models.App{AppID: lineID, UserID: "owner"}
	pure, _, err := services.NewIdentityService(h.db).ScanSignUp(services.ScanSignUpInput{App: &app, Issuer: models.OAuthIssuerWechat, Subject: "openid-9", Now: h.now})
	require.NoError(t, err)
	locked, _ := h.act(h.signIn(pure), unbindReq("op-u4", ""))
	require.Equal(t, termv1.Status_STATUS_LAST_KEY_LOCKED, locked.Status)
}
