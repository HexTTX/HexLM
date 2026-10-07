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

	mu          sync.Mutex
	sessions    map[string]*fakeSession
	chains      map[string][]byte
	refusals    map[termwire.Kind][]refusal
	messages    []*termv1.PendingMsg
	acked       []string
	identities  []*termv1.IdentityPlain
	firstAuths  int
	reissues    int
	beats       int
	dailies     int
	ends        int
	graceMs     uint64
	heartbeatMs uint64
	clockSkew   time.Duration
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
}

func newFakeServer(t *testing.T) *fakeServer {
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
		versionPK: termcrypto.PublicKeyPrefix + base64.StdEncoding.EncodeToString(raw),
		sessions:  map[string]*fakeSession{}, chains: map[string][]byte{}, refusals: map[termwire.Kind][]refusal{},
	}
	s.http = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.http.Close)
	return s
}

// refuse queues a refusal for the next request of kind.
func (s *fakeServer) refuse(kind termwire.Kind, status termv1.Status, reject *termv1.RejectPayload) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusals[kind] = append(s.refusals[kind], refusal{status, reject})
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
	return uint64(time.Now().Add(s.clockSkew).UnixMilli()) // #nosec G115 -- a current time
}

func (s *fakeServer) serve(w http.ResponseWriter, r *http.Request) {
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
	defer s.mu.Unlock()
	if queued := s.refusals[kind]; len(queued) > 0 {
		s.refusals[kind] = queued[1:]
		_, _ = w.Write(s.reject(req, queued[0].status, queued[0].reject))
		return
	}
	var out []byte
	switch kind {
	case termwire.KindFirstAuth:
		out = s.firstAuth(req)
	case termwire.KindReissue:
		out = s.reissue(req)
	case termwire.KindHeartbeat:
		out = s.heartbeat(req)
	case termwire.KindDaily:
		out = s.daily(req)
	}
	_, _ = w.Write(out)
}

func (s *fakeServer) reject(req *termwire.Request, status termv1.Status, reject *termv1.RejectPayload) []byte {
	payload, _ := proto.Marshal(reject)
	header := termwire.ResponseHeader{Status: status, NonceEcho: req.Header.Nonce, SrvTime: s.srvTime()}
	return termwire.EncodeResponse(&header, payload)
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
	plain, _ := proto.Marshal(&termv1.KeyEnvelopePlain{
		SignKey: signKey, SessionKey: sessionKey, SessionId: id, NewReissueKeyId: keyID, NewReissueKey: chainKey,
		RightsSnapshot: &termv1.RightsSnapshot{FeatCodes: []string{"pdf"}}, GraceWindowMs: s.graceMs,
		HeartbeatIntervalMs: s.heartbeatMs,
	})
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
	s.identities = append(s.identities, &identity)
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
	key, ok := s.chains[body.ReissueKeyId]
	if !ok {
		return s.reject(req, termv1.Status_STATUS_REISSUE_KEY_INVALID, nil)
	}
	nonce, err := termcrypto.OpenReissueNonce(key, s.bootAAD(req, body.SoftwareId, body.VersionId), body.NonceCipher)
	if err != nil || !bytes.Equal(nonce, req.Header.Nonce[:]) {
		return s.reject(req, termv1.Status_STATUS_VERIFY_FAILED, nil)
	}
	delete(s.chains, body.ReissueKeyId)
	s.reissues++
	plain := s.newSession()
	return s.bootResponse(req, func(aad []byte) []byte {
		sealed, _ := termcrypto.SealReissueEnvelope(key, aad, plain)
		return sealed
	})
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
	payload, _ := proto.Marshal(&termv1.HeartbeatResp{HintFlag: hint})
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
	}
	out, _ := proto.Marshal(result)
	session.seq++
	header := termwire.ResponseHeader{NonceEcho: req.Header.Nonce, SrvTime: s.srvTime(), Seq: session.seq}
	cipher, _ := session.keys.SealResponse(session.seq, header.SignedBytes(), out)
	payload, _ := proto.Marshal(&termv1.DailyResp{Cipher: cipher})
	header.Signature = session.keys.ResponseMAC(header.SignedBytes(), payload)
	return termwire.EncodeResponse(&header, payload)
}
