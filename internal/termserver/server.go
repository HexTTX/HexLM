// Package termserver runs the terminal frame pipeline behind POST /term. It reads one frame,
// runs the checks in the order the protocol fixes (magic, size, flag byte, source gate and rate,
// time window, signature, session rate, replay, decryption), and hands what passes to the
// heartbeat bypass, the daily dispatcher or a bootstrap handler.
package termserver

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
	"hexlm/config"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"go.uber.org/zap"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// ContentType is the media type of request and response bodies on POST /term.
const ContentType = "application/x-hexlm-frame"

// unavailableRetry is how far ahead a TemporarilyUnavailable rejection sets its retry time.
const unavailableRetry = 2 * time.Second

// Cache holds the replay entries of daily requests.
type Cache interface {
	SetNX(ctx context.Context, key string, value any, expiration time.Duration) (bool, error)
	Get(ctx context.Context, key string, dest any) error
}

// Limiter is a token bucket per key that refills perMinute tokens a minute and holds at most
// burst.
type Limiter interface {
	Allow(ctx context.Context, key string, perMinute, burst int) (bool, error)
}

// Outcome is a handler's answer. Status 0 carries the result: a daily handler's plaintext, which
// the pipeline seals, or a bootstrap handler's finished payload, which it sends as is. Any other
// status goes out as a rejection with Reject, which may be nil, as its payload; authenticated
// in-session rejections carry a session ResponseMAC and bootstrap rejections carry RejectPayload.sig
// when RejectSigner is configured.
type Outcome struct {
	Status termv1.Status
	Result []byte
	Reject *termv1.RejectPayload
	// SrvTime, when set, replaces the time in a bootstrap response header: a replayed answer
	// must carry the time its signature covers.
	SrvTime time.Time
	// EndSession asks the pipeline to end the daily request's session once the answer is sealed
	// under it, so the terminal still gets a verifiable answer.
	EndSession bool
	// RightsDigest is the digest of the rights snapshot a daily result carries, when it carries
	// one. The pipeline records it on the session once the answer is sealed, so later responses
	// leave the snapshot out until it changes.
	RightsDigest string
}

// DailyRequest is a daily request that passed every pipeline check.
type DailyRequest struct {
	Session   termsession.Session
	Header    termwire.RequestHeader
	Plaintext []byte
	Source    string
	Now       time.Time
}

// Dispatcher runs the action a daily request asks for.
type Dispatcher interface {
	Dispatch(ctx context.Context, req *DailyRequest) Outcome
}

// BootRequest is a bootstrap frame that passed the checks in front of its path: frame format,
// source gate and source rate. Now is also the SrvTime of the response, which the handler signs.
type BootRequest struct {
	Request *termwire.Request
	Source  string
	Now     time.Time
}

// BootHandler answers one of the two bootstrap paths. They sign with the version key, not a
// session key, so a successful outcome is the finished payload.
type BootHandler interface {
	Boot(ctx context.Context, req *BootRequest) Outcome
}

// Limits are the pipeline parameters.
type Limits struct {
	SizeCap             int
	UnzipCap            int
	TimeWindow          time.Duration
	DedupeTTL           time.Duration
	SessionTTL          time.Duration
	SourcePerMinute     int
	SourceBurst         int
	SessionPerMinute    int
	SessionBurst        int
	SessionPerMinuteMax int
	// SrcGateThreshold is how many failures one source may cause in srcGateWindow before it is
	// dropped for srcGateBlock.
	SrcGateThreshold int
	// AnomalyStreak is how many failed frames in a row one session may send before the risk
	// engine judges a protocol anomaly.
	AnomalyStreak int
	// ThrottleFactor multiplies the rate and burst of a throttled session.
	ThrottleFactor float64
}

// LimitsFromConfig reads the pipeline parameters from the configuration.
func LimitsFromConfig() Limits {
	limits := Limits{
		SizeCap:             config.GetTerminalSizeCap(),
		UnzipCap:            config.GetTerminalUnzipCap(),
		TimeWindow:          config.GetTerminalTimeWindow(),
		DedupeTTL:           config.GetTerminalDedupeTTL(),
		SessionTTL:          config.GetTerminalSessionTTL(),
		SessionPerMinuteMax: config.GetTerminalSessionRateMax(),
		SrcGateThreshold:    config.GetRiskAnomalyStreak() * config.GetRiskSrcGateFactor(),
		AnomalyStreak:       config.GetRiskAnomalyStreak(),
		ThrottleFactor:      config.GetRiskThrottleFactor(),
	}
	limits.SourcePerMinute, limits.SourceBurst = config.GetTerminalSourceRate()
	limits.SessionPerMinute, limits.SessionBurst = config.GetTerminalSessionRate()
	return limits
}

// RiskSink hears of a session whose failed frames reached the anomaly streak and decides the
// enforcement. It runs on the path of the frame that completed the streak, before its rejection
// goes out.
type RiskSink interface {
	FailStreak(ctx context.Context, session termsession.Session, now time.Time)
}

// Releases names the newest build a terminal can install over its own, for the rejection that tells
// it its version was revoked. Nil means none: the rejection then goes without an offer.
type Releases interface {
	ReleaseOffer(ctx context.Context, appID, versionID string) *termv1.ReleaseOffer
}

// RevokedPayload is the rejection payload of VersionRevoked for an offer, or nil without one. The
// title and notes stay behind: nothing on a rejection is signed, and only the manifest carries the
// owner's signature.
func RevokedPayload(offer *termv1.ReleaseOffer) *termv1.RejectPayload {
	if offer == nil || offer.GetLatestVersionId() == "" {
		return nil
	}
	return &termv1.RejectPayload{
		LatestVersionId: offer.GetLatestVersionId(), DownloadUrl: offer.GetDownloadUrl(),
		Manifest: offer.GetManifest(), ManifestSig: offer.GetManifestSig(),
	}
}

// Options wires a Server. Nil dependencies resolve at each request to the process-wide ones,
// so a test that swaps the session store or the cache reaches a server built before it. A nil
// Risk counts streaks without judging them.
type Options struct {
	Store     termsession.Store
	Cache     Cache
	Limiter   Limiter
	Now       func() time.Time
	Limits    func() Limits
	Daily     Dispatcher
	FirstAuth BootHandler
	Reissue   BootHandler
	Risk      RiskSink
	Releases  Releases
	// Presence hears that a session's identity was online; nil hears nothing.
	Presence PresenceSink
	// Requests hears of every daily request a session sends; nil hears nothing.
	Requests RequestSink
	// SessionDrift observes the client source address of verified heartbeat and daily frames; nil
	// observes nothing.
	SessionDrift SessionDriftSink
	// RejectSigner signs rejection frames with the version Ed25519 key when a bootstrap or ended
	// session identifies a known software line and version. Nil sends unsigned rejections.
	RejectSigner func(ctx context.Context, appID, versionID string, headerSigned, bodyWithoutSig []byte) ([]byte, bool)
	// GraceRefresher builds a fresh signed offline grace token on heartbeats for hardware-key
	// chains with a nonzero grace window. Nil leaves HeartbeatResp without a grace grant.
	GraceRefresher func(ctx context.Context, session termsession.Session, now time.Time) ([]byte, []byte)
}

// SessionDriftSink observes the client source of verified heartbeat and daily frames so the risk
// engine can detect session IP drift or cross-province jumps after sign-in.
type SessionDriftSink interface {
	ObserveSessionSource(ctx context.Context, session termsession.Session, source string, now time.Time)
}

// RequestSink hears of a daily request a verified session sent, for the timing the risk engine
// judges machine traffic by.
type RequestSink interface {
	Daily(ctx context.Context, session termsession.Session, now time.Time)
}

// PresenceSink hears that an identity was online on a heartbeat, for the activity points of
// user levels. It must be cheap: it runs on every heartbeat.
type PresenceSink interface {
	Online(ctx context.Context, session termsession.Session, now time.Time)
}

// Server runs the frame pipeline.
//
// Concurrency: Safe for concurrent use; the source gate and the streak counter carry their own
// locks and everything else is read-only after New.
type Server struct {
	opts    Options
	gate    *srcGate
	streaks *failStreaks
}

// New builds a Server.
func New(opts Options) *Server {
	return &Server{opts: opts, gate: newSrcGate(), streaks: newFailStreaks()}
}

func (s *Server) now() time.Time {
	if s.opts.Now != nil {
		return s.opts.Now()
	}
	return time.Now()
}

func (s *Server) limits() Limits {
	if s.opts.Limits != nil {
		return s.opts.Limits()
	}
	return LimitsFromConfig()
}

func (s *Server) store() termsession.Store {
	if s.opts.Store != nil {
		return s.opts.Store
	}
	return termsession.Default()
}

func (s *Server) cache() Cache {
	if s.opts.Cache != nil {
		return s.opts.Cache
	}
	manager := kit.GlobalCacheManager()
	if manager == nil {
		return nil
	}
	return manager
}

func (s *Server) allow(ctx context.Context, key string, perMinute, burst int) (bool, error) {
	if s.opts.Limiter != nil {
		return s.opts.Limiter.Allow(ctx, key, perMinute, burst)
	}
	limiter := kit.CurrentRateLimiter()
	if limiter == nil {
		return true, nil
	}
	return limiter.AllowWithLimit(ctx, key, time.Minute/time.Duration(perMinute), burst)
}

// exchange is one request on its way through the pipeline.
type exchange struct {
	ctx    context.Context
	source string
	now    time.Time
	limits Limits
	req    *termwire.Request
}

// Serve runs one request body through the pipeline and returns the HTTP status and the response
// frame. A body that is not a frame gets 400 and no frame, which tells a prober nothing; every
// other body gets 200 and a frame whose Status is the outcome.
func (s *Server) Serve(ctx context.Context, source string, body io.Reader) (int, []byte) {
	normalizedSource := kit.NormalizeClientSource(source)
	x := &exchange{ctx: ctx, source: normalizedSource, now: s.now(), limits: s.limits()}
	data, err := io.ReadAll(io.LimitReader(body, int64(x.limits.SizeCap)+1))
	var tooLarge *http.MaxBytesError
	if err != nil && !errors.As(err, &tooLarge) {
		return http.StatusBadRequest, nil
	}
	if err != nil || len(data) > x.limits.SizeCap {
		nonce, ok := frameNonce(data)
		if !ok {
			return http.StatusBadRequest, nil
		}
		return http.StatusOK, reject(nonce, x.now, termv1.Status_STATUS_SIZE_EXCEEDED, nil)
	}

	x.req, err = termwire.ParseRequest(data)
	switch {
	case errors.Is(err, termwire.ErrNotFrame):
		return http.StatusBadRequest, nil
	case errors.Is(err, termwire.ErrVersion):
		nonce, _ := frameNonce(data)
		return http.StatusOK, reject(nonce, x.now, termv1.Status_STATUS_VER_UNSUPPORTED, nil)
	case err != nil:
		nonce, _ := frameNonce(data)
		s.gate.fail(x.source, x.now, x.limits.SrcGateThreshold)
		return http.StatusOK, reject(nonce, x.now, termv1.Status_STATUS_FRAME_MALFORMED, nil)
	}
	return http.StatusOK, s.route(x)
}

func (s *Server) route(x *exchange) []byte {
	if until, blocked := s.gate.blocked(x.source, x.now); blocked {
		return x.reject(termv1.Status_STATUS_SRC_GATE_THROTTLED, retryAt(until))
	}
	allowed, err := s.allow(x.ctx, "term:src:"+x.source, x.limits.SourcePerMinute, x.limits.SourceBurst)
	if err != nil {
		return x.reject(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, retryAt(x.now.Add(unavailableRetry)))
	}
	if !allowed {
		return x.reject(termv1.Status_STATUS_RATE_LIMITED, retryAt(x.now.Add(refillTime(x.limits.SourcePerMinute))))
	}
	// Only daily requests have a sequence number; everything else sends eight zero bytes.
	if x.req.Kind != termwire.KindDaily && x.req.Header.Seq != 0 {
		return s.malformed(x)
	}

	switch x.req.Kind {
	case termwire.KindFirstAuth:
		return s.boot(x, s.opts.FirstAuth)
	case termwire.KindReissue:
		return s.boot(x, s.opts.Reissue)
	case termwire.KindHeartbeat:
		return s.heartbeat(x)
	default:
		return s.daily(x)
	}
}

func (s *Server) boot(x *exchange, handler BootHandler) []byte {
	if handler == nil {
		return s.bootReject(x, termv1.Status_STATUS_INTERNAL_ERROR, nil)
	}
	outcome := handler.Boot(x.ctx, &BootRequest{Request: x.req, Source: x.source, Now: x.now})
	switch outcome.Status {
	case termv1.Status_STATUS_SUCCESS:
	case termv1.Status_STATUS_FRAME_MALFORMED, termv1.Status_STATUS_VERIFY_FAILED:
		// The bootstrap paths decrypt inside their handlers, so what they cannot read or open
		// counts against the source like any other malformed or unverifiable frame.
		s.gate.fail(x.source, x.now, x.limits.SrcGateThreshold)
		return s.bootReject(x, outcome.Status, outcome.Reject)
	default:
		return s.bootReject(x, outcome.Status, outcome.Reject)
	}
	srvTime := x.now
	if !outcome.SrvTime.IsZero() {
		srvTime = outcome.SrvTime
	}
	header := termwire.ResponseHeader{NonceEcho: x.req.Header.Nonce, SrvTime: UnixMilli(srvTime)}
	return termwire.EncodeResponse(&header, outcome.Result)
}

func (s *Server) bootReject(x *exchange, status termv1.Status, payload *termv1.RejectPayload) []byte {
	appID, versionID := bootTarget(x.req)
	return s.rejectSigned(x, appID, versionID, status, payload)
}

func bootTarget(req *termwire.Request) (softwareID, versionID string) {
	switch req.Kind {
	case termwire.KindFirstAuth:
		var body termv1.FirstAuthReq
		if proto.Unmarshal(req.Payload, &body) == nil {
			return body.GetSoftwareId(), body.GetVersionId()
		}
	case termwire.KindReissue:
		var body termv1.ReissueReq
		if proto.Unmarshal(req.Payload, &body) == nil {
			return body.GetSoftwareId(), body.GetVersionId()
		}
	}
	return "", ""
}

// malformed answers a frame the pipeline cannot read and counts it against its source.
func (s *Server) malformed(x *exchange) []byte {
	s.gate.fail(x.source, x.now, x.limits.SrcGateThreshold)
	return x.reject(termv1.Status_STATUS_FRAME_MALFORMED, nil)
}

// unverified answers a frame whose signature or ciphertext does not authenticate and counts it
// against its source. One code for both, so the sender cannot tell which step failed.
func (s *Server) unverified(x *exchange) []byte {
	s.gate.fail(x.source, x.now, x.limits.SrcGateThreshold)
	return x.reject(termv1.Status_STATUS_VERIFY_FAILED, nil)
}

// sessionFailed counts a failed frame that carried a session against that session's streak, and
// hands the session to the risk engine when the streak is complete.
func (s *Server) sessionFailed(x *exchange, session termsession.Session) {
	if s.streaks.fail(session.SessionID, x.now, x.limits.AnomalyStreak) && s.opts.Risk != nil {
		s.opts.Risk.FailStreak(x.ctx, session, x.now)
	}
}

func (x *exchange) reject(status termv1.Status, payload *termv1.RejectPayload) []byte {
	return reject(x.req.Header.Nonce, x.now, status, payload)
}

// reject builds an unsigned rejection: zero Signature, Seq 0, and a plaintext payload, used
// before a session or software version has been authenticated.
func reject(nonce [termwire.NonceSize]byte, now time.Time, status termv1.Status, payload *termv1.RejectPayload) []byte {
	var body []byte
	if payload != nil {
		// Marshalling a message built here cannot fail.
		body, _ = proto.Marshal(payload)
	}
	header := termwire.ResponseHeader{Status: status, NonceEcho: nonce, SrvTime: UnixMilli(now)}
	return termwire.EncodeResponse(&header, body)
}

// rejectSession builds a rejection authenticated by the live session's ResponseMAC.
func (s *Server) rejectSession(x *exchange, session termsession.Session, keys *termcrypto.Session, status termv1.Status, payload *termv1.RejectPayload) []byte {
	var body []byte
	if payload != nil {
		body, _ = proto.Marshal(payload)
	}
	header := termwire.ResponseHeader{Status: status, NonceEcho: x.req.Header.Nonce, SrvTime: UnixMilli(x.now)}
	switch {
	case keys != nil:
		header.Signature = keys.ResponseMAC(header.SignedBytes(), body)
	default:
		if cached := s.cachedCryptoSession(session.SessionID); cached != nil {
			header.Signature = cached.ResponseMAC(header.SignedBytes(), body)
		} else if sig, err := termcrypto.ResponseMACForKey(session.SessionKey, header.SignedBytes(), body); err == nil {
			header.Signature = sig
		}
	}
	return termwire.EncodeResponse(&header, body)
}

// rejectSigned builds a rejection signed in RejectPayload.sig by the version Ed25519 key when
// RejectSigner is configured and recognizes (appID, versionID). Appending field 17 directly onto
// the marshaled wire bytes guarantees CutField(payload, 17) recovers the exact signed bytes.
func (s *Server) rejectSigned(x *exchange, appID, versionID string, status termv1.Status, payload *termv1.RejectPayload) []byte {
	var body []byte
	if payload != nil {
		if len(payload.GetSig()) > 0 {
			cloned := proto.CloneOf(payload)
			cloned.Sig = nil
			body, _ = proto.Marshal(cloned)
		} else {
			body, _ = proto.Marshal(payload)
		}
	}
	header := termwire.ResponseHeader{Status: status, NonceEcho: x.req.Header.Nonce, SrvTime: UnixMilli(x.now)}
	if s.opts.RejectSigner != nil && appID != "" && versionID != "" {
		if sig, ok := s.opts.RejectSigner(x.ctx, appID, versionID, header.SignedBytes(), body); ok && len(sig) > 0 {
			body = protowire.AppendTag(body, termcrypto.RejectSigField, protowire.BytesType)
			body = protowire.AppendBytes(body, sig)
		}
	}
	return termwire.EncodeResponse(&header, body)
}

func retryAt(t time.Time) *termv1.RejectPayload {
	return &termv1.RejectPayload{RetryAfter: UnixMilli(t)}
}

// refillTime is how long a bucket that refills perMinute tokens a minute takes for one token.
func refillTime(perMinute int) time.Duration {
	if perMinute < 1 {
		return time.Minute
	}
	return (time.Minute + time.Duration(perMinute) - 1) / time.Duration(perMinute)
}

// frameNonce reads the header nonce of a body that starts like a frame, so even a frame the
// pipeline refuses early gets a response its sender can match.
func frameNonce(data []byte) ([termwire.NonceSize]byte, bool) {
	var nonce [termwire.NonceSize]byte
	if len(data) < termwire.HeaderSize || [4]byte(data[:4]) != termwire.Magic {
		return nonce, false
	}
	copy(nonce[:], data[14:30])
	return nonce, true
}

// UnixMilli is t in Unix milliseconds as frames carry it; a time before 1970 is 0.
func UnixMilli(t time.Time) uint64 {
	ms := t.UnixMilli()
	if ms < 0 {
		return 0
	}
	return uint64(ms) // #nosec G115 -- non-negative above
}

// WithinWindow reports whether a request timestamp is at most window away from now, either way.
func WithinWindow(timestamp uint64, now time.Time, window time.Duration) bool {
	nowMS := now.UnixMilli()
	if nowMS < 0 || timestamp > math.MaxInt64 {
		return false
	}
	diff := nowMS - int64(timestamp) // #nosec G115 -- bounded above
	if diff < 0 {
		diff = -diff
	}
	return diff <= window.Milliseconds()
}

// signedBy reports whether the request Signature is the HMAC of the signed header and the payload
// under signKey.
func signedBy(signKey []byte, req *termwire.Request) bool {
	want := termcrypto.RequestMAC(signKey, req.Header.SignedBytes(), req.Payload)
	return termcrypto.EqualMAC(want, req.Header.Signature)
}

func logWarn(message string, fields ...zap.Field) {
	if kit.Logger != nil {
		kit.Logger.Warn(message, fields...)
	}
}
