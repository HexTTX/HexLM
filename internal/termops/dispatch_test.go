package termops_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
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
	lineID   = "Hex-1a2b-3c4d"
	source   = "198.51.100.9"
	password = "Correct-Horse-9"
)

func TestMain(m *testing.M) {
	_ = kit.InitLogger("", "error", false)
	kittest.InstallServerSecrets()
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Password.KdfMemory, config.ConfigData.Password.KdfTime = 8, 1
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

type harness struct {
	t      *testing.T
	db     *gorm.DB
	now    time.Time
	store  *termsession.MemoryStore
	cache  *memoryCache
	server *termserver.Server
	// tickets are the third-party tickets binding and the callback share.
	tickets *oauthlogin.Tickets
}

func newHarness(t *testing.T) *harness {
	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.OAuthApp{}, &models.SignupPolicy{}, &models.Entitlement{}, &models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{},
		&models.RedeemCode{}, &models.Purchase{}, &models.CoinSpend{}, &models.EditionBase{}, &models.Edition{}, &models.TierFeatureMap{},
		&models.PushMessage{}, &models.PushSend{}, &models.Organization{}, &models.SeatGrant{}, &models.OrgProvider{}, &models.SeatLog{},
		&models.Pricing{}, &models.Coupon{}, &models.PriceSale{}, &models.MerchantConfig{}, &models.PayCapBucket{},
	))
	require.NoError(t, db.Create(&models.App{
		AppID: lineID, UserID: "owner", Name: "Line", LoginMode: "account,card", BillingMode: models.BillingModeTime,
		Status: models.AppStatusActive, DeviceQuota: 1, PinPolicy: "strict",
	}).Error)
	h := &harness{t: t, db: db, now: time.Now().Truncate(time.Millisecond), store: termsession.NewMemoryStore(), cache: &memoryCache{values: map[string]string{}}}
	// Messages set the hint on the process-wide store, as they do in the server.
	t.Cleanup(termsession.SetDefault(h.store))
	backoff := config.PasswordBackoff{Window: 15 * time.Minute, SourceThreshold: 2, AccountThreshold: 20, Base: 30 * time.Second, Max: 15 * time.Minute, MissFloor: time.Millisecond}
	passwords := termauth.New(termauth.Options{DB: db, Store: h.store, Cache: h.cache, Backoff: &backoff})
	h.tickets = passwords.Tickets()
	h.server = termserver.New(termserver.Options{
		Store: h.store, Cache: h.cache, Limiter: allowAll{}, Now: func() time.Time { return h.now },
		Daily: termops.New(termops.Options{DB: db, Cache: h.cache, Passwords: passwords, Tickets: passwords.Tickets()}),
	})
	return h
}

func (h *harness) createAccount(name string, organization string) *services.Identity {
	h.t.Helper()
	identity, err := services.NewIdentityService(h.db).CreateEndUser(services.CreateEndUserInput{
		AppID: lineID, Mode: models.EndUserModeAccount, UserName: name, Password: password, OrganizationID: organization, Now: h.now,
	})
	require.NoError(h.t, err)
	return identity
}

// signIn puts a session for the identity straight into the store, holding the rights snapshot a
// bootstrap would have given it, and returns the client side.
func (h *harness) signIn(identity *services.Identity) *termclient.Session {
	h.t.Helper()
	sessionKey, signKey := make([]byte, 32), make([]byte, 32)
	_, _ = rand.Read(sessionKey)
	_, _ = rand.Read(signKey)
	id := "session-" + identity.EndUser.EndUserID
	_, err := h.store.Create(termsession.Session{
		SessionID: id, AppID: lineID, EndUserID: identity.EndUser.EndUserID, ChainID: "chain-" + id,
		SessionKey: sessionKey, SignKey: signKey, RightsDigest: termauth.RightsDigest(h.snapshot(identity.EndUser.EndUserID)),
		CreatedAt: h.now, LastSeenAt: h.now, ExpiresAt: h.now.Add(time.Hour), HardExpiresAt: h.now.Add(24 * time.Hour),
	}, 0, h.now)
	require.NoError(h.t, err)
	session, err := termclient.NewSession(id, sessionKey, signKey)
	require.NoError(h.t, err)
	return session
}

// snapshot works out the rights snapshot of the identity as it stands.
func (h *harness) snapshot(endUserID string) *termv1.RightsSnapshot {
	h.t.Helper()
	identity, err := services.NewIdentityService(h.db).Get(lineID, endUserID)
	require.NoError(h.t, err)
	app, err := services.LoadTerminalApp(h.db, lineID)
	require.NoError(h.t, err)
	rights, err := services.NewLinePolicyService(h.db).TerminalRightsFor(app, identity, h.now)
	require.NoError(h.t, err)
	return termauth.Snapshot(rights)
}

func (h *harness) act(session *termclient.Session, plain *termv1.DailyPlain) (*termclient.Result, *termv1.DailyResult) {
	h.t.Helper()
	req, err := session.Act(h.now, plain)
	require.NoError(h.t, err)
	status, frame := h.server.Serve(context.Background(), source, bytes.NewReader(req.Frame))
	require.Equal(h.t, http.StatusOK, status)
	result, body, err := session.ReadAct(req, frame)
	require.NoError(h.t, err)
	return result, body
}

// mintCard mints one month card of the given kind on its own purchase: a store sale for a paid card,
// an issue for a trial card.
func (h *harness) mintCard(kind string) string {
	h.t.Helper()
	channel := models.PurchaseChannelStore
	if kind == models.RedeemCodeKindTrial {
		channel = models.PurchaseChannelIssue
	}
	fulfilledAt := h.now
	purchase := models.Purchase{
		AppID: lineID, Channel: channel, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, Quantity: 1,
		Status: models.PurchaseStatusFulfilled, FulfilledAt: &fulfilledAt,
	}
	services.PreparePurchase(&purchase, h.now)
	require.NoError(h.t, h.db.Create(&purchase).Error)
	minted, err := services.NewPurchaseRedeemCodeService(h.db).Mint(services.MintInput{
		AppID: lineID, PurchaseID: purchase.PurchaseID, Kind: kind, Count: 1, ExpiresAt: h.now.Add(24 * time.Hour), Now: h.now,
	})
	require.NoError(h.t, err)
	h.now = h.now.Add(time.Microsecond)
	return minted[0].Code
}

func redeem(opID, code string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_REDEEM, OpId: opID, Body: &termv1.DailyPlain_Redeem{Redeem: &termv1.RedeemReq{CardCode: code}}}
}

func spend(opID string, amount int64) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_COIN_SPEND, OpId: opID, Body: &termv1.DailyPlain_CoinSpend{CoinSpend: &termv1.CoinSpendReq{Amount: amount}}}
}

func changePass(opID, oldPass, newPass string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_CHANGE_PASS, OpId: opID, Body: &termv1.DailyPlain_ChangePass{ChangePass: &termv1.ChangePassReq{OldPass: oldPass, NewPass: newPass}}}
}

func promo(opID string, optOut bool) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_PROMO_OPT_OUT, OpId: opID, Body: &termv1.DailyPlain_PromoOptOut{PromoOptOut: &termv1.PromoOptOutReq{OptOut: optOut}}}
}

func (h *harness) entitlement(endUserID string) models.Entitlement {
	h.t.Helper()
	var entitlement models.Entitlement
	require.NoError(h.t, h.db.Take(&entitlement, "end_user_id = ?", endUserID).Error)
	return entitlement
}

func TestRedeemAddsTheCardOnceAndAnswersTheRights(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)
	code := h.mintCard(models.RedeemCodeKindPaid)

	result, body := h.act(session, redeem("op-1", code))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Equal(t, termv1.TimeTier_TIME_TIER_MONTH, body.GetRightsSnapshot().GetActiveTier())
	expires := h.entitlement(alice.EndUser.EndUserID).ExpiresAt

	// The answer was lost; the retry is a new frame with the same OpID.
	result, again := h.act(session, redeem("op-1", code))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Equal(t, body.GetRightsSnapshot().GetExpiresAt(), again.GetRightsSnapshot().GetExpiresAt())
	require.Equal(t, expires, h.entitlement(alice.EndUser.EndUserID).ExpiresAt, "the card counted once")

	other := h.mintCard(models.RedeemCodeKindPaid)
	result, _ = h.act(session, redeem("op-1", other))
	require.Equal(t, termv1.Status_STATUS_OP_ID_CONFLICT, result.Status, "one OpID, another request")

	for _, card := range []string{code, "ABCDE-FGHJK-MNPQR-STVWX"} {
		result, _ = h.act(session, redeem("op-bad-"+card, card))
		require.Equal(t, termv1.Status_STATUS_REDEEM_INVALID, result.Status, "a used and an unknown card answer alike")
	}
}

func TestCoinSpendTakesAllOrNothingOncePerOpID(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	_, err := services.NewEntitlementService(h.db).ApplyGrant(lineID, alice.EndUser.EndUserID, services.Grant{Kind: services.GrantCoin, Coins: 100}, h.now)
	require.NoError(t, err)
	session := h.signIn(alice)

	result, body := h.act(session, spend("spend-1", 30))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.EqualValues(t, 70, body.GetCoinSpend().GetCoinBalance())
	result, body = h.act(session, spend("spend-1", 30))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.EqualValues(t, 70, body.GetCoinSpend().GetCoinBalance(), "a retry charges nothing")

	// After a restart the cache has forgotten the OpID; the spend row in storage still has it.
	h.cache.values = map[string]string{}
	result, body = h.act(session, spend("spend-1", 30))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.EqualValues(t, 70, body.GetCoinSpend().GetCoinBalance())
	require.EqualValues(t, 70, h.entitlement(alice.EndUser.EndUserID).CoinBalance)

	// Even with the OpID cache empty, replaying the same OpID with a different amount must reject
	// with STATUS_OP_ID_CONFLICT rather than succeeding or deducting again.
	h.cache.values = map[string]string{}
	result, _ = h.act(session, spend("spend-1", 50))
	require.Equal(t, termv1.Status_STATUS_OP_ID_CONFLICT, result.Status)
	require.EqualValues(t, 70, h.entitlement(alice.EndUser.EndUserID).CoinBalance)

	for _, amount := range []int64{0, -5} {
		result, _ = h.act(session, spend("spend-bad", amount))
		require.Equal(t, termv1.Status_STATUS_AMOUNT_INVALID, result.Status, "amount %d", amount)
		delete(h.cache.values, "term:op:"+lineID+":"+alice.EndUser.EndUserID+":spend-bad")
	}
	result, _ = h.act(session, spend("spend-2", 71))
	require.Equal(t, termv1.Status_STATUS_COIN_NOT_ENOUGH, result.Status)
	require.EqualValues(t, 70, h.entitlement(alice.EndUser.EndUserID).CoinBalance, "no partial spend")
}

func TestChangePassProvesTheOldPasswordBehindTheAccountGate(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)

	result, _ := h.act(session, changePass("pw-1", "Wrong-Horse-1", "Fresh-Horse-7"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)
	result, _ = h.act(session, changePass("pw-1", "Wrong-Horse-2", "Fresh-Horse-7"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status, "a wrong password is not remembered by the OpID")
	result, _ = h.act(session, changePass("pw-2", password, "Fresh-Horse-7"))
	require.Equal(t, termv1.Status_STATUS_AUTH_THROTTLED, result.Status, "guessing in a session is held back like at the login")
	require.NotZero(t, result.Reject.GetRetryAfter())

	h.now = h.now.Add(31 * time.Second)
	result, _ = h.act(session, changePass("pw-3", password, "weak"))
	require.Equal(t, termv1.Status_STATUS_PASSWORD_REJECTED, result.Status)
	result, body := h.act(session, changePass("pw-4", password, "Fresh-Horse-7"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.NotNil(t, body)

	identities := services.NewIdentityService(h.db)
	reloaded, err := identities.Get(lineID, alice.EndUser.EndUserID)
	require.NoError(t, err)
	matched, err := identities.VerifyPassword(reloaded, "Fresh-Horse-7")
	require.NoError(t, err)
	require.True(t, matched)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(session), "the session carries on")

	enterprise := h.createAccount("carol", "org-1")
	result, _ = h.act(h.signIn(enterprise), changePass("pw-5", password, "Fresh-Horse-7"))
	require.Equal(t, termv1.Status_STATUS_SHARED_CRED_LOCKED, result.Status)

	// A per-user member's account is their own.
	require.NoError(t, h.db.Create(&models.Organization{
		OrganizationID: "org-2", AppID: lineID, Name: "Office", SeatCap: 2, MemberMode: models.OrgMemberPerUser,
		Status: models.OrgStatusActive, CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)
	member := h.createAccount("dave", "org-2")
	result, _ = h.act(h.signIn(member), changePass("pw-6", password, "Fresh-Horse-7"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
}

func TestAnEnterpriseIdentityRedeemsNoCards(t *testing.T) {
	h := newHarness(t)
	enterprise := h.createAccount("lab", "org-1")
	code := h.mintCard(models.RedeemCodeKindPaid)
	result, _ := h.act(h.signIn(enterprise), redeem("op-1", code))
	require.Equal(t, termv1.Status_STATUS_SHARED_CRED_LOCKED, result.Status, "its time is its organization's")
	var card models.RedeemCode
	require.NoError(t, h.db.Take(&card).Error)
	require.Nil(t, card.RedeemedAt, "the card stays unspent")
}

func TestSessionEndAnswersAndThenEndsTheSession(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)
	end := &termv1.DailyPlain{Action: termv1.Action_ACTION_SESSION_END, Body: &termv1.DailyPlain_SessionEnd{SessionEnd: &termv1.SessionEndReq{}}}

	result, body := h.act(session, end)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "the answer is sealed under the session before it ends")
	require.NotNil(t, body)
	_, err := h.store.Get("session-"+alice.EndUser.EndUserID, h.now)
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended)
	require.Equal(t, termsession.EndLoggedOut, ended.Reason)
	require.Equal(t, termv1.Status_STATUS_SESSION_EXPIRED, h.heartbeat(session), "the terminal rebuilds next time it starts")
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

func TestALateRetryCannotTurnThePromoSwitchBack(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)

	result, body := h.act(session, promo("promo-1", true))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.True(t, body.GetPromoOptOut().GetPromoOptOut())
	result, body = h.act(session, promo("promo-2", false))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.False(t, body.GetPromoOptOut().GetPromoOptOut())

	result, body = h.act(session, promo("promo-1", true))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.True(t, body.GetPromoOptOut().GetPromoOptOut(), "the late retry gets its first answer")
	var endUser models.EndUser
	require.NoError(t, h.db.Take(&endUser, "end_user_id = ?", alice.EndUser.EndUserID).Error)
	require.False(t, endUser.PromoOptOut, "and changes nothing")
}

func TestActionsTheServerCannotPlaceAreRefused(t *testing.T) {
	h := newHarness(t)
	session := h.signIn(h.createAccount("alice", ""))
	for name, plain := range map[string]*termv1.DailyPlain{
		"no action":      {OpId: "op"},
		"unknown action": {Action: termv1.Action(99), OpId: "op"},
		"wrong fields":   {Action: termv1.Action_ACTION_REDEEM, OpId: "op", Body: &termv1.DailyPlain_CoinSpend{CoinSpend: &termv1.CoinSpendReq{Amount: 1}}},
		"no OpID":        spend("", 1),
		"OpID too long":  spend(strings.Repeat("x", 65), 1),
	} {
		result, _ := h.act(session, plain)
		require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, result.Status, name)
	}
}

func TestAnOpIDStillRunningAsksTheRetryToWait(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)
	result, _ := h.act(session, promo("promo-1", true))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)

	key := "term:op:" + lineID + ":" + alice.EndUser.EndUserID + ":promo-2"
	require.NoError(t, h.cache.Set(context.Background(), key, `{"digest":"irrelevant","done":false}`, time.Minute))
	result, _ = h.act(session, promo("promo-2", false))
	require.Equal(t, termv1.Status_STATUS_OP_ID_CONFLICT, result.Status, "a record of another request conflicts even while running")

	delete(h.cache.values, key)
	result, _ = h.act(session, promo("promo-2", false))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	h.cache.values[key] = strings.Replace(h.cache.values[key], `"done":true`, `"done":false`, 1)
	result, _ = h.act(session, promo("promo-2", false))
	require.Equal(t, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, result.Status, "the same request while it runs")
	require.NotZero(t, result.Reject.GetRetryAfter())
}

func unfreeze(opID string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_UNFREEZE, OpId: opID, Body: &termv1.DailyPlain_Unfreeze{Unfreeze: &termv1.UnfreezeReq{}}}
}

func TestUnfreezeTakesTheUnusedFrozenTimeBack(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	entitlements := services.NewEntitlementService(h.db)
	_, err := entitlements.ApplyGrant(lineID, alice.EndUser.EndUserID, services.Grant{Kind: services.GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * 86400}, h.now)
	require.NoError(t, err)
	session := h.signIn(alice)

	result, body := h.act(session, unfreeze("op-idle"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "nothing frozen is no error")
	require.Zero(t, body.GetUnfreeze().GetUnusedMs())
	require.Nil(t, body.GetRightsSnapshot(), "nothing changed, so the terminal's snapshot stands")

	// The freeze started two days ago; the session stays live, so the clock is left alone.
	_, err = entitlements.ApplyGrant(lineID, alice.EndUser.EndUserID, services.Grant{Kind: services.GrantFreeze, Seconds: 7 * 86400}, h.now.Add(-48*time.Hour))
	require.NoError(t, err)
	frozen := h.entitlement(alice.EndUser.EndUserID)

	result, body = h.act(session, unfreeze("op-1"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.EqualValues(t, (5 * 24 * time.Hour).Milliseconds(), body.GetUnfreeze().GetUnusedMs(), "five of seven frozen days were unused")
	after := h.entitlement(alice.EndUser.EndUserID)
	require.Nil(t, after.FreezeUntil)
	require.True(t, after.ExpiresAt.Equal(frozen.ExpiresAt.Add(-5*24*time.Hour)), "the unused days come off the expiry")
	require.True(t, body.GetRightsSnapshot().GetTimeValid())
	require.Nil(t, body.GetRightsSnapshot().FreezeUntil)

	result, again := h.act(session, unfreeze("op-1"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Equal(t, body.GetUnfreeze().GetUnusedMs(), again.GetUnfreeze().GetUnusedMs(), "a retry gets the first answer")
	require.True(t, h.entitlement(alice.EndUser.EndUserID).ExpiresAt.Equal(*after.ExpiresAt), "and takes nothing twice")
}

func TestRightsChangedOutOfBandRideOnTheNextResponseOnce(t *testing.T) {
	h := newHarness(t)
	alice, bob := h.createAccount("alice", ""), h.createAccount("bob", "")
	session, idle := h.signIn(alice), h.signIn(bob)
	fetch := &termv1.DailyPlain{Action: termv1.Action_ACTION_MSG_FETCH, Body: &termv1.DailyPlain_MsgFetch{MsgFetch: &termv1.MsgFetchReq{}}}

	_, body := h.act(session, fetch)
	require.Nil(t, body.GetRightsSnapshot(), "nothing changed since the session was built")
	_, body = h.act(idle, fetch)
	require.Nil(t, body.GetRightsSnapshot())

	_, err := services.NewEntitlementService(h.db).ApplyGrant(lineID, alice.EndUser.EndUserID, services.Grant{Kind: services.GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * 60}, h.now)
	require.NoError(t, err)
	result, body := h.act(session, fetch)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.True(t, body.GetRightsSnapshot().GetTimeValid(), "time granted outside the session reaches it")
	require.Equal(t, termv1.TimeTier_TIME_TIER_MONTH, body.GetRightsSnapshot().GetActiveTier())
	stored, err := h.store.Get("session-"+alice.EndUser.EndUserID, h.now)
	require.NoError(t, err)
	require.Equal(t, termauth.RightsDigest(body.GetRightsSnapshot()), stored.RightsDigest, "the session remembers what it was given")

	_, body = h.act(session, fetch)
	require.Nil(t, body.GetRightsSnapshot(), "and only once")
	_, body = h.act(idle, fetch)
	require.Nil(t, body.GetRightsSnapshot(), "another identity's rights did not change")

	// Running out is a change too, though nobody wrote anything.
	h.now = h.now.Add(31 * time.Minute)
	_, body = h.act(session, fetch)
	require.NotNil(t, body.GetRightsSnapshot())
	require.False(t, body.GetRightsSnapshot().GetTimeValid())

	// An action that answers with the rights moves the session along with it.
	code := h.mintCard(models.RedeemCodeKindPaid)
	_, body = h.act(session, redeem("op-card", code))
	require.True(t, body.GetRightsSnapshot().GetTimeValid())
	_, body = h.act(session, fetch)
	require.Nil(t, body.GetRightsSnapshot(), "the redeem already told the terminal")
}
