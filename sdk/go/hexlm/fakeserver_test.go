package hexlm

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// fakeServer answers terminal frames the way the real server does, with only what these tests
// need: sessions in memory, reissue keys that rotate on use, a message queue, and refusals a test
// can queue for the next request of a kind.
type fakeServer struct {
	t         *testing.T
	http      *httptest.Server
	sign      ed25519.PrivateKey
	exchange  *ecdh.PrivateKey
	versionPK string

	mu                   sync.Mutex
	sessions             map[string]*fakeSession
	chains               map[string][]byte
	reissueCache         map[string]fakeReissueReplay
	reissueDeviceIDs     []string
	reissueNonces        [][termwire.NonceSize]byte
	dropNextReissueResp  bool
	refusals             map[termwire.Kind][]refusal
	messages             []*termv1.PendingMsg
	acked                []string
	identities           []*termv1.IdentityPlain
	rawRequests          int
	firstAuths           int
	reissues             int
	beats                int
	dailies              int
	ends                 int
	graceMs              uint64
	heartbeatMs          uint64
	sessionTtlMs         uint64
	clockSkew            time.Duration
	fixedSrvTime         uint64
	dropBeats            bool
	blockBeats           chan struct{}
	lastSoftwareID       string
	lastVersionID        string
	lastDogID            string
	emitLease            bool
	emitGraceGrant       bool
	heartbeatRefreshGrace bool
	attestTamperSig      bool
	attestWrongNonce     bool
	attestExpired        bool

	// oauthPolls is how many polls a third-party ticket stays pending; quotaFull makes the
	// authorized sign-in hit a full device quota until it carries the user's consent.
	oauthPolls int
	quotaFull  bool
	polled     int
	ops        []opSeen
	events     int
	blobs      map[string][]byte
}

type fakeReissueReplay struct {
	nonce    [termwire.NonceSize]byte
	key      []byte
	deviceID string
	frame    []byte
}

// opSeen is one daily action as the server received it.
type opSeen struct {
	action termv1.Action
	opID   string
}

type fakeSession struct {
	keys    *termcrypto.Session
	signKey []byte
	seen    map[uint64]bool
	seq     uint64
}

type refusal struct {
	status termv1.Status
	reject *termv1.RejectPayload
	signed bool
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	return startFakeServer(t, httptest.NewServer)
}

// newFakeTLSServer is the fake server behind TLS, with the test certificate httptest makes.
func newFakeTLSServer(t *testing.T) *fakeServer {
	t.Helper()
	return startFakeServer(t, httptest.NewTLSServer)
}

func startFakeServer(t *testing.T, start func(http.Handler) *httptest.Server) *fakeServer {
	t.Helper()
	seed := make([]byte, termcrypto.SecretSize)
	_, _ = rand.Read(seed)
	exchange, err := ecdh.X25519().NewPrivateKey(termcrypto.Derive(seed, termcrypto.LabelX25519Seed, termcrypto.SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	sign := ed25519.NewKeyFromSeed(termcrypto.Derive(seed, termcrypto.LabelEd25519Seed, ed25519.SeedSize))
	raw := append(append([]byte{}, sign.Public().(ed25519.PublicKey)...), exchange.PublicKey().Bytes()...)
	s := &fakeServer{
		t: t, sign: sign, exchange: exchange,
		versionPK:    termcrypto.PublicKeyPrefix + base64.StdEncoding.EncodeToString(raw),
		sessions:     map[string]*fakeSession{},
		chains:       map[string][]byte{},
		reissueCache: map[string]fakeReissueReplay{},
		refusals:     map[termwire.Kind][]refusal{},
		blobs:        map[string][]byte{},
	}
	s.http = start(http.HandlerFunc(s.serve))
	t.Cleanup(s.http.Close)
	return s
}

// refuse queues a version-key-signed refusal for the next request of kind.
func (s *fakeServer) refuse(kind termwire.Kind, status termv1.Status, reject *termv1.RejectPayload) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusals[kind] = append(s.refusals[kind], refusal{status: status, reject: reject, signed: true})
}

// refuseUnsigned queues an unsigned forged refusal for the next request of kind.
func (s *fakeServer) refuseUnsigned(kind termwire.Kind, status termv1.Status, reject *termv1.RejectPayload) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusals[kind] = append(s.refusals[kind], refusal{status: status, reject: reject, signed: false})
}

// dropSessions forgets every session, as a cache flush does.
func (s *fakeServer) dropSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.sessions)
}

// forgetChains revokes every device chain.
func (s *fakeServer) forgetChains() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.chains)
}

func (s *fakeServer) queue(msgs ...*termv1.PendingMsg) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = append(s.messages, msgs...)
}

func (s *fakeServer) counts() (firstAuths, reissues, beats, dailies, ends int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.firstAuths, s.reissues, s.beats, s.dailies, s.ends
}

func (s *fakeServer) srvTime() uint64 {
	if s.fixedSrvTime != 0 {
		return s.fixedSrvTime
	}
	return uint64(time.Now().Add(s.clockSkew).UnixMilli()) // #nosec G115 -- a current time
}

func (s *fakeServer) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.rawRequests++
	s.mu.Unlock()
	if key, ok := strings.CutPrefix(r.URL.Path, "/xfer/"); ok {
		s.transfer(w, r, key)
		return
	}
	frame, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	req, err := termwire.ParseRequest(frame)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	kind, _ := req.Header.Flag.Kind()
	s.mu.Lock()
	block := s.blockBeats
	drop := s.dropBeats
	s.mu.Unlock()
	if kind == termwire.KindHeartbeat {
		if block != nil {
			select {
			case <-block:
			case <-r.Context().Done():
				return
			}
		}
		if drop {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if queued := s.refusals[kind]; len(queued) > 0 {
		s.refusals[kind] = queued[1:]
		if queued[0].signed {
			_, _ = w.Write(s.rejectSigned(req, queued[0].status, queued[0].reject))
		} else {
			_, _ = w.Write(s.rejectUnsigned(req, queued[0].status, queued[0].reject))
		}
		return
	}
	var out []byte
	switch kind {
	case termwire.KindFirstAuth:
		out = s.firstAuth(req)
	case termwire.KindReissue:
		out = s.reissue(req)
		if out == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	case termwire.KindHeartbeat:
		out = s.heartbeat(req)
	case termwire.KindDaily:
		out = s.daily(req)
	}
	_, _ = w.Write(out)
}

func (s *fakeServer) rejectUnsigned(req *termwire.Request, status termv1.Status, reject *termv1.RejectPayload) []byte {
	payload, _ := proto.Marshal(reject)
	header := termwire.ResponseHeader{Status: status, NonceEcho: req.Header.Nonce, SrvTime: s.srvTime()}
	return termwire.EncodeResponse(&header, payload)
}

func (s *fakeServer) rejectSigned(req *termwire.Request, status termv1.Status, reject *termv1.RejectPayload) []byte {
	var body []byte
	if reject != nil {
		cloned := proto.CloneOf(reject)
		cloned.Sig = nil
		body, _ = proto.Marshal(cloned)
	}
	header := termwire.ResponseHeader{Status: status, NonceEcho: req.Header.Nonce, SrvTime: s.srvTime()}
	sig := termcrypto.SignReject(s.sign, header.SignedBytes(), body)
	body = protowire.AppendTag(body, termcrypto.RejectSigField, protowire.BytesType)
	body = protowire.AppendBytes(body, sig)
	return termwire.EncodeResponse(&header, body)
}

func (s *fakeServer) rejectSession(req *termwire.Request, session *fakeSession, status termv1.Status, reject *termv1.RejectPayload) []byte {
	var body []byte
	if reject != nil {
		body, _ = proto.Marshal(reject)
	}
	header := termwire.ResponseHeader{Status: status, NonceEcho: req.Header.Nonce, SrvTime: s.srvTime()}
	header.Signature = session.keys.ResponseMAC(header.SignedBytes(), body)
	return termwire.EncodeResponse(&header, body)
}

func (s *fakeServer) reject(req *termwire.Request, status termv1.Status, reject *termv1.RejectPayload) []byte {
	return s.rejectSigned(req, status, reject)
}

func (s *fakeServer) makeLease(sessionID string, hostNonce []byte, expMs uint64) ([]byte, []byte) {
	nowMs := s.srvTime()
	if expMs == 0 {
		expMs = nowMs + uint64((5 * time.Minute).Milliseconds())
	}
	raw, _ := proto.Marshal(&termv1.EntitlementLease{
		SoftwareId:  s.lastSoftwareID,
		VersionId:   s.lastVersionID,
		EndUserId:   "eu-1",
		SessionId:   sessionID,
		HostNonce:   hostNonce,
		IssuedAtMs:  nowMs,
		ExpiresAtMs: expMs,
		Rights:      &termv1.RightsSnapshot{FeatCodes: []string{"pdf"}},
	})
	return raw, termcrypto.SignLease(s.sign, raw)
}

func (s *fakeServer) makeGraceGrant() ([]byte, []byte) {
	raw, _ := proto.Marshal(&termv1.GraceGrant{
		SoftwareId:    s.lastSoftwareID,
		VersionId:     s.lastVersionID,
		ChainId:       "ch-1",
		DogId:         s.lastDogID,
		AnchorMs:      s.srvTime(),
		GraceWindowMs: s.graceMs,
		Rights:        &termv1.RightsSnapshot{FeatCodes: []string{"pdf"}},
	})
	return raw, termcrypto.SignGraceGrant(s.sign, raw)
}

func (s *fakeServer) bootAAD(req *termwire.Request, softwareID, versionID string) []byte {
	aad, err := termwire.BootAAD(req.Header.SignedBytes(), softwareID, versionID)
	if err != nil {
		s.t.Error(err)
	}
	return aad
}

// newSession issues session material and a fresh chain key, and returns the envelope plaintext.
func (s *fakeServer) newSession() []byte {
	sessionKey, signKey, chainKey := make([]byte, 32), make([]byte, 32), make([]byte, 32)
	_, _ = rand.Read(sessionKey)
	_, _ = rand.Read(signKey)
	_, _ = rand.Read(chainKey)
	keys, _ := termcrypto.NewSession(sessionKey)
	id, keyID := hex.EncodeToString(sessionKey[:8]), hex.EncodeToString(chainKey[:8])
	s.sessions[id] = &fakeSession{keys: keys, signKey: signKey, seen: map[uint64]bool{}}
	s.chains[keyID] = chainKey
	env := &termv1.KeyEnvelopePlain{
		SignKey: signKey, SessionKey: sessionKey, SessionId: id, NewReissueKeyId: keyID, NewReissueKey: chainKey,
		RightsSnapshot: &termv1.RightsSnapshot{FeatCodes: []string{"pdf"}}, GraceWindowMs: s.graceMs,
		HeartbeatIntervalMs: s.heartbeatMs, SessionTtlMs: s.sessionTtlMs,
	}
	if s.emitLease && s.lastSoftwareID != "" && s.lastVersionID != "" {
		env.Lease, env.LeaseSig = s.makeLease(id, nil, 0)
	}
	if s.emitGraceGrant && s.graceMs > 0 && s.lastDogID != "" {
		env.GraceGrant, env.GraceGrantSig = s.makeGraceGrant()
	}
	plain, _ := proto.Marshal(env)
	return plain
}

// bootResponse seals the envelope with seal and signs the response with the version key.
func (s *fakeServer) bootResponse(req *termwire.Request, seal func(aad []byte) []byte) []byte {
	header := termwire.ResponseHeader{NonceEcho: req.Header.Nonce, SrvTime: s.srvTime()}
	signed := header.SignedBytes()
	payload, _ := proto.Marshal(&termv1.FirstAuthResp{KeyEnvelope: seal(signed)})
	sig := ed25519.Sign(s.sign, append(append([]byte{}, signed...), payload...))
	out := protowire.AppendTag(nil, termcrypto.SigField, protowire.BytesType)
	out = protowire.AppendBytes(out, sig)
	return termwire.EncodeResponse(&header, append(out, payload...))
}

func (s *fakeServer) firstAuth(req *termwire.Request) []byte {
	var body termv1.FirstAuthReq
	if err := proto.Unmarshal(req.Payload, &body); err != nil {
		s.t.Error(err)
	}
	s.lastSoftwareID = body.SoftwareId
	s.lastVersionID = body.VersionId
	raw, err := termcrypto.HPKEOpen(s.exchange, termcrypto.InfoBoot, s.bootAAD(req, body.SoftwareId, body.VersionId), body.IdentityCipher)
	if err != nil {
		s.t.Errorf("identity does not open: %v", err)
		return s.reject(req, termv1.Status_STATUS_VERIFY_FAILED, nil)
	}
	var identity termv1.IdentityPlain
	_ = proto.Unmarshal(raw, &identity)
	if !bytes.Equal(identity.InnerNonce, req.Header.Nonce[:]) {
		s.t.Error("inner nonce differs from the header nonce")
	}
	if dog := identity.GetHardKey(); dog != nil && dog.GetDogId() != "" {
		s.lastDogID = dog.GetDogId()
	}
	s.identities = append(s.identities, &identity)
	if refused := s.flow(req, &identity); refused != nil {
		return refused
	}
	s.firstAuths++
	plain := s.newSession()
	return s.bootResponse(req, func(aad []byte) []byte {
		pub, _ := ecdh.X25519().NewPublicKey(identity.ReplyPub)
		sealed, err := termcrypto.HPKESeal(pub, termcrypto.InfoEnvelope, aad, plain)
		if err != nil {
			s.t.Error(err)
		}
		return sealed
	})
}

func (s *fakeServer) reissue(req *termwire.Request) []byte {
	var body termv1.ReissueReq
	_ = proto.Unmarshal(req.Payload, &body)
	s.lastSoftwareID = body.SoftwareId
	s.lastVersionID = body.VersionId
	s.reissueDeviceIDs = append(s.reissueDeviceIDs, body.GetDeviceId())
	s.reissueNonces = append(s.reissueNonces, req.Header.Nonce)
	key, ok := s.chains[body.ReissueKeyId]
	if !ok {
		if cached, hit := s.reissueCache[body.ReissueKeyId]; hit {
			nonce, err := termcrypto.OpenReissueNonce(cached.key, s.bootAAD(req, body.SoftwareId, body.VersionId), body.NonceCipher)
			if err == nil && bytes.Equal(nonce, req.Header.Nonce[:]) && cached.nonce == req.Header.Nonce {
				return cached.frame
			}
		}
		return s.reject(req, termv1.Status_STATUS_REISSUE_KEY_INVALID, nil)
	}
	nonce, err := termcrypto.OpenReissueNonce(key, s.bootAAD(req, body.SoftwareId, body.VersionId), body.NonceCipher)
	if err != nil || !bytes.Equal(nonce, req.Header.Nonce[:]) {
		return s.reject(req, termv1.Status_STATUS_VERIFY_FAILED, nil)
	}
	delete(s.chains, body.ReissueKeyId)
	s.reissues++
	plain := s.newSession()
	frame := s.bootResponse(req, func(aad []byte) []byte {
		sealed, _ := termcrypto.SealReissueEnvelope(key, aad, plain)
		return sealed
	})
	s.reissueCache[body.ReissueKeyId] = fakeReissueReplay{
		nonce:    req.Header.Nonce,
		key:      bytes.Clone(key),
		deviceID: body.GetDeviceId(),
		frame:    bytes.Clone(frame),
	}
	if s.dropNextReissueResp {
		s.dropNextReissueResp = false
		return nil
	}
	return frame
}

// session finds the session a frame names and checks the request MAC.
func (s *fakeServer) session(req *termwire.Request, id string) *fakeSession {
	session := s.sessions[id]
	if session == nil {
		return nil
	}
	if !termcrypto.EqualMAC(termcrypto.RequestMAC(session.signKey, req.Header.SignedBytes(), req.Payload), req.Header.Signature) {
		s.t.Error("request MAC does not verify")
		return nil
	}
	return session
}

func (s *fakeServer) heartbeat(req *termwire.Request) []byte {
	var body termv1.HeartbeatReq
	_ = proto.Unmarshal(req.Payload, &body)
	session := s.session(req, body.SessionId)
	if session == nil {
		return s.reject(req, termv1.Status_STATUS_SESSION_EXPIRED, nil)
	}
	s.beats++
	hint := uint32(0)
	if len(s.messages) > 0 {
		hint = 1
	}
	respBody := &termv1.HeartbeatResp{HintFlag: hint}
	if s.heartbeatRefreshGrace && s.graceMs > 0 && s.lastDogID != "" {
		respBody.GraceGrant, respBody.GraceGrantSig = s.makeGraceGrant()
	}
	payload, _ := proto.Marshal(respBody)
	header := termwire.ResponseHeader{NonceEcho: req.Header.Nonce, SrvTime: s.srvTime()}
	header.Signature = session.keys.ResponseMAC(header.SignedBytes(), payload)
	return termwire.EncodeResponse(&header, payload)
}

func (s *fakeServer) daily(req *termwire.Request) []byte {
	var body termv1.DailyReq
	_ = proto.Unmarshal(req.Payload, &body)
	session := s.session(req, body.SessionId)
	if session == nil {
		return s.reject(req, termv1.Status_STATUS_SESSION_EXPIRED, nil)
	}
	if session.seen[req.Header.Seq] {
		return s.reject(req, termv1.Status_STATUS_REPLAYED, nil)
	}
	session.seen[req.Header.Seq] = true
	raw, err := session.keys.OpenRequest(req.Header.Seq, req.Header.SignedBytes(), body.Cipher)
	if err != nil {
		s.t.Errorf("daily request does not open: %v", err)
		return s.reject(req, termv1.Status_STATUS_VERIFY_FAILED, nil)
	}
	var plain termv1.DailyPlain
	_ = proto.Unmarshal(raw, &plain)
	s.ops = append(s.ops, opSeen{plain.Action, plain.OpId})
	if ack := plain.AckMsgId; ack != "" {
		s.acked = append(s.acked, ack)
		s.messages = slices.DeleteFunc(s.messages, func(m *termv1.PendingMsg) bool { return m.MsgId == ack })
	}
	s.dailies++
	result := &termv1.DailyResult{}
	switch plain.Action {
	case termv1.Action_ACTION_MSG_FETCH:
		if len(s.messages) > 0 {
			result.PendingMsg = s.messages[0]
		}
	case termv1.Action_ACTION_SESSION_END:
		s.ends++
		delete(s.sessions, body.SessionId)
	case termv1.Action_ACTION_TELEMETRY_BATCH:
		n := len(plain.GetTelemetry().GetEvents())
		s.events += n
		result.Body = &termv1.DailyResult_Telemetry{Telemetry: &termv1.TelemetryResp{Accepted: uint32(n)}} // #nosec G115 -- a batch
	case termv1.Action_ACTION_DATA_PRESIGN:
		result.Body = &termv1.DailyResult_DataPresign{DataPresign: &termv1.DataPresignResp{Url: "/xfer/" + plain.GetDataPresign().GetKey()}}
	case termv1.Action_ACTION_OAUTH_BIND:
		if plain.GetOauthBind().GetAuthTicket() == "" || s.polled < s.oauthPolls {
			s.polled++
			return s.rejectSession(req, session, termv1.Status_STATUS_AUTH_PENDING, s.pending(plain.GetOauthBind().GetProviderId()))
		}
		result.Body = &termv1.DailyResult_OauthBind{OauthBind: &termv1.OAuthBindResp{}}
	case termv1.Action_ACTION_ATTEST:
		nonce := plain.GetAttest().GetHostNonce()
		if s.attestWrongNonce {
			nonce = []byte("wrong-nonce")
		}
		expMs := uint64(0)
		if s.attestExpired {
			expMs = s.srvTime() - 1_000
		}
		leaseBytes, leaseSig := s.makeLease(body.SessionId, nonce, expMs)
		if s.attestTamperSig && len(leaseSig) > 0 {
			leaseSig[0] ^= 0xff
		}
		result.Body = &termv1.DailyResult_Attest{Attest: &termv1.AttestResp{Lease: leaseBytes, LeaseSig: leaseSig}}
	}
	out, _ := proto.Marshal(result)
	session.seq++
	header := termwire.ResponseHeader{NonceEcho: req.Header.Nonce, SrvTime: s.srvTime(), Seq: session.seq}
	cipher, _ := session.keys.SealResponse(session.seq, header.SignedBytes(), out)
	payload, _ := proto.Marshal(&termv1.DailyResp{Cipher: cipher})
	header.Signature = session.keys.ResponseMAC(header.SignedBytes(), payload)
	return termwire.EncodeResponse(&header, payload)
}

// flow answers the multi-step sign-ins: a code request needs the picture check answered first and
// then sends code 123456; a third-party sign-in stays pending for oauthPolls polls, then may meet a
// full quota until the user consents.
func (s *fakeServer) flow(req *termwire.Request, identity *termv1.IdentityPlain) []byte {
	if account := identity.GetAccount(); account != nil {
		switch account.AcctIntent {
		case termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, termv1.AcctIntent_ACCT_INTENT_RECOVER_CODE:
			if account.HumanProof != "q1:right" {
				return s.reject(req, termv1.Status_STATUS_HUMAN_CHECK_FAILED, &termv1.RejectPayload{
					HumanId: "q1", HumanImage: []byte("png"), AccountKinds: []string{"email"}, AgreementUrl: "https://example.com/terms"})
			}
			return s.reject(req, termv1.Status_STATUS_VERIFY_CODE_SENT, &termv1.RejectPayload{RetryAfter: s.srvTime() + 60_000})
		case termv1.AcctIntent_ACCT_INTENT_SIGNUP, termv1.AcctIntent_ACCT_INTENT_RECOVER:
			if account.VerifyCode != "123456" {
				return s.reject(req, termv1.Status_STATUS_VERIFY_CODE_INVALID, nil)
			}
		}
	}
	if oauth := identity.GetOauth(); oauth != nil {
		if oauth.AuthTicket == "" || s.polled < s.oauthPolls {
			s.polled++
			return s.reject(req, termv1.Status_STATUS_AUTH_PENDING, s.pending(oauth.ProviderId))
		}
		if s.quotaFull && !identity.RebindConfirm {
			return s.reject(req, termv1.Status_STATUS_DEVICE_QUOTA_FULL, nil)
		}
	}
	return nil
}

// pending is the 27 a third-party flow waits on; ProviderIDs starting with op are enterprise SSO.
func (s *fakeServer) pending(providerID string) *termv1.RejectPayload {
	r := &termv1.RejectPayload{Issuer: providerID, AppId: "app-1", AuthTicket: "ticket-1", State: "state-1",
		RedirectUri: "https://lm.example/api/oauth/callback/" + providerID, RetryAfter: s.srvTime() + 30}
	if strings.HasPrefix(providerID, "op") {
		r.Issuer, r.Nonce, r.CodeChallenge = "oidc", "nonce-1", "challenge-1"
	}
	return r
}

// transfer stores and serves hosted files at the transfer endpoint.
func (s *fakeServer) transfer(w http.ResponseWriter, r *http.Request, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.Method {
	case http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		if int64(len(body)) != r.ContentLength {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.blobs[key] = body
	case http.MethodGet:
		body, ok := s.blobs[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	}
}
