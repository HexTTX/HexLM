package termserver

import (
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
)

// endStatus tells a terminal why its session is gone. Holds, closed lines and revoked versions
// end sessions in the store the moment they happen, so neither path here reads the database for
// the status; only a revoked version looks up the build to offer instead, in endPayload.
func endStatus(err error) termv1.Status {
	// Shared state that cannot be read is a wait, not an end.
	if errors.Is(err, kit.ErrSharedUnavailable) {
		return termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE
	}
	var ended *termsession.EndedError
	if errors.As(err, &ended) {
		switch ended.Reason {
		case termsession.EndKicked:
			return termv1.Status_STATUS_SESSION_KICKED
		case termsession.EndRevoked:
			return termv1.Status_STATUS_VERSION_REVOKED
		case termsession.EndHeld:
			return termv1.Status_STATUS_MANUAL_HOLD_FROZEN
		case termsession.EndDropped:
			return termv1.Status_STATUS_RISK_DROPPED
		case termsession.EndGateClosed:
			return termv1.Status_STATUS_TENANT_GATE_CLOSED
		}
	}
	// Expired, disconnected and invalidated sessions all send the terminal to a reissue.
	return termv1.Status_STATUS_SESSION_EXPIRED
}

// endPayload is what goes with the reason a session ended: the time the terminal may come back
// when the end carries one, as a risk Drop does, or for a revoked version the build the terminal
// can install instead. Every other reason goes without a payload.
func (s *Server) endPayload(x *exchange, err error) *termv1.RejectPayload {
	if errors.Is(err, kit.ErrSharedUnavailable) {
		return retryAt(x.now.Add(unavailableRetry))
	}
	var ended *termsession.EndedError
	if !errors.As(err, &ended) {
		return nil
	}
	if !ended.RetryAfter.IsZero() {
		return retryAt(ended.RetryAfter)
	}
	if s.opts.Releases == nil || ended.Reason != termsession.EndRevoked {
		return nil
	}
	return RevokedPayload(s.opts.Releases.ReleaseOffer(x.ctx, ended.AppID, ended.VersionID))
}

// endReject builds the rejection for a missing or ended session, signing RejectPayload.sig when
// the ended record identifies a known software line and version.
func (s *Server) endReject(x *exchange, err error) []byte {
	status, payload := endStatus(err), s.endPayload(x, err)
	var ended *termsession.EndedError
	if errors.As(err, &ended) {
		return s.rejectSigned(x, ended.AppID, ended.VersionID, status, payload)
	}
	return x.reject(status, payload)
}

// session runs the steps both session paths share, in pipeline order: time window, session
// lookup, signature. It returns the session, or the rejection to send.
func (s *Server) session(x *exchange, sessionID string) (termsession.Session, []byte) {
	if !WithinWindow(x.req.Header.Timestamp, x.now, x.limits.TimeWindow) {
		return termsession.Session{}, x.reject(termv1.Status_STATUS_CLOCK_SKEW, nil)
	}
	if sessionID == "" {
		return termsession.Session{}, s.malformed(x)
	}
	session, err := s.store().Get(sessionID, x.now)
	if err != nil {
		return termsession.Session{}, s.endReject(x, err)
	}
	if !signedBy(session.SignKey, x.req) {
		// Do not charge the session's fail streak on an unauthenticated MAC: session_id travels
		// in plaintext, so an attacker could otherwise force risk enforcement on any victim.
		return termsession.Session{}, s.unverified(x)
	}
	return session, nil
}

func (s *Server) cachedCryptoSession(sessionID string) *termcrypto.Session {
	if provider, ok := s.store().(interface {
		CryptoSession(string) *termcrypto.Session
	}); ok {
		return provider.CryptoSession(sessionID)
	}
	return nil
}

func (s *Server) cryptoSession(session termsession.Session) (*termcrypto.Session, error) {
	if cached := s.cachedCryptoSession(session.SessionID); cached != nil {
		return cached, nil
	}
	return termcrypto.NewSession(session.SessionKey)
}

// heartbeat is the bypass for PING frames: signature, then a TTL refresh, with no replay entry
// and no decryption. A replayed heartbeat can at most refresh the TTL once more.
func (s *Server) heartbeat(x *exchange) []byte {
	var body termv1.HeartbeatReq
	if err := proto.Unmarshal(x.req.Payload, &body); err != nil {
		return s.malformed(x)
	}
	session, rejection := s.session(x, body.GetSessionId())
	if rejection != nil {
		return rejection
	}
	touched, err := s.store().Touch(session.SessionID, x.now, x.limits.SessionTTL)
	if err != nil {
		return s.rejectSession(x, session, nil, endStatus(err), s.endPayload(x, err))
	}
	s.streaks.clear(session.SessionID)
	if s.opts.Presence != nil {
		s.opts.Presence.Online(x.ctx, session, x.now)
	}
	if s.opts.SessionDrift != nil {
		s.opts.SessionDrift.ObserveSessionSource(x.ctx, session, x.source, x.now)
	}
	// The hint rides on the session the heartbeat reads anyway; messages set and clear it.
	var hint uint32
	if touched.Hint {
		hint = 1
	}
	respBody := &termv1.HeartbeatResp{HintFlag: hint}
	if s.opts.GraceRefresher != nil {
		if grant, sig := s.opts.GraceRefresher(x.ctx, touched, x.now); len(grant) > 0 && len(sig) > 0 {
			respBody.GraceGrant, respBody.GraceGrantSig = grant, sig
		}
	}
	payload, err := proto.Marshal(respBody)
	if err != nil {
		return s.rejectSession(x, session, nil, termv1.Status_STATUS_INTERNAL_ERROR, nil)
	}
	header := termwire.ResponseHeader{NonceEcho: x.req.Header.Nonce, SrvTime: UnixMilli(x.now)}
	if cached := s.cachedCryptoSession(session.SessionID); cached != nil {
		header.Signature = cached.ResponseMAC(header.SignedBytes(), payload)
	} else {
		sig, err := termcrypto.ResponseMACForKey(session.SessionKey, header.SignedBytes(), payload)
		if err != nil {
			return x.reject(termv1.Status_STATUS_INTERNAL_ERROR, nil)
		}
		header.Signature = sig
	}
	return termwire.EncodeResponse(&header, payload)
}

// sessionRate is the bucket of a session's daily requests: the line's own rate when it set one,
// with a burst of the same size, otherwise the platform default; never above the platform cap.
// A throttled session gets both multiplied by the throttle factor, keeping at least one.
func sessionRate(session termsession.Session, limits Limits) (perMinute, burst int) {
	perMinute, burst = limits.SessionPerMinute, limits.SessionBurst
	if session.RateLimit > 0 {
		perMinute, burst = session.RateLimit, session.RateLimit
	}
	if limits.SessionPerMinuteMax > 0 {
		perMinute = min(perMinute, limits.SessionPerMinuteMax)
		burst = min(burst, limits.SessionPerMinuteMax)
	}
	if session.Throttled && limits.ThrottleFactor > 0 && limits.ThrottleFactor < 1 {
		perMinute = max(1, int(float64(perMinute)*limits.ThrottleFactor))
		burst = max(1, int(float64(burst)*limits.ThrottleFactor))
	}
	return perMinute, burst
}

// daily runs the full pipeline: signature, session rate, replay entry, decryption, then the
// dispatcher, and seals the result at the server's own sequence number.
func (s *Server) daily(x *exchange) []byte {
	var body termv1.DailyReq
	if err := proto.Unmarshal(x.req.Payload, &body); err != nil || len(body.GetCipher()) == 0 {
		return s.malformed(x)
	}
	session, rejection := s.session(x, body.GetSessionId())
	if rejection != nil {
		return rejection
	}
	if s.opts.Requests != nil {
		s.opts.Requests.Daily(x.ctx, session, x.now)
	}
	if s.opts.SessionDrift != nil {
		s.opts.SessionDrift.ObserveSessionSource(x.ctx, session, x.source, x.now)
	}

	perMinute, burst := sessionRate(session, x.limits)
	allowed, err := s.allow(x.ctx, "term:session:"+session.SessionID, perMinute, burst)
	if err != nil {
		return s.rejectSession(x, session, nil, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, retryAt(x.now.Add(unavailableRetry)))
	}
	if !allowed {
		return s.rejectSession(x, session, nil, termv1.Status_STATUS_RATE_LIMITED, retryAt(x.now.Add(refillTime(perMinute))))
	}

	if rejection := s.dedupe(x, session); rejection != nil {
		return rejection
	}

	keys, err := s.cryptoSession(session)
	if err != nil {
		return x.reject(termv1.Status_STATUS_INTERNAL_ERROR, nil)
	}
	plaintext, err := keys.OpenRequest(x.req.Header.Seq, x.req.Header.SignedBytes(), body.GetCipher())
	if err != nil {
		s.sessionFailed(x, session)
		s.gate.fail(x.source, x.now, x.limits.SrcGateThreshold)
		return s.rejectSession(x, session, keys, termv1.Status_STATUS_VERIFY_FAILED, nil)
	}
	if x.req.Header.Flag.Compressed() {
		plaintext, err = termwire.Inflate(plaintext, x.limits.UnzipCap)
		if errors.Is(err, termwire.ErrTooLarge) {
			return s.rejectSession(x, session, keys, termv1.Status_STATUS_SIZE_EXCEEDED, nil)
		}
		if err != nil {
			s.sessionFailed(x, session)
			s.gate.fail(x.source, x.now, x.limits.SrcGateThreshold)
			return s.rejectSession(x, session, keys, termv1.Status_STATUS_FRAME_MALFORMED, nil)
		}
	}

	outcome := s.dispatch(x, &DailyRequest{Session: session, Header: x.req.Header, Plaintext: plaintext, Source: x.source, Now: x.now})
	// A plaintext the dispatcher cannot read is as malformed as a frame that does not inflate;
	// any other answer means the request went through.
	if outcome.Status == termv1.Status_STATUS_FRAME_MALFORMED {
		s.sessionFailed(x, session)
	} else {
		s.streaks.clear(session.SessionID)
	}
	if outcome.Status != termv1.Status_STATUS_SUCCESS {
		return s.rejectSession(x, session, keys, outcome.Status, outcome.Reject)
	}
	seq, err := s.store().NextSeq(session.SessionID)
	if errors.Is(err, termcrypto.ErrSeqExhausted) {
		// The server side ran out of sequence numbers under this key: the terminal rebuilds the
		// session, just as it does when its own side runs out.
		s.store().EndOne(session.SessionID, termsession.EndInvalidated, x.now)
		return s.rejectSession(x, session, keys, termv1.Status_STATUS_SESSION_EXPIRED, nil)
	}
	if err != nil {
		return s.rejectSession(x, session, keys, endStatus(err), s.endPayload(x, err))
	}
	header := termwire.ResponseHeader{NonceEcho: x.req.Header.Nonce, SrvTime: UnixMilli(x.now), Seq: seq}
	cipher, err := keys.SealResponse(seq, header.SignedBytes(), outcome.Result)
	if err != nil {
		return s.rejectSession(x, session, keys, termv1.Status_STATUS_INTERNAL_ERROR, nil)
	}
	payload, err := proto.Marshal(&termv1.DailyResp{Cipher: cipher})
	if err != nil {
		return s.rejectSession(x, session, keys, termv1.Status_STATUS_INTERNAL_ERROR, nil)
	}
	header.Signature = keys.ResponseMAC(header.SignedBytes(), payload)
	if outcome.RightsDigest != "" && outcome.RightsDigest != session.RightsDigest {
		// A digest that is not recorded only sends the same snapshot once more.
		if err := s.store().SetRightsDigest(session.SessionID, outcome.RightsDigest); err != nil {
			logWarn("terminal session could not record its rights snapshot",
				zap.String("session_id", session.SessionID), zap.Error(err))
		}
	}
	if outcome.EndSession {
		s.store().EndOne(session.SessionID, termsession.EndLoggedOut, x.now)
	}
	return termwire.EncodeResponse(&header, payload)
}

// dedupe records the (session, sequence) pair with its nonce. The same pair with the same nonce
// is a resend and gets Replayed; the same pair with another nonce means an IV was reused under
// this key, so the session is ended on the spot and the terminal rebuilds it under a new key.
func (s *Server) dedupe(x *exchange, session termsession.Session) []byte {
	seq := x.req.Header.Seq
	if seq >= termcrypto.SeqLimit {
		s.store().EndOne(session.SessionID, termsession.EndInvalidated, x.now)
		return s.rejectSession(x, session, nil, termv1.Status_STATUS_SESSION_EXPIRED, nil)
	}
	cache := s.cache()
	if cache == nil {
		return s.rejectSession(x, session, nil, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, retryAt(x.now.Add(unavailableRetry)))
	}
	key := "term:seq:" + session.SessionID + ":" + strconv.FormatUint(seq, 10)
	nonce := hex.EncodeToString(x.req.Header.Nonce[:])
	stored, err := cache.SetNX(x.ctx, key, nonce, x.limits.DedupeTTL)
	if err != nil {
		return s.rejectSession(x, session, nil, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, retryAt(x.now.Add(unavailableRetry)))
	}
	if stored {
		return nil
	}
	var previous string
	if err := cache.Get(x.ctx, key, &previous); err == nil && previous != nonce {
		s.store().EndOne(session.SessionID, termsession.EndInvalidated, x.now)
		logWarn("terminal sequence number reused with another nonce; session ended",
			zap.String("session_id", session.SessionID), zap.String("app_id", session.AppID), zap.Uint64("seq", seq))
		return s.rejectSession(x, session, nil, termv1.Status_STATUS_SESSION_EXPIRED, nil)
	} else if err != nil && !kit.IsCacheMiss(err) {
		return s.rejectSession(x, session, nil, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, retryAt(x.now.Add(unavailableRetry)))
	}
	return s.rejectSession(x, session, nil, termv1.Status_STATUS_REPLAYED, nil)
}

func (s *Server) dispatch(x *exchange, req *DailyRequest) Outcome {
	if s.opts.Daily == nil {
		// No actions are registered yet, so no plaintext names one the server knows.
		return Outcome{Status: termv1.Status_STATUS_FRAME_MALFORMED}
	}
	return s.opts.Daily.Dispatch(x.ctx, req)
}
