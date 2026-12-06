package termauth_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/protobuf/proto"
)

func (h *harness) sendReissue(req *termclient.Reissue) (*termclient.Result, *termclient.Bootstrap) {
	h.t.Helper()
	status, frame := h.server.Serve(context.Background(), source, bytes.NewReader(req.Frame))
	require.Equal(h.t, http.StatusOK, status)
	result, boot, err := req.Read(frame)
	require.NoError(h.t, err)
	return result, boot
}

func (h *harness) rebuild(boot *termclient.Bootstrap) (*termclient.Result, *termclient.Bootstrap) {
	h.t.Helper()
	req, err := termclient.NewReissue(h.wireVersion(), boot.ReissueKeyID, boot.ReissueKey, h.now)
	require.NoError(h.t, err)
	return h.sendReissue(req)
}

func (h *harness) chainOf(sessionID string) models.ReissueCredential {
	h.t.Helper()
	var chain models.ReissueCredential
	require.NoError(h.t, h.db.Joins("JOIN devices ON devices.device_id = reissue_credentials.device_id").
		Where("reissue_credentials.chain_id = ?", h.sessionChain(sessionID)).Take(&chain).Error)
	return chain
}

func (h *harness) sessionChain(sessionID string) string {
	h.t.Helper()
	for _, session := range h.store.List(termsession.Match{}, h.now) {
		if session.SessionID == sessionID {
			return session.ChainID
		}
	}
	h.t.Fatalf("no live session %s", sessionID)
	return ""
}

func TestReissueTurnsTheKeyOverOnTheSameChain(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	firstSession, err := h.store.Get(first.Session.ID, h.now)
	require.NoError(t, err)

	h.now = h.now.Add(10 * time.Minute)
	result, second := h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "reject %v", result.Reject)
	require.NotEqual(t, first.Session.ID, second.Session.ID)
	require.NotEqual(t, first.ReissueKeyID, second.ReissueKeyID)
	require.NotEqual(t, first.ReissueKey, second.ReissueKey)
	require.NotNil(t, second.Rights)

	session, err := h.store.Get(second.Session.ID, h.now)
	require.NoError(t, err)
	require.Equal(t, firstSession.ChainID, session.ChainID, "a rebuild stays on its chain")
	require.True(t, session.HardExpiresAt.Equal(firstSession.HardExpiresAt), "and keeps its hard end")
	require.Equal(t, alice.EndUser.EndUserID, session.EndUserID)
	chain := h.chainOf(second.Session.ID)
	require.EqualValues(t, 2, chain.Generation)
	require.Equal(t, second.ReissueKeyID, chain.ReissueKeyID)

	_, err = h.store.Get(first.Session.ID, h.now)
	require.ErrorIs(t, err, termsession.ErrNotFound, "the chain's old session is replaced")
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))
	var endUser models.EndUser
	require.NoError(t, h.db.Take(&endUser, "end_user_id = ?", alice.EndUser.EndUserID).Error)
	require.True(t, endUser.LastSeenAt.Equal(h.now))
	require.Len(t, h.loginLogs(), 1, "a rebuild is not a sign-in")

	h.now = h.now.Add(time.Minute)
	result, third := h.rebuild(second)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "the new key rebuilds in turn")
	require.EqualValues(t, 3, h.chainOf(third.Session.ID).Generation)
}

func TestResentReissueGetsTheFirstAnswerWithinTheWindow(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	req, err := termclient.NewReissue(h.wireVersion(), first.ReissueKeyID, first.ReissueKey, h.now)
	require.NoError(t, err)
	result, second := h.sendReissue(req)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)

	// The answer was lost; the terminal sends the very same frame again a little later.
	h.now = h.now.Add(20 * time.Second)
	again, resent := h.sendReissue(req)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, again.Status)
	require.Equal(t, second.Session.ID, resent.Session.ID, "the first answer, not a second rotation")
	require.Equal(t, second.ReissueKeyID, resent.ReissueKeyID)
	require.Equal(t, result.SrvTime, again.SrvTime, "with the time its signature covers")

	// Another frame with the used key inside the window is no proof of theft.
	other, err := termclient.NewReissue(h.wireVersion(), first.ReissueKeyID, first.ReissueKey, h.now)
	require.NoError(t, err)
	result, _ = h.sendReissue(other)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session), "the chain carries on")
	require.Nil(t, h.chainOf(second.Session.ID).RevokedAt)
}

func TestAUsedKeyBackAfterTheWindowEndsTheChain(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	result, second := h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	chainID := h.sessionChain(second.Session.ID)

	// A made-up frame naming the used key without holding it burns nothing.
	forged, err := termclient.NewReissue(h.wireVersion(), first.ReissueKeyID, bytes.Repeat([]byte{9}, 32), h.now)
	require.NoError(t, err)
	result, _ = h.sendReissue(forged)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))

	// The window runs out; then the old key shows up again, proven: it was copied.
	h.now = h.now.Add(2 * time.Minute)
	h.cache.forget("term:reissue:answer:")
	result, _ = h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status)
	var chain models.ReissueCredential
	require.NoError(t, h.db.Take(&chain, "chain_id = ?", chainID).Error)
	require.NotNil(t, chain.RevokedAt, "the copied chain is revoked")
	require.Equal(t, termv1.Status_STATUS_SESSION_EXPIRED, h.heartbeat(second.Session), "its session ends with it")
	result, _ = h.rebuild(second)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status, "the current key is gone too")
}

func TestReissueNeedsTheKeyItNames(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	boot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))

	unknown, err := termclient.NewReissue(h.wireVersion(), "no-such-key", boot.ReissueKey, h.now)
	require.NoError(t, err)
	result, _ := h.sendReissue(unknown)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status)

	wrongKey, err := termclient.NewReissue(h.wireVersion(), boot.ReissueKeyID, bytes.Repeat([]byte{7}, 32), h.now)
	require.NoError(t, err)
	result, _ = h.sendReissue(wrongKey)
	require.Equal(t, termv1.Status_STATUS_VERIFY_FAILED, result.Status)

	// While the key is being turned over, a second frame with it waits instead of racing.
	h.cache.values["term:reissue:claim:"+boot.ReissueKeyID] = "1"
	result, _ = h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, result.Status)
	require.NotZero(t, result.Reject.GetRetryAfter())
	delete(h.cache.values, "term:reissue:claim:"+boot.ReissueKeyID)
	result, _ = h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
}

func TestReissueIsRefusedLikeASignIn(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")
	boot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	chainID := h.sessionChain(boot.Session.ID)

	holds := services.NewEnforcementService(h.db)
	_, err := holds.Hold(lineID, alice.EndUser.EndUserID, h.now)
	require.NoError(t, err)
	result, _ := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_MANUAL_HOLD_FROZEN, result.Status, "a hold blocks rebuilds too")
	require.NoError(t, holds.Release(lineID, alice.EndUser.EndUserID, h.now))

	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("status", "inactive").Error)
	result, _ = h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_TENANT_GATE_CLOSED, result.Status)
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("status", models.AppStatusActive).Error)

	// A disconnected device lost its chain: the terminal has to sign in again.
	require.NoError(t, services.NewDeviceChainService(h.db).RevokeChain(chainID, h.now))
	result, _ = h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status)

	fresh := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	_, _, err = services.NewVersionService(h.db).RevokeVersion(h.version.VersionID, h.now)
	require.NoError(t, err)
	result, _ = h.rebuild(fresh)
	require.Equal(t, termv1.Status_STATUS_VERSION_REVOKED, result.Status)
}

func TestReissueRejectsOutOfWindowTimestampsAndPreservesChainOnDelayedReplay(t *testing.T) {
	prevReplay := config.ConfigData.TerminalSession.ReissueReplaySeconds
	config.ConfigData.TerminalSession.ReissueReplaySeconds = 60
	t.Cleanup(func() { config.ConfigData.TerminalSession.ReissueReplaySeconds = prevReplay })

	h := newHarness(t, nil)
	h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	window := config.GetTerminalTimeWindow()

	// Stale and future timestamps outside the window must fail with CLOCK_SKEW before touching the chain.
	staleReq, err := termclient.NewReissue(h.wireVersion(), first.ReissueKeyID, first.ReissueKey, h.now.Add(-window-time.Second))
	require.NoError(t, err)
	result, _ := h.sendReissue(staleReq)
	require.Equal(t, termv1.Status_STATUS_CLOCK_SKEW, result.Status)

	futureReq, err := termclient.NewReissue(h.wireVersion(), first.ReissueKeyID, first.ReissueKey, h.now.Add(window+time.Second))
	require.NoError(t, err)
	result, _ = h.sendReissue(futureReq)
	require.Equal(t, termv1.Status_STATUS_CLOCK_SKEW, result.Status)

	// A valid rebuild succeeds and retains its cached replay answer for at least 2*window.
	req, err := termclient.NewReissue(h.wireVersion(), first.ReissueKeyID, first.ReissueKey, h.now)
	require.NoError(t, err)
	result, second := h.sendReissue(req)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.GreaterOrEqual(t, h.cache.ttls["term:reissue:answer:"+first.ReissueKeyID], 2*window)
	chainID := h.sessionChain(second.Session.ID)

	// Replaying the exact same frame past the replay grace window but still inside the timestamp
	// window returns the cached answer and never revokes the chain.
	h.now = h.now.Add(config.GetTerminalReissueReplayWindow() + 30*time.Second)
	again, resent := h.sendReissue(req)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, again.Status)
	require.Equal(t, second.Session.ID, resent.Session.ID)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))

	// Replaying that captured frame after the timestamp window expires is rejected with CLOCK_SKEW
	// before reaching stale-key revocation, even after the cached answer is gone.
	h.now = h.now.Add(window)
	h.cache.forget("term:reissue:answer:")
	delayed, _ := h.sendReissue(req)
	require.Equal(t, termv1.Status_STATUS_CLOCK_SKEW, delayed.Status)
	var chain models.ReissueCredential
	require.NoError(t, h.db.Take(&chain, "chain_id = ?", chainID).Error)
	require.Nil(t, chain.RevokedAt, "a delayed replay of an old frame must not revoke the chain")
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))
}

func TestReissueClonedKeyWithNewNoncePastReplayWindowStillRevokes(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	result, second := h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	chainID := h.sessionChain(second.Session.ID)

	// Past the replay grace window (while the exact-frame answer is still cached for 2*window),
	// a brand-new frame proving the old key must still revoke the copied chain.
	h.now = h.now.Add(config.GetTerminalReissueReplayWindow() + time.Second)
	result, _ = h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status)
	var chain models.ReissueCredential
	require.NoError(t, h.db.Take(&chain, "chain_id = ?", chainID).Error)
	require.NotNil(t, chain.RevokedAt)
	require.Equal(t, termv1.Status_STATUS_SESSION_EXPIRED, h.heartbeat(second.Session))
}

type flakyCreateStore struct {
	termsession.Store
	failCreate error
}

func (f *flakyCreateStore) Create(session termsession.Session, quota int, now time.Time) ([]termsession.Session, error) {
	if f.failCreate != nil {
		return nil, f.failCreate
	}
	return f.Store.Create(session, quota, now)
}

func TestReissueDoesNotRotateChainWhenSessionCreateFails(t *testing.T) {
	var flaky *flakyCreateStore
	h := newHarness(t, func(h *harness) {
		flaky = &flakyCreateStore{Store: h.store}
		h.storeOverride = flaky
	})
	h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	chainID := h.sessionChain(first.Session.ID)

	// Shared session store is temporarily down: reissue must return temporarily unavailable
	// without rotating the chain or marking the key stale.
	flaky.failCreate = kit.ErrSharedUnavailable
	result, _ := h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, result.Status)
	var chain models.ReissueCredential
	require.NoError(t, h.db.Take(&chain, "chain_id = ?", chainID).Error)
	require.EqualValues(t, 1, chain.Generation)
	require.Equal(t, first.ReissueKeyID, chain.ReissueKeyID)
	require.Nil(t, chain.RevokedAt)

	// Once shared storage recovers, retrying with the same reissue key succeeds cleanly.
	flaky.failCreate = nil
	h.now = h.now.Add(5 * time.Second)
	result, second := h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.EqualValues(t, 2, h.chainOf(second.Session.ID).Generation)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))
}

func TestReissueRefusesExpiredOrganizationWithoutRotatingKey(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 2, nil)
	ends := h.now.Add(time.Hour)
	require.NoError(t, h.db.Model(&models.Organization{}).Where("organization_id = ?", org.OrganizationID).Update("expires_at", ends).Error)
	h.register(orgs, org, "pc-1")
	h.now = h.now.Add(time.Millisecond)
	boot := h.mustSignIn(accountIdentity("lab", password, "pc-1"))
	chainID := h.sessionChain(boot.Session.ID)

	// At exact expiration, reissue is rejected and keeps the reissue key intact.
	h.now = ends
	before := len(h.seatLog())
	result, _ := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, result.Status)
	trail := h.seatLog()
	require.Len(t, trail, before+1)
	require.Equal(t, models.SeatUnassigned, trail[len(trail)-1].Outcome)
	require.Equal(t, chainID, *trail[len(trail)-1].ChainID)

	// Once extended, the unrotated key rebuilds the session cleanly.
	extended := ends.Add(2 * time.Hour)
	require.NoError(t, h.db.Model(&models.Organization{}).Where("organization_id = ?", org.OrganizationID).Update("expires_at", extended).Error)
	h.now = ends.Add(time.Second)
	rebuilt, fresh := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, rebuilt.Status)
	require.NotEqual(t, boot.ReissueKeyID, fresh.ReissueKeyID)
}

func TestReissueDeviceBindingAndTenMinutePendingNonceRetry(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	chainID := h.sessionChain(first.Session.ID)

	// Mismatched device_id is refused with STATUS_REISSUE_KEY_INVALID without rotating the chain.
	wrongDev, err := termclient.NewReissueWithDevice(h.wireVersion(), first.ReissueKeyID, "pc-2", first.ReissueKey, h.now)
	require.NoError(t, err)
	result, _ := h.sendReissue(wrongDev)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status)
	require.True(t, result.Authenticated)
	require.EqualValues(t, 1, h.chainOf(first.Session.ID).Generation)

	// Whitespace-only device_id is also refused cleanly.
	blankDev, err := termclient.NewReissueWithDevice(h.wireVersion(), first.ReissueKeyID, "   ", first.ReissueKey, h.now)
	require.NoError(t, err)
	result, _ = h.sendReissue(blankDev)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status)

	// Matching device_id succeeds with a chosen pending_nonce and returns a signed EntitlementLease.
	pendingNonce := termclient.NewNonce()
	req, err := termclient.NewReissueWithDeviceAndNonce(h.wireVersion(), first.ReissueKeyID, "pc-1", first.ReissueKey, h.now, pendingNonce)
	require.NoError(t, err)
	firstRes, second := h.sendReissue(req)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, firstRes.Status)
	signPub, _, err := termcrypto.ParsePublicKey(h.version.PublicKey)
	require.NoError(t, err)
	require.True(t, termcrypto.VerifyLease(signPub, second.Lease, second.LeaseSig))
	var lease termv1.EntitlementLease
	require.NoError(t, proto.Unmarshal(second.Lease, &lease))
	require.Equal(t, second.Session.ID, lease.GetSessionId())

	// Simulate a lost response: 7 minutes later (past the old 60s window, inside the 10-minute default
	// replay window), rebuilding a fresh frame with the persisted pending_nonce gets the exact first
	// answer back without revoking the chain.
	require.Equal(t, 10*time.Minute, config.GetTerminalReissueReplayWindow())
	h.now = h.now.Add(7 * time.Minute)
	retryWrongDev, err := termclient.NewReissueWithDeviceAndNonce(h.wireVersion(), first.ReissueKeyID, "pc-2", first.ReissueKey, h.now, pendingNonce)
	require.NoError(t, err)
	wrongRes, _ := h.sendReissue(retryWrongDev)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, wrongRes.Status)

	retryReq, err := termclient.NewReissueWithDeviceAndNonce(h.wireVersion(), first.ReissueKeyID, "pc-1", first.ReissueKey, h.now, pendingNonce)
	require.NoError(t, err)
	retryRes, retryBoot := h.sendReissue(retryReq)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, retryRes.Status)
	require.Equal(t, second.Session.ID, retryBoot.Session.ID)
	require.Equal(t, second.ReissueKeyID, retryBoot.ReissueKeyID)
	require.Equal(t, firstRes.SrvTime, retryRes.SrvTime)
	var chain models.ReissueCredential
	require.NoError(t, h.db.Take(&chain, "chain_id = ?", chainID).Error)
	require.Nil(t, chain.RevokedAt)
}

// legacyZeroIVReissue crafts a 32-byte zero-IV reissue frame mimicking older clients while
// preserving the termclient.Reissue handle so responses still verify against the header and key.
func legacyZeroIVReissue(t *testing.T, version termclient.Version, keyID string, key []byte, now time.Time) *termclient.Reissue {
	t.Helper()
	req, err := termclient.NewReissue(version, keyID, key, now)
	require.NoError(t, err)

	aad, err := termwire.BootAAD(req.Header.SignedBytes(), version.SoftwareID, version.VersionID)
	require.NoError(t, err)

	block, err := aes.NewCipher(termcrypto.Derive(key, termcrypto.LabelReissueReq, termcrypto.AEADKeySize))
	require.NoError(t, err)
	aead, err := cipher.NewGCM(block)
	require.NoError(t, err)
	var zeroIV [termcrypto.IVSize]byte
	legacyCipher := aead.Seal(nil, zeroIV[:], req.Header.Nonce[:], aad)
	require.Len(t, legacyCipher, 32)

	payload, err := proto.Marshal(&termv1.ReissueReq{
		SoftwareId:   version.SoftwareID,
		VersionId:    version.VersionID,
		ReissueKeyId: keyID,
		NonceCipher:  legacyCipher,
	})
	require.NoError(t, err)
	req.Frame = termwire.EncodeRequest(&req.Header, payload)
	return req
}

func setAllowLegacyZeroIVReissue(t *testing.T, allow *bool) {
	t.Helper()
	prev := config.Current()
	copied := *prev
	copied.TerminalAuth.AllowLegacyZeroIVReissue = allow
	config.SetCurrent(&copied)
	t.Cleanup(func() {
		config.SetCurrent(prev)
	})
}

func TestReissueLegacyZeroIVTelemetryAndSunsetSwitch(t *testing.T) {
	core, logs := observer.New(zapcore.WarnLevel)
	prevLogger := kit.Logger
	kit.Logger = zap.New(core)
	t.Cleanup(func() { kit.Logger = prevLogger })

	h := newHarness(t, nil)
	h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	chainID := h.sessionChain(first.Session.ID)

	// Derived-IV reissue succeeds under the default (nil -> true) policy without tripping legacy telemetry.
	baseHits := termauth.LegacyZeroIVReissueHits()
	setAllowLegacyZeroIVReissue(t, nil)
	require.True(t, config.GetTerminalAllowLegacyZeroIVReissue())
	res, second := h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)
	require.Equal(t, baseHits, termauth.LegacyZeroIVReissueHits())
	require.Empty(t, logs.FilterMessage("legacy zero-IV reissue request accepted").All())

	// Hand-crafted 32-byte zero-IV legacy frame succeeds while allow_legacy_zero_iv_reissue is true,
	// increments the telemetry counter, and logs a structured warning without leaking secrets.
	allowTrue := true
	setAllowLegacyZeroIVReissue(t, &allowTrue)
	h.now = h.now.Add(time.Minute)
	legacyReq := legacyZeroIVReissue(t, h.wireVersion(), second.ReissueKeyID, second.ReissueKey, h.now)
	res, third := h.sendReissue(legacyReq)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)
	require.Equal(t, baseHits+1, termauth.LegacyZeroIVReissueHits())

	warnEntries := logs.FilterMessage("legacy zero-IV reissue request accepted").All()
	require.Len(t, warnEntries, 1)
	fields := warnEntries[0].ContextMap()
	require.Equal(t, h.app.AppID, fields["app_id"])
	require.Equal(t, h.version.VersionID, fields["version_id"])
	require.Equal(t, baseHits+1, fields["legacy_hits"])
	require.Len(t, fields, 3, "warning must only emit non-secret telemetry fields")
	keyHex := hex.EncodeToString(second.ReissueKey)
	for _, v := range fields {
		require.NotContains(t, fmt.Sprint(v), keyHex)
	}

	// Resending the exact same legacy frame hits the stale-key path: allowed while true and counted.
	h.now = h.now.Add(10 * time.Second)
	resentRes, resentBoot := h.sendReissue(legacyReq)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, resentRes.Status)
	require.Equal(t, third.Session.ID, resentBoot.Session.ID)
	require.Equal(t, baseHits+2, termauth.LegacyZeroIVReissueHits())
	require.Len(t, logs.FilterMessage("legacy zero-IV reissue request accepted").All(), 2)

	// Flipping the sunset switch to false rejects both stale and active legacy zero-IV frames
	// without incrementing the counter, logging a warning, or revoking/rotating the chain.
	allowFalse := false
	setAllowLegacyZeroIVReissue(t, &allowFalse)
	require.False(t, config.GetTerminalAllowLegacyZeroIVReissue())

	staleRejected, _ := h.sendReissue(legacyReq)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, staleRejected.Status)
	require.Equal(t, baseHits+2, termauth.LegacyZeroIVReissueHits())
	require.Len(t, logs.FilterMessage("legacy zero-IV reissue request accepted").All(), 2)

	h.now = h.now.Add(time.Minute)
	activeLegacyReq := legacyZeroIVReissue(t, h.wireVersion(), third.ReissueKeyID, third.ReissueKey, h.now)
	rejectedRes, _ := h.sendReissue(activeLegacyReq)
	require.Equal(t, termv1.Status_STATUS_VERIFY_FAILED, rejectedRes.Status)
	require.Equal(t, baseHits+2, termauth.LegacyZeroIVReissueHits())
	require.Len(t, logs.FilterMessage("legacy zero-IV reissue request accepted").All(), 2)

	var chain models.ReissueCredential
	require.NoError(t, h.db.Take(&chain, "chain_id = ?", chainID).Error)
	require.Nil(t, chain.RevokedAt)
	require.Equal(t, third.ReissueKeyID, chain.ReissueKeyID, "rejected legacy request must not rotate the key")

	// Derived-IV reissue continues to succeed when legacy zero-IV fallback is disabled.
	res, fourth := h.rebuild(third)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)
	require.NotEqual(t, third.ReissueKeyID, fourth.ReissueKeyID)
	require.Equal(t, baseHits+2, termauth.LegacyZeroIVReissueHits())
	require.Len(t, logs.FilterMessage("legacy zero-IV reissue request accepted").All(), 2)
}
