package sdktest

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/hexlm"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/oauthlogin"

	"github.com/stretchr/testify/require"
)

func TestSignUpAndActionsWithTheRealServer(t *testing.T) {
	box := &Inbox{}
	s := newServer(t, Options{HumanCheck: FakeHuman{}, CodeDelivery: box, App: func(a *models.App) { a.OAuthSignup = models.OAuthSignupFull }})
	require.NoError(t, s.SetSignupMode(models.SignupModeAccount))
	require.NoError(t, s.AddSender(models.SenderChannelEmail, models.SenderProviderSMTP))

	client, err := hexlm.New(s.config(t.TempDir()))
	require.NoError(t, err)
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err = client.RequestSignUpCode(ctx, "bob@example.com", hexlm.HumanAnswer{})
	var check *hexlm.HumanCheck
	require.ErrorAs(t, err, &check)
	require.Equal(t, "q1", check.ID)
	require.Equal(t, "https://example.com/terms", check.AgreementURL)
	sent, err := client.RequestSignUpCode(ctx, "bob@example.com", hexlm.HumanAnswer{ID: check.ID, Text: "right"})
	require.NoError(t, err)
	require.True(t, sent.RetryAfter.After(time.Now()))
	require.Eventually(t, func() bool { return box.Last() != "" }, 5*time.Second, 20*time.Millisecond)
	require.NoError(t, client.SignUp(ctx, "bob@example.com", box.Last(), "Fresh-Horse-42", hexlm.SignInOptions{}))

	require.NoError(t, client.ChangePassword(ctx, "Fresh-Horse-42", "Newer-Horse-43"))
	optedOut, err := client.SetPromoOptOut(ctx, true)
	require.NoError(t, err)
	require.True(t, optedOut)
	require.NoError(t, client.StoreVar(ctx, "theme", "dark"))
	values, err := client.FetchVars(ctx, "theme")
	require.NoError(t, err)
	require.Equal(t, "dark", values["theme"])
	for _, kind := range []string{"open", "export", "export"} {
		require.NoError(t, client.Track(hexlm.Event{Type: kind, Extra: map[string]string{"from": "test"}}))
	}
	require.NoError(t, client.Flush(ctx))
	events, err := s.Telemetry()
	require.NoError(t, err)
	require.EqualValues(t, 3, events)

	// The new password signs in on the next start; the old one does not.
	require.NoError(t, client.SignOut(ctx))
	err = client.SignInAccount(ctx, "bob@example.com", "Fresh-Horse-42", hexlm.SignInOptions{})
	var refusal *hexlm.StatusError
	require.True(t, errors.As(err, &refusal), "%v", err)
	require.NoError(t, client.SignInAccount(ctx, "bob@example.com", "Newer-Horse-43", hexlm.SignInOptions{}))
}

func TestScanSignInWithTheRealServer(t *testing.T) {
	previous := config.ConfigData.App.PublicBaseURL
	config.ConfigData.App.PublicBaseURL = "https://hexlm.example"
	t.Cleanup(func() { config.ConfigData.App.PublicBaseURL = previous })
	s := newServer(t, Options{App: func(a *models.App) { a.OAuthSignup = models.OAuthSignupFull }})
	require.NoError(t, s.SetSignupMode(models.SignupModeScan))
	require.NoError(t, s.AddWechatApp())

	client, err := hexlm.New(s.config(t.TempDir()))
	require.NoError(t, err)
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// The user scans: the callback the provider would make lands while the SDK polls.
	var link string
	callback := make(chan oauthlogin.Page, 1)
	show := func(p hexlm.OAuthPrompt) {
		link = p.URL
		parsed, err := url.Parse(p.URL)
		if err != nil {
			callback <- oauthlogin.Page{}
			return
		}
		go func() {
			callback <- s.CompleteOAuth(context.Background(), models.OAuthIssuerWechat, parsed.Query().Get("state"), "code-1", FakeExchanger{"code-1": "openid-1"})
		}()
	}
	require.NoError(t, client.SignInOAuth(ctx, hexlm.ProviderWechat, hexlm.OAuthHandlers{Show: show}, hexlm.SignInOptions{}))
	require.Equal(t, oauthlogin.ResultDone, (<-callback).Result)
	require.Contains(t, link, "https://open.weixin.qq.com/connect/qrconnect?")
	require.Contains(t, link, "redirect_uri="+url.QueryEscape("https://hexlm.example/api/oauth/callback/wechat"))

	var bound int64
	require.NoError(t, s.DB.Model(&models.OAuthBinding{}).Where("app_id = ? AND subject_id = ?", LineID, "openid-1").Count(&bound).Error)
	require.EqualValues(t, 1, bound, "the scan opened an identity with the provider key")
	bindings, err := client.OAuthBindings(ctx)
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	require.Equal(t, models.OAuthIssuerWechat, bindings[0].GetProviderId())
}
