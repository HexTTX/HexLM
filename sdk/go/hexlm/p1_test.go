package hexlm

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"

	"google.golang.org/protobuf/proto"
)

func TestAttestAndCachedLeaseVerification(t *testing.T) {
	s := newFakeServer(t)
	s.emitLease = true
	cfg := newTestConfig(t, s)
	c := mustClient(t, cfg)
	ctx := ctxFor(t)

	if lease, sig := c.LatestLease(); lease != nil || sig != nil {
		t.Fatalf("expected empty lease before sign-in, got %d/%d", len(lease), len(sig))
	}
	if err := c.SignInAccount(ctx, "alice", "secret", SignInOptions{}); err != nil {
		t.Fatal(err)
	}

	bootLease, bootSig := c.LatestLease()
	if len(bootLease) == 0 || len(bootSig) != ed25519.SignatureSize {
		t.Fatalf("bootstrap lease not cached: lease=%d sig=%d", len(bootLease), len(bootSig))
	}
	// Mutating returned slices must not mutate cached bytes.
	bootLease[0] ^= 0xff
	bootSig[0] ^= 0xff
	againLease, againSig := c.LatestLease()
	if !termcrypto.VerifyLease(c.signPub, againLease, againSig) {
		t.Fatal("LatestLease did not return defensive copies")
	}

	hostNonce := []byte("host-challenge-0123456789abcdef!")
	att, err := c.Attest(ctx, hostNonce)
	if err != nil {
		t.Fatalf("Attest failed: %v", err)
	}
	if !termcrypto.VerifyLease(c.signPub, att.Lease, att.LeaseSig) {
		t.Fatal("returned attestation signature failed verification")
	}
	if att.Claims.GetSoftwareId() != termclient.WireID(cfg.SoftwareID) ||
		att.Claims.GetVersionId() != termclient.WireID(cfg.VersionID) ||
		!bytes.Equal(att.Claims.GetHostNonce(), hostNonce) {
		t.Fatalf("unexpected attestation claims: %+v", att.Claims)
	}
	cachedLease, cachedSig := c.LatestLease()
	if !bytes.Equal(cachedLease, att.Lease) || !bytes.Equal(cachedSig, att.LeaseSig) {
		t.Fatal("LatestLease was not updated after Attest")
	}

	// Tampered signature must fail closed without overwriting cached lease.
	s.mu.Lock()
	s.attestTamperSig = true
	s.mu.Unlock()
	if _, err := c.Attest(ctx, hostNonce); !errors.Is(err, termclient.ErrVerify) {
		t.Fatalf("tampered lease sig got %v, want termclient.ErrVerify", err)
	}
	s.mu.Lock()
	s.attestTamperSig = false
	s.attestWrongNonce = true
	s.mu.Unlock()
	if _, err := c.Attest(ctx, hostNonce); err == nil {
		t.Fatal("wrong host_nonce accepted by Attest")
	}
	s.mu.Lock()
	s.attestWrongNonce = false
	s.attestExpired = true
	s.mu.Unlock()
	if _, err := c.Attest(ctx, hostNonce); err == nil {
		t.Fatal("expired lease accepted by Attest")
	}
	afterFailLease, afterFailSig := c.LatestLease()
	if !bytes.Equal(afterFailLease, att.Lease) || !bytes.Equal(afterFailSig, att.LeaseSig) {
		t.Fatal("failed Attest mutated cached LatestLease")
	}
}

func TestSharedStateV2LayoutMaskingTagAndClamping(t *testing.T) {
	sid := "S-1-5-21-100-200-300-1001"
	sw := "Hex-5d6e-7f80"
	ipcKey := deriveIPCKey(sid, sw)
	wantKey := sha256.Sum256([]byte("hexlm/ipc/v2\x00" + sid + "\x00" + sw))
	if !bytes.Equal(ipcKey, wantKey[:]) {
		t.Fatalf("deriveIPCKey mismatch")
	}

	buf := make([]byte, sharedSize)
	st := sharedState{b: buf, ipcKey: ipcKey}
	st.init()
	if !st.verifyTag() {
		t.Fatal("init did not produce valid HMAC tag")
	}
	if binary.LittleEndian.Uint32(buf[offMagic:]) != sharedMagic ||
		binary.LittleEndian.Uint32(buf[offLayout:]) != 2 {
		t.Fatalf("header mismatch: magic=%x layout=%d", binary.LittleEndian.Uint32(buf[offMagic:]), binary.LittleEndian.Uint32(buf[offLayout:]))
	}

	rawSK := bytes.Repeat([]byte{0x11}, 32)
	rawSign := bytes.Repeat([]byte{0x22}, 32)
	st.setSession("se-1", rawSK, rawSign, 120_000, 360_000)
	if !st.verifyTag() || !st.active() || st.generation() != 1 {
		t.Fatalf("setSession state invalid: verify=%v active=%v gen=%d", st.verifyTag(), st.active(), st.generation())
	}
	// Keys in shared buffer must be XOR-masked, not raw plaintext.
	if bytes.Equal(buf[offSessionKey:offSessionKey+32], rawSK) || bytes.Equal(buf[offSignKey:offSignKey+32], rawSign) {
		t.Fatal("session keys were stored unmasked in shared memory")
	}
	// Reserved bytes 56..63 must be zero.
	if binary.LittleEndian.Uint64(buf[offReserved:]) != 0 {
		t.Fatalf("reserved field non-zero: %d", binary.LittleEndian.Uint64(buf[offReserved:]))
	}
	// Verify tag formula matches HMAC-SHA256(ipcKey, bytes[0:288]).
	mac := hmac.New(sha256.New, ipcKey)
	mac.Write(buf[:offTag])
	if !hmac.Equal(mac.Sum(nil), buf[offTag:offTag+32]) {
		t.Fatal("HMAC tag does not match canonical v2 formula")
	}

	id, sk, sign, hb, ttl := st.session()
	if id != "se-1" || !bytes.Equal(sk, rawSK) || !bytes.Equal(sign, rawSign) || hb != 120_000 || ttl != 360_000 {
		t.Fatalf("session read mismatch: id=%q hb=%d ttl=%d", id, hb, ttl)
	}

	// Verify clamping and ID length truncation.
	st.setSession(strings.Repeat("x", 200), rawSK, rawSign, 50, 999_999_999)
	id, _, _, hb, ttl = st.session()
	if len(id) != sessionIDMax || hb != sharedMinHeartbeatMs || ttl != sharedMaxTTLMs {
		t.Fatalf("clamping failed: idLen=%d hb=%d ttl=%d", len(id), hb, ttl)
	}
	st.setSession("se-2", rawSK, rawSign, 99_999_999, 10)
	_, _, _, hb, ttl = st.session()
	if hb != sharedMaxHeartbeatMs || ttl != sharedMinTTLMs {
		t.Fatalf("reverse clamping failed: hb=%d ttl=%d", hb, ttl)
	}

	// EndSession wipes masked keys, ID, and salt while keeping valid tag.
	st.endSession()
	if !st.verifyTag() || st.active() {
		t.Fatal("endSession left invalid tag or active session")
	}
	for i := offSessionKey; i < offTag; i++ {
		if buf[i] != 0 {
			t.Fatalf("byte %d not zeroed by endSession", i)
		}
	}

	// Tampering any byte breaks VerifyTag and causes active() to reset cleanly.
	st.setSession("se-tamper", rawSK, rawSign, 60_000, 180_000)
	buf[offSessionKey] ^= 0x01
	if st.verifyTag() {
		t.Fatal("tampered shared block passed verifyTag")
	}
	if st.active() {
		t.Fatal("tampered shared block reported active")
	}
	if !st.verifyTag() {
		t.Fatal("active() did not cleanly re-initialize tampered block")
	}
	if id, _, _, _, _ := st.session(); id != "" {
		t.Fatalf("reset block still returned session id %q", id)
	}
}

func TestIsolateSessionAvoidsSharedMemory(t *testing.T) {
	s := newFakeServer(t)
	line := "sw-iso-" + rand.Text()[:10]
	cfg1 := newTestConfig(t, s)
	cfg1.SoftwareID = line
	cfg1.IsolateSession = true
	cfg2 := newTestConfig(t, s)
	cfg2.SoftwareID = line
	cfg2.IsolateSession = true

	c1 := mustClient(t, cfg1)
	c2 := mustClient(t, cfg2)
	if _, ok := c1.area.(*isolatedArea); !ok {
		t.Fatalf("IsolateSession did not use isolatedArea: got %T", c1.area)
	}
	if err := c1.SignInAccount(ctxFor(t), "alice", "secret", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	// c2 has its own isolated area and empty store, so it must NOT see c1's session.
	if err := c2.Resume(ctxFor(t)); !errors.Is(err, ErrSignInRequired) {
		t.Fatalf("isolated c2 saw c1's session: got %v, want ErrSignInRequired", err)
	}
}

func TestResumeOnlineVerificationRejectsForgedOrDeadAdoptedSession(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("cross-instance shared memory adoption is Windows-only")
	}
	ctx := ctxFor(t)

	// 1. Dead adopted session triggers fallback to reissue when a valid chain exists.
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	c1 := mustClient(t, cfg)
	if err := c1.SignInAccount(ctx, "alice", "secret", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	waitInitialFetch(t, s)
	s.dropSessions()

	c2 := mustClient(t, cfg)
	if err := c2.Resume(ctx); err != nil {
		t.Fatalf("Resume did not recover from dead adopted session: %v", err)
	}
	if _, reissues, _, _, _ := s.counts(); reissues != 1 {
		t.Fatalf("expected 1 reissue after dead adoption, got %d", reissues)
	}

	// 2. Forged/bogus shared session with NO stored chain fails closed with ErrSignInRequired.
	s2 := newFakeServer(t)
	cfgForge := newTestConfig(t, s2)
	cForge := mustClient(t, cfgForge)
	st, unlock, err := cForge.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.setSession("forged-session", bytes.Repeat([]byte{0xAA}, 32), bytes.Repeat([]byte{0xBB}, 32), 60_000, 180_000)
	unlock()

	if err := cForge.Resume(ctx); !errors.Is(err, ErrSignInRequired) {
		t.Fatalf("forged shared session without chain got %v, want ErrSignInRequired", err)
	}
	st, unlock, err = cForge.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stillActive := st.active()
	unlock()
	if stillActive {
		t.Fatal("forged shared session was not cleared after server rejection")
	}

	// 3. Network outage during adoption verification fails closed WITHOUT clearing sibling's session.
	s3 := newFakeServer(t)
	cfgNet := newTestConfig(t, s3)
	a := mustClient(t, cfgNet)
	if err := a.SignInAccount(ctx, "bob", "secret", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	s3.mu.Lock()
	s3.dropBeats = true
	s3.mu.Unlock()

	b := mustClient(t, cfgNet)
	if err := b.Resume(ctx); err == nil {
		t.Fatal("Resume succeeded during heartbeat outage")
	}
	s3.mu.Lock()
	s3.dropBeats = false
	s3.mu.Unlock()
	if _, err := fetchVar(t, a); err != nil {
		t.Fatalf("failed adoption verification broke sibling session: %v", err)
	}
}

func TestNonWindowsChainGCMSealingAndLegacyFallback(t *testing.T) {
	dir := t.TempDir()
	sw := "Hex-5d6e-7f80"
	dev := "0123456789abcdef0123456789abcdef"
	plain := []byte(`{"key_id":"rk1","key":"AQID","kind":"account"}`)

	sealed, err := sealChainGCM(dir, sw, dev, plain)
	if err != nil {
		t.Fatalf("sealChainGCM: %v", err)
	}
	if !bytes.HasPrefix(sealed, []byte(chainSealMagic)) {
		t.Fatalf("sealed chain missing magic prefix: %q", sealed[:min(len(sealed), 8)])
	}
	if bytes.Contains(sealed, []byte("rk1")) {
		t.Fatal("sealed chain leaked plaintext key_id")
	}
	keyInfo, err := os.Stat(filepath.Join(dir, chainKeyFilename))
	if err != nil || keyInfo.Size() != chainKeySize {
		t.Fatalf("chain key file missing or wrong size: info=%v err=%v", keyInfo, err)
	}

	opened, err := openChainGCM(dir, sw, dev, sealed)
	if err != nil || !bytes.Equal(opened, plain) {
		t.Fatalf("openChainGCM mismatch: got %q err=%v", opened, err)
	}

	// Wrong softwareID, wrong deviceID, or tampered ciphertext/tag must fail.
	if _, err := openChainGCM(dir, "other-sw", dev, sealed); err == nil {
		t.Fatal("wrong softwareID opened sealed chain")
	}
	if _, err := openChainGCM(dir, sw, "other-device", sealed); err == nil {
		t.Fatal("wrong deviceID opened sealed chain")
	}
	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := openChainGCM(dir, sw, dev, tampered); err == nil {
		t.Fatal("tampered ciphertext opened sealed chain")
	}

	// Transparent legacy plaintext JSON fallback for upgrading non-Windows installations.
	legacy, err := openChainGCM(dir, sw, dev, plain)
	if err != nil || !bytes.Equal(legacy, plain) {
		t.Fatalf("legacy plaintext JSON fallback failed: got %q err=%v", legacy, err)
	}
	if _, err := openChainGCM(dir, sw, dev, []byte("not-json-and-not-sealed")); err == nil {
		t.Fatal("unrecognized garbage bytes were accepted")
	}
}

func TestSignedGraceGrantVerificationAndHeartbeatRefresh(t *testing.T) {
	s := newFakeServer(t)
	s.graceMs = uint64(time.Hour.Milliseconds())
	s.emitGraceGrant = true
	cfg := newTestConfig(t, s)
	dog, err := termclient.NewSoftDog(termcrypto.DogKeyEd25519)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Dog = testDog{dog}
	c := mustClient(t, cfg)
	ctx := ctxFor(t)
	if err := c.SignInDog(ctx, SignInOptions{}); err != nil {
		t.Fatal(err)
	}

	rec, err := loadChain(c.store)
	if err != nil || rec == nil || len(rec.GraceGrant) == 0 || len(rec.GraceGrantSig) != ed25519.SignatureSize {
		t.Fatalf("signed GraceGrant not stored on bootstrap: rec=%+v err=%v", rec, err)
	}
	grace, err := c.Offline(ctx)
	if err != nil || !grace.Allowed || grace.RolledBack {
		t.Fatalf("valid signed GraceGrant denied: %+v %v", grace, err)
	}
	signedUntil := grace.Until

	edit := func(fn func(*chainRecord)) {
		t.Helper()
		r, err := loadChain(c.store)
		if err != nil || r == nil {
			t.Fatal(err)
		}
		fn(r)
		if err := saveChain(c.store, r); err != nil {
			t.Fatal(err)
		}
	}

	// Tampering untrusted JSON grace_ms/anchor_ms cannot extend the signed window.
	edit(func(r *chainRecord) {
		r.GraceMs = uint64((365 * 24 * time.Hour).Milliseconds())
		r.AnchorMs += (24 * time.Hour).Milliseconds()
	})
	grace2, err := c.Offline(ctx)
	if err != nil || !grace2.Allowed || !grace2.Until.Equal(signedUntil) {
		t.Fatalf("untrusted JSON fields altered signed grace window: got %v want %v (err=%v)", grace2.Until, signedUntil, err)
	}

	// Corrupting grace_grant_sig must fail closed.
	origSig := bytes.Clone(rec.GraceGrantSig)
	edit(func(r *chainRecord) { r.GraceGrantSig[0] ^= 0xff })
	if g, err := c.Offline(ctx); err != nil || g.Allowed {
		t.Fatalf("corrupted GraceGrantSig allowed offline: %+v %v", g, err)
	}
	edit(func(r *chainRecord) { r.GraceGrantSig = origSig })

	// GraceGrant signed for another dog_id must fail closed.
	wrongDogGrant, _ := proto.Marshal(&termv1.GraceGrant{
		SoftwareId:    termclient.WireID(cfg.SoftwareID),
		VersionId:     termclient.WireID(cfg.VersionID),
		ChainId:       "ch-1",
		DogId:         strings.Repeat("a", 64),
		AnchorMs:      uint64(time.Now().UnixMilli()), // #nosec G115 -- current time
		GraceWindowMs: s.graceMs,
	})
	edit(func(r *chainRecord) {
		r.GraceGrant = wrongDogGrant
		r.GraceGrantSig = termcrypto.SignGraceGrant(s.sign, wrongDogGrant)
	})
	if g, err := c.Offline(ctx); err != nil || g.Allowed {
		t.Fatalf("wrong dog_id GraceGrant allowed offline: %+v %v", g, err)
	}

	// HeartbeatResp carrying a refreshed signed GraceGrant updates the stored grant immediately.
	refreshedSrv := uint64(time.Now().Add(2 * time.Minute).UnixMilli()) // #nosec G115 -- current time
	s.mu.Lock()
	s.heartbeatRefreshGrace = true
	s.fixedSrvTime = refreshedSrv
	s.mu.Unlock()
	// Clear shared lastBeat so beat() sends immediately.
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.setLastBeat(0)
	unlock()
	c.beat(ctx)

	updated, err := loadChain(c.store)
	if err != nil || updated == nil {
		t.Fatal(err)
	}
	var parsed termv1.GraceGrant
	if err := proto.Unmarshal(updated.GraceGrant, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.GetAnchorMs() != refreshedSrv || !termcrypto.VerifyGraceGrant(c.signPub, updated.GraceGrant, updated.GraceGrantSig) {
		t.Fatalf("heartbeat did not persist refreshed GraceGrant: anchor=%d want=%d", parsed.GetAnchorMs(), refreshedSrv)
	}
}

type customRoundTripper struct {
	rt http.RoundTripper
}

func (c customRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return c.rt.RoundTrip(r)
}

func TestStrictTLSPinningHttpsByDefaultAndRedirectLockdown(t *testing.T) {
	s := newFakeTLSServer(t)
	leaf := sha256.Sum256(s.http.Certificate().RawSubjectPublicKeyInfo)
	goodPin := base64.StdEncoding.EncodeToString(leaf[:])
	badPin := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, sha256.Size))

	// 1. HTTPS-by-default & PinMode config validation.
	for _, badURL := range []string{
		"http://lm.example.com",
		"http://192.0.2.1:8080",
		"ftp://lm.example.com",
		"https://lm.example.com\r\n",
	} {
		cfg := newTestConfig(t, s)
		cfg.ServerURL = badURL
		if c, err := New(cfg); err == nil {
			_ = c.Close()
			t.Fatalf("ServerURL %q was unexpectedly accepted", badURL)
		}
	}
	// Non-loopback HTTP is allowed only when AllowInsecureHTTP is explicitly enabled.
	allowCfg := newTestConfig(t, s)
	allowCfg.ServerURL = "http://lm.example.com"
	allowCfg.AllowInsecureHTTP = true
	mustClient(t, allowCfg)

	for _, okURL := range []string{"http://127.0.0.1:8080", "http://localhost:8080", "http://[::1]:8080", "https://lm.example.com"} {
		cfg := newTestConfig(t, s)
		cfg.ServerURL = okURL
		mustClient(t, cfg)
	}
	badMode := newTestConfig(t, s)
	badMode.PinMode = "warn"
	if c, err := New(badMode); err == nil {
		_ = c.Close()
		t.Fatal("invalid PinMode was accepted")
	}

	// 2. Strict TLS pinning (default PinMode=="") aborts during TLS handshake BEFORE any HTTP bytes reach server.
	s.mu.Lock()
	s.rawRequests = 0
	s.mu.Unlock()
	strictBad := newTestConfig(t, s)
	strictBad.HTTPClient = s.http.Client()
	strictBad.CertPins = []string{badPin}
	cBad := mustClient(t, strictBad)
	if err := cBad.SignInAccount(ctxFor(t), "alice", "secret", SignInOptions{}); !errors.Is(err, ErrCertPinMismatch) {
		t.Fatalf("strict mismatch SignIn got %v, want ErrCertPinMismatch", err)
	}
	s.mu.Lock()
	seen := s.rawRequests
	s.mu.Unlock()
	if seen != 0 {
		t.Fatalf("strict TLS pin mismatch sent %d HTTP requests to server; expected 0", seen)
	}

	// 3. Strict TLS pinning with custom non-*http.Transport RoundTripper also aborts with ErrCertPinMismatch.
	customBad := newTestConfig(t, s)
	baseClient := s.http.Client()
	customBad.HTTPClient = &http.Client{Transport: customRoundTripper{rt: baseClient.Transport}}
	customBad.CertPins = []string{badPin}
	customBad.PinMode = "strict"
	cCustom := mustClient(t, customBad)
	if err := cCustom.SignInAccount(ctxFor(t), "alice", "secret", SignInOptions{}); !errors.Is(err, ErrCertPinMismatch) {
		t.Fatalf("custom RT strict mismatch got %v, want ErrCertPinMismatch", err)
	}

	// 4. Strict TLS pinning with matching pin works across SignIn, Do, and third-party HTTPS release downloads.
	strictGood := newTestConfig(t, s)
	strictGood.HTTPClient = s.http.Client()
	strictGood.CertPins = []string{goodPin}
	cGood := mustClient(t, strictGood)
	if err := cGood.SignInAccount(ctxFor(t), "alice", "secret", SignInOptions{}); err != nil {
		t.Fatalf("strict matching pin SignIn failed: %v", err)
	}
	if _, err := fetchVar(t, cGood); err != nil {
		t.Fatalf("strict matching pin Do failed: %v", err)
	}
	// Same-origin transfer with strict matching pin succeeds, while a second TLS server on a
	// different origin (different port/cert) is NOT rejected by ServerURL's pin.
	otherTLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("other-origin-ok"))
	}))
	t.Cleanup(otherTLS.Close)
	bothPool := s.http.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs.Clone()
	bothPool.AddCert(otherTLS.Certificate())
	bothClient := s.http.Client()
	bothClient.Transport = s.http.Client().Transport.(*http.Transport).Clone()
	bothClient.Transport.(*http.Transport).TLSClientConfig.RootCAs = bothPool
	multiCfg := newTestConfig(t, s)
	multiCfg.HTTPClient = bothClient
	multiCfg.CertPins = []string{goodPin}
	cMulti := mustClient(t, multiCfg)
	respOther, err := cMulti.transfer(ctxFor(t), http.MethodGet, otherTLS.URL+"/file.bin", nil, 0)
	if err != nil {
		t.Fatalf("different-origin HTTPS transfer was blocked by ServerURL pin: %v", err)
	}
	_ = respOther.Body.Close()

	// 5. Redirect lockdown: /term and /api/xfer NEVER follow redirects; DownloadRelease blocks https->http downgrade.
	var targetHits atomic.Int32
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		_, _ = w.Write([]byte("redirected-body"))
	}))
	t.Cleanup(sink.Close)

	redirSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/term":
			http.Redirect(w, r, sink.URL+"/term", http.StatusFound)
		case strings.HasPrefix(r.URL.Path, "/api/xfer/"):
			http.Redirect(w, r, sink.URL+"/stolen", http.StatusFound)
		case r.URL.Path == "/downgrade.exe":
			http.Redirect(w, r, sink.URL+"/plain.exe", http.StatusFound)
		case r.URL.Path == "/https-redir.exe":
			http.Redirect(w, r, "/final.exe", http.StatusFound)
		case r.URL.Path == "/final.exe":
			_, _ = w.Write([]byte("ok-release"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(redirSrv.Close)

	redirCfg := newTestConfig(t, s)
	redirCfg.ServerURL = redirSrv.URL
	redirCfg.HTTPClient = redirSrv.Client()
	cRedir := mustClient(t, redirCfg)
	if err := cRedir.SignInAccount(ctxFor(t), "alice", "secret", SignInOptions{}); err == nil {
		t.Fatal("/term redirect unexpectedly succeeded")
	}
	if targetHits.Load() != 0 {
		t.Fatalf("/term followed redirect (%d hits)", targetHits.Load())
	}
	var te *TransferError
	if _, err := cRedir.transfer(ctxFor(t), http.MethodGet, redirSrv.URL+"/api/xfer/tok123", nil, 0); !errors.As(err, &te) || te.HTTPStatus != http.StatusFound {
		t.Fatalf("/api/xfer redirect got %v, want TransferError 302", err)
	}
	if targetHits.Load() != 0 {
		t.Fatalf("/api/xfer followed redirect (%d hits)", targetHits.Load())
	}

	// DownloadRelease refuses https -> http downgrade redirect, allows https -> https redirect.
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pkg := []byte("ok-release")
	sum := sha256.Sum256(pkg)
	dlCfg := redirCfg
	dlCfg.CodeSignKey = base64.StdEncoding.EncodeToString(pub)
	dlCfg.Platform = "windows"
	dlCfg.VersionCode = 1
	cDL := mustClient(t, dlCfg)

	makeRelease := func(dlURL string) *Release {
		t.Helper()
		raw, err := codesign.Encode(&codesign.Manifest{
			Format: codesign.Format, SoftwareID: dlCfg.SoftwareID, VersionID: "vr-0000-0002",
			VersionNumber: "2.0.0", VersionCode: 2, Platform: "windows",
			DownloadURL: dlURL, SizeBytes: int64(len(pkg)), SHA256: hex.EncodeToString(sum[:]),
		})
		if err != nil {
			t.Fatal(err)
		}
		rel, err := cDL.VerifyRelease(&termv1.ReleaseOffer{
			LatestVersionId: "vr00000002", Manifest: raw, ManifestSig: codesign.Sign(priv, raw),
		})
		if err != nil {
			t.Fatal(err)
		}
		return rel
	}
	if err := cDL.DownloadRelease(ctxFor(t), makeRelease(redirSrv.URL+"/downgrade.exe"), filepath.Join(t.TempDir(), "bad.exe")); err == nil {
		t.Fatal("DownloadRelease allowed https->http downgrade redirect")
	}
	if targetHits.Load() != 0 {
		t.Fatalf("https->http downgrade hit plain HTTP target %d times", targetHits.Load())
	}
	goodPath := filepath.Join(t.TempDir(), "good.exe")
	if err := cDL.DownloadRelease(ctxFor(t), makeRelease(redirSrv.URL+"/https-redir.exe"), goodPath); err != nil {
		t.Fatalf("DownloadRelease https->https redirect failed: %v", err)
	}
	if got, _ := os.ReadFile(goodPath); !bytes.Equal(got, pkg) {
		t.Fatalf("downloaded release mismatch: %q", got)
	}
}

func TestAuthenticatedRejectionsBlockForgedDestructiveActions(t *testing.T) {
	s := newFakeServer(t)
	ctx := ctxFor(t)
	cfg := newTestConfig(t, s)
	var ended atomic.Int32
	cfg.OnSessionEnd = func(SessionEnd) { ended.Add(1) }
	c := mustClient(t, cfg)
	if err := c.SignInAccount(ctx, "alice", "secret", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	waitInitialFetch(t, s)

	// 1. Unsigned forged STATUS_SESSION_KICKED (29) on Do must fail with ErrVerify without ending session.
	s.refuseUnsigned(termwire.KindDaily, termv1.Status_STATUS_SESSION_KICKED, nil)
	if _, err := fetchVar(t, c); !errors.Is(err, termclient.ErrVerify) {
		t.Fatalf("unsigned 29 on Do got %v, want termclient.ErrVerify", err)
	}
	if ended.Load() != 0 {
		t.Fatal("unsigned 29 triggered OnSessionEnd")
	}
	if _, err := fetchVar(t, c); err != nil {
		t.Fatalf("unsigned 29 killed live session: %v", err)
	}

	// 2. Unsigned forged STATUS_VERSION_REVOKED (20) on heartbeat must not end session.
	s.refuseUnsigned(termwire.KindHeartbeat, termv1.Status_STATUS_VERSION_REVOKED, nil)
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.setLastBeat(0)
	unlock()
	c.beat(ctx)
	if ended.Load() != 0 {
		t.Fatal("unsigned 20 on heartbeat triggered OnSessionEnd")
	}
	if _, err := fetchVar(t, c); err != nil {
		t.Fatalf("unsigned 20 on heartbeat killed live session: %v", err)
	}

	// 3. Unsigned forged STATUS_AUTH_PENDING (27) on SignInOAuth and BindOAuth must fail without Show.
	var shown atomic.Int32
	s.refuseUnsigned(termwire.KindDaily, termv1.Status_STATUS_AUTH_PENDING, s.pending(ProviderWechat))
	if err := c.BindOAuth(ctx, ProviderWechat, OAuthHandlers{Show: func(OAuthPrompt) { shown.Add(1) }}); !errors.Is(err, termclient.ErrVerify) {
		t.Fatalf("unsigned 27 on BindOAuth got %v, want termclient.ErrVerify", err)
	}
	if shown.Load() != 0 {
		t.Fatal("unsigned 27 invoked OAuthHandlers.Show")
	}

	// 4. Unsigned forged STATUS_REISSUE_KEY_INVALID (23) on Resume must NOT delete chain.bin.
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c2 := mustClient(t, cfg)
	s.refuseUnsigned(termwire.KindReissue, termv1.Status_STATUS_REISSUE_KEY_INVALID, nil)
	if err := c2.Resume(ctx); !errors.Is(err, termclient.ErrVerify) {
		t.Fatalf("unsigned 23 on Resume got %v, want termclient.ErrVerify", err)
	}
	if rec, err := loadChain(c2.store); err != nil || rec == nil {
		t.Fatalf("unsigned 23 deleted chain.bin: rec=%+v err=%v", rec, err)
	}
	// Real signed reissue still succeeds because chain.bin was preserved.
	if err := c2.Resume(ctx); err != nil {
		t.Fatalf("Resume after forged 23 failed: %v", err)
	}

	// 5. Unsigned 27 on SignInOAuth must fail without Show.
	s.refuseUnsigned(termwire.KindFirstAuth, termv1.Status_STATUS_AUTH_PENDING, s.pending(ProviderWechat))
	cOAuth := mustClient(t, newTestConfig(t, s))
	if err := cOAuth.SignInOAuth(ctx, ProviderWechat, OAuthHandlers{Show: func(OAuthPrompt) { shown.Add(1) }}, SignInOptions{}); !errors.Is(err, termclient.ErrVerify) {
		t.Fatalf("unsigned 27 on SignInOAuth got %v, want termclient.ErrVerify", err)
	}
	if shown.Load() != 0 {
		t.Fatal("unsigned 27 on SignInOAuth invoked Show")
	}

	// 6. Legacy opt-in AllowUnauthenticatedRejects=true allows unsigned 23 to clear chain.
	legacyCfg := newTestConfig(t, s)
	legacyCfg.AllowUnauthenticatedRejects = true
	cLegacy := mustClient(t, legacyCfg)
	if err := cLegacy.SignInAccount(ctx, "legacy", "secret", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := cLegacy.Close(); err != nil {
		t.Fatal(err)
	}
	cLegacy2 := mustClient(t, legacyCfg)
	s.refuseUnsigned(termwire.KindReissue, termv1.Status_STATUS_REISSUE_KEY_INVALID, nil)
	if err := cLegacy2.Resume(ctx); !errors.Is(err, ErrSignInRequired) {
		t.Fatalf("legacy AllowUnauthenticatedRejects unsigned 23 got %v, want ErrSignInRequired", err)
	}
}

func TestReissuePersistsPendingNonceAndSendsDeviceID(t *testing.T) {
	s := newFakeServer(t)
	ctx := ctxFor(t)
	cfg := newTestConfig(t, s)
	c1 := mustClient(t, cfg)
	if err := c1.SignInAccount(ctx, "alice", "secret", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	wantDevID := c1.DeviceID()
	initialRec, err := loadChain(c1.store)
	if err != nil || initialRec == nil {
		t.Fatal(err)
	}
	if initialRec.PendingReissueKeyID != "" || len(initialRec.PendingReissueNonce) != 0 {
		t.Fatalf("fresh chain had pending reissue state: %+v", initialRec)
	}
	if err := c1.Close(); err != nil {
		t.Fatal(err)
	}

	// Simulate a lost response after the server rotated the key AND an immediate process crash
	// (cancelling the retry context right after the first 503 response).
	var firstDone atomic.Bool
	crashCtx, crashCancel := context.WithCancel(ctx)
	var mu sync.Mutex
	s.mu.Lock()
	s.dropNextReissueResp = true
	s.mu.Unlock()

	crashCfg := cfg
	baseRT := http.DefaultTransport
	crashCfg.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			resp, err := baseRT.RoundTrip(r)
			if err == nil && resp.StatusCode == http.StatusServiceUnavailable {
				mu.Lock()
				if !firstDone.Swap(true) {
					crashCancel()
				}
				mu.Unlock()
			}
			return resp, err
		}),
	}
	cCrash := mustClient(t, crashCfg)
	if err := cCrash.Resume(crashCtx); err == nil {
		t.Fatal("expected Resume to fail after simulated crash on lost response")
	}
	if err := cCrash.Close(); err != nil {
		t.Fatal(err)
	}

	// Verify PendingReissueKeyID and PendingReissueNonce were persisted on disk before sending.
	pendingRec, err := loadChain(cCrash.store)
	if err != nil || pendingRec == nil {
		t.Fatal(err)
	}
	if pendingRec.PendingReissueKeyID != initialRec.KeyID || len(pendingRec.PendingReissueNonce) != termwire.NonceSize {
		t.Fatalf("pending reissue nonce not persisted: keyID=%q nonceLen=%d", pendingRec.PendingReissueKeyID, len(pendingRec.PendingReissueNonce))
	}

	// A brand-new Client instance after restart reuses the persisted PendingReissueNonce, hits the
	// server's replay cache, recovers the rotated session, and clears pending reissue state.
	cRecovered := mustClient(t, cfg)
	if err := cRecovered.Resume(ctx); err != nil {
		t.Fatalf("post-crash Resume with persisted pending nonce failed: %v", err)
	}
	if _, err := fetchVar(t, cRecovered); err != nil {
		t.Fatalf("Do after recovered Resume failed: %v", err)
	}

	s.mu.Lock()
	nonces := append([][termwire.NonceSize]byte(nil), s.reissueNonces...)
	devIDs := append([]string(nil), s.reissueDeviceIDs...)
	s.mu.Unlock()
	if len(nonces) < 2 || nonces[0] != nonces[1] {
		t.Fatalf("reissue retry did not reuse persisted pending nonce: %x", nonces)
	}
	for i, id := range devIDs {
		if id != wantDevID {
			t.Fatalf("reissue[%d] device_id=%q, want %q", i, id, wantDevID)
		}
	}

	clearedRec, err := loadChain(cRecovered.store)
	if err != nil || clearedRec == nil {
		t.Fatal(err)
	}
	if clearedRec.PendingReissueKeyID != "" || len(clearedRec.PendingReissueNonce) != 0 {
		t.Fatalf("pending reissue state not cleared after success: %+v", clearedRec)
	}
	if clearedRec.KeyID == initialRec.KeyID {
		t.Fatal("reissue key did not rotate")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
