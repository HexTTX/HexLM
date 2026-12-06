package termops_test

import (
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/funcsts/funcststest"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func newCloudHarness(t *testing.T) *harness {
	h := newHarness(t)
	require.NoError(t, h.db.AutoMigrate(&models.CloudVarEntry{}, &models.LinkHostEntry{}, &models.CredHostEntry{}, &models.DataHostObject{}, &models.AppFileCleanupTask{}, &models.TelemetryEvent{}))
	return h
}

func (h *harness) grantTime(identity *services.Identity, d time.Duration) {
	h.t.Helper()
	expires := h.now.Add(d)
	require.NoError(h.t, h.db.Model(&models.Entitlement{}).
		Where("app_id = ? AND end_user_id = ?", lineID, identity.EndUser.EndUserID).
		Updates(map[string]any{"active_tier": models.TimeTierMonth, "expires_at": expires, "freeze_until": nil}).Error)
}

func (h *harness) grantCoins(identity *services.Identity, coins int64) {
	h.t.Helper()
	require.NoError(h.t, h.db.Model(&models.Entitlement{}).
		Where("app_id = ? AND end_user_id = ?", lineID, identity.EndUser.EndUserID).
		Update("coin_balance", coins).Error)
}

func (h *harness) grantFeat(identity *services.Identity, feats string) {
	h.t.Helper()
	require.NoError(h.t, h.db.Model(&models.Entitlement{}).
		Where("app_id = ? AND end_user_id = ?", lineID, identity.EndUser.EndUserID).
		Update("feat_codes", feats).Error)
}

func (h *harness) freezeFor(identity *services.Identity, d time.Duration) {
	h.t.Helper()
	until := h.now.Add(d)
	require.NoError(h.t, h.db.Model(&models.Entitlement{}).
		Where("app_id = ? AND end_user_id = ?", lineID, identity.EndUser.EndUserID).
		Update("freeze_until", until).Error)
}

func (h *harness) createActiveAccount(name string) *services.Identity {
	h.t.Helper()
	identity := h.createAccount(name, "")
	h.grantTime(identity, time.Hour)
	return identity
}

func (h *harness) lineVar(key, value, feature string) {
	h.t.Helper()
	require.NoError(h.t, h.db.Create(&models.CloudVarEntry{
		EntryID: "line-" + key, AppID: lineID, Scope: models.CloudVarScopeLine, Key: key, Value: value,
		RequiredFeat: feature, CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)
}

func varFetch(keys ...string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_VAR_FETCH, Body: &termv1.DailyPlain_VarFetch{VarFetch: &termv1.VarFetchReq{Keys: keys}}}
}

func varStore(opID, key, value string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_VAR_STORE, OpId: opID, Body: &termv1.DailyPlain_VarStore{VarStore: &termv1.VarStoreReq{Key: key, Value: value}}}
}

func varDelete(opID, key string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_VAR_DELETE, OpId: opID, Body: &termv1.DailyPlain_VarDelete{VarDelete: &termv1.VarDeleteReq{Key: key}}}
}

func linkFetch(key string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_LINK_FETCH, Body: &termv1.DailyPlain_LinkFetch{LinkFetch: &termv1.LinkFetchReq{Key: key}}}
}

func credStore(opID, key string, fields map[string]string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_CRED_STORE, OpId: opID, Body: &termv1.DailyPlain_CredStore{CredStore: &termv1.CredStoreReq{Key: key, Fields: fields}}}
}

func credFetch(key string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_CRED_FETCH, Body: &termv1.DailyPlain_CredFetch{CredFetch: &termv1.CredFetchReq{Key: key}}}
}

func telemetryBatch(events ...*termv1.TelemetryEvent) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_TELEMETRY_BATCH, Body: &termv1.DailyPlain_Telemetry{Telemetry: &termv1.TelemetryReq{Events: events}}}
}

func TestCloudVariablesPutTheLineKeyFirstAndKeepUserKeysToTheirOwner(t *testing.T) {
	h := newCloudHarness(t)
	h.lineVar("banner", "line banner", "")
	h.lineVar("beta.switch", "on", "pro")
	alice := h.signIn(h.createActiveAccount("alice"))
	bob := h.signIn(h.createActiveAccount("bob"))

	result, _ := h.act(alice, varStore("op-1", "theme", "dark"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	result, _ = h.act(alice, varStore("op-2", "banner", "mine"))
	require.Equal(t, termv1.Status_STATUS_KEY_RESERVED, result.Status, "a line key's name is not free for a user key")

	result, body := h.act(alice, varFetch("banner", "theme", "beta.switch", "missing"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Equal(t, map[string]string{"banner": "line banner", "theme": "dark"}, body.GetVarFetch().GetValues(),
		"the locked key is left out without the feature, and unknown keys are simply absent")
	_, body = h.act(bob, varFetch("theme"))
	require.Empty(t, body.GetVarFetch().GetValues(), "another identity's user key is not readable")

	require.NoError(t, h.db.Create(&models.EditionBase{AppID: lineID, FeatCodes: "pro"}).Error)
	_, body = h.act(alice, varFetch("beta.switch"))
	require.Equal(t, "on", body.GetVarFetch().GetValues()["beta.switch"])

	result, _ = h.act(alice, varDelete("op-3", "theme"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	result, _ = h.act(alice, varDelete("op-4", "theme"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "removing a key that is gone still succeeds")
	_, body = h.act(alice, varFetch("theme"))
	require.Empty(t, body.GetVarFetch().GetValues())
}

func TestCloudVariablesHoldTheirBounds(t *testing.T) {
	h := newCloudHarness(t)
	saved := config.ConfigData.CloudVar
	t.Cleanup(func() { config.ConfigData.CloudVar = saved })
	config.ConfigData.CloudVar.MaxUserKeys, config.ConfigData.CloudVar.MaxUserValueBytes, config.ConfigData.CloudVar.MaxFetchKeys = 2, 8, 3
	alice := h.signIn(h.createActiveAccount("alice"))

	for i, key := range []string{"a", "b"} {
		result, _ := h.act(alice, varStore("op-fill-"+key, key, "x"))
		require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, i)
	}
	result, _ := h.act(alice, varStore("op-c", "c", "x"))
	require.Equal(t, termv1.Status_STATUS_STORAGE_QUOTA_FULL, result.Status)
	result, _ = h.act(alice, varStore("op-a2", "a", "again"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "a key already held can be rewritten at the cap")
	result, _ = h.act(alice, varStore("op-big", "a", "nine bytes"))
	require.Equal(t, termv1.Status_STATUS_DATA_SIZE_EXCEEDED, result.Status)
	result, _ = h.act(alice, varStore("op-bad", "has space", "x"))
	require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, result.Status)
	result, _ = h.act(alice, varFetch("a", "b", "c", "d"))
	require.Equal(t, termv1.Status_STATUS_DATA_SIZE_EXCEEDED, result.Status)
	result, body := h.act(alice, varFetch())
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Empty(t, body.GetVarFetch().GetValues(), "naming no keys lists nothing")
}

func TestHostedLinksAnswerEmptyWhenMissingAndNameTheLock(t *testing.T) {
	h := newCloudHarness(t)
	require.NoError(t, h.db.Create(&[]models.LinkHostEntry{
		{EntryID: "l-1", AppID: lineID, Key: "tutorial", TargetURL: "https://cdn.example.com/intro.mp4", CreatedAt: h.now, UpdatedAt: h.now},
		{EntryID: "l-2", AppID: lineID, Key: "pro.pack", TargetURL: "https://cdn.example.com/pro.zip", RequiredFeat: "pro", CreatedAt: h.now, UpdatedAt: h.now},
	}).Error)
	alice := h.signIn(h.createActiveAccount("alice"))

	_, body := h.act(alice, linkFetch("tutorial"))
	require.Equal(t, "https://cdn.example.com/intro.mp4", body.GetLinkFetch().GetUrl())
	result, body := h.act(alice, linkFetch("missing"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Empty(t, body.GetLinkFetch().GetUrl())
	result, _ = h.act(alice, linkFetch("pro.pack"))
	require.Equal(t, termv1.Status_STATUS_FEATURE_LOCKED, result.Status)
}

func TestTheVaultKeepsEachEntryToItsIdentityAndSealed(t *testing.T) {
	h := newCloudHarness(t)
	alice := h.signIn(h.createActiveAccount("alice"))
	bob := h.signIn(h.createActiveAccount("bob"))
	webdav := map[string]string{"user": "alice@dav", "password": "s3cret-dav"}

	result, _ := h.act(alice, credStore("op-1", "webdav", webdav))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	var row models.CredHostEntry
	require.NoError(t, h.db.Take(&row, "cred_key = ?", "webdav").Error)
	require.NotContains(t, row.FieldsCipher, "s3cret-dav")

	_, body := h.act(alice, credFetch("webdav"))
	require.Equal(t, webdav, body.GetCredFetch().GetFields())
	result, body = h.act(bob, credFetch("webdav"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Empty(t, body.GetCredFetch().GetFields(), "another identity's entry answers like a missing one")

	result, _ = h.act(alice, credStore("op-2", "webdav", map[string]string{"user": "alice@dav"}))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	_, body = h.act(alice, credFetch("webdav"))
	require.Equal(t, map[string]string{"user": "alice@dav"}, body.GetCredFetch().GetFields(), "a store replaces the entry whole")
	result, _ = h.act(alice, credStore("op-3", "webdav", nil))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	_, body = h.act(alice, credFetch("webdav"))
	require.Empty(t, body.GetCredFetch().GetFields(), "empty fields remove the entry")

	result, _ = h.act(alice, credStore("op-4", strings.Repeat("k", 65), webdav))
	require.Equal(t, termv1.Status_STATUS_DATA_SIZE_EXCEEDED, result.Status)
}

func TestTelemetryNeedsNoOpIDAndTakesWhatFits(t *testing.T) {
	h := newCloudHarness(t)
	alice := h.signIn(h.createActiveAccount("alice"))
	early := uint64(h.now.Add(-time.Hour).UnixMilli())    // #nosec G115 -- a test time
	recent := uint64(h.now.Add(-time.Minute).UnixMilli()) // #nosec G115 -- a test time

	result, body := h.act(alice, telemetryBatch(
		&termv1.TelemetryEvent{EventType: "export", FeatCode: "pro", OccurredAt: recent, Extra: map[string]string{"format": "pdf"}},
		&termv1.TelemetryEvent{EventType: "crash", OccurredAt: early},
		&termv1.TelemetryEvent{EventType: strings.Repeat("t", 65)},
		&termv1.TelemetryEvent{EventType: ""},
	))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "a batch carries no op_id")
	require.EqualValues(t, 2, body.GetTelemetry().GetAccepted())

	var rows []models.TelemetryEvent
	require.NoError(t, h.db.Order("event_type").Find(&rows).Error)
	require.Len(t, rows, 2)
	require.Equal(t, "crash", rows[0].EventType)
	require.WithinDuration(t, h.now, rows[0].OccurredAt, time.Second, "an hour off the server's clock is recorded at the server's time")
	require.Equal(t, "export", rows[1].EventType)
	require.Equal(t, "pro", rows[1].FeatCode)
	require.JSONEq(t, `{"format":"pdf"}`, rows[1].Extra)
	require.WithinDuration(t, h.now.Add(-time.Minute), rows[1].OccurredAt, time.Second)

	_, body = h.act(alice, telemetryBatch(&termv1.TelemetryEvent{EventType: "export"}))
	require.EqualValues(t, 1, body.GetTelemetry().GetAccepted(), "the same event again is another data point")
}

func TestThePausedCloudSwitchStopsEveryPrimitive(t *testing.T) {
	h := newCloudHarness(t)
	h.lineVar("banner", "line banner", "")
	alice := h.signIn(h.createAccount("alice", ""))
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("cloud_enabled", false).Error)

	for name, plain := range map[string]*termv1.DailyPlain{
		"var fetch":  varFetch("banner"),
		"var store":  varStore("op-1", "theme", "dark"),
		"var delete": varDelete("op-2", "theme"),
		"link fetch": linkFetch("tutorial"),
		"cred store": credStore("op-3", "webdav", map[string]string{"user": "a"}),
		"cred fetch": credFetch("webdav"),
		"telemetry":  telemetryBatch(&termv1.TelemetryEvent{EventType: "start"}),
	} {
		result, _ := h.act(alice, plain)
		require.Equal(t, termv1.Status_STATUS_CLOUD_PAUSED, result.Status, name)
	}
	var kept int64
	require.NoError(t, h.db.Model(&models.CloudVarEntry{}).Count(&kept).Error)
	require.EqualValues(t, 1, kept, "pausing keeps the configuration")
}

func TestCloudPrimitivesRequireActiveEntitlement(t *testing.T) {
	h := newCloudHarness(t)
	require.NoError(t, h.db.AutoMigrate(&models.DataHostCfg{}, &models.FuncAccount{}, &models.FuncCredential{}))
	sts := funcststest.New(t, "s3cret-value")
	t.Cleanup(services.UseFuncSTS(sts.Client()))
	require.NoError(t, h.db.Create(&models.EditionBase{AppID: lineID, FeatCodes: "basic"}).Error)
	h.lineVar("banner", "line banner", "")
	require.NoError(t, h.db.Create(&models.LinkHostEntry{
		EntryID: "l-1", AppID: lineID, Key: "tutorial", TargetURL: "https://cdn.example.com/intro.mp4", CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)
	require.NoError(t, h.db.Create(&models.DataHostCfg{AppID: lineID, PerUserBytes: 1 << 20, UpdatedAt: h.now}).Error)
	_, err := services.NewFuncService(h.db).SaveAccount(lineID, services.FuncAccountInput{
		KeyID: "LTAI5tAbCdEfGh8Q2", Secret: "s3cret-value", RoleArn: "acs:ram::1234567890:role/hexlm-fc",
	}, "owner", h.now)
	require.NoError(t, err)
	require.NoError(t, h.db.Create(&models.FuncCredential{
		ID: "f-1", AppID: lineID, FunctionID: "render", Region: "cn-hangzhou", FunctionName: "render_pdf", CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)

	allCloudActions := func(prefix string) map[string]*termv1.DailyPlain {
		return map[string]*termv1.DailyPlain{
			"var fetch":    varFetch("banner"),
			"var store":    varStore(prefix+"-vs", "theme", "dark"),
			"var delete":   varDelete(prefix+"-vd", "theme"),
			"link fetch":   linkFetch("tutorial"),
			"cred store":   credStore(prefix+"-cs", "webdav", map[string]string{"user": "a"}),
			"cred fetch":   credFetch("webdav"),
			"telemetry":    telemetryBatch(&termv1.TelemetryEvent{EventType: "start"}),
			"data presign": dataPresign("saves/one.dat", true, 5),
			"data list":    dataList(),
			"data delete":  dataDelete(prefix+"-dd", "saves/one.dat"),
			"func ticket":  funcTicket("render"),
		}
	}

	// Unpaid personal time-billed account is rejected on every cloud primitive.
	unpaid := h.signIn(h.createAccount("unpaid", ""))
	for name, plain := range allCloudActions("unpaid") {
		result, _ := h.act(unpaid, plain)
		require.Equal(t, termv1.Status_STATUS_FEATURE_LOCKED, result.Status, "unpaid: %s", name)
	}

	// Expired personal time-billed account is rejected on every cloud primitive.
	expiredID := h.createAccount("expired", "")
	h.grantTime(expiredID, -time.Minute)
	expired := h.signIn(expiredID)
	for name, plain := range allCloudActions("expired") {
		result, _ := h.act(expired, plain)
		require.Equal(t, termv1.Status_STATUS_FEATURE_LOCKED, result.Status, "expired: %s", name)
	}

	// Self-frozen personal time-billed account is rejected on every cloud primitive.
	frozenID := h.createActiveAccount("frozen")
	h.freezeFor(frozenID, time.Hour)
	frozen := h.signIn(frozenID)
	for name, plain := range allCloudActions("frozen") {
		result, _ := h.act(frozen, plain)
		require.Equal(t, termv1.Status_STATUS_FEATURE_LOCKED, result.Status, "frozen: %s", name)
	}

	// Expired and disabled enterprise organizations are rejected; active organizations are admitted.
	expiredAt := h.now.Add(-time.Minute)
	require.NoError(t, h.db.Create(&models.Organization{
		OrganizationID: "org-exp", AppID: lineID, Name: "ExpiredOrg", SeatCap: 1, MemberMode: models.OrgMemberShared,
		Status: models.OrgStatusActive, ExpiresAt: &expiredAt, CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)
	orgExpired := h.signIn(h.createAccount("org_expired_user", "org-exp"))
	for name, plain := range allCloudActions("org-exp") {
		result, _ := h.act(orgExpired, plain)
		require.Equal(t, termv1.Status_STATUS_FEATURE_LOCKED, result.Status, "expired org: %s", name)
	}

	require.NoError(t, h.db.Create(&models.Organization{
		OrganizationID: "org-dis", AppID: lineID, Name: "DisabledOrg", SeatCap: 1, MemberMode: models.OrgMemberShared,
		Status: models.OrgStatusDisabled, CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)
	orgDisabled := h.signIn(h.createAccount("org_disabled_user", "org-dis"))
	for name, plain := range allCloudActions("org-dis") {
		result, _ := h.act(orgDisabled, plain)
		require.Equal(t, termv1.Status_STATUS_FEATURE_LOCKED, result.Status, "disabled org: %s", name)
	}

	future := h.now.Add(time.Hour)
	require.NoError(t, h.db.Create(&models.Organization{
		OrganizationID: "org-ok", AppID: lineID, Name: "ActiveOrg", SeatCap: 1, MemberMode: models.OrgMemberShared,
		Status: models.OrgStatusActive, ExpiresAt: &future, CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)
	orgActive := h.signIn(h.createAccount("org_active_user", "org-ok"))
	result, _ := h.act(orgActive, varFetch("banner"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	result, _ = h.act(orgActive, funcTicket("render"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)

	// Switch the line to coin billing: zero-coin accounts without bought features are rejected;
	// accounts with positive coins or standalone purchased features are admitted.
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("billing_mode", models.BillingModePoints).Error)
	zeroCoin := h.signIn(h.createAccount("zero_coin", ""))
	for name, plain := range allCloudActions("zero-coin") {
		result, _ := h.act(zeroCoin, plain)
		require.Equal(t, termv1.Status_STATUS_FEATURE_LOCKED, result.Status, "zero-coin: %s", name)
	}

	paidCoinID := h.createAccount("paid_coin", "")
	h.grantCoins(paidCoinID, 10)
	paidCoin := h.signIn(paidCoinID)
	result, _ = h.act(paidCoin, varFetch("banner"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	result, _ = h.act(paidCoin, dataList())
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)

	boughtFeatID := h.createAccount("bought_feat", "")
	h.grantFeat(boughtFeatID, "vip")
	boughtFeat := h.signIn(boughtFeatID)
	result, _ = h.act(boughtFeat, linkFetch("tutorial"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	result, _ = h.act(boughtFeat, funcTicket("render"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)

	// A deleted end user whose session is still live in memory is rejected with FEATURE_LOCKED.
	goneID := h.createAccount("gone_user", "")
	h.grantCoins(goneID, 5)
	gone := h.signIn(goneID)
	require.NoError(t, h.db.Where("end_user_id = ?", goneID.EndUser.EndUserID).Delete(&models.EndUser{}).Error)
	result, _ = h.act(gone, varFetch("banner"))
	require.Equal(t, termv1.Status_STATUS_FEATURE_LOCKED, result.Status)
}
