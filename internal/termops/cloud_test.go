package termops_test

import (
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func newCloudHarness(t *testing.T) *harness {
	h := newHarness(t)
	require.NoError(t, h.db.AutoMigrate(&models.CloudVarEntry{}, &models.LinkHostEntry{}, &models.CredHostEntry{}, &models.DataHostObject{}, &models.AppFileCleanupTask{}, &models.TelemetryEvent{}))
	return h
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
	alice := h.signIn(h.createAccount("alice", ""))
	bob := h.signIn(h.createAccount("bob", ""))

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
	alice := h.signIn(h.createAccount("alice", ""))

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
	alice := h.signIn(h.createAccount("alice", ""))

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
	alice := h.signIn(h.createAccount("alice", ""))
	bob := h.signIn(h.createAccount("bob", ""))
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
	alice := h.signIn(h.createAccount("alice", ""))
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
