package termserver_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
	"hexlm/internal/kit"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

const source = "198.51.100.7"

type fakeCache struct {
	mu   sync.Mutex
	data map[string]string
	err  error
}

func (c *fakeCache) SetNX(_ context.Context, key string, value any, _ time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return false, c.err
	}
	if _, ok := c.data[key]; ok {
		return false, nil
	}
	c.data[key] = value.(string)
	return true, nil
}

func (c *fakeCache) Get(_ context.Context, key string, dest any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	value, ok := c.data[key]
	if !ok {
		return kit.ErrCacheMiss
	}
	*dest.(*string) = value
	return nil
}

// fakeLimiter allows burst calls per key and never refills, so tests can count to the limit.
type fakeLimiter struct {
	mu    sync.Mutex
	used  map[string]int
	rates map[string]int
}

func (l *fakeLimiter) Allow(_ context.Context, key string, perMinute, burst int) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rates[key] = perMinute
	l.used[key]++
	return l.used[key] <= burst, nil
}

// echo answers a daily request with its plaintext behind a prefix, with CoinNotEnough when asked
// to fail, and with FrameMalformed when the plaintext is garbage.
type echo struct{}

func (echo) Dispatch(_ context.Context, req *termserver.DailyRequest) termserver.Outcome {
	switch string(req.Plaintext) {
	case "fail":
		return termserver.Outcome{Status: termv1.Status_STATUS_COIN_NOT_ENOUGH}
	case "garbage":
		return termserver.Outcome{Status: termv1.Status_STATUS_FRAME_MALFORMED}
	case "rights":
		return termserver.Outcome{Result: []byte("rights"), RightsDigest: "digest-2"}
	}
	return termserver.Outcome{Result: append([]byte("echo:"), req.Plaintext...)}
}

// riskRecorder keeps the sessions the pipeline judged to have completed a fail streak.
type riskRecorder struct {
	mu       sync.Mutex
	sessions []string
}

func (r *riskRecorder) FailStreak(_ context.Context, session termsession.Session, _ time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions = append(r.sessions, session.SessionID)
}

func (r *riskRecorder) judged() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.sessions...)
}

type bootFunc func(context.Context, *termserver.BootRequest) termserver.Outcome

func (f bootFunc) Boot(ctx context.Context, req *termserver.BootRequest) termserver.Outcome {
	return f(ctx, req)
}

type harness struct {
	t       *testing.T
	now     time.Time
	store   *termsession.MemoryStore
	cache   *fakeCache
	limiter *fakeLimiter
	limits  termserver.Limits
	server  *termserver.Server
}

func newHarness(t *testing.T, configure func(*termserver.Options)) *harness {
	h := &harness{
		t:       t,
		now:     time.UnixMilli(1_790_000_000_000),
		store:   termsession.NewMemoryStore(),
		cache:   &fakeCache{data: map[string]string{}},
		limiter: &fakeLimiter{used: map[string]int{}, rates: map[string]int{}},
		limits: termserver.Limits{
			SizeCap: 4096, UnzipCap: 8192,
			TimeWindow: 5 * time.Minute, DedupeTTL: 10 * time.Minute, SessionTTL: 6 * time.Minute,
			SourcePerMinute: 1000, SourceBurst: 1000,
			SessionPerMinute: 60, SessionBurst: 60, SessionPerMinuteMax: 600,
			SrcGateThreshold: 3,
		},
	}
	opts := termserver.Options{
		Store: h.store, Cache: h.cache, Limiter: h.limiter,
		Now:    func() time.Time { return h.now },
		Limits: func() termserver.Limits { return h.limits },
		Daily:  echo{},
	}
	if configure != nil {
		configure(&opts)
	}
	h.server = termserver.New(opts)
	return h
}

func (h *harness) serve(frame []byte) (int, []byte) {
	return h.server.Serve(context.Background(), source, bytes.NewReader(frame))
}

// open creates a session in the store and returns the client's copy of it.
func (h *harness) open(id string, mutate func(*termsession.Session)) *termclient.Session {
	sessionKey, signKey := make([]byte, termcrypto.SecretSize), make([]byte, termcrypto.SecretSize)
	_, _ = rand.Read(sessionKey)
	_, _ = rand.Read(signKey)
	session := termsession.Session{
		SessionID: id, AppID: "line-a", EndUserID: "user-" + id, VersionID: "vr-1", ChainID: "chain-" + id,
		SessionKey: sessionKey, SignKey: signKey,
		CreatedAt: h.now, LastSeenAt: h.now, ExpiresAt: h.now.Add(6 * time.Minute), HardExpiresAt: h.now.Add(24 * time.Hour),
	}
	if mutate != nil {
		mutate(&session)
	}
	_, err := h.store.Create(session, 0, h.now)
	require.NoError(h.t, err)
	client, err := termclient.NewSession(id, sessionKey, signKey)
	require.NoError(h.t, err)
	return client
}

func (h *harness) heartbeat(client *termclient.Session) *termclient.Result {
	req, err := client.Heartbeat(h.now)
	require.NoError(h.t, err)
	status, frame := h.serve(req.Frame)
	require.Equal(h.t, http.StatusOK, status)
	result, err := client.ReadHeartbeat(req, frame)
	require.NoError(h.t, err)
	return result
}

func (h *harness) send(client *termclient.Session, req *termclient.Request) *termclient.Result {
	status, frame := h.serve(req.Frame)
	require.Equal(h.t, http.StatusOK, status)
	result, err := client.ReadDaily(req, frame)
	require.NoError(h.t, err)
	return result
}

func (h *harness) daily(client *termclient.Session, plaintext string, compress bool) *termclient.Result {
	req, err := client.Daily(h.now, []byte(plaintext), compress)
	require.NoError(h.t, err)
	return h.send(client, req)
}

// rawFrame builds a frame with a chosen flag byte and payload and no valid signature.
func rawFrame(flag termwire.Flag, seq uint64, payload []byte) *termclient.Request {
	header := termwire.RequestHeader{Flag: flag, Timestamp: 1_790_000_000_000, Nonce: termclient.NewNonce(), Seq: seq}
	return &termclient.Request{Frame: termwire.EncodeRequest(&header, payload), Header: header}
}

func requireReject(t *testing.T, h *harness, req *termclient.Request, want termv1.Status) *termclient.Result {
	t.Helper()
	status, frame := h.serve(req.Frame)
	require.Equal(t, http.StatusOK, status)
	result, err := termclient.ReadReject(req, frame)
	require.NoError(t, err)
	require.Equal(t, want, result.Status)
	response, err := termwire.ParseResponse(frame)
	require.NoError(t, err)
	require.Equal(t, [termwire.SignatureSize]byte{}, response.Header.Signature, "unauthenticated rejections are zero-signed")
	require.Zero(t, response.Header.Seq)
	return result
}

func requireAuthedReject(t *testing.T, h *harness, client *termclient.Session, req *termclient.Request, want termv1.Status) *termclient.Result {
	t.Helper()
	status, frame := h.serve(req.Frame)
	require.Equal(t, http.StatusOK, status)
	response, err := termwire.ParseResponse(frame)
	require.NoError(t, err)
	require.NotEqual(t, [termwire.SignatureSize]byte{}, response.Header.Signature, "in-session rejections carry a session ResponseMAC")
	require.Zero(t, response.Header.Seq)
	result, err := client.ReadDaily(req, frame)
	require.NoError(t, err)
	require.Equal(t, want, result.Status)
	require.True(t, result.Authenticated)
	return result
}

func TestBodiesThatAreNotFramesGetAnEmpty400(t *testing.T) {
	h := newHarness(t, nil)
	for name, body := range map[string][]byte{
		"empty":                   nil,
		"short":                   []byte("HLMX"),
		"bad magic":               bytes.Repeat([]byte{'x'}, termwire.HeaderSize),
		"oversized without magic": bytes.Repeat([]byte{'x'}, h.limits.SizeCap+1),
	} {
		status, frame := h.serve(body)
		require.Equal(t, http.StatusBadRequest, status, name)
		require.Nil(t, frame, name)
	}
}

func TestFrameChecksRunBeforeAnySession(t *testing.T) {
	h := newHarness(t, nil)

	oversized := rawFrame(termwire.FlagPing, 0, make([]byte, h.limits.SizeCap))
	requireReject(t, h, oversized, termv1.Status_STATUS_SIZE_EXCEEDED)

	future := rawFrame(termwire.FlagPing, 0, nil)
	future.Frame[4] = termwire.Version + 1
	requireReject(t, h, future, termv1.Status_STATUS_VER_UNSUPPORTED)

	requireReject(t, h, rawFrame(termwire.FlagBoot|termwire.FlagPing, 0, nil), termv1.Status_STATUS_FRAME_MALFORMED)
	requireReject(t, h, rawFrame(termwire.FlagPing, 9, nil), termv1.Status_STATUS_FRAME_MALFORMED)
	requireReject(t, h, rawFrame(termwire.FlagPing, 0, []byte{0xff}), termv1.Status_STATUS_FRAME_MALFORMED)
}

func TestMalformedAndUnverifiedFramesCloseTheSourceGate(t *testing.T) {
	h := newHarness(t, nil)
	client := h.open("s1", nil)

	// A skewed clock is the client's mistake, not an attack; it does not count.
	stale, err := client.Heartbeat(h.now.Add(-time.Hour))
	require.NoError(t, err)
	for range 5 {
		requireReject(t, h, stale, termv1.Status_STATUS_CLOCK_SKEW)
	}
	require.Zero(t, h.heartbeat(client).Status)

	forged := h.open("s2", nil)
	forgedFrame, err := forged.Heartbeat(h.now)
	require.NoError(t, err)
	forgedFrame.Frame[termwire.SignedHeaderSize] ^= 1
	requireReject(t, h, forgedFrame, termv1.Status_STATUS_VERIFY_FAILED)
	requireReject(t, h, rawFrame(0xF0, 0, nil), termv1.Status_STATUS_FRAME_MALFORMED)
	requireReject(t, h, forgedFrame, termv1.Status_STATUS_VERIFY_FAILED)

	// Three failures within a minute: the source is dropped for five minutes, valid frames too.
	req, err := client.Heartbeat(h.now)
	require.NoError(t, err)
	result := requireReject(t, h, req, termv1.Status_STATUS_SRC_GATE_THROTTLED)
	require.EqualValues(t, h.now.Add(5*time.Minute).UnixMilli(), result.Reject.GetRetryAfter())

	h.now = h.now.Add(5 * time.Minute)
	require.Zero(t, h.heartbeat(client).Status)
}

func TestSourceRateLimitSetsARetryTime(t *testing.T) {
	h := newHarness(t, nil)
	h.limits.SourcePerMinute, h.limits.SourceBurst = 30, 1
	client := h.open("s1", nil)
	require.Zero(t, h.heartbeat(client).Status)

	req, err := client.Heartbeat(h.now)
	require.NoError(t, err)
	result := requireReject(t, h, req, termv1.Status_STATUS_RATE_LIMITED)
	require.EqualValues(t, h.now.Add(2*time.Second).UnixMilli(), result.Reject.GetRetryAfter())
}

func TestHeartbeatRefreshesTheSessionAndSignsTheResponse(t *testing.T) {
	h := newHarness(t, nil)
	client := h.open("s1", nil)

	h.now = h.now.Add(4 * time.Minute)
	result := h.heartbeat(client)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Zero(t, result.HintFlag)
	require.Zero(t, result.Seq, "a heartbeat takes no sequence number")
	require.Equal(t, h.now.UnixMilli(), result.SrvTime.UnixMilli())

	session, err := h.store.Get("s1", h.now)
	require.NoError(t, err)
	require.Equal(t, h.now, session.LastSeenAt)
	require.Equal(t, h.now.Add(h.limits.SessionTTL), session.ExpiresAt)

	// A replayed heartbeat only refreshes the TTL once more; it carries nothing to steal.
	req, err := client.Heartbeat(h.now)
	require.NoError(t, err)
	for range 2 {
		_, frame := h.serve(req.Frame)
		replayed, err := client.ReadHeartbeat(req, frame)
		require.NoError(t, err)
		require.Zero(t, replayed.Status)
	}
}

func TestSessionPathsTellWhyASessionIsGone(t *testing.T) {
	cases := []struct {
		reason termsession.EndReason
		want   termv1.Status
	}{
		{termsession.EndKicked, termv1.Status_STATUS_SESSION_KICKED},
		{termsession.EndRevoked, termv1.Status_STATUS_VERSION_REVOKED},
		{termsession.EndHeld, termv1.Status_STATUS_MANUAL_HOLD_FROZEN},
		{termsession.EndGateClosed, termv1.Status_STATUS_TENANT_GATE_CLOSED},
		{termsession.EndDisconnected, termv1.Status_STATUS_SESSION_EXPIRED},
		{termsession.EndInvalidated, termv1.Status_STATUS_SESSION_EXPIRED},
	}
	for _, tc := range cases {
		h := newHarness(t, nil)
		client := h.open("s1", nil)
		require.True(t, h.store.EndOne("s1", tc.reason, h.now))

		heartbeat, err := client.Heartbeat(h.now)
		require.NoError(t, err)
		requireReject(t, h, heartbeat, tc.want)
		daily, err := client.Daily(h.now, []byte("x"), false)
		require.NoError(t, err)
		requireReject(t, h, daily, tc.want)
	}

	h := newHarness(t, nil)
	stranger, err := termclient.NewSession("never-issued", make([]byte, 32), make([]byte, 32))
	require.NoError(t, err)
	req, err := stranger.Heartbeat(h.now)
	require.NoError(t, err)
	requireReject(t, h, req, termv1.Status_STATUS_SESSION_EXPIRED)
}

func TestADroppedSessionIsToldWhenTheDropRunsOut(t *testing.T) {
	h := newHarness(t, nil)
	client := h.open("s1", nil)
	expires := h.now.Add(2 * time.Hour)
	require.Equal(t, 1, h.store.EndWithRetry(termsession.Match{EndUserID: "user-s1"}, termsession.EndDropped, expires, h.now))

	heartbeat, err := client.Heartbeat(h.now)
	require.NoError(t, err)
	result := requireReject(t, h, heartbeat, termv1.Status_STATUS_RISK_DROPPED)
	require.Equal(t, termserver.UnixMilli(expires), result.Reject.GetRetryAfter())
	daily, err := client.Daily(h.now, []byte("x"), false)
	require.NoError(t, err)
	result = requireReject(t, h, daily, termv1.Status_STATUS_RISK_DROPPED)
	require.Equal(t, termserver.UnixMilli(expires), result.Reject.GetRetryAfter())
}

func TestTheSessionRemembersTheRightsSnapshotItWasSent(t *testing.T) {
	h := newHarness(t, nil)
	client := h.open("s1", func(s *termsession.Session) { s.RightsDigest = "digest-1" })

	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.daily(client, "x", false).Status)
	session, err := h.store.Get("s1", h.now)
	require.NoError(t, err)
	require.Equal(t, "digest-1", session.RightsDigest, "a result without a snapshot leaves the digest alone")

	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.daily(client, "rights", false).Status)
	session, err = h.store.Get("s1", h.now)
	require.NoError(t, err)
	require.Equal(t, "digest-2", session.RightsDigest)
}

func TestDailyRequestsRoundTripSealedResults(t *testing.T) {
	h := newHarness(t, nil)
	client := h.open("s1", nil)

	first := h.daily(client, "hello", false)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, first.Status)
	require.Equal(t, "echo:hello", string(first.Plaintext))
	require.EqualValues(t, 1, first.Seq)

	large := string(bytes.Repeat([]byte("abc"), 2000))
	second := h.daily(client, large, true)
	require.Equal(t, "echo:"+large, string(second.Plaintext))
	require.EqualValues(t, 2, second.Seq, "the server numbers its own responses")

	failed, err := client.Daily(h.now, []byte("fail"), false)
	require.NoError(t, err)
	requireAuthedReject(t, h, client, failed, termv1.Status_STATUS_COIN_NOT_ENOUGH)

	bomb, err := client.Daily(h.now, bytes.Repeat([]byte{0}, h.limits.UnzipCap+1), true)
	require.NoError(t, err)
	requireAuthedReject(t, h, client, bomb, termv1.Status_STATUS_SIZE_EXCEEDED)
}

func TestDailyReplaysAndReusedSequenceNumbers(t *testing.T) {
	h := newHarness(t, nil)
	client := h.open("s1", nil)

	nonce := termclient.NewNonce()
	req, err := client.DailyAt(h.now, 7, nonce, []byte("once"), false)
	require.NoError(t, err)
	require.Equal(t, "echo:once", string(h.send(client, req).Plaintext))
	requireAuthedReject(t, h, client, req, termv1.Status_STATUS_REPLAYED)

	// The same sequence number under another nonce reuses an IV: the session is ended.
	reused, err := client.DailyAt(h.now, 7, termclient.NewNonce(), []byte("again"), false)
	require.NoError(t, err)
	requireAuthedReject(t, h, client, reused, termv1.Status_STATUS_SESSION_EXPIRED)
	_, err = h.store.Get("s1", h.now)
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended)
	require.Equal(t, termsession.EndInvalidated, ended.Reason)

	// A sequence number past the per-key limit ends the session too; the client refuses to seal
	// one, so the frame is put together by hand.
	other := h.open("s2", nil)
	_, err = other.DailyAt(h.now, termcrypto.SeqLimit, termclient.NewNonce(), nil, false)
	require.ErrorIs(t, err, termcrypto.ErrSeqExhausted)
	session, err := h.store.Get("s2", h.now)
	require.NoError(t, err)
	exhausted := rawFrame(0, termcrypto.SeqLimit, mustMarshal(t, &termv1.DailyReq{SessionId: "s2", Cipher: []byte{1}}))
	requireAuthedReject(t, h, other, resign(t, exhausted, session.SignKey), termv1.Status_STATUS_SESSION_EXPIRED)
	_, err = h.store.Get("s2", h.now)
	require.ErrorAs(t, err, &ended)
	require.Equal(t, termsession.EndInvalidated, ended.Reason)
}

func TestDailyRequestsNeedAnAuthenticCiphertext(t *testing.T) {
	h := newHarness(t, nil)
	client := h.open("s1", nil)

	// Signed with the right key but sealed under another session key: decryption fails, which
	// answers the same as a bad signature. It takes a sequence number of its own, since the one
	// it passes the signature with is recorded.
	stray, err := termclient.NewSession("s1", bytes.Repeat([]byte{7}, 32), nil)
	require.NoError(t, err)
	req, err := stray.DailyAt(h.now, 100, termclient.NewNonce(), []byte("x"), false)
	require.NoError(t, err)
	session, err := h.store.Get("s1", h.now)
	require.NoError(t, err)
	resigned := resign(t, req, session.SignKey)
	requireAuthedReject(t, h, client, resigned, termv1.Status_STATUS_VERIFY_FAILED)

	empty := rawFrame(0, 1, mustMarshal(t, &termv1.DailyReq{SessionId: "s1"}))
	requireReject(t, h, empty, termv1.Status_STATUS_FRAME_MALFORMED)
	require.Equal(t, "echo:ok", string(h.daily(client, "ok", false).Plaintext))
}

func TestSessionRateFollowsTheLineWithinThePlatformCap(t *testing.T) {
	h := newHarness(t, nil)
	h.limits.SessionPerMinuteMax = 2
	own := h.open("own", func(s *termsession.Session) { s.RateLimit = 5 })
	for range 2 {
		require.Zero(t, h.daily(own, "x", false).Status)
	}
	req, err := own.Daily(h.now, []byte("x"), false)
	require.NoError(t, err)
	result := requireAuthedReject(t, h, own, req, termv1.Status_STATUS_RATE_LIMITED)
	require.EqualValues(t, h.now.Add(30*time.Second).UnixMilli(), result.Reject.GetRetryAfter())
	require.Equal(t, 2, h.limiter.rates["term:session:own"])

	// Heartbeats keep the session alive and never draw on the bucket.
	require.Zero(t, h.heartbeat(own).Status)
}

func TestThrottledSessionsDrawOnADiscountedBucket(t *testing.T) {
	h := newHarness(t, nil)
	h.limits.ThrottleFactor = 0.5
	throttled := h.open("slow", func(s *termsession.Session) { s.RateLimit, s.Throttled = 5, true })
	for range 2 {
		require.Zero(t, h.daily(throttled, "x", false).Status)
	}
	req, err := throttled.Daily(h.now, []byte("x"), false)
	require.NoError(t, err)
	requireAuthedReject(t, h, throttled, req, termv1.Status_STATUS_RATE_LIMITED)
	require.Equal(t, 2, h.limiter.rates["term:session:slow"], "five a minute halved, rounded down")

	// A session that is already live takes the discount on its next request.
	live := h.open("live", nil)
	require.Zero(t, h.daily(live, "x", false).Status)
	require.Equal(t, 60, h.limiter.rates["term:session:live"])
	h.store.SetThrottled("line-a", "user-live", true)
	require.Zero(t, h.daily(live, "x", false).Status)
	require.Equal(t, 30, h.limiter.rates["term:session:live"])

	// At least one request a minute stays.
	trickle := h.open("trickle", func(s *termsession.Session) { s.RateLimit, s.Throttled = 1, true })
	require.Zero(t, h.daily(trickle, "x", false).Status)
	require.Equal(t, 1, h.limiter.rates["term:session:trickle"])
}

func TestAFailStreakOfOneSessionReachesTheRiskEngine(t *testing.T) {
	risk := &riskRecorder{}
	h := newHarness(t, func(opts *termserver.Options) { opts.Risk = risk })
	h.limits.AnomalyStreak, h.limits.SrcGateThreshold = 3, 100
	client := h.open("s1", nil)
	session, err := h.store.Get("s1", h.now)
	require.NoError(t, err)
	// Signed with the session's real SignKey so the frame passes MAC verification and fails
	// post-authentication AEAD decryption, attributing the anomaly to the session itself.
	// Use high sequence numbers so authenticated bad-AEAD probes do not collide with client's seqs.
	forged, err := termclient.NewSession("s1", bytes.Repeat([]byte{7}, 32), session.SignKey)
	require.NoError(t, err)
	forgeSeq := uint64(100)
	forge := func() {
		t.Helper()
		forgeSeq++
		req, err := forged.DailyAt(h.now, forgeSeq, termclient.NewNonce(), []byte("x"), false)
		require.NoError(t, err)
		requireAuthedReject(t, h, client, req, termv1.Status_STATUS_VERIFY_FAILED)
	}

	// Two failures, then a heartbeat that goes through: the streak starts over.
	forge()
	forge()
	require.Zero(t, h.heartbeat(client).Status)
	forge()
	forge()
	require.Empty(t, risk.judged())

	// A business rejection is a request that went through as well.
	require.Equal(t, termv1.Status_STATUS_COIN_NOT_ENOUGH, h.daily(client, "fail", false).Status)
	forge()
	forge()
	require.Empty(t, risk.judged())
	forge()
	require.Equal(t, []string{"s1"}, risk.judged(), "three in a row complete the streak")

	// Garbage inside an authentic frame counts the same, and a judged streak starts over.
	for range 2 {
		require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, h.daily(client, "garbage", false).Status)
	}
	require.Len(t, risk.judged(), 1)
	forge()
	require.Equal(t, []string{"s1", "s1"}, risk.judged())

	// Frames that carry no session the store knows count against no one.
	stranger, err := termclient.NewSession("nobody", bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{8}, 32))
	require.NoError(t, err)
	for range 3 {
		req, err := stranger.Daily(h.now, []byte("x"), false)
		require.NoError(t, err)
		requireReject(t, h, req, termv1.Status_STATUS_SESSION_EXPIRED)
	}
	require.Len(t, risk.judged(), 2)
}

func TestUnauthenticatedBadMACFramesNeverAdvanceVictimFailStreak(t *testing.T) {
	risk := &riskRecorder{}
	h := newHarness(t, func(opts *termserver.Options) { opts.Risk = risk })
	h.limits.AnomalyStreak, h.limits.SrcGateThreshold = 3, 10
	victim := h.open("s1", nil)
	session, err := h.store.Get("s1", h.now)
	require.NoError(t, err)

	attacker, err := termclient.NewSession("s1", bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{8}, 32))
	require.NoError(t, err)

	serveFrom := func(src string, req *termclient.Request, want termv1.Status) {
		t.Helper()
		status, frame := h.server.Serve(context.Background(), src, bytes.NewReader(req.Frame))
		require.Equal(t, http.StatusOK, status)
		res, err := termclient.ReadReject(req, frame)
		require.NoError(t, err)
		require.Equal(t, want, res.Status)
	}

	// Send 15 bad-MAC frames (alternating heartbeat and daily) from attacker-1: the first 10 fail
	// MAC verification and fill srcGate, and the next 5 are throttled by srcGate.
	for i := range 15 {
		var req *termclient.Request
		if i%2 == 0 {
			req, err = attacker.Heartbeat(h.now)
		} else {
			req, err = attacker.Daily(h.now, []byte("spoof"), false)
		}
		require.NoError(t, err)
		want := termv1.Status_STATUS_VERIFY_FAILED
		if i >= h.limits.SrcGateThreshold {
			want = termv1.Status_STATUS_SRC_GATE_THROTTLED
		}
		serveFrom("203.0.113.99", req, want)
	}

	// A second attacker source sending 10 more bad-MAC frames also never penalizes the victim.
	for i := range 10 {
		var req *termclient.Request
		if i%2 == 0 {
			req, err = attacker.Daily(h.now, []byte("spoof-2"), false)
		} else {
			req, err = attacker.Heartbeat(h.now)
		}
		require.NoError(t, err)
		serveFrom("203.0.113.100", req, termv1.Status_STATUS_VERIFY_FAILED)
	}

	require.Empty(t, risk.judged(), "unauthenticated bad-MAC frames must never trigger victim FailStreak")

	// Confirm the victim's own streak counter stayed at 0: two authenticated bad-AEAD failures
	// still remain below AnomalyStreak=3, and valid victim traffic works normally.
	badAEAD, err := termclient.NewSession("s1", bytes.Repeat([]byte{9}, 32), session.SignKey)
	require.NoError(t, err)
	for range 2 {
		req, err := badAEAD.Daily(h.now, []byte("bad-cipher"), false)
		require.NoError(t, err)
		requireAuthedReject(t, h, victim, req, termv1.Status_STATUS_VERIFY_FAILED)
	}
	require.Empty(t, risk.judged())
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(victim).Status)
}

func TestIPv6Slash64AddressesShareSourceGate(t *testing.T) {
	h := newHarness(t, nil)
	h.limits.SrcGateThreshold = 3
	client := h.open("s1", nil)
	forged, err := termclient.NewSession("s1", bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	require.NoError(t, err)

	hosts := []string{"2001:db8:abcd:1::1", "2001:db8:abcd:1::2", "2001:db8:abcd:1::3"}
	for _, host := range hosts {
		req, err := forged.Heartbeat(h.now)
		require.NoError(t, err)
		status, frame := h.server.Serve(context.Background(), host, bytes.NewReader(req.Frame))
		require.Equal(t, http.StatusOK, status)
		res, err := termclient.ReadReject(req, frame)
		require.NoError(t, err)
		require.Equal(t, termv1.Status_STATUS_VERIFY_FAILED, res.Status)
	}

	// A fourth host in the same /64 must see the srcGate block triggered by the first three.
	blockedReq, err := client.Heartbeat(h.now)
	require.NoError(t, err)
	status, frame := h.server.Serve(context.Background(), "2001:db8:abcd:1::ffff", bytes.NewReader(blockedReq.Frame))
	require.Equal(t, http.StatusOK, status)
	res, err := termclient.ReadReject(blockedReq, frame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SRC_GATE_THROTTLED, res.Status)

	// A host in a different /64 remains unaffected.
	otherReq, err := client.Heartbeat(h.now)
	require.NoError(t, err)
	status, frame = h.server.Serve(context.Background(), "2001:db8:abcd:2::1", bytes.NewReader(otherReq.Frame))
	require.Equal(t, http.StatusOK, status)
	okRes, err := client.ReadHeartbeat(otherReq, frame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, okRes.Status)
}

func TestDailyRequestsWaitWhenTheReplayCacheIsDown(t *testing.T) {
	h := newHarness(t, nil)
	client := h.open("s1", nil)
	h.cache.err = errors.New("cache down")
	req, err := client.Daily(h.now, []byte("x"), false)
	require.NoError(t, err)
	result := requireAuthedReject(t, h, client, req, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE)
	require.EqualValues(t, h.now.Add(2*time.Second).UnixMilli(), result.Reject.GetRetryAfter())
}

func TestWithoutADispatcherNoActionIsKnown(t *testing.T) {
	h := newHarness(t, func(opts *termserver.Options) { opts.Daily = nil })
	client := h.open("s1", nil)
	req, err := client.Daily(h.now, []byte("x"), false)
	require.NoError(t, err)
	requireAuthedReject(t, h, client, req, termv1.Status_STATUS_FRAME_MALFORMED)
}

func TestBootstrapFramesReachTheirHandler(t *testing.T) {
	var seen *termserver.BootRequest
	h := newHarness(t, func(opts *termserver.Options) {
		opts.FirstAuth = bootFunc(func(_ context.Context, req *termserver.BootRequest) termserver.Outcome {
			seen = req
			return termserver.Outcome{Result: []byte("signed payload")}
		})
		opts.Reissue = bootFunc(func(context.Context, *termserver.BootRequest) termserver.Outcome {
			return termserver.Outcome{Status: termv1.Status_STATUS_REISSUE_KEY_INVALID}
		})
	})

	// Bootstrap frames take no time window and no signature in the pipeline.
	req := rawFrame(termwire.FlagBoot, 0, []byte("first auth"))
	status, frame := h.serve(req.Frame)
	require.Equal(t, http.StatusOK, status)
	response, err := termwire.ParseResponse(frame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, response.Header.Status)
	require.Equal(t, req.Header.Nonce, response.Header.NonceEcho)
	require.EqualValues(t, h.now.UnixMilli(), response.Header.SrvTime)
	require.Equal(t, "signed payload", string(response.Payload))
	require.Equal(t, source, seen.Source)
	require.Equal(t, "first auth", string(seen.Request.Payload))

	requireReject(t, h, rawFrame(termwire.FlagBoot|termwire.FlagReis, 0, nil), termv1.Status_STATUS_REISSUE_KEY_INVALID)
	requireReject(t, h, rawFrame(termwire.FlagBoot, 3, nil), termv1.Status_STATUS_FRAME_MALFORMED)

	missing := newHarness(t, nil)
	requireReject(t, missing, rawFrame(termwire.FlagBoot, 0, nil), termv1.Status_STATUS_INTERNAL_ERROR)
}

func TestFramesTravelOverHTTP(t *testing.T) {
	h := newHarness(t, nil)
	client := h.open("s1", nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, frame := h.server.Serve(r.Context(), source, r.Body)
		if frame != nil {
			w.Header().Set("Content-Type", termserver.ContentType)
		}
		w.WriteHeader(status)
		_, _ = w.Write(frame)
	}))
	defer server.Close()

	req, err := client.Daily(h.now, []byte("over http"), true)
	require.NoError(t, err)
	status, frame, err := termclient.Post(context.Background(), server.Client(), server.URL, req.Frame)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	result, err := client.ReadDaily(req, frame)
	require.NoError(t, err)
	require.Equal(t, "echo:over http", string(result.Plaintext))

	status, body, err := termclient.Post(context.Background(), server.Client(), server.URL, []byte("nope"))
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, status)
	require.Empty(t, body)
}

func TestAuthenticatedRejectionsAndHeartbeatGraceRefresh(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer := func(_ context.Context, appID, versionID string, headerSigned, bodyWithoutSig []byte) ([]byte, bool) {
		if appID != "line-a" || versionID != "vr-1" {
			return nil, false
		}
		return termcrypto.SignReject(priv, headerSigned, bodyWithoutSig), true
	}
	wantGrant := []byte("signed-grace-grant")
	wantGrantSig := termcrypto.SignGraceGrant(priv, wantGrant)

	h := newHarness(t, func(opts *termserver.Options) {
		opts.RejectSigner = signer
		opts.GraceRefresher = func(_ context.Context, _ termsession.Session, _ time.Time) ([]byte, []byte) {
			return wantGrant, wantGrantSig
		}
		opts.FirstAuth = bootFunc(func(context.Context, *termserver.BootRequest) termserver.Outcome {
			return termserver.Outcome{
				Status: termv1.Status_STATUS_AUTH_THROTTLED,
				Reject: &termv1.RejectPayload{RetryAfter: termserver.UnixMilli(hNow(1_790_000_030_000))},
			}
		})
		opts.Reissue = bootFunc(func(context.Context, *termserver.BootRequest) termserver.Outcome {
			return termserver.Outcome{Status: termv1.Status_STATUS_REISSUE_KEY_INVALID}
		})
	})

	// Heartbeat refreshes GraceGrant under the session ResponseMAC.
	client := h.open("s1", nil)
	client.SetVersionSignPub(pub)
	hbRes := h.heartbeat(client)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, hbRes.Status)
	require.True(t, hbRes.Authenticated)
	require.Equal(t, wantGrant, hbRes.GraceGrant)
	require.Equal(t, wantGrantSig, hbRes.GraceGrantSig)
	require.True(t, termcrypto.VerifyGraceGrant(pub, hbRes.GraceGrant, hbRes.GraceGrantSig))

	// In-session rejection carries a verified ResponseMAC and fails on tampering.
	dailyFailReq, err := client.Daily(h.now, []byte("fail"), false)
	require.NoError(t, err)
	status, frame := h.serve(dailyFailReq.Frame)
	require.Equal(t, http.StatusOK, status)
	res, err := client.ReadDaily(dailyFailReq, frame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_COIN_NOT_ENOUGH, res.Status)
	require.True(t, res.Authenticated)
	tampered := bytes.Clone(frame)
	tampered[5] ^= 1
	_, err = client.ReadDaily(dailyFailReq, tampered)
	require.ErrorIs(t, err, termclient.ErrResponseMAC)

	// Ended-session rejection carries RejectPayload.sig signed by RejectSigner and fails on tampering.
	require.True(t, h.store.EndOne("s1", termsession.EndKicked, h.now))
	hbReq, err := client.Heartbeat(h.now)
	require.NoError(t, err)
	_, endedFrame := h.serve(hbReq.Frame)
	res, err = client.ReadHeartbeat(hbReq, endedFrame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SESSION_KICKED, res.Status)
	require.True(t, res.Authenticated)
	tamperedEnded := bytes.Clone(endedFrame)
	tamperedEnded[len(tamperedEnded)-1] ^= 1
	_, err = client.ReadHeartbeat(hbReq, tamperedEnded)
	require.ErrorIs(t, err, termclient.ErrVerify)

	// Bootstrap rejections (FirstAuth and Reissue) carry RejectPayload.sig when line/version match.
	faReq := rawFrame(termwire.FlagBoot, 0, mustMarshal(t, &termv1.FirstAuthReq{SoftwareId: "line-a", VersionId: "vr-1", IdentityCipher: []byte{1}}))
	_, faFrame := h.serve(faReq.Frame)
	faRes, err := termclient.ReadRejectWithKey(pub, faReq, faFrame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_AUTH_THROTTLED, faRes.Status)
	require.True(t, faRes.Authenticated)
	require.EqualValues(t, 1_790_000_030_000, faRes.Reject.GetRetryAfter())
	tamperedFA := bytes.Clone(faFrame)
	tamperedFA[len(tamperedFA)-1] ^= 1
	_, err = termclient.ReadRejectWithKey(pub, faReq, tamperedFA)
	require.ErrorIs(t, err, termclient.ErrVerify)

	reReq := rawFrame(termwire.FlagBoot|termwire.FlagReis, 0, mustMarshal(t, &termv1.ReissueReq{SoftwareId: "line-a", VersionId: "vr-1", ReissueKeyId: "rk", NonceCipher: []byte{1}}))
	_, reFrame := h.serve(reReq.Frame)
	reRes, err := termclient.ReadRejectWithKey(pub, reReq, reFrame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, reRes.Status)
	require.True(t, reRes.Authenticated)

	// Unknown version stays unsigned cleanly.
	unkReq := rawFrame(termwire.FlagBoot, 0, mustMarshal(t, &termv1.FirstAuthReq{SoftwareId: "line-a", VersionId: "vr-unknown", IdentityCipher: []byte{1}}))
	_, unkFrame := h.serve(unkReq.Frame)
	unkRes, err := termclient.ReadRejectWithKey(pub, unkReq, unkFrame)
	require.NoError(t, err)
	require.False(t, unkRes.Authenticated)
}

type sessionDriftRecorder struct {
	mu     sync.Mutex
	events []struct {
		sessionID string
		source    string
	}
}

func (r *sessionDriftRecorder) ObserveSessionSource(_ context.Context, session termsession.Session, source string, _ time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, struct {
		sessionID string
		source    string
	}{sessionID: session.SessionID, source: source})
}

func TestSessionDriftObserverReceivesVerifiedHeartbeatAndDailySources(t *testing.T) {
	drift := &sessionDriftRecorder{}
	h := newHarness(t, func(opts *termserver.Options) { opts.SessionDrift = drift })
	client := h.open("s-drift", func(s *termsession.Session) { s.IP = "198.51.100.1" })

	hbReq, err := client.Heartbeat(h.now)
	require.NoError(t, err)
	status, frame := h.server.Serve(context.Background(), "2001:db8:abcd:1::42", bytes.NewReader(hbReq.Frame))
	require.Equal(t, http.StatusOK, status)
	res, err := client.ReadHeartbeat(hbReq, frame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)

	dailyReq, err := client.Daily(h.now, []byte("ping"), false)
	require.NoError(t, err)
	status, frame = h.server.Serve(context.Background(), "203.0.113.55", bytes.NewReader(dailyReq.Frame))
	require.Equal(t, http.StatusOK, status)
	res, err = client.ReadDaily(dailyReq, frame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)

	// Unauthenticated frames with a forged MAC must never reach the session drift observer.
	forged, err := termclient.NewSession("s-drift", bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	require.NoError(t, err)
	badReq, err := forged.Heartbeat(h.now)
	require.NoError(t, err)
	_, _ = h.server.Serve(context.Background(), "203.0.113.99", bytes.NewReader(badReq.Frame))

	drift.mu.Lock()
	defer drift.mu.Unlock()
	require.Len(t, drift.events, 2)
	require.Equal(t, "s-drift", drift.events[0].sessionID)
	require.Equal(t, "2001:db8:abcd:1::/64", drift.events[0].source)
	require.Equal(t, "s-drift", drift.events[1].sessionID)
	require.Equal(t, "203.0.113.55", drift.events[1].source)
}

func hNow(ms int64) time.Time { return time.UnixMilli(ms) }

func mustMarshal(t *testing.T, message proto.Message) []byte {
	t.Helper()
	data, err := proto.Marshal(message)
	require.NoError(t, err)
	return data
}

// resign replaces the Signature of a request frame with the HMAC under signKey.
func resign(t *testing.T, req *termclient.Request, signKey []byte) *termclient.Request {
	t.Helper()
	parsed, err := termwire.ParseRequest(req.Frame)
	require.NoError(t, err)
	parsed.Header.Signature = termcrypto.RequestMAC(signKey, parsed.Header.SignedBytes(), parsed.Payload)
	return &termclient.Request{Frame: termwire.EncodeRequest(&parsed.Header, parsed.Payload), Header: parsed.Header}
}
