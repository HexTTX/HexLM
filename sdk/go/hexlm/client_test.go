package hexlm

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
)

// newTestConfig points a client at the fake server with its own line, so named objects never
// collide between tests.
func newTestConfig(t *testing.T, s *fakeServer) Config {
	t.Helper()
	return Config{
		ServerURL:   s.http.URL,
		SoftwareID:  "sw-" + rand.Text()[:12],
		VersionID:   "vr-0000-0001",
		VersionKey:  s.versionPK,
		StoreDir:    t.TempDir(),
		StartJitter: -1,
	}
}

func mustClient(t *testing.T, cfg Config) *Client {
	t.Helper()
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func account(name string) *termv1.IdentityPlain {
	return &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{Account: &termv1.AccountIdentity{UserName: name, UserPass: "secret"}}}
}

func fetchVar(t *testing.T, c *Client) (*termv1.DailyResult, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_VAR_FETCH,
		Body: &termv1.DailyPlain_VarFetch{VarFetch: &termv1.VarFetchReq{Keys: []string{"motd"}}}})
}

func TestSignInWorksUntilCloseAndResumeRebuilds(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	c := mustClient(t, cfg)
	if err := c.Resume(context.Background()); !errors.Is(err, ErrSignInRequired) {
		t.Fatalf("a fresh machine resumed: %v", err)
	}
	if err := c.SignIn(context.Background(), account("alice")); err != nil {
		t.Fatal(err)
	}
	if got := s.identities[0].GetAccount().DeviceId; got != c.DeviceID() || len(got) != 32 {
		t.Fatalf("device id %q, client has %q", got, c.DeviceID())
	}
	if _, err := fetchVar(t, c); err != nil {
		t.Fatal(err)
	}
	if c.Rights().GetFeatCodes()[0] != "pdf" {
		t.Fatal("the snapshot of the bootstrap was not kept")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, ends := s.counts(); ends != 1 {
		t.Fatalf("closing the last instance sent %d session ends", ends)
	}

	// The next start rebuilds the session from the stored chain, without a password.
	again := mustClient(t, cfg)
	if err := again.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := fetchVar(t, again); err != nil {
		t.Fatal(err)
	}
	if firstAuths, reissues, _, _, _ := s.counts(); firstAuths != 1 || reissues != 1 {
		t.Fatalf("first auths %d, reissues %d", firstAuths, reissues)
	}
	if again.Rights().GetFeatCodes()[0] != "pdf" {
		t.Fatal("the rebuilt session lost the snapshot")
	}
}

func TestDroppedSessionIsRebuiltOnce(t *testing.T) {
	s := newFakeServer(t)
	c := mustClient(t, newTestConfig(t, s))
	if err := c.SignIn(context.Background(), account("bob")); err != nil {
		t.Fatal(err)
	}
	s.dropSessions()
	if _, err := fetchVar(t, c); err != nil {
		t.Fatalf("a cache flush was not survived: %v", err)
	}
	if _, reissues, _, _, _ := s.counts(); reissues != 1 {
		t.Fatalf("reissues %d", reissues)
	}
}

func TestLostChainAsksTheHostToSignIn(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	var ends []SessionEnd
	var mu sync.Mutex
	cfg.OnSessionEnd = func(e SessionEnd) {
		mu.Lock()
		ends = append(ends, e)
		mu.Unlock()
	}
	c := mustClient(t, cfg)
	if err := c.SignIn(context.Background(), account("carol")); err != nil {
		t.Fatal(err)
	}
	s.dropSessions()
	s.forgetChains()
	if _, err := fetchVar(t, c); !errors.Is(err, ErrSignInRequired) {
		t.Fatalf("got %v", err)
	}
	mu.Lock()
	if len(ends) != 1 || !ends[0].SignInRequired || ends[0].Status != termv1.Status_STATUS_REISSUE_KEY_INVALID {
		t.Fatalf("session ends %+v", ends)
	}
	mu.Unlock()
	if _, err := fetchVar(t, c); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("a dead session still sent: %v", err)
	}
	if err := c.Resume(context.Background()); !errors.Is(err, ErrSignInRequired) {
		t.Fatalf("the dead chain was kept: %v", err)
	}
}

// testDog adapts the SDK's soft dog to the Dog interface.
type testDog struct{ d *termclient.SoftDog }

func (d testDog) KeyVer() string                      { return d.d.KeyVer }
func (d testDog) PublicKey() string                   { return d.d.PublicKey }
func (d testDog) Sign(message []byte) ([]byte, error) { return d.d.Sign(message) }

func TestHardKeySignsInAgainOnItsOwn(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	dog, err := termclient.NewSoftDog(termcrypto.DogKeyEd25519)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Dog = testDog{dog}
	c := mustClient(t, cfg)
	if err := c.SignIn(context.Background(), &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_HardKey{HardKey: &termv1.HardKeyIdentity{}}}); err != nil {
		t.Fatal(err)
	}
	hard := s.identities[0].GetHardKey()
	if hard.DogId != dog.PublicKey || len(hard.DogSig) != termcrypto.DogSignatureSize {
		t.Fatalf("dog identity %+v", hard)
	}
	s.dropSessions()
	s.forgetChains()
	if _, err := fetchVar(t, c); err != nil {
		t.Fatalf("a plugged-in dog did not sign in again: %v", err)
	}
	if firstAuths, _, _, _, _ := s.counts(); firstAuths != 2 {
		t.Fatalf("first auths %d", firstAuths)
	}
}

func TestMessagesAreShownOnceAndAcknowledged(t *testing.T) {
	s := newFakeServer(t)
	s.heartbeatMs = 100
	s.queue(&termv1.PendingMsg{MsgId: "m1", Content: "first", Priority: termv1.MsgPriority_MSG_PRIORITY_MANDATORY, RecordId: "r1"},
		&termv1.PendingMsg{MsgId: "m2", Content: "second"})
	cfg := newTestConfig(t, s)
	shown := make(chan Message, 10)
	cfg.OnMessage = func(m Message) { shown <- m }
	c := mustClient(t, cfg)
	if err := c.SignIn(context.Background(), account("dave")); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"m1", "m2"} {
		select {
		case m := <-shown:
			if m.ID != want {
				t.Fatalf("got %s, want %s", m.ID, want)
			}
			if m.ID == "m1" && (m.RecordID != "r1" || m.Priority != termv1.MsgPriority_MSG_PRIORITY_MANDATORY) {
				t.Fatalf("message fields lost: %+v", m)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s never shown", want)
		}
	}
	// Once heartbeats run, a message held again is found through the hint, acknowledged, and not
	// shown twice.
	for deadline := time.Now().Add(5 * time.Second); ; {
		if _, _, beats, _, _ := s.counts(); beats > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no heartbeat at a 100 ms pace")
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.queue(&termv1.PendingMsg{MsgId: "m1", Content: "first"})
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.mu.Lock()
		left, acked := len(s.messages), copyOf(s.acked)
		s.mu.Unlock()
		if left == 0 && count(acked, "m1") >= 2 && count(acked, "m2") == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("left %d, acked %v", left, acked)
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case m := <-shown:
		t.Fatalf("shown twice: %+v", m)
	default:
	}
}

func copyOf(in []string) []string { return append([]string(nil), in...) }

func count(in []string, v string) int {
	n := 0
	for _, x := range in {
		if x == v {
			n++
		}
	}
	return n
}

func TestRefusalsEndTheSessionOrWait(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	ended := make(chan SessionEnd, 1)
	cfg.OnSessionEnd = func(e SessionEnd) { ended <- e }
	c := mustClient(t, cfg)
	if err := c.SignIn(context.Background(), account("erin")); err != nil {
		t.Fatal(err)
	}

	// A short wait is waited out; the request then goes through.
	retry := uint64(time.Now().Add(200 * time.Millisecond).UnixMilli()) // #nosec G115 -- a current time
	s.refuse(termwire.KindDaily, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, &termv1.RejectPayload{RetryAfter: retry})
	if _, err := fetchVar(t, c); err != nil {
		t.Fatalf("a 200 ms wait was not waited out: %v", err)
	}
	// A long one comes back to the host with its time.
	long := uint64(time.Now().Add(time.Hour).UnixMilli()) // #nosec G115 -- a current time
	s.refuse(termwire.KindDaily, termv1.Status_STATUS_RATE_LIMITED, &termv1.RejectPayload{RetryAfter: long})
	_, err := fetchVar(t, c)
	var refusal *StatusError
	if !errors.As(err, &refusal) || refusal.Status != termv1.Status_STATUS_RATE_LIMITED || refusal.RetryAfter().IsZero() {
		t.Fatalf("got %v", err)
	}
	// A clock the server finds off is corrected once and the request sent again.
	s.mu.Lock()
	s.clockSkew = time.Hour
	s.mu.Unlock()
	s.refuse(termwire.KindDaily, termv1.Status_STATUS_CLOCK_SKEW, nil)
	if _, err := fetchVar(t, c); err != nil {
		t.Fatalf("clock skew was not corrected: %v", err)
	}
	if off := c.offsetMs.Load(); off < (59 * time.Minute).Milliseconds() {
		t.Fatalf("offset %d ms", off)
	}
	// A newer sign-in elsewhere ends the session here.
	s.refuse(termwire.KindDaily, termv1.Status_STATUS_SESSION_KICKED, nil)
	if _, err := fetchVar(t, c); !errors.As(err, &refusal) || refusal.Status != termv1.Status_STATUS_SESSION_KICKED {
		t.Fatalf("got %v", err)
	}
	select {
	case e := <-ended:
		if e.Status != termv1.Status_STATUS_SESSION_KICKED || e.SignInRequired {
			t.Fatalf("session end %+v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("the host never heard the session end")
	}
	if _, err := fetchVar(t, c); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("got %v", err)
	}
}

func TestInstancesShareOneSession(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	first := mustClient(t, cfg)
	second, err := New(cfg)
	if runtime.GOOS != "windows" {
		if !errors.Is(err, ErrAlreadyRunning) {
			t.Fatalf("a second instance opened the chain: %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	if err := first.SignIn(context.Background(), account("frank")); err != nil {
		t.Fatal(err)
	}
	if err := second.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for _, c := range []*Client{first, second} {
		for range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := fetchVar(t, c); err != nil {
					errs <- err
				}
			}()
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	firstAuths, reissues, _, dailies, _ := s.counts()
	if firstAuths != 1 || reissues != 0 || dailies < 40 {
		t.Fatalf("first auths %d, reissues %d, dailies %d", firstAuths, reissues, dailies)
	}
	s.mu.Lock()
	sessions := len(s.sessions)
	s.mu.Unlock()
	if sessions != 1 {
		t.Fatalf("%d sessions for one machine", sessions)
	}
	// Only the last instance to close ends the session.
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := fetchVar(t, second); err != nil {
		t.Fatalf("closing one instance broke the other: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, ends := s.counts(); ends != 1 {
		t.Fatalf("session ends %d", ends)
	}
}

func TestOfflineGraceFollowsTheThreeRules(t *testing.T) {
	s := newFakeServer(t)
	s.graceMs = uint64(time.Hour.Milliseconds())
	cfg := newTestConfig(t, s)
	dog, _ := termclient.NewSoftDog(termcrypto.DogKeyEd25519)
	cfg.Dog = testDog{dog}
	c := mustClient(t, cfg)
	ctx := context.Background()
	if err := c.SignIn(ctx, &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_HardKey{HardKey: &termv1.HardKeyIdentity{}}}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	grace, err := c.Offline(ctx)
	if err != nil || !grace.Allowed || time.Until(grace.Until) < 59*time.Minute {
		t.Fatalf("grace %+v %v", grace, err)
	}

	edit := func(change func(*chainRecord)) {
		t.Helper()
		record, err := loadChain(c.store)
		if err != nil || record == nil {
			t.Fatal(err)
		}
		change(record)
		if err := saveChain(c.store, record); err != nil {
			t.Fatal(err)
		}
	}
	// A frozen clock: the reading did not move past the last check.
	edit(func(r *chainRecord) { r.LocalMs = time.Now().Add(time.Minute).UnixMilli() })
	if grace, _ := c.Offline(ctx); grace.Allowed || !grace.RolledBack {
		t.Fatalf("a frozen clock passed: %+v", grace)
	}
	// A clock turned back behind the last contact.
	edit(func(r *chainRecord) {
		r.LocalMs = 0
		r.AnchorMs = time.Now().Add(time.Hour).UnixMilli()
	})
	if grace, _ := c.Offline(ctx); grace.Allowed || !grace.RolledBack {
		t.Fatalf("a turned-back clock passed: %+v", grace)
	}
	// A window used up.
	edit(func(r *chainRecord) { r.AnchorMs = time.Now().Add(-2 * time.Hour).UnixMilli() })
	if grace, _ := c.Offline(ctx); grace.Allowed || grace.RolledBack {
		t.Fatalf("an expired window passed: %+v", grace)
	}

	// An account gets no window at all.
	s.graceMs = 0
	plain := mustClient(t, newTestConfig(t, s))
	if err := plain.SignIn(ctx, account("gina")); err != nil {
		t.Fatal(err)
	}
	if grace, _ := plain.Offline(ctx); grace.Allowed || !grace.Until.IsZero() {
		t.Fatalf("an account may work offline: %+v", grace)
	}
}

func TestDefaultHTTPTransportEnablesHTTP2AndKeepAlive(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	cfg.HTTPClient = nil
	c := mustClient(t, cfg)
	tr, ok := c.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", c.http.Transport)
	}
	if !tr.ForceAttemptHTTP2 {
		t.Fatal("default transport must enable HTTP/2")
	}
	if tr.IdleConnTimeout < 180*time.Second {
		t.Fatalf("idle conn timeout %s is below 180s heartbeat alignment target", tr.IdleConnTimeout)
	}
}

func TestBootstrapRetriesAdmissionFullWithSkewedClock(t *testing.T) {
	s := newFakeServer(t)
	s.mu.Lock()
	s.clockSkew = time.Hour
	s.mu.Unlock()

	cfg := newTestConfig(t, s)
	c := mustClient(t, cfg)
	serverNow := time.Now().Add(time.Hour)
	retryAt := uint64(serverNow.Add(20 * time.Millisecond).UnixMilli()) // #nosec G115 -- current time
	s.refuse(termwire.KindFirstAuth, termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, &termv1.RejectPayload{RetryAfter: retryAt})
	if err := c.SignIn(context.Background(), account("admit-user")); err != nil {
		t.Fatalf("first auth should retry admission full: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	c2 := mustClient(t, cfg)
	retryAt2 := uint64(time.Now().Add(time.Hour + 20*time.Millisecond).UnixMilli()) // #nosec G115 -- current time
	s.refuse(termwire.KindReissue, termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, &termv1.RejectPayload{RetryAfter: retryAt2})
	if err := c2.Resume(context.Background()); err != nil {
		t.Fatalf("reissue should retry admission full: %v", err)
	}
}

func TestConcurrentDoRotationSignOutAndCloseAreRaceFree(t *testing.T) {
	s := newFakeServer(t)
	cfg := newTestConfig(t, s)
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SignIn(context.Background(), account("race-user")); err != nil {
		_ = c.Close()
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_, _ = c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_VAR_FETCH,
					Body: &termv1.DailyPlain_VarFetch{VarFetch: &termv1.VarFetchReq{Keys: []string{"motd"}}}})
				cancel()
			}
		}()
	}

	// Trigger multiple session rebuilds while concurrent Do calls are signing and sending.
	for range 4 {
		time.Sleep(15 * time.Millisecond)
		s.dropSessions()
	}
	time.Sleep(25 * time.Millisecond)

	// Concurrently close, sign out, and check offline while Do workers are still running.
	var closeWG sync.WaitGroup
	for range 3 {
		closeWG.Add(1)
		go func() {
			defer closeWG.Done()
			_ = c.Close()
		}()
	}
	closeWG.Add(2)
	go func() {
		defer closeWG.Done()
		_ = c.SignOut(context.Background())
	}()
	go func() {
		defer closeWG.Done()
		_, _ = c.Offline(context.Background())
	}()

	close(stop)
	closeWG.Wait()
	wg.Wait()

	if err := c.SignOut(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("SignOut after Close: got %v, want ErrClosed", err)
	}
	if _, err := c.Offline(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Offline after Close: got %v, want ErrClosed", err)
	}
}
