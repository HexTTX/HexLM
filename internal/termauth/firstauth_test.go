package termauth_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"
	"hexlm/internal/termtest"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

const (
	lineID   = "Hex-1a2b-3c4d"
	source   = "198.51.100.9"
	password = "Correct-Horse-9"
)

func TestMain(m *testing.M) {
	_ = kit.InitLogger("", "error", false)
	kittest.InstallServerSecrets()
	// Device chains remember turned-over keys in the process-wide cache, as they do in production.
	kit.SetGlobalCacheManager(kit.NewCacheManager(kit.NewMemoryCache(), nil))
	config.ConfigData = config.DefaultConfig()
	// Fast password hashing keeps the suite quick; the cost is not what is under test.
	config.ConfigData.Password.KdfMemory, config.ConfigData.Password.KdfTime = 8, 1
	os.Exit(m.Run())
}

// memoryCache keeps strings only, which is all the bootstrap paths store. Expiry is up to the
// test, which drops entries to act out a window running out.
type memoryCache struct {
	mu     sync.Mutex
	values map[string]string
	ttls   map[string]time.Duration
}

func (c *memoryCache) SetNX(_ context.Context, key string, value any, ttl time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.values[key]; ok {
		return false, nil
	}
	c.values[key] = value.(string)
	if c.ttls != nil {
		c.ttls[key] = ttl
	}
	return true, nil
}

func (c *memoryCache) Set(_ context.Context, key string, value any, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value.(string)
	if c.ttls != nil {
		c.ttls[key] = ttl
	}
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

// forget drops every entry whose key starts with prefix.
func (c *memoryCache) forget(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.values {
		if strings.HasPrefix(key, prefix) {
			delete(c.values, key)
		}
	}
}

type allowAll struct{}

func (allowAll) Allow(context.Context, string, int, int) (bool, error) { return true, nil }

type harness struct {
	t             *testing.T
	db            *gorm.DB
	now           time.Time
	store         *termsession.MemoryStore
	storeOverride termsession.Store
	server        *termserver.Server
	app     models.App
	version *models.Version
	slept   []time.Duration
	backoff config.PasswordBackoff
	cache   *memoryCache
	// human and codes replace the picture check and the background sending when set.
	human termauth.HumanCheck
	codes termauth.CodeDelivery
	// lastStatus is the status of the last code request.
	lastStatus termv1.Status
	// tickets are the third-party tickets the bootstrap and the callback share.
	tickets *oauthlogin.Tickets
}

func newHarness(t *testing.T, configure func(*harness)) *harness {
	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.Version{}, &models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.OAuthApp{}, &models.Entitlement{},
		&models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}, &models.Purchase{}, &models.Device{}, &models.ReissueCredential{},
		&models.BootNonce{}, &models.LoginLog{}, &models.EditionBase{}, &models.Edition{}, &models.TierFeatureMap{}, &models.CoinSpend{}, &models.TimeSpend{},
		&models.PushMessage{}, &models.SignupPolicy{}, &models.SenderConfig{}, &models.VerifyCode{}, &models.CodeSendLog{},
		&models.RiskSignal{}, &models.Organization{}, &models.SeatGrant{}, &models.OrgProvider{}, &models.SeatLog{},
	))
	h := &harness{
		t: t, db: db, now: time.Now().Truncate(time.Millisecond), store: termsession.NewMemoryStore(),
		app: models.App{
			AppID: lineID, UserID: "owner", Name: "Line", LoginMode: "account,card", BillingMode: models.BillingModeTime,
			Status: models.AppStatusActive, DeviceQuota: 1, PinPolicy: "strict",
		},
		backoff: config.PasswordBackoff{
			Window: 15 * time.Minute, SourceThreshold: 2, AccountThreshold: 20,
			Base: 30 * time.Second, Max: 15 * time.Minute, MissFloor: 300 * time.Millisecond,
		},
	}
	if configure != nil {
		configure(h)
	}
	require.NoError(t, db.Create(&h.app).Error)
	h.version, err = services.NewVersionService(db).PublishVersion(lineID, services.PublishVersionInput{VersionNumber: "1.0.0", VersionCode: 1}, h.now)
	require.NoError(t, err)

	admission := config.AdmissionLimits{
		AdmitCapAccount: 4, AdmitCapLookup: 4, TrialAdmit: 2, Argon2Pool: 2, PoolCap: 8, PerLine: 8,
		RetryBase: 2 * time.Second, JitterCap: 3 * time.Second,
	}
	h.cache = &memoryCache{values: map[string]string{}, ttls: map[string]time.Duration{}}
	h.tickets = oauthlogin.NewTickets(func() oauthlogin.Cache { return h.cache })
	activeStore := termsession.Store(h.store)
	if h.storeOverride != nil {
		activeStore = h.storeOverride
	}
	bootstrap := termauth.New(termauth.Options{
		DB: db, Store: activeStore, Cache: h.cache,
		Admission: &admission, Backoff: &h.backoff,
		// The clock stands still, so every unknown name waits out the whole floor.
		Clock:      func() time.Time { return h.now },
		Sleep:      func(_ context.Context, d time.Duration) { h.slept = append(h.slept, d) },
		HumanCheck: h.human,
		Codes:      h.codes,
		Tickets:    h.tickets,
	})
	h.server = termserver.New(termserver.Options{
		Store: activeStore, Limiter: allowAll{}, Now: func() time.Time { return h.now },
		Limits: func() termserver.Limits {
			limits := termserver.LimitsFromConfig()
			limits.SrcGateThreshold = 1000
			return limits
		},
		FirstAuth:      bootstrap.FirstAuth(),
		Reissue:        bootstrap.Reissue(),
		Releases:       bootstrap,
		RejectSigner:   bootstrap.SignReject,
		GraceRefresher: bootstrap.RefreshGraceGrant,
	})
	return h
}

func (h *harness) wireVersion() termclient.Version {
	return termclient.Version{SoftwareID: termclient.WireID(lineID), VersionID: termclient.WireID(h.version.VersionID), PublicKey: h.version.PublicKey}
}

func accountIdentity(name, pass, device string) *termv1.IdentityPlain {
	return &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{Account: &termv1.AccountIdentity{UserName: name, UserPass: pass, DeviceId: device}}}
}

func cardIdentity(number, device string) *termv1.IdentityPlain {
	return &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_OneCard{OneCard: &termv1.OneCardIdentity{CardNumber: number, DeviceId: device}}}
}

// signIn sends a first authentication and returns the checked result, with the bootstrap on
// success.
func (h *harness) signIn(version termclient.Version, identity *termv1.IdentityPlain) (*termclient.Result, *termclient.Bootstrap) {
	h.t.Helper()
	req, err := termclient.NewFirstAuth(version, identity, h.now)
	require.NoError(h.t, err)
	return h.send(req)
}

func (h *harness) send(req *termclient.FirstAuth) (*termclient.Result, *termclient.Bootstrap) {
	h.t.Helper()
	status, frame := h.server.Serve(context.Background(), source, bytes.NewReader(req.Frame))
	require.Equal(h.t, http.StatusOK, status)
	result, boot, err := req.Read(frame)
	require.NoError(h.t, err)
	return result, boot
}

func (h *harness) mustSignIn(identity *termv1.IdentityPlain) *termclient.Bootstrap {
	h.t.Helper()
	result, boot := h.signIn(h.wireVersion(), identity)
	require.Equal(h.t, termv1.Status_STATUS_SUCCESS, result.Status, "reject %v", result.Reject)
	return boot
}

func (h *harness) heartbeat(session *termclient.Session) termv1.Status {
	h.t.Helper()
	req, err := session.Heartbeat(h.now)
	require.NoError(h.t, err)
	_, frame := h.server.Serve(context.Background(), source, bytes.NewReader(req.Frame))
	result, err := session.ReadHeartbeat(req, frame)
	require.NoError(h.t, err)
	return result.Status
}

func (h *harness) createAccount(name string) *services.Identity {
	h.t.Helper()
	identity, err := services.NewIdentityService(h.db).CreateEndUser(services.CreateEndUserInput{
		AppID: lineID, Mode: models.EndUserModeAccount, UserName: name, Password: password, Now: h.now,
	})
	require.NoError(h.t, err)
	return identity
}

// mintCard issues one card of kind whose purchase grants a month of time: a store sale for a paid
// card, an issue for a trial card.
func (h *harness) mintCard(kind string) string {
	h.t.Helper()
	channel := models.PurchaseChannelStore
	if kind == models.RedeemCodeKindTrial {
		channel = models.PurchaseChannelIssue
	}
	return h.mintOnPurchase(kind, models.Purchase{
		AppID: lineID, Channel: channel, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, Quantity: 1,
	})
}

// mintOnPurchase writes the purchase as fulfilled now and mints one card of kind on it.
func (h *harness) mintOnPurchase(kind string, purchase models.Purchase) string {
	h.t.Helper()
	fulfilledAt := h.now
	purchase.Status, purchase.FulfilledAt = models.PurchaseStatusFulfilled, &fulfilledAt
	services.PreparePurchase(&purchase, h.now)
	require.NoError(h.t, h.db.Create(&purchase).Error)
	minted, err := services.NewPurchaseRedeemCodeService(h.db).Mint(services.MintInput{
		AppID: lineID, PurchaseID: purchase.PurchaseID, Kind: kind, Count: 1, ExpiresAt: h.now.Add(24 * time.Hour), Now: h.now,
	})
	require.NoError(h.t, err)
	h.now = h.now.Add(time.Microsecond)
	return minted[0].Code
}

func (h *harness) loginLogs() []models.LoginLog {
	var logs []models.LoginLog
	require.NoError(h.t, h.db.Order("id").Find(&logs).Error)
	return logs
}

func TestAccountSignInOpensAChainAndASession(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")

	boot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(boot.Session), "the delivered session works")

	session, err := h.store.Get(boot.Session.ID, h.now)
	require.NoError(t, err)
	require.Equal(t, alice.EndUser.EndUserID, session.EndUserID)
	require.Equal(t, h.version.VersionID, session.VersionID)
	var chain models.ReissueCredential
	require.NoError(t, h.db.Take(&chain, "chain_id = ?", session.ChainID).Error)
	require.Equal(t, boot.ReissueKeyID, chain.ReissueKeyID)
	require.Len(t, boot.ReissueKey, services.ReissueKeySize)
	require.True(t, session.HardExpiresAt.Equal(chain.ExpiresAt), "the chain's end is the session's hard end")
	require.False(t, session.ExpiresAt.After(session.HardExpiresAt))

	require.NotNil(t, boot.Rights)
	require.Nil(t, boot.Rights.ActiveTier, "nothing bought yet")
	require.Nil(t, boot.Rights.CoinBalance, "a time-billed line shows no coins")
	require.Nil(t, boot.Rights.Level, "a line without user levels carries no level")

	// FirstAuth delivers a server-signed EntitlementLease verifiable with the version public key.
	signPub, _, err := termcrypto.ParsePublicKey(h.version.PublicKey)
	require.NoError(t, err)
	require.True(t, termcrypto.VerifyLease(signPub, boot.Lease, boot.LeaseSig))
	var lease termv1.EntitlementLease
	require.NoError(t, proto.Unmarshal(boot.Lease, &lease))
	require.Equal(t, termclient.WireID(lineID), lease.GetSoftwareId())
	require.Equal(t, termclient.WireID(h.version.VersionID), lease.GetVersionId())
	require.Equal(t, alice.EndUser.EndUserID, lease.GetEndUserId())
	require.Equal(t, boot.Session.ID, lease.GetSessionId())
	require.EqualValues(t, h.now.UnixMilli(), lease.GetIssuedAtMs())
	require.GreaterOrEqual(t, lease.GetExpiresAtMs(), uint64(h.now.Add(5*time.Minute).UnixMilli()))
	require.Empty(t, boot.GraceGrant, "non-hardkey accounts receive no offline grace grant")

	var nonces int64
	require.NoError(t, h.db.Model(&models.BootNonce{}).Count(&nonces).Error)
	require.EqualValues(t, 1, nonces)
	logs := h.loginLogs()
	require.Len(t, logs, 1)
	require.Equal(t, models.LoginLog{
		ID: logs[0].ID, CreatedAt: logs[0].CreatedAt, UpdatedAt: logs[0].UpdatedAt,
		AppID: lineID, UserID: alice.EndUser.EndUserID, Username: "alice", DeviceID: session.DeviceID, IP: source, ClientIP: source,
		ClientVersion: "1.0.0", LoginMethod: "password", Status: "success",
	}, logs[0])
	var endUser models.EndUser
	require.NoError(t, h.db.Take(&endUser, "end_user_id = ?", alice.EndUser.EndUserID).Error)
	require.NotNil(t, endUser.LastSeenAt)

	// The stored, hyphenated IDs are accepted as well as the wire form.
	stored := termclient.Version{SoftwareID: lineID, VersionID: h.version.VersionID, PublicKey: h.version.PublicKey}
	result, _ := h.signIn(stored, accountIdentity("alice", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
}

func TestAccountsSignInByEmailWithoutLoggingIt(t *testing.T) {
	h := newHarness(t, nil)
	_, err := services.NewIdentityService(h.db).CreateEndUser(services.CreateEndUserInput{
		AppID: lineID, Mode: models.EndUserModeAccount, Email: "bob@example.com", Password: password, Now: h.now,
	})
	require.NoError(t, err)
	h.mustSignIn(accountIdentity("Bob@Example.com", password, "pc-1"))
	logs := h.loginLogs()
	require.Len(t, logs, 1)
	require.Equal(t, "success", logs[0].Status)
	require.Empty(t, logs[0].Username, "a contact the database keeps sealed never reaches the log")
}
func TestReplayedFirstAuthenticationIsRefused(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	req, err := termclient.NewFirstAuth(h.wireVersion(), accountIdentity("alice", password, "pc-1"), h.now)
	require.NoError(t, err)
	result, _ := h.send(req)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	result, _ = h.send(req)
	require.Equal(t, termv1.Status_STATUS_REPLAYED, result.Status)

	var chains int64
	require.NoError(t, h.db.Model(&models.ReissueCredential{}).Count(&chains).Error)
	require.EqualValues(t, 1, chains, "the replay opened nothing")
}

func TestVersionCheckRunsBeforeDecryption(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	identity := accountIdentity("alice", password, "pc-1")

	unknown := h.wireVersion()
	unknown.VersionID = "vr00000000"
	result, _ := h.signIn(unknown, identity)
	require.Equal(t, termv1.Status_STATUS_VERSION_UNKNOWN, result.Status)
	otherLine := h.wireVersion()
	otherLine.SoftwareID = "Hex99999999"
	result, _ = h.signIn(otherLine, identity)
	require.Equal(t, termv1.Status_STATUS_VERSION_UNKNOWN, result.Status, "a missing line and a missing version answer alike")

	stale, err := termclient.NewFirstAuth(h.wireVersion(), identity, h.now.Add(-49*time.Hour))
	require.NoError(t, err)
	result, _ = h.send(stale)
	require.Equal(t, termv1.Status_STATUS_CLOCK_SKEW, result.Status)

	tampered, err := termclient.NewFirstAuth(h.wireVersion(), identity, h.now)
	require.NoError(t, err)
	tampered.Frame[len(tampered.Frame)-1] ^= 1
	result, _ = h.send(tampered)
	require.Equal(t, termv1.Status_STATUS_VERIFY_FAILED, result.Status)

	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("status", "inactive").Error)
	result, _ = h.signIn(h.wireVersion(), identity)
	require.Equal(t, termv1.Status_STATUS_TENANT_GATE_CLOSED, result.Status)
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("status", models.AppStatusActive).Error)

	_, _, err = services.NewVersionService(h.db).RevokeVersion(h.version.VersionID, h.now)
	require.NoError(t, err)
	result, _ = h.signIn(h.wireVersion(), identity)
	require.Equal(t, termv1.Status_STATUS_VERSION_REVOKED, result.Status)
}

func TestWrongPasswordsAndUnknownNamesAnswerAlikeAndBackOff(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")

	result, _ := h.signIn(h.wireVersion(), accountIdentity("alice", "Wrong-Horse-1", "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)
	require.Empty(t, h.slept, "a real password check needs no padding")
	result, _ = h.signIn(h.wireVersion(), accountIdentity("nobody", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)
	require.Equal(t, []time.Duration{300 * time.Millisecond}, h.slept, "an unknown name waits out the floor")

	// Two failures from this source: the next attempt, even with the right password, waits.
	h.signIn(h.wireVersion(), accountIdentity("alice", "Wrong-Horse-2", "pc-1"))
	result, _ = h.signIn(h.wireVersion(), accountIdentity("alice", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_THROTTLED, result.Status)
	require.EqualValues(t, h.now.Add(30*time.Second).UnixMilli(), result.Reject.GetRetryAfter())
	h.signIn(h.wireVersion(), accountIdentity("nobody", password, "pc-1"))
	result, _ = h.signIn(h.wireVersion(), accountIdentity("nobody", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_THROTTLED, result.Status, "unknown names are held back the same way")

	h.now = h.now.Add(31 * time.Second)
	result, _ = h.signIn(h.wireVersion(), accountIdentity("alice", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)

	var reasons []string
	for _, log := range h.loginLogs() {
		reasons = append(reasons, log.Status+":"+log.ErrorMsg)
	}
	require.Equal(t, []string{
		"failed:wrong_password", "failed:unknown_user", "failed:wrong_password", "failed:throttled",
		"failed:unknown_user", "failed:throttled", "success:",
	}, reasons)
}

func TestClosedLoginModesAnswerAuthFailed(t *testing.T) {
	h := newHarness(t, func(h *harness) { h.app.LoginMode = "account" })
	code := h.mintCard(models.RedeemCodeKindPaid)
	result, _ := h.signIn(h.wireVersion(), cardIdentity(code, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)
	logs := h.loginLogs()
	require.Len(t, logs, 1)
	require.Equal(t, "mode_closed", logs[0].ErrorMsg)
	require.Equal(t, "card", logs[0].LoginMethod)

	oauth := &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Oauth{Oauth: &termv1.OAuthIdentity{ProviderId: "wechat", DeviceId: "pc-1"}}}
	result, _ = h.signIn(h.wireVersion(), oauth)
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status, "a line whose owner has no WeChat app offers no WeChat sign-in")
}

func TestFirstCardLoginOpensAnIdentityAndRedeemsTheCard(t *testing.T) {
	h := newHarness(t, nil)
	code := h.mintCard(models.RedeemCodeKindPaid)

	boot := h.mustSignIn(cardIdentity(code, "pc-1"))
	require.Equal(t, termv1.TimeTier_TIME_TIER_MONTH, boot.Rights.GetActiveTier())
	require.NotNil(t, boot.Rights.ExpiresAt)
	session, err := h.store.Get(boot.Session.ID, h.now)
	require.NoError(t, err)
	identity, err := services.NewIdentityService(h.db).FindByCardCode(lineID, code)
	require.NoError(t, err)
	require.Equal(t, identity.EndUser.EndUserID, session.EndUserID)
	require.Equal(t, models.EndUserModeOneCard, identity.EndUser.Mode)
	require.False(t, identity.Entitlement.TrialGrant)
	card, err := services.NewPurchaseRedeemCodeService(h.db).FindCard(lineID, code)
	require.NoError(t, err)
	require.Equal(t, identity.EndUser.EndUserID, *card.RedeemedByEndUserID)

	// The card now names that identity: signing in again finds it instead of a new one.
	h.now = h.now.Add(time.Second)
	again := h.mustSignIn(cardIdentity(strings.ToLower(code), "pc-1"))
	session, err = h.store.Get(again.Session.ID, h.now)
	require.NoError(t, err)
	require.Equal(t, identity.EndUser.EndUserID, session.EndUserID)
	var identities int64
	require.NoError(t, h.db.Model(&models.EndUser{}).Count(&identities).Error)
	require.EqualValues(t, 1, identities)

	trial := h.mintCard(models.RedeemCodeKindTrial)
	h.mustSignIn(cardIdentity(trial, "pc-2"))
	trialIdentity, err := services.NewIdentityService(h.db).FindByCardCode(lineID, trial)
	require.NoError(t, err)
	require.True(t, trialIdentity.Entitlement.TrialGrant)
}

func TestUnusableCardsAnswerAuthFailed(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	redeemed := h.mintCard(models.RedeemCodeKindPaid)
	_, err := services.NewPurchaseRedeemCodeService(h.db).Redeem(services.RedeemInput{AppID: lineID, Code: redeemed, EndUserID: alice.EndUser.EndUserID, Now: h.now})
	require.NoError(t, err)
	revoked := h.mintCard(models.RedeemCodeKindPaid)
	_, err = services.NewPurchaseRedeemCodeService(h.db).RevokeByCode(lineID, revoked, h.now)
	require.NoError(t, err)
	expired := h.mintCard(models.RedeemCodeKindPaid)

	for name, code := range map[string]string{"redeemed by an account": redeemed, "revoked": revoked, "unknown": "ABCDE-FGHJK-MNPQR-STVWX"} {
		result, _ := h.signIn(h.wireVersion(), cardIdentity(code, "pc-1"))
		require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status, name)
	}
	h.now = h.now.Add(25 * time.Hour)
	result, _ := h.signIn(h.wireVersion(), cardIdentity(expired, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status, "expired")
	var identities int64
	require.NoError(t, h.db.Model(&models.EndUser{}).Count(&identities).Error)
	require.EqualValues(t, 1, identities, "no card opened an identity")
}

func TestFreezeAndFeatureCardsOpenNoIdentity(t *testing.T) {
	h := newHarness(t, nil)
	cards := map[string]string{
		"feature": h.mintOnPurchase(models.RedeemCodeKindPaid, models.Purchase{
			AppID: lineID, Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeFeatCode, ItemCode: "Feat:export", Quantity: 1,
		}),
		"freeze": h.mintOnPurchase(models.RedeemCodeKindPaid, models.Purchase{
			AppID: lineID, Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeFreeze, ItemCode: "Freeze:7", Quantity: 1,
		}),
	}
	for name, code := range cards {
		result, _ := h.signIn(h.wireVersion(), cardIdentity(code, "pc-1"))
		require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status, name)
		card, err := services.NewPurchaseRedeemCodeService(h.db).FindCard(lineID, code)
		require.NoError(t, err)
		require.Nil(t, card.RedeemedAt, "%s card stays unused", name)
	}
	var identities int64
	require.NoError(t, h.db.Model(&models.EndUser{}).Count(&identities).Error)
	require.Zero(t, identities)
	logs := h.loginLogs()
	require.Len(t, logs, 2)
	for _, log := range logs {
		require.Equal(t, "card_not_for_login", log.ErrorMsg)
	}

	h.mustSignIn(cardIdentity(h.mintCard(models.RedeemCodeKindPaid), "pc-1"))
}

func TestADroppedIdentitySignsInOnlyAfterTheDropEnds(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	owner, ends := alice.EndUser.EndUserID, h.now.Add(6*time.Hour)
	require.NoError(t, h.db.Create(&models.EnforcementRecord{RecordID: "drop-1", EndUserID: &owner, AppID: lineID, Action: models.EnforceDrop,
		TriggeredByTag: models.EnforceTagQuotaAbuse, OccurredAt: h.now, ExpiresAt: &ends, Status: models.EnforceStatusActive}).Error)

	result, _ := h.signIn(h.wireVersion(), accountIdentity("alice", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_RISK_DROPPED, result.Status)
	require.NotNil(t, result.Reject)
	require.Equal(t, uint64(ends.UnixMilli()), result.Reject.GetRetryAfter(), "the client learns when it may come back")

	require.NoError(t, h.db.Model(&models.EnforcementRecord{}).Where("record_id = ?", "drop-1").Update("status", models.EnforceStatusDegraded).Error)
	result, _ = h.signIn(h.wireVersion(), accountIdentity("alice", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
}

func TestHeldIdentitiesAndRefusedPinsGetNoSession(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	_, err := services.NewEnforcementService(h.db).Hold(lineID, alice.EndUser.EndUserID, h.now)
	require.NoError(t, err)
	result, _ := h.signIn(h.wireVersion(), accountIdentity("alice", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_MANUAL_HOLD_FROZEN, result.Status)
	require.NoError(t, services.NewEnforcementService(h.db).Release(lineID, alice.EndUser.EndUserID, h.now))

	pinned := accountIdentity("alice", password, "pc-1")
	pinned.ObservedPin = "sha256/unexpected"
	result, _ = h.signIn(h.wireVersion(), pinned)
	require.Equal(t, termv1.Status_STATUS_CERT_PIN_REFUSED, result.Status, "strict lines refuse")
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("pin_policy", "permit").Error)
	result, _ = h.signIn(h.wireVersion(), pinned)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "permit lines issue and only log")
	require.Empty(t, h.store.List(termsession.Match{EndUserID: "nobody"}, h.now))

	// Both reports are kept with the pin the client saw, refused or not.
	var signals []models.RiskSignal
	require.NoError(t, h.db.Where("end_user_id = ?", alice.EndUser.EndUserID).Find(&signals).Error)
	require.Len(t, signals, 2)
	for _, signal := range signals {
		require.Equal(t, models.SignalPinMismatch, signal.SignalType)
		require.Equal(t, "sha256/unexpected", *signal.ReportedPin)
	}
}

func TestNewSessionsStartThrottledWhileAThrottleRuns(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	owner, expires := alice.EndUser.EndUserID, h.now.Add(time.Hour)
	require.NoError(t, h.db.Create(&models.EnforcementRecord{
		RecordID: "throttle-1", EndUserID: &owner, AppID: lineID, Action: models.EnforceThrottle,
		TriggeredByTag: models.EnforceTagProtocolAnomaly, OccurredAt: h.now, ExpiresAt: &expires, Status: models.EnforceStatusActive,
	}).Error)
	boot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	session, err := h.store.Get(boot.Session.ID, h.now)
	require.NoError(t, err)
	require.True(t, session.Throttled)

	h.now = expires.Add(time.Second)
	boot = h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	session, err = h.store.Get(boot.Session.ID, h.now)
	require.NoError(t, err)
	require.False(t, session.Throttled, "a throttle that ran out is no throttle")
}

func TestDeviceQuotaCountsChainsAndTheEditionAddsSlots(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	h.now = h.now.Add(time.Second)
	h.mustSignIn(accountIdentity("alice", password, "pc-1"))

	h.now = h.now.Add(time.Second)
	result, _ := h.signIn(h.wireVersion(), accountIdentity("alice", password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, result.Status, "signing in again on one machine took no second slot")

	editionID := "edition-pro"
	require.NoError(t, h.db.Create(&models.Edition{EditionID: editionID, AppID: lineID, Rank: 1, Code: "pro", Name: "Pro", Kind: "sale", DeviceBonus: 1, FeatCodes: "export"}).Error)
	require.NoError(t, h.db.Create(&models.EditionBase{AppID: lineID, FeatCodes: "basic"}).Error)
	expires := h.now.Add(24 * time.Hour)
	require.NoError(t, h.db.Model(&models.Entitlement{}).Where("end_user_id = ?", alice.EndUser.EndUserID).
		Updates(map[string]any{"active_edition_id": editionID, "expires_at": expires, "active_tier": models.TimeTierDays}).Error)
	h.now = h.now.Add(time.Second)
	boot := h.mustSignIn(accountIdentity("alice", password, "pc-2"))
	require.Equal(t, []string{"basic", "export"}, boot.Rights.GetFeatCodes())
}

func TestSessionQuotaKicksTheOldestSession(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		h.app.DeviceQuota = 2
		one := 1
		h.app.SessionQuota = &one
	})
	h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	h.now = h.now.Add(time.Second)
	second := h.mustSignIn(accountIdentity("alice", password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_SESSION_KICKED, h.heartbeat(first.Session))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))
}

func TestFirstAuthResponsesAreSignedByTheVersion(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	req, err := termclient.NewFirstAuth(h.wireVersion(), accountIdentity("alice", password, "pc-1"), h.now)
	require.NoError(t, err)
	_, frame := h.server.Serve(context.Background(), source, bytes.NewReader(req.Frame))
	response, err := termwire.ParseResponse(frame)
	require.NoError(t, err)
	require.Equal(t, [termwire.SignatureSize]byte{}, response.Header.Signature, "the header is zero-signed; the payload carries the signature")
	frame[len(frame)-1] ^= 1
	_, _, err = req.Read(frame)
	require.Error(t, err, "a changed byte breaks the version signature")
}

func TestLoginNamesOfOneAccountShareItsBackoff(t *testing.T) {
	h := newHarness(t, nil)
	_, err := services.NewIdentityService(h.db).CreateEndUser(services.CreateEndUserInput{
		AppID: lineID, Mode: models.EndUserModeAccount, UserName: "bob", Email: "bob@example.com", Password: password, Now: h.now,
	})
	require.NoError(t, err)
	result, _ := h.signIn(h.wireVersion(), accountIdentity("bob@example.com", "Wrong-Horse-1", "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)
	result, _ = h.signIn(h.wireVersion(), accountIdentity("bob", "Wrong-Horse-2", "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)
	result, _ = h.signIn(h.wireVersion(), accountIdentity("bob", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_THROTTLED, result.Status, "switching login names does not reset the count")
}

func TestExpiredOrganizationAdmitsNobodyAtFirstAuth(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 2, nil)
	require.NoError(t, h.db.Create(&models.EditionBase{AppID: lineID, FeatCodes: "basic"}).Error)
	ends := h.now.Add(time.Hour)
	require.NoError(t, h.db.Model(&models.Organization{}).Where("organization_id = ?", org.OrganizationID).Update("expires_at", ends).Error)

	h.register(orgs, org, "pc-1")
	h.now = h.now.Add(time.Millisecond)
	boot := h.mustSignIn(accountIdentity("lab", password, "pc-1"))
	require.True(t, boot.Rights.GetTimeValid())
	require.Equal(t, []string{"basic"}, boot.Rights.GetFeatCodes())

	// At the exact expiration boundary and past it, first auth is refused with SEAT_UNASSIGNED.
	h.now = ends
	before := len(h.seatLog())
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, "pc-1")))
	trail := h.seatLog()
	require.Len(t, trail, before+1)
	require.Equal(t, models.SeatUnassigned, trail[len(trail)-1].Outcome)
	logs := h.loginLogs()
	require.Equal(t, "org_expired", logs[len(logs)-1].ErrorMsg)

	h.now = ends.Add(time.Minute)
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, "pc-1")))

	// Extending the organization's end date admits the listed machine again.
	extended := h.now.Add(2 * time.Hour)
	require.NoError(t, h.db.Model(&models.Organization{}).Where("organization_id = ?", org.OrganizationID).Update("expires_at", extended).Error)
	h.now = h.now.Add(time.Millisecond)
	renewed := h.mustSignIn(accountIdentity("lab", password, "pc-1"))
	require.True(t, renewed.Rights.GetTimeValid())
	require.Equal(t, []string{"basic"}, renewed.Rights.GetFeatCodes())
}

func TestEnterpriseHardwareDogGetsZeroOfflineGrace(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 2, func(h *harness) {
		servesDogs(h)
		h.app.GraceWindowSeconds = 3600
	})

	personalDog, _ := h.newDog(termcrypto.DogKeyEd25519, "HK-PERSONAL")
	result, personalBoot := h.dogSignIn(labelled(personalDog.Identity(), "Personal PC"), personalDog.Sign)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.EqualValues(t, 3600*1000, personalBoot.GraceWindowMs)

	orgDog, err := termtest.NewSoftDog(termcrypto.DogKeyEd25519)
	require.NoError(t, err)
	enrolled, err := orgs.EnrollSharedDogs(lineID, org.OrganizationID, []services.DogInput{
		{Serial: "HK-ORG-1", PublicKey: orgDog.PublicKey, KeyVer: orgDog.KeyVer},
	}, h.now)
	require.NoError(t, err)
	require.NoError(t, enrolled[0].Err)

	h.now = h.now.Add(time.Millisecond)
	result, _ = h.dogSignIn(labelled(orgDog.Identity(), "Lab PC"), orgDog.Sign)
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, result.Status)
	var chain models.ReissueCredential
	require.NoError(t, h.db.Where("end_user_id = ? AND revoked_at IS NULL", enrolled[0].EndUserID).Take(&chain).Error)
	_, err = orgs.Grant(lineID, org.OrganizationID, chain.ChainID, "owner", h.now)
	require.NoError(t, err)

	h.now = h.now.Add(time.Millisecond)
	result, orgBoot := h.dogSignIn(labelled(orgDog.Identity(), "Lab PC"), orgDog.Sign)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Zero(t, orgBoot.GraceWindowMs, "shared enterprise dogs must never receive offline grace")

	h.now = h.now.Add(time.Minute)
	result, rebuilt := h.rebuild(orgBoot)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Zero(t, rebuilt.GraceWindowMs, "rebuilds for shared enterprise dogs also carry zero offline grace")
}

func TestPerUserAccountCapsConcurrentSessionsAndMemberChains(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		h.app.EnterpriseEnabled = true
	})
	t.Cleanup(termsession.SetDefault(h.store))
	orgs := services.NewOrganizationService(h.db)
	org, err := orgs.Create(lineID, services.OrganizationInput{Name: "Office", SeatCap: 3, MemberMode: models.OrgMemberPerUser}, h.now)
	require.NoError(t, err)
	_, err = orgs.CreateSharedAccount(lineID, org.OrganizationID, "alice", password, "owner", h.now)
	require.NoError(t, err)
	_, err = orgs.CreateSharedAccount(lineID, org.OrganizationID, "bob", password, "owner", h.now)
	require.NoError(t, err)

	// Two concurrent devices stay online under Alice's single seat.
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	h.now = h.now.Add(time.Second)
	second := h.mustSignIn(accountIdentity("alice", password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(first.Session))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))

	// A third concurrent device kicks the oldest session while keeping 2 live sessions under 1 seat.
	h.now = h.now.Add(time.Second)
	third := h.mustSignIn(accountIdentity("alice", password, "pc-3"))
	require.Equal(t, termv1.Status_STATUS_SESSION_KICKED, h.heartbeat(first.Session))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(third.Session))

	// Alice may register up to ChainCapPerSeat (5) live chains, not the whole org's 15.
	h.now = h.now.Add(time.Second)
	h.mustSignIn(accountIdentity("alice", password, "pc-4"))
	h.now = h.now.Add(time.Second)
	h.mustSignIn(accountIdentity("alice", password, "pc-5"))
	h.now = h.now.Add(time.Second)
	require.Equal(t, termv1.Status_STATUS_CHAIN_CAP_REACHED, h.status(accountIdentity("alice", password, "pc-6")))
	logs := h.loginLogs()
	require.Equal(t, "chain_cap_reached", logs[len(logs)-1].ErrorMsg)

	// Re-signing on an already registered device still works.
	h.now = h.now.Add(time.Second)
	h.mustSignIn(accountIdentity("alice", password, "pc-1"))

	// Another member in the same organization still gets their own 5-chain budget.
	for _, device := range []string{"bob-1", "bob-2", "bob-3", "bob-4", "bob-5"} {
		h.now = h.now.Add(time.Second)
		h.mustSignIn(accountIdentity("bob", password, device))
	}
	h.now = h.now.Add(time.Second)
	require.Equal(t, termv1.Status_STATUS_CHAIN_CAP_REACHED, h.status(accountIdentity("bob", password, "bob-6")))
}

func TestBootstrapAndEndedSessionRejectionsCarryVersionSignature(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		h.app.DeviceQuota = 2
		one := 1
		h.app.SessionQuota = &one
	})
	t.Cleanup(termsession.SetDefault(h.store))
	alice := h.createAccount("alice")

	// Wrong password bootstrap rejection is signed with the version key.
	req, err := termclient.NewFirstAuth(h.wireVersion(), accountIdentity("alice", "Wrong-Horse-1", "pc-1"), h.now)
	require.NoError(t, err)
	_, rawFrame := h.server.Serve(context.Background(), source, bytes.NewReader(req.Frame))
	result, _, err := req.Read(rawFrame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)
	require.True(t, result.Authenticated)
	tampered := bytes.Clone(rawFrame)
	tampered[len(tampered)-1] ^= 1
	_, _, err = req.Read(tampered)
	require.ErrorIs(t, err, termclient.ErrVerify)

	// Unknown version stays unsigned cleanly.
	unknownVer := h.wireVersion()
	unknownVer.VersionID = "vr00000000"
	unkRes, _ := h.signIn(unknownVer, accountIdentity("alice", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_VERSION_UNKNOWN, unkRes.Status)
	require.False(t, unkRes.Authenticated)

	// Ended-session rejection (kicked) carries RejectPayload.sig verified by Session.ReadHeartbeat.
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	h.now = h.now.Add(time.Second)
	second := h.mustSignIn(accountIdentity("alice", password, "pc-2"))
	hbReq, err := first.Session.Heartbeat(h.now)
	require.NoError(t, err)
	_, kickedFrame := h.server.Serve(context.Background(), source, bytes.NewReader(hbReq.Frame))
	kickedRes, err := first.Session.ReadHeartbeat(hbReq, kickedFrame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SESSION_KICKED, kickedRes.Status)
	require.True(t, kickedRes.Authenticated)
	tamperedKick := bytes.Clone(kickedFrame)
	tamperedKick[len(tamperedKick)-1] ^= 1
	_, err = first.Session.ReadHeartbeat(hbReq, tamperedKick)
	require.ErrorIs(t, err, termclient.ErrVerify)

	// Revoked version still signs STATUS_VERSION_REVOKED on both ended sessions and new bootstraps.
	_, _, err = services.NewVersionService(h.db).RevokeVersion(h.version.VersionID, h.now)
	require.NoError(t, err)
	hbReq2, err := second.Session.Heartbeat(h.now)
	require.NoError(t, err)
	_, revokedFrame := h.server.Serve(context.Background(), source, bytes.NewReader(hbReq2.Frame))
	revRes, err := second.Session.ReadHeartbeat(hbReq2, revokedFrame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_VERSION_REVOKED, revRes.Status)
	require.True(t, revRes.Authenticated)

	bootRevRes, _ := h.signIn(h.wireVersion(), accountIdentity("alice", password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_VERSION_REVOKED, bootRevRes.Status)
	require.True(t, bootRevRes.Authenticated)
	_ = alice
}

func TestLeaseExpiryClampsToShortTimeEntitlement(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	shortExp := h.now.Add(2 * time.Minute)
	require.NoError(t, h.db.Model(&models.Entitlement{}).Where("end_user_id = ?", alice.EndUser.EndUserID).
		Updates(map[string]any{"active_tier": models.TimeTierDays, "expires_at": shortExp}).Error)

	boot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	signPub, _, err := termcrypto.ParsePublicKey(h.version.PublicKey)
	require.NoError(t, err)
	require.True(t, termcrypto.VerifyLease(signPub, boot.Lease, boot.LeaseSig))
	var lease termv1.EntitlementLease
	require.NoError(t, proto.Unmarshal(boot.Lease, &lease))
	require.EqualValues(t, shortExp.UnixMilli(), lease.GetExpiresAtMs(), "lease must not outlive a shorter time entitlement")
	require.True(t, lease.GetRights().GetTimeValid())
}
