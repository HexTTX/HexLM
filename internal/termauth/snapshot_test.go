package termauth_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termops"
	"hexlm/internal/termserver"

	"github.com/stretchr/testify/require"
)

func labelled(identity *termv1.IdentityPlain, label string) *termv1.IdentityPlain {
	identity.DeviceLabel = label
	return identity
}

func TestDeviceLabelsAreCleanedAndKeptOnTheChain(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	reported := "  Windows 11 专业版 · HexClient 3.2\u202e\x07 " + strings.Repeat("长", 80)

	boot := h.mustSignIn(labelled(accountIdentity("alice", password, "pc-1"), reported))
	chain := h.chainOf(boot.Session.ID)
	require.True(t, strings.HasPrefix(chain.DeviceLabel, "Windows 11 专业版 · HexClient 3.2"), chain.DeviceLabel)
	require.NotContains(t, chain.DeviceLabel, "\u202e", "format characters that reorder text are dropped")
	require.NotContains(t, chain.DeviceLabel, "\x07")
	require.Len(t, []rune(chain.DeviceLabel), services.DeviceLabelMaxRunes)
	session, err := h.store.Get(boot.Session.ID, h.now)
	require.NoError(t, err)
	require.Equal(t, chain.DeviceLabel, session.DeviceInfo, "the session monitor shows the chain's label")
	logs := h.loginLogs()
	require.Equal(t, chain.DeviceLabel, logs[len(logs)-1].DeviceInfo)

	// A rebuild keeps the label; the next first authentication replaces it, even with none.
	result, rebuilt := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	session, err = h.store.Get(rebuilt.Session.ID, h.now)
	require.NoError(t, err)
	require.Equal(t, chain.DeviceLabel, session.DeviceInfo)
	again := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	require.Empty(t, h.chainOf(again.Session.ID).DeviceLabel)
}

func TestOnlyHardwareKeysGetAGraceWindow(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		h.app.LoginMode, h.app.GraceWindowSeconds = "account,card,hardkey", 3*86400
	})
	h.createAccount("alice")
	boot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	require.Zero(t, boot.GraceWindowMs, "an account on a line that also serves dogs cannot work offline")
	result, rebuilt := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Zero(t, rebuilt.GraceWindowMs)
}

func TestEnvelopeCarriesTheHeartbeatPace(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	boot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	require.Equal(t, config.GetTerminalHeartbeatInterval(), boot.HeartbeatInterval)
	require.Equal(t, config.GetTerminalSessionTTL(), boot.SessionTTL)
	_, rebuilt := h.rebuild(boot)
	require.Equal(t, config.GetTerminalHeartbeatInterval(), rebuilt.HeartbeatInterval, "a reissue tells the pace again")
}

func TestSnapshotsTellFrozenTimeApart(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	boot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	require.False(t, boot.Rights.GetTimeValid(), "no time bought yet")
	require.NotNil(t, boot.Rights.TimeValid, "time-billed lines always say")

	entitlements := services.NewEntitlementService(h.db)
	_, err := entitlements.ApplyGrant(lineID, alice.EndUser.EndUserID, services.Grant{Kind: services.GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * 86400}, h.now)
	require.NoError(t, err)
	boot = h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	require.True(t, boot.Rights.GetTimeValid())
	require.Nil(t, boot.Rights.FreezeUntil)

	frozen, err := entitlements.ApplyGrant(lineID, alice.EndUser.EndUserID, services.Grant{Kind: services.GrantFreeze, Seconds: 7 * 86400}, h.now)
	require.NoError(t, err)
	h.now = h.now.Add(time.Hour)
	boot = h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	require.False(t, boot.Rights.GetTimeValid(), "frozen time counts as expired")
	require.EqualValues(t, frozen.FreezeUntil.UnixMilli(), boot.Rights.GetFreezeUntil())
}

// dailyServer serves daily requests on the sessions the harness's bootstraps create.
func (h *harness) dailyServer() *termserver.Server {
	return termserver.New(termserver.Options{
		Store: h.store, Cache: h.cache, Limiter: allowAll{}, Now: func() time.Time { return h.now },
		Daily: termops.New(termops.Options{DB: h.db, Cache: h.cache}),
	})
}

// fetch sends a message fetch, which changes nothing, and returns the result it got.
func (h *harness) fetch(server *termserver.Server, session *termclient.Session) *termv1.DailyResult {
	h.t.Helper()
	req, err := session.Act(h.now, &termv1.DailyPlain{Action: termv1.Action_ACTION_MSG_FETCH, Body: &termv1.DailyPlain_MsgFetch{MsgFetch: &termv1.MsgFetchReq{}}})
	require.NoError(h.t, err)
	status, frame := server.Serve(context.Background(), source, bytes.NewReader(req.Frame))
	require.Equal(h.t, http.StatusOK, status)
	result, body, err := session.ReadAct(req, frame)
	require.NoError(h.t, err)
	require.Equal(h.t, termv1.Status_STATUS_SUCCESS, result.Status, "reject %v", result.Reject)
	return body
}

func TestDailyResponsesCarryTheSnapshotOnlyWhenItChanged(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	boot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	daily := h.dailyServer()
	require.Nil(t, h.fetch(daily, boot.Session).GetRightsSnapshot(), "the session was built with the snapshot it still holds")

	_, err := services.NewEntitlementService(h.db).ApplyGrant(lineID, alice.EndUser.EndUserID, services.Grant{Kind: services.GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * 86400}, h.now)
	require.NoError(t, err)
	changed := h.fetch(daily, boot.Session).GetRightsSnapshot()
	require.NotNil(t, changed, "time granted outside the session reaches it on its next response")
	require.True(t, changed.GetTimeValid())
	require.Nil(t, h.fetch(daily, boot.Session).GetRightsSnapshot(), "and only once")

	result, rebuilt := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.True(t, rebuilt.Rights.GetTimeValid())
	require.Nil(t, h.fetch(daily, rebuilt.Session).GetRightsSnapshot(), "a rebuilt session starts from the snapshot it was given")
}
