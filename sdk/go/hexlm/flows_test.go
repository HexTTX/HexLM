package hexlm

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
)

func ctxFor(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestSignUpWalksThePictureCheckAndTheCode(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	cfg.AppVersion = "2.3.1"
	c := mustClient(t, cfg)
	ctx := ctxFor(t)

	_, err := c.RequestSignUpCode(ctx, "", HumanAnswer{})
	var check *HumanCheck
	if !errors.As(err, &check) || check.ID != "q1" || string(check.Image) != "png" || check.AccountKinds[0] != "email" || check.AgreementURL == "" {
		t.Fatalf("got %v", err)
	}
	sent, err := c.RequestSignUpCode(ctx, "bob@example.com", HumanAnswer{ID: check.ID, Text: "right"})
	if err != nil || time.Until(sent.RetryAfter) < 50*time.Second {
		t.Fatalf("code request %+v %v", sent, err)
	}
	if err := c.SignUp(ctx, "bob@example.com", "000000", "pass", SignInOptions{}); statusOf(err) != termv1.Status_STATUS_VERIFY_CODE_INVALID {
		t.Fatalf("a wrong code got %v", err)
	}
	if err := c.SignUp(ctx, "bob@example.com", "123456", "pass", SignInOptions{InviteCode: "INV1"}); err != nil {
		t.Fatal(err)
	}
	signUp := s.identities[len(s.identities)-1]
	if signUp.GetAccount().InviteCode != "INV1" || !strings.HasSuffix(signUp.DeviceLabel, " · 2.3.1") {
		t.Fatalf("sign-up identity %+v", signUp)
	}
	if _, err := fetchVar(t, c); err != nil {
		t.Fatal(err)
	}
}

func TestScanSignInPollsAndAsksBeforeTakingASlot(t *testing.T) {
	s := newFakeServer(t)
	s.oauthPolls, s.quotaFull = 2, true
	c := mustClient(t, newTestConfig(t, s))
	var prompts []OAuthPrompt
	asked := 0
	err := c.SignInOAuth(ctxFor(t), ProviderWechat, OAuthHandlers{
		Show:          func(p OAuthPrompt) { prompts = append(prompts, p) },
		ConfirmRebind: func() bool { asked++; return true },
	}, SignInOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(prompts) != 1 || asked != 1 {
		t.Fatalf("prompts %d, asked %d", len(prompts), asked)
	}
	link, err := url.Parse(prompts[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	q := link.Query()
	if link.Host != "open.weixin.qq.com" || link.Path != "/connect/qrconnect" || link.Fragment != "wechat_redirect" ||
		q.Get("appid") != "app-1" || q.Get("state") != "state-1" || q.Get("scope") != "snsapi_login" ||
		q.Get("redirect_uri") != "https://lm.example/api/oauth/callback/wechat" || prompts[0].Browser {
		t.Fatalf("authorization link %s", prompts[0].URL)
	}
	last := s.identities[len(s.identities)-1]
	if last.GetOauth().AuthTicket != "ticket-1" || !last.RebindConfirm {
		t.Fatalf("final poll %+v", last)
	}
}

func TestScanSignInStopsWhenTheUserDeclinesTheSwitch(t *testing.T) {
	s := newFakeServer(t)
	s.quotaFull = true
	c := mustClient(t, newTestConfig(t, s))
	err := c.SignInOAuth(ctxFor(t), ProviderQQ, OAuthHandlers{ConfirmRebind: func() bool { return false }}, SignInOptions{})
	if statusOf(err) != termv1.Status_STATUS_DEVICE_QUOTA_FULL {
		t.Fatalf("got %v", err)
	}
}

func TestEnterpriseLinkUsesTheConfiguredEndpoint(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	cfg.SSO = map[string]string{"op1234567890abcd": "https://idp.example/authorize?tenant=acme"}
	c := mustClient(t, cfg)
	var prompt OAuthPrompt
	if err := c.SignInOAuth(ctxFor(t), "op1234567890abcd", OAuthHandlers{Show: func(p OAuthPrompt) { prompt = p }}, SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	link, _ := url.Parse(prompt.URL)
	q := link.Query()
	if !prompt.Browser || link.Host != "idp.example" || q.Get("tenant") != "acme" || q.Get("client_id") != "app-1" ||
		q.Get("nonce") != "nonce-1" || q.Get("code_challenge") != "challenge-1" || q.Get("code_challenge_method") != "S256" || q.Get("scope") != "openid" {
		t.Fatalf("enterprise link %s", prompt.URL)
	}
	missing := mustClient(t, newTestConfig(t, s))
	if err := missing.SignInOAuth(ctxFor(t), "op0000000000ffff", OAuthHandlers{}, SignInOptions{}); err == nil || !strings.Contains(err.Error(), "Config.SSO") {
		t.Fatalf("an unconfigured provider got %v", err)
	}
}

func TestWritesCarryOpIDsAndReadsDoNot(t *testing.T) {
	s := newFakeServer(t)
	c := mustClient(t, newTestConfig(t, s))
	ctx := ctxFor(t)
	if err := c.SignInAccount(ctx, "carol", "pass", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := c.StoreVar(ctx, "k", "v"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.FetchVars(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	if err := c.StoreVar(WithOpID(ctx, "kept-across-restarts"), "k", "w"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SubmitAppeal(ctx, "r1", "not me"); err != nil {
		t.Fatal(err)
	}
	if err := c.BindOAuth(ctx, ProviderDouyin, OAuthHandlers{}); err != nil {
		t.Fatal(err)
	}
	ops := map[termv1.Action][]string{}
	s.mu.Lock()
	for _, op := range s.ops {
		ops[op.action] = append(ops[op.action], op.opID)
	}
	s.mu.Unlock()
	stores := ops[termv1.Action_ACTION_VAR_STORE]
	if len(stores) != 2 || len(stores[0]) != 32 || stores[1] != "kept-across-restarts" {
		t.Fatalf("store op ids %q", stores)
	}
	if ops[termv1.Action_ACTION_VAR_FETCH][0] != "" || ops[termv1.Action_ACTION_APPEAL_SUBMIT][0] != "" {
		t.Fatal("a read or an appeal carried an op id")
	}
	binds := ops[termv1.Action_ACTION_OAUTH_BIND]
	if len(binds) != 2 || binds[0] == "" || binds[0] != binds[1] {
		t.Fatalf("a binding's polls must share one op id: %q", binds)
	}
}

func TestTelemetryGoesOutInBatches(t *testing.T) {
	s := newFakeServer(t)
	c := mustClient(t, newTestConfig(t, s))
	ctx := ctxFor(t)
	if err := c.Track(Event{Type: strings.Repeat("x", 65)}); !errors.Is(err, ErrEventInvalid) {
		t.Fatalf("an oversized type got %v", err)
	}
	for i := range 1100 {
		if err := c.Track(Event{Type: "export", FeatCode: "pro", Extra: map[string]string{"n": string(rune('a' + i%26))}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Flush(ctx); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("a flush without a session got %v", err)
	}
	if err := c.SignInAccount(ctx, "dan", "pass", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	// The background send may hold a batch Flush did not wait for; Close waits for it.
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if events, batches := telemetrySeen(s); events != 1000 || batches != 10 {
		t.Fatalf("sent %d events in %d batches", events, batches)
	}
}

func TestTelemetrySendsOnceABatchIsQueued(t *testing.T) {
	s := newFakeServer(t)
	c := mustClient(t, newTestConfig(t, s))
	if err := c.SignInAccount(ctxFor(t), "dan", "pass", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	// The heartbeat is a minute away, so only reaching 100 events can send them.
	for range 150 {
		if err := c.Track(Event{Type: "export"}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		events, batches := telemetrySeen(s)
		if events == 100 && batches == 1 {
			break
		}
		if events > 100 || batches > 1 || time.Now().After(deadline) {
			t.Fatalf("sent %d events in %d batches, want one batch of 100", events, batches)
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.mu.Lock()
	left := len(c.events)
	c.mu.Unlock()
	if left != 50 {
		t.Fatalf("%d events left queued, want 50", left)
	}
}

// telemetrySeen counts the telemetry events and batches the server took.
func telemetrySeen(s *fakeServer) (events, batches int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, op := range s.ops {
		if op.action == termv1.Action_ACTION_TELEMETRY_BATCH {
			batches++
		}
	}
	return s.events, batches
}

func TestFilesTravelThroughTheTransferEndpoint(t *testing.T) {
	s := newFakeServer(t)
	c := mustClient(t, newTestConfig(t, s))
	ctx := ctxFor(t)
	if err := c.SignInAccount(ctx, "erin", "pass", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	data := []byte("saved game")
	if err := c.Upload(ctx, "saves/slot1", bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if n, err := c.Download(ctx, "saves/slot1", &out); err != nil || n != int64(len(data)) || out.String() != string(data) {
		t.Fatalf("download %d %q %v", n, out.String(), err)
	}
	var refusal *TransferError
	if _, err := c.Download(ctx, "saves/none", &out); !errors.As(err, &refusal) || refusal.HTTPStatus != http.StatusNotFound {
		t.Fatalf("a missing file got %v", err)
	}
}

func TestReleasesAreCheckedBeforeTheyAreOffered(t *testing.T) {
	s := newFakeServer(t)
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pkg := []byte("installer bytes")
	sum := sha256.Sum256(pkg)
	downloads := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/good.exe" {
			_, _ = w.Write(pkg)
			return
		}
		_, _ = w.Write([]byte("something else"))
	}))
	t.Cleanup(downloads.Close)
	cfg := newTestConfig(t, s)
	cfg.CodeSignKey, cfg.Platform, cfg.VersionCode = base64.StdEncoding.EncodeToString(public), "windows", 10
	c := mustClient(t, cfg)

	offer := func(change func(*codesign.Manifest)) *termv1.ReleaseOffer {
		t.Helper()
		m := &codesign.Manifest{Format: codesign.Format, SoftwareID: cfg.SoftwareID, VersionID: "vr-0000-0002", VersionNumber: "1.1.0",
			VersionCode: 11, Platform: "windows", DownloadURL: downloads.URL + "/good.exe", SizeBytes: int64(len(pkg)), SHA256: hex.EncodeToString(sum[:]), MinVersionCode: 5}
		if change != nil {
			change(m)
		}
		raw, err := codesign.Encode(m)
		if err != nil {
			t.Fatal(err)
		}
		return &termv1.ReleaseOffer{LatestVersionId: "vr00000002", Manifest: raw, ManifestSig: codesign.Sign(private, raw), LatestTitle: "1.1"}
	}

	release, err := c.VerifyRelease(offer(nil))
	if err != nil || release.Title != "1.1" {
		t.Fatalf("a good release got %v", err)
	}
	if crossPlatform, err := c.VerifyRelease(offer(func(m *codesign.Manifest) { m.Platform = "all" })); err != nil || crossPlatform.Manifest.Platform != "all" {
		t.Fatalf("an all-platform release got %v", err)
	}
	path := filepath.Join(t.TempDir(), "setup.exe")
	if err := c.DownloadRelease(ctxFor(t), release, path); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, pkg) {
		t.Fatal("the package on disk differs")
	}

	forged := offer(nil)
	forged.ManifestSig[0] ^= 1
	for name, o := range map[string]*termv1.ReleaseOffer{
		"forged signature": forged,
		"other platform":   offer(func(m *codesign.Manifest) { m.Platform = "linux" }),
		"not newer":        offer(func(m *codesign.Manifest) { m.VersionCode = 10 }),
		"too old to start": offer(func(m *codesign.Manifest) { m.VersionCode, m.MinVersionCode = 12, 11 }),
		"other line":       offer(func(m *codesign.Manifest) { m.SoftwareID = "sw-other" }),
	} {
		if _, err := c.VerifyRelease(o); !errors.Is(err, ErrReleaseRejected) {
			t.Errorf("%s got %v", name, err)
		}
	}

	swapped, err := c.VerifyRelease(offer(func(m *codesign.Manifest) { m.DownloadURL = downloads.URL + "/swapped.exe" }))
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "swapped.exe")
	if err := c.DownloadRelease(ctxFor(t), swapped, bad); !errors.Is(err, ErrReleaseRejected) {
		t.Fatalf("a swapped package got %v", err)
	}
	if _, err := os.Stat(bad); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a swapped package was left on disk")
	}
	if _, err := os.Stat(bad + ".part"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a partial download was left on disk")
	}
	entries, err := os.ReadDir(filepath.Dir(bad))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".part") {
			t.Fatalf("leftover partial download file %q", entry.Name())
		}
	}

	// VersionCode <= 0 must fail closed instead of accepting any historical signed manifest.
	for _, badVC := range []int64{0, -5} {
		badCfg := newTestConfig(t, s)
		badCfg.CodeSignKey = cfg.CodeSignKey
		badCfg.Platform = "windows"
		badCfg.VersionCode = badVC
		badClient := mustClient(t, badCfg)
		if _, err := badClient.VerifyRelease(offer(nil)); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("VersionCode=%d got %v, want ErrInvalidConfig", badVC, err)
		}
	}
}

func TestReleasesEnforceManifestV2FreshnessEpochAndHTTPS(t *testing.T) {
	s := newFakeServer(t)
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pkg := []byte("manifest v2 installer bytes")
	sum := sha256.Sum256(pkg)
	tlsDownloads := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(pkg)
	}))
	t.Cleanup(tlsDownloads.Close)

	nowMs := time.Now().UnixMilli()
	softwareID := newTestConfig(t, s).SoftwareID
	newClient := func(minEpoch int64) *Client {
		cfg := newTestConfig(t, s)
		cfg.SoftwareID = softwareID
		cfg.CodeSignKey = base64.StdEncoding.EncodeToString(public)
		cfg.Platform = "windows"
		cfg.VersionCode = 10
		cfg.MinManifestEpoch = minEpoch
		cfg.HTTPClient = tlsDownloads.Client()
		return mustClient(t, cfg)
	}

	makeV2Offer := func(change func(*codesign.Manifest)) *termv1.ReleaseOffer {
		t.Helper()
		m := &codesign.Manifest{
			Format: codesign.FormatV2, SoftwareID: softwareID, VersionID: "vr-0000-0002", VersionNumber: "2.0.0",
			VersionCode: 20, Platform: "windows", DownloadURL: tlsDownloads.URL + "/good.exe",
			SizeBytes: int64(len(pkg)), SHA256: hex.EncodeToString(sum[:]), MinVersionCode: 5,
			IssuedAt: nowMs - 60_000, ExpiresAt: nowMs + 3_600_000, MinEpoch: 5,
		}
		if change != nil {
			change(m)
		}
		raw, err := codesign.Encode(m)
		if err != nil {
			t.Fatal(err)
		}
		return &termv1.ReleaseOffer{LatestVersionId: "vr00000002", Manifest: raw, ManifestSig: codesign.Sign(private, raw), LatestTitle: "2.0"}
	}

	makeV1Offer := func() *termv1.ReleaseOffer {
		t.Helper()
		m := &codesign.Manifest{
			Format: codesign.Format, SoftwareID: softwareID, VersionID: "vr-0000-0002", VersionNumber: "1.1.0",
			VersionCode: 11, Platform: "windows", DownloadURL: "http://cdn.example.com/v1.exe",
			SizeBytes: int64(len(pkg)), SHA256: hex.EncodeToString(sum[:]),
		}
		raw, err := codesign.Encode(m)
		if err != nil {
			t.Fatal(err)
		}
		return &termv1.ReleaseOffer{LatestVersionId: "vr00000002", Manifest: raw, ManifestSig: codesign.Sign(private, raw)}
	}

	// Valid v2 verifies and downloads cleanly over HTTPS.
	c := newClient(5)
	rel, err := c.VerifyRelease(makeV2Offer(nil))
	if err != nil || rel.Manifest.Format != codesign.FormatV2 || rel.Manifest.MinEpoch != 5 {
		t.Fatalf("valid v2 offer got rel=%+v err=%v", rel, err)
	}
	dest := filepath.Join(t.TempDir(), "setup-v2.exe")
	if err := c.DownloadRelease(ctxFor(t), rel, dest); err != nil {
		t.Fatalf("download v2 over HTTPS: %v", err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, pkg) {
		t.Fatal("downloaded v2 package differs")
	}

	// Defense-in-depth: DownloadRelease rejects a v2 Release mutated to an http:// URL.
	tamperedRel := &Release{Manifest: &codesign.Manifest{
		Format: codesign.FormatV2, DownloadURL: "http://cdn.example.com/good.exe",
		SizeBytes: int64(len(pkg)), SHA256: hex.EncodeToString(sum[:]),
	}}
	if err := c.DownloadRelease(ctxFor(t), tamperedRel, filepath.Join(t.TempDir(), "bad.exe")); !errors.Is(err, ErrReleaseRejected) {
		t.Fatalf("http v2 download got %v, want ErrReleaseRejected", err)
	}

	// Cross-version signature (v1 prefix on v2 raw) must be rejected.
	crossOffer := makeV2Offer(nil)
	crossOffer.ManifestSig = codesign.SignFor(private, codesign.Format, crossOffer.Manifest)
	if _, err := c.VerifyRelease(crossOffer); !errors.Is(err, ErrReleaseRejected) {
		t.Fatalf("cross-version v1 sig on v2 manifest got %v", err)
	}

	// Expired v2 manifest must be rejected with ErrReleaseRejected + ErrManifestExpired.
	expiredOffer := makeV2Offer(func(m *codesign.Manifest) {
		m.IssuedAt = nowMs - 120_000
		m.ExpiresAt = nowMs - 1_000
	})
	if _, err := c.VerifyRelease(expiredOffer); !errors.Is(err, ErrReleaseRejected) || !errors.Is(err, codesign.ErrManifestExpired) {
		t.Fatalf("expired v2 offer got %v", err)
	}

	// Future-dated v2 manifest (> 24h ahead) must be rejected.
	futureOffer := makeV2Offer(func(m *codesign.Manifest) {
		m.IssuedAt = nowMs + codesign.MaxIssuedAtSkewMs + 60_000
		m.ExpiresAt = m.IssuedAt + 3_600_000
	})
	if _, err := c.VerifyRelease(futureOffer); !errors.Is(err, ErrReleaseRejected) || !errors.Is(err, codesign.ErrManifestExpired) {
		t.Fatalf("future v2 offer got %v", err)
	}

	// Rolled-back epoch on v2 must be rejected with ErrReleaseRejected + ErrManifestEpoch.
	oldEpochOffer := makeV2Offer(func(m *codesign.Manifest) { m.MinEpoch = 4 })
	if _, err := c.VerifyRelease(oldEpochOffer); !errors.Is(err, ErrReleaseRejected) || !errors.Is(err, codesign.ErrManifestEpoch) {
		t.Fatalf("old epoch v2 offer got %v", err)
	}

	// Legacy v1 is rejected when MinManifestEpoch > 0, and still accepted when MinManifestEpoch == 0.
	if _, err := c.VerifyRelease(makeV1Offer()); !errors.Is(err, ErrReleaseRejected) || !errors.Is(err, codesign.ErrManifestEpoch) {
		t.Fatalf("v1 offer with MinManifestEpoch=5 got %v", err)
	}
	cCompat := newClient(0)
	if _, err := cCompat.VerifyRelease(makeV1Offer()); err != nil {
		t.Fatalf("v1 offer with MinManifestEpoch=0 should pass, got %v", err)
	}

	// Negative MinManifestEpoch is rejected at client creation.
	negCfg := newTestConfig(t, s)
	negCfg.MinManifestEpoch = -1
	if _, err := New(negCfg); err == nil {
		t.Fatal("negative MinManifestEpoch should fail New(cfg)")
	}
}

func TestRejectPayloadURLValidation(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	c := mustClient(t, cfg)
	ctx := ctxFor(t)

	// Validate safe/unsafe URL rules directly with an https ServerURL as in production.
	const httpsServer = "https://lm.example.com"
	for _, bad := range []string{
		"javascript:alert(1)",
		"file:///C:/Windows/calc.exe",
		"http://evil.example.com/terms",
		"https://example.com/terms\r\nX-Inject: 1",
		"https://example.com/terms\x00x",
		"https://user@example.com/terms",
		"https://example.com\\evil/terms",
	} {
		if err := validateRejectURL(bad, httpsServer, "agreement_url", true); err == nil {
			t.Errorf("expected %q to be rejected under https ServerURL", bad)
		}
	}
	for _, okURL := range []string{
		"",
		"https://example.com/terms",
		"http://127.0.0.1:8080/terms",
		"http://localhost:8080/terms",
		"http://[::1]:8080/terms",
	} {
		if err := validateRejectURL(okURL, httpsServer, "agreement_url", true); err != nil {
			t.Errorf("expected %q to be accepted: %v", okURL, err)
		}
	}
	if err := validateRejectURL("", httpsServer, "redirect_uri", false); err == nil {
		t.Fatal("expected empty redirect_uri to be rejected")
	}

	// End-to-end through requestCode and SignInOAuth against fakeServer.
	s.refuse(termwire.KindFirstAuth, termv1.Status_STATUS_HUMAN_CHECK_FAILED, &termv1.RejectPayload{
		HumanId: "q1", AgreementUrl: "javascript:alert(1)",
	})
	if _, err := c.RequestSignUpCode(ctx, "u@example.com", HumanAnswer{}); err == nil || strings.Contains(err.Error(), "picture check") {
		t.Fatalf("unsafe human-check agreement_url was not rejected: %v", err)
	}

	s.refuse(termwire.KindFirstAuth, termv1.Status_STATUS_VERIFY_CODE_SENT, &termv1.RejectPayload{
		AgreementUrl: "file:///C:/Windows/calc.exe",
	})
	if _, err := c.RequestSignUpCode(ctx, "u@example.com", HumanAnswer{ID: "q1", Text: "right"}); err == nil {
		t.Fatal("unsafe verify-code agreement_url was not rejected")
	}

	s.refuse(termwire.KindFirstAuth, termv1.Status_STATUS_AUTH_PENDING, &termv1.RejectPayload{
		Issuer: ProviderWechat, AppId: "app-1", AuthTicket: "t-1", State: "s-1",
		RedirectUri: "javascript:alert(1)",
	})
	shown := false
	err := c.SignInOAuth(ctx, ProviderWechat, OAuthHandlers{
		Show: func(OAuthPrompt) { shown = true },
	}, SignInOptions{})
	if err == nil || shown {
		t.Fatalf("unsafe redirect_uri was not rejected: err=%v shown=%v", err, shown)
	}
}

func TestDownloadAndTermClientPostEnforceMemoryBounds(t *testing.T) {
	// Verify copyBounded stops cleanly at the configured limit without writing extra bytes.
	var small bytes.Buffer
	n, err := copyBounded(&small, bytes.NewReader([]byte("abcdef")), 4)
	if !errors.Is(err, ErrResponseTooLarge) || n != 4 || small.Len() != 4 {
		t.Fatalf("copyBounded over limit: n=%d len=%d err=%v", n, small.Len(), err)
	}

	// Verify Download enforces the 64 MiB cap on a streaming oversized response.
	bigServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := make([]byte, 32*1024)
		remaining := int64(maxDownloadBytes) + 1
		for remaining > 0 {
			n := int64(len(chunk))
			if remaining < n {
				n = remaining
			}
			if _, err := w.Write(chunk[:n]); err != nil {
				return
			}
			remaining -= n
		}
	}))
	t.Cleanup(bigServer.Close)
	s := newFakeServer(t)
	c := mustClient(t, newTestConfig(t, s))
	ctx := ctxFor(t)
	if err := c.SignInAccount(ctx, "big-dl", "pass", SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	resp, err := c.transfer(ctx, http.MethodGet, bigServer.URL+"/huge", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	written, err := copyBounded(io.Discard, resp.Body, maxDownloadBytes)
	if !errors.Is(err, ErrResponseTooLarge) || written != maxDownloadBytes {
		t.Fatalf("oversized download: written=%d err=%v", written, err)
	}

	// Verify termclient.Post rejects terminal frame responses larger than 4 MiB.
	hugeFrame := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := make([]byte, 64*1024)
		for range (4<<20)/(64*1024) + 1 {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	t.Cleanup(hugeFrame.Close)
	_, _, err = termclient.Post(ctx, hugeFrame.Client(), hugeFrame.URL, []byte("HLMX"))
	if !errors.Is(err, termclient.ErrResponseTooLarge) {
		t.Fatalf("oversized frame response got %v, want termclient.ErrResponseTooLarge", err)
	}
}

func TestFileStoreAtomicSaveAndDefaultDirIgnoresEnv(t *testing.T) {
	dir := t.TempDir()
	store := newFileStore(dir, "Hex-5d6e-7f80", "test-device")
	if err := store.Save([]byte("first-chain")); err != nil {
		t.Fatal(err)
	}
	if err := store.Save([]byte("second-chain")); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil || string(got) != "second-chain" {
		t.Fatalf("load got %q %v", string(got), err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp") {
			t.Fatalf("leftover temp file %q", entry.Name())
		}
	}

	if runtime.GOOS == "windows" {
		poison := filepath.Join(t.TempDir(), "poison-localappdata")
		t.Setenv("LOCALAPPDATA", poison)
		resolved, err := defaultDir("Hex-5d6e-7f80")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(resolved), strings.ToLower(poison)) {
			t.Fatalf("defaultDir trusted LOCALAPPDATA env override: %s", resolved)
		}
	}
}
