package sdktest

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/hexlm"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"
	"hexlm/internal/termauth"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// fakeHuman asks one question whose right answer is "right".
type fakeHuman struct{}

func (fakeHuman) Ask(context.Context) (string, []byte, error) { return "q1", []byte("png"), nil }

func (fakeHuman) Check(_ context.Context, proof string) (bool, error) {
	return proof == "q1:right", nil
}

// inbox keeps the codes that would have gone out.
type inbox struct {
	mu   sync.Mutex
	jobs []termauth.CodeJob
}

func (b *inbox) Deliver(job termauth.CodeJob) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.jobs = append(b.jobs, job)
}

func (b *inbox) last() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.jobs) == 0 {
		return ""
	}
	return b.jobs[len(b.jobs)-1].Code
}

func addSender(t *testing.T, db *gorm.DB, channel, provider string) {
	t.Helper()
	secret, err := kit.EncryptKey("secret")
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.SenderConfig{
		ID: channel + "-sender", UserID: "owner", Channel: channel, Provider: provider, Name: channel, Secret: secret, Enabled: true,
	}).Error)
}

func TestSignUpAndActionsWithTheRealServer(t *testing.T) {
	box := &inbox{}
	s := newServer(t, Options{HumanCheck: fakeHuman{}, CodeDelivery: box, App: func(a *models.App) { a.OAuthSignup = models.OAuthSignupFull }})
	require.NoError(t, s.DB.Create(&models.SignupPolicy{
		AppID: LineID, SignupMode: models.SignupModeAccount, AccountKinds: "email", AgreementURL: "https://example.com/terms",
	}).Error)
	addSender(t, s.DB, models.SenderChannelEmail, models.SenderProviderSMTP)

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
	require.Eventually(t, func() bool { return box.last() != "" }, 5*time.Second, 20*time.Millisecond)
	require.NoError(t, client.SignUp(ctx, "bob@example.com", box.last(), "Fresh-Horse-42", hexlm.SignInOptions{}))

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
	var events int64
	require.NoError(t, s.DB.Model(&models.TelemetryEvent{}).Where("app_id = ?", LineID).Count(&events).Error)
	require.EqualValues(t, 3, events)

	// The new password signs in on the next start; the old one does not.
	require.NoError(t, client.SignOut(ctx))
	err = client.SignInAccount(ctx, "bob@example.com", "Fresh-Horse-42", hexlm.SignInOptions{})
	var refusal *hexlm.StatusError
	require.True(t, errors.As(err, &refusal), "%v", err)
	require.NoError(t, client.SignInAccount(ctx, "bob@example.com", "Newer-Horse-43", hexlm.SignInOptions{}))
}

// fakeExchanger answers one code with one provider subject.
type fakeExchanger map[string]string

func (f fakeExchanger) Exchange(_ context.Context, _ services.OAuthAppSecret, code, _ string) (string, error) {
	if subject, ok := f[code]; ok {
		return subject, nil
	}
	return "", oauthlogin.ErrExchangeRefused
}

func TestScanSignInWithTheRealServer(t *testing.T) {
	previous := config.ConfigData.App.PublicBaseURL
	config.ConfigData.App.PublicBaseURL = "https://hexlm.example"
	t.Cleanup(func() { config.ConfigData.App.PublicBaseURL = previous })
	s := newServer(t, Options{App: func(a *models.App) { a.OAuthSignup = models.OAuthSignupFull }})
	require.NoError(t, s.DB.Create(&models.SignupPolicy{AppID: LineID, SignupMode: models.SignupModeScan, ScanIssuers: "wechat"}).Error)
	secret := "secret-wechat"
	_, err := services.NewOAuthAppService(s.DB).SaveOAuthApp("owner", models.OAuthIssuerWechat, "app-wechat", &secret, true)
	require.NoError(t, err)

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
			cb := &oauthlogin.Callback{DB: s.DB, Tickets: s.Tickets, Exchange: fakeExchanger{"code-1": "openid-1"}}
			callback <- cb.Handle(context.Background(), models.OAuthIssuerWechat, url.Values{"state": {parsed.Query().Get("state")}, "code": {"code-1"}}, time.Now())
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
