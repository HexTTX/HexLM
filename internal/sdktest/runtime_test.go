// Package sdktest runs the Go SDK's session runtime against the real terminal server: bootstrap,
// session store, daily dispatcher and messages, over HTTP and on the real clock.
package sdktest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/hexlm"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termops"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const (
	lineID   = "Hex-5d6e-7f80"
	password = "Correct-Horse-9"
)

func TestMain(m *testing.M) {
	_ = kit.InitLogger("", "error", false)
	kittest.InstallServerSecrets()
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Password.KdfMemory, config.ConfigData.Password.KdfTime = 8, 1
	// A one-second pace lets the test watch heartbeats bring messages in.
	config.ConfigData.TerminalSession.HeartbeatInterval = 1
	os.Exit(m.Run())
}

type memoryCache struct {
	mu     sync.Mutex
	values map[string]string
}

func (c *memoryCache) SetNX(_ context.Context, key string, value any, _ time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.values[key]; ok {
		return false, nil
	}
	c.values[key] = value.(string)
	return true, nil
}

func (c *memoryCache) Set(_ context.Context, key string, value any, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value.(string)
	return nil
}

func (c *memoryCache) Get(_ context.Context, key string, dest any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	value, ok := c.values[key]
	if !ok {
		return kit.ErrCacheMiss
	}
	*dest.(*string) = value
	return nil
}

func (c *memoryCache) Delete(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.values, key)
	return nil
}

type allowAll struct{}

func (allowAll) Allow(context.Context, string, int, int) (bool, error) { return true, nil }

type server struct {
	db      *gorm.DB
	store   *termsession.MemoryStore
	version *models.Version
	url     string
	tickets *oauthlogin.Tickets
}

// options adjust the line and plug in the picture check and the code delivery.
type options struct {
	app   func(*models.App)
	human termauth.HumanCheck
	codes termauth.CodeDelivery
}

func newServer(t *testing.T, opts options) *server {
	db, err := gorm.Open(sqlite.Open("file:"+strings.ReplaceAll(t.Name(), "/", "_")+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.Version{}, &models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.OAuthApp{}, &models.Entitlement{},
		&models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{},
		&models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}, &models.Purchase{}, &models.Device{},
		&models.ReissueCredential{}, &models.BootNonce{}, &models.LoginLog{}, &models.EditionBase{}, &models.Edition{}, &models.TierFeatureMap{},
		&models.CoinSpend{}, &models.TimeSpend{}, &models.PushMessage{}, &models.PushSend{}, &models.SignupPolicy{}, &models.SenderConfig{},
		&models.VerifyCode{}, &models.CodeSendLog{}, &models.RiskSignal{}, &models.Organization{}, &models.SeatGrant{}, &models.OrgProvider{},
		&models.SeatLog{}, &models.Pricing{}, &models.Coupon{}, &models.PriceSale{}, &models.MerchantConfig{}, &models.PayCapBucket{},
		&models.CloudVarEntry{}, &models.LinkHostEntry{}, &models.CredHostEntry{}, &models.TelemetryEvent{},
	))
	app := models.App{
		AppID: lineID, UserID: "owner", Name: "Line", LoginMode: "account,card", BillingMode: models.BillingModeTime,
		Status: models.AppStatusActive, DeviceQuota: 1, PinPolicy: "strict", CloudEnabled: true,
	}
	if opts.app != nil {
		opts.app(&app)
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	version, err := services.NewVersionService(db).PublishVersion(lineID, services.PublishVersionInput{VersionNumber: "1.0.0", VersionCode: 1}, time.Now())
	require.NoError(t, err)

	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))
	cache := &memoryCache{values: map[string]string{}}
	backoff := config.PasswordBackoff{Window: 15 * time.Minute, SourceThreshold: 20, AccountThreshold: 20, Base: 30 * time.Second, Max: 15 * time.Minute, MissFloor: time.Millisecond}
	bootstrap := termauth.New(termauth.Options{DB: db, Store: store, Cache: cache, Backoff: &backoff, HumanCheck: opts.human, Codes: opts.codes})
	frames := termserver.New(termserver.Options{
		Store: store, Cache: cache, Limiter: allowAll{},
		FirstAuth: bootstrap.FirstAuth(), Reissue: bootstrap.Reissue(), Releases: bootstrap,
		Daily: termops.New(termops.Options{DB: db, Cache: cache, Passwords: bootstrap, Tickets: bootstrap.Tickets()}),
	})
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, frame := frames.Serve(r.Context(), "198.51.100.20", r.Body)
		if frame == nil {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", termserver.ContentType)
		w.WriteHeader(status)
		_, _ = w.Write(frame)
	}))
	t.Cleanup(web.Close)
	return &server{db: db, store: store, version: version, url: web.URL, tickets: bootstrap.Tickets()}
}

func (s *server) config(t *testing.T, dir string) hexlm.Config {
	return hexlm.Config{
		ServerURL: s.url, SoftwareID: lineID, VersionID: s.version.VersionID, VersionKey: s.version.PublicKey,
		StoreDir: dir, StartJitter: -1,
	}
}

func (s *server) queue(t *testing.T, identity *services.Identity, content string) {
	t.Helper()
	_, err := services.NewPushService(s.db).Enqueue(services.PushInput{
		AppID: lineID, EndUserID: identity.EndUser.EndUserID, Priority: models.PushPriorityMandatory, Content: content, Now: time.Now(),
	})
	require.NoError(t, err)
}

func fetch(ctx context.Context, c *hexlm.Client) error {
	_, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_MSG_FETCH, Body: &termv1.DailyPlain_MsgFetch{MsgFetch: &termv1.MsgFetchReq{}}})
	return err
}

func TestRuntimeKeepsASessionWithTheRealServer(t *testing.T) {
	s := newServer(t, options{})
	alice, err := services.NewIdentityService(s.db).CreateEndUser(services.CreateEndUserInput{
		AppID: lineID, Mode: models.EndUserModeAccount, UserName: "alice@example.com", Password: password, Now: time.Now(),
	})
	require.NoError(t, err)
	s.queue(t, alice, "held before sign-in")

	dir := t.TempDir()
	cfg := s.config(t, dir)
	shown := make(chan hexlm.Message, 4)
	cfg.OnMessage = func(m hexlm.Message) { shown <- m }
	client, err := hexlm.New(cfg)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, client.SignIn(ctx, &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{
		Account: &termv1.AccountIdentity{UserName: "alice@example.com", UserPass: password}}}))

	waitMessage := func(want string) {
		t.Helper()
		select {
		case m := <-shown:
			require.Equal(t, want, m.Content)
		case <-time.After(10 * time.Second):
			t.Fatalf("%q never shown", want)
		}
	}
	waitMessage("held before sign-in")
	// A message queued once the first round of fetching is over reaches the idle client only
	// through the heartbeat hint, so it takes at least most of a one-second beat.
	time.Sleep(300 * time.Millisecond)
	queued := time.Now()
	s.queue(t, alice, "sent while idle")
	waitMessage("sent while idle")
	require.Greater(t, time.Since(queued), 200*time.Millisecond, "the idle message came without a heartbeat")

	// A flushed session store is rebuilt from the device chain without the password.
	require.Positive(t, s.store.Remove(termsession.Match{AppIDs: []string{lineID}}))
	require.NoError(t, fetch(ctx, client))
	var chains int64
	require.NoError(t, s.db.Model(&models.ReissueCredential{}).Where("app_id = ?", lineID).Count(&chains).Error)
	require.EqualValues(t, 1, chains, "the rebuild rotated the same chain")

	// Closing the last instance ends the session on the server at once.
	require.NoError(t, client.Close())
	require.Empty(t, s.store.List(termsession.Match{AppIDs: []string{lineID}}, time.Now()))

	// The next start resumes from the stored chain.
	again, err := hexlm.New(s.config(t, dir))
	require.NoError(t, err)
	defer func() { _ = again.Close() }()
	require.NoError(t, again.Resume(ctx))
	require.NoError(t, fetch(ctx, again))
	require.Len(t, s.store.List(termsession.Match{AppIDs: []string{lineID}}, time.Now()), 1)
}
