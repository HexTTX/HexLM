package hexlm

import (
	"context"
	"crypto/rand"
	"errors"
	"math"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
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
	c.mu.Lock()
	off := c.verifiedOffsetMs
	c.mu.Unlock()
	if off < (59 * time.Minute).Milliseconds() {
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
	// A rolled-back clock: local time is behind the last persisted check.
	edit(func(r *chainRecord) { r.LocalMs = time.Now().Add(time.Minute).UnixMilli() })
	if grace, _ := c.Offline(ctx); grace.Allowed || !grace.RolledBack {
		t.Fatalf("a rolled-back clock passed: %+v", grace)
	}
	// A clock turned back behind the last contact (reset sticky state to test independently).
	edit(func(r *chainRecord) {
		r.RolledBack = false
		r.GraceMs = s.graceMs
		r.LocalMs = 0
		r.AnchorMs = time.Now().Add(time.Hour).UnixMilli()
	})
	if grace, _ := c.Offline(ctx); grace.Allowed || !grace.RolledBack {
		t.Fatalf("a turned-back clock passed: %+v", grace)
	}
	// A window used up (reset sticky state to test independently).
	edit(func(r *chainRecord) {
		r.RolledBack = false
		r.GraceMs = s.graceMs
		r.LocalMs = 0
		r.AnchorMs = time.Now().Add(-2 * time.Hour).UnixMilli()
	})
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

type flakyDog struct {
	d       *termclient.SoftDog
	fail    atomic.Bool
	corrupt atomic.Bool
}

func (d *flakyDog) KeyVer() string    { return d.d.KeyVer }
func (d *flakyDog) PublicKey() string { return d.d.PublicKey }
func (d *flakyDog) Sign(message []byte) ([]byte, error) {
	if d.fail.Load() {
		return nil, errors.New("dongle unplugged")
	}
	sig, err := d.d.Sign(message)
	if err != nil {
		return nil, err
	}
	if d.corrupt.Load() && len(sig) > 0 {
		bad := append([]byte(nil), sig...)
		bad[0] ^= 0xff
		return bad, nil
	}
	return sig, nil
}

func waitInitialFetch(t *testing.T, s *fakeServer) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, _, _, dailies, _ := s.counts(); dailies > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("initial message fetch never ran")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSessionTTLWatchdogExpiresOnFailingAndBlackholedHeartbeats(t *testing.T) {
	for _, mode := range []string{"http503", "blackhole"} {
		t.Run(mode, func(t *testing.T) {
			s := newFakeServer(t)
			s.heartbeatMs = 80
			s.sessionTtlMs = 260
			cfg := newTestConfig(t, s)
			ended := make(chan SessionEnd, 2)
			cfg.OnSessionEnd = func(e SessionEnd) { ended <- e }
			c := mustClient(t, cfg)
			if err := c.SignIn(context.Background(), account("ttl-user")); err != nil {
				t.Fatal(err)
			}
			waitInitialFetch(t, s)

			s.mu.Lock()
			if mode == "http503" {
				s.dropBeats = true
			} else {
				s.blockBeats = make(chan struct{})
				t.Cleanup(func() { close(s.blockBeats) })
			}
			s.mu.Unlock()

			select {
			case e := <-ended:
				if e.Status != termv1.Status_STATUS_SESSION_EXPIRED || e.SignInRequired {
					t.Fatalf("unexpected session end: %+v", e)
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("session did not expire at sessionTTL in %s mode", mode)
			}

			if _, err := fetchVar(t, c); !errors.Is(err, ErrNotSignedIn) {
				t.Fatalf("expected ErrNotSignedIn after TTL expiry, got %v", err)
			}
		})
	}
}

func TestNextFailsClosedWhenMonotonicTTLElapsed(t *testing.T) {
	s := newFakeServer(t)
	s.heartbeatMs = 60_000
	s.sessionTtlMs = 200
	cfg := newTestConfig(t, s)
	ended := make(chan SessionEnd, 1)
	cfg.OnSessionEnd = func(e SessionEnd) { ended <- e }
	c := mustClient(t, cfg)
	if err := c.SignIn(context.Background(), account("next-ttl")); err != nil {
		t.Fatal(err)
	}
	waitInitialFetch(t, s)
	// Backdate lastVerifiedMono past sessionTTL while heartbeats are still idle.
	c.mu.Lock()
	c.lastVerifiedMono = time.Now().Add(-time.Second)
	c.mu.Unlock()

	_, _, _, dailiesBefore, _ := s.counts()
	_, err := fetchVar(t, c)
	var refusal *StatusError
	if !errors.As(err, &refusal) || refusal.Status != termv1.Status_STATUS_SESSION_EXPIRED {
		t.Fatalf("expected STATUS_SESSION_EXPIRED, got %v", err)
	}
	_, _, _, dailiesAfter, _ := s.counts()
	if dailiesAfter != dailiesBefore {
		t.Fatalf("expired session still sent daily request: before=%d after=%d", dailiesBefore, dailiesAfter)
	}
	select {
	case e := <-ended:
		if e.Status != termv1.Status_STATUS_SESSION_EXPIRED {
			t.Fatalf("unexpected session end: %+v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("OnSessionEnd did not fire from next()")
	}
}

func TestWallClockRollbackDoesNotSuppressHeartbeats(t *testing.T) {
	s := newFakeServer(t)
	s.heartbeatMs = 60_000
	s.sessionTtlMs = 180_000
	cfg := newTestConfig(t, s)
	c := mustClient(t, cfg)
	ctx := context.Background()
	if err := c.SignIn(ctx, account("rollback-beat")); err != nil {
		t.Fatal(err)
	}

	// Simulate a wall clock rolled back behind the shared lastBeat timestamp.
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.setLastBeat(time.Now().Add(time.Hour).UnixMilli())
	unlock()

	c.beat(ctx)
	if _, _, beats, _, _ := s.counts(); beats != 1 {
		t.Fatalf("heartbeat was suppressed on wall-clock rollback: beats=%d", beats)
	}

	// Failed heartbeats must not advance shared lastBeat.
	s.mu.Lock()
	s.dropBeats = true
	s.mu.Unlock()
	st, unlock, err = c.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.setLastBeat(0)
	unlock()

	c.beat(ctx)
	st, unlock, err = c.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	lastAfterFail := st.lastBeat()
	unlock()
	if lastAfterFail != 0 {
		t.Fatalf("failed heartbeat mutated shared lastBeat to %d", lastAfterFail)
	}
}

func TestUnauthenticatedClockSkewDoesNotMutateVerifiedClockOrAnchor(t *testing.T) {
	s := newFakeServer(t)
	s.graceMs = uint64(time.Hour.Milliseconds())
	cfg := newTestConfig(t, s)
	dog, err := termclient.NewSoftDog(termcrypto.DogKeyEd25519)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Dog = testDog{dog}
	c := mustClient(t, cfg)
	ctx := context.Background()
	if err := c.SignInDog(ctx, SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	waitInitialFetch(t, s)
	// Flush the anchor from initial fetchMessages so chain.bin matches the client's current verified clock.
	_, unlock, err := c.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c.saveAnchorsLocked(true)
	unlock()

	beforeRec, err := loadChain(c.store)
	if err != nil || beforeRec == nil {
		t.Fatalf("loadChain before: %v", err)
	}
	c.mu.Lock()
	beforeOffset := c.verifiedOffsetMs
	beforeSrv := c.verifiedSrvTimeMs
	c.mu.Unlock()

	// Inject forged +24h SrvTime on two consecutive unauthenticated CLOCK_SKEW rejections so the
	// retry also fails without any verified server response.
	s.mu.Lock()
	s.clockSkew = 24 * time.Hour
	s.mu.Unlock()
	s.refuse(termwire.KindDaily, termv1.Status_STATUS_CLOCK_SKEW, nil)
	s.refuse(termwire.KindDaily, termv1.Status_STATUS_CLOCK_SKEW, nil)
	if _, err := fetchVar(t, c); statusOf(err) != termv1.Status_STATUS_CLOCK_SKEW {
		t.Fatalf("expected CLOCK_SKEW refusal, got %v", err)
	}

	c.mu.Lock()
	afterOffset := c.verifiedOffsetMs
	afterSrv := c.verifiedSrvTimeMs
	hasHint := c.hasSkewHint
	c.mu.Unlock()
	if afterOffset != beforeOffset || afterSrv != beforeSrv {
		t.Fatalf("unauthenticated CLOCK_SKEW mutated verified clock: offset %d->%d srv %d->%d",
			beforeOffset, afterOffset, beforeSrv, afterSrv)
	}
	if !hasHint {
		t.Fatal("expected temporary skew hint to be recorded for retries")
	}

	// Forcing anchor save must not persist the forged skew hint into chain.bin.
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	afterRec, err := loadChain(c.store)
	if err != nil || afterRec == nil {
		t.Fatalf("loadChain after: %v", err)
	}
	if afterRec.AnchorMs != beforeRec.AnchorMs || afterRec.OffsetMs != beforeRec.OffsetMs {
		t.Fatalf("forged CLOCK_SKEW polluted chain anchor: before=(%d,%d) after=(%d,%d)",
			beforeRec.AnchorMs, beforeRec.OffsetMs, afterRec.AnchorMs, afterRec.OffsetMs)
	}
}

func TestSaveAnchorsPreservesExactVerifiedServerTime(t *testing.T) {
	s := newFakeServer(t)
	s.graceMs = uint64(time.Hour.Milliseconds())
	cfg := newTestConfig(t, s)
	dog, err := termclient.NewSoftDog(termcrypto.DogKeyEd25519)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Dog = testDog{dog}
	c := mustClient(t, cfg)
	ctx := context.Background()
	if err := c.SignInDog(ctx, SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	waitInitialFetch(t, s)

	fixedSrv := time.Now().Add(5 * time.Second).UnixMilli()
	s.mu.Lock()
	s.fixedSrvTime = uint64(fixedSrv)
	s.mu.Unlock()
	if _, err := fetchVar(t, c); err != nil {
		t.Fatal(err)
	}
	// Let local wall clock move forward offline before forcing anchor persistence.
	time.Sleep(60 * time.Millisecond)
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_ = st
	c.saveAnchorsLocked(true)
	unlock()

	rec, err := loadChain(c.store)
	if err != nil || rec == nil {
		t.Fatalf("loadChain: %v", err)
	}
	if rec.AnchorMs != fixedSrv {
		t.Fatalf("saveAnchorsLocked synthesized anchor: got %d, want exact verified %d", rec.AnchorMs, fixedSrv)
	}

	// When verifiedSrvTimeMs == 0, saveAnchorsLocked must never overwrite record.AnchorMs.
	c.mu.Lock()
	c.verifiedSrvTimeMs = 0
	c.anchorDue = true
	c.mu.Unlock()
	st, unlock, err = c.lockArea(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_ = st
	c.saveAnchorsLocked(true)
	unlock()

	rec2, err := loadChain(c.store)
	if err != nil || rec2 == nil {
		t.Fatalf("loadChain after zero srvTime: %v", err)
	}
	if rec2.AnchorMs != fixedSrv {
		t.Fatalf("anchor overwritten with zero verifiedSrvTimeMs: got %d, want %d", rec2.AnchorMs, fixedSrv)
	}
}

func TestOfflineGraceHardening(t *testing.T) {
	s := newFakeServer(t)
	s.graceMs = uint64(time.Hour.Milliseconds())
	cfg := newTestConfig(t, s)
	soft, err := termclient.NewSoftDog(termcrypto.DogKeyEd25519)
	if err != nil {
		t.Fatal(err)
	}
	dog := &flakyDog{d: soft}
	cfg.Dog = dog
	c := mustClient(t, cfg)
	ctx := context.Background()
	if err := c.SignInDog(ctx, SignInOptions{}); err != nil {
		t.Fatal(err)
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

	// Same-millisecond check (now == LocalMs) must not false-trigger rollback.
	for range 5 {
		grace, err := c.Offline(ctx)
		if err != nil || !grace.Allowed || grace.RolledBack {
			t.Fatalf("same-ms Offline false rollback: grace=%+v err=%v", grace, err)
		}
	}

	// Unplugged dongle (Sign fails) must fail closed.
	dog.fail.Store(true)
	if grace, err := c.Offline(ctx); err != nil || grace.Allowed || grace.RolledBack {
		t.Fatalf("unplugged dog allowed offline: grace=%+v err=%v", grace, err)
	}
	dog.fail.Store(false)

	// Forged signature from dog must fail closed.
	dog.corrupt.Store(true)
	if grace, err := c.Offline(ctx); err != nil || grace.Allowed || grace.RolledBack {
		t.Fatalf("corrupt dog signature allowed offline: grace=%+v err=%v", grace, err)
	}
	dog.corrupt.Store(false)

	// Nil Dog on a separate client sharing the same hard_key store must fail closed.
	noDogCfg := cfg
	noDogCfg.Dog = nil
	if runtime.GOOS == "windows" {
		noDog := mustClient(t, noDogCfg)
		if grace, err := noDog.Offline(ctx); err != nil || grace.Allowed {
			t.Fatalf("nil dog allowed offline: grace=%+v err=%v", grace, err)
		}
		if err := noDog.Close(); err != nil {
			t.Fatal(err)
		}
	}

	// Non-hard_key kind must be rejected even if GraceMs > 0 in store.
	edit(func(r *chainRecord) { r.Kind = kindAccount })
	if grace, err := c.Offline(ctx); err != nil || grace.Allowed || grace.RolledBack {
		t.Fatalf("non-hard_key chain allowed offline: grace=%+v err=%v", grace, err)
	}
	edit(func(r *chainRecord) { r.Kind = kindHardKey })

	// Overflowing GraceMs must be rejected cleanly.
	for _, huge := range []uint64{math.MaxUint64, uint64(math.MaxInt64)} {
		edit(func(r *chainRecord) { r.GraceMs = huge })
		if grace, err := c.Offline(ctx); err != nil || grace.Allowed || grace.RolledBack {
			t.Fatalf("overflowing GraceMs=%d allowed offline: grace=%+v err=%v", huge, grace, err)
		}
	}
	edit(func(r *chainRecord) { r.GraceMs = s.graceMs })

	// Sticky rollback: once rolled back, advancing clock past LocalMs must NOT restore access.
	edit(func(r *chainRecord) { r.LocalMs = time.Now().Add(time.Minute).UnixMilli() })
	if grace, err := c.Offline(ctx); err != nil || grace.Allowed || !grace.RolledBack {
		t.Fatalf("rollback not detected: grace=%+v err=%v", grace, err)
	}
	persisted, err := loadChain(c.store)
	if err != nil || persisted == nil || !persisted.RolledBack || persisted.GraceMs != 0 {
		t.Fatalf("sticky rollback not persisted: %+v err=%v", persisted, err)
	}
	// Simulate user turning wall clock forward again (making LocalMs older than now).
	edit(func(r *chainRecord) { r.LocalMs = time.Now().Add(-time.Minute).UnixMilli() })
	if grace, err := c.Offline(ctx); err != nil || grace.Allowed || !grace.RolledBack {
		t.Fatalf("sticky rollback did not survive clock advance: grace=%+v err=%v", grace, err)
	}

	// Fresh online SignIn resets RolledBack and restores offline grace.
	if err := c.SignInDog(ctx, SignInOptions{}); err != nil {
		t.Fatal(err)
	}
	if grace, err := c.Offline(ctx); err != nil || !grace.Allowed || grace.RolledBack {
		t.Fatalf("fresh online SignIn did not reset sticky rollback: grace=%+v err=%v", grace, err)
	}

	// Reissue via Resume also resets sticky rollback once the client reconnects online.
	edit(func(r *chainRecord) { r.LocalMs = time.Now().Add(time.Minute).UnixMilli() })
	if grace, err := c.Offline(ctx); err != nil || grace.Allowed || !grace.RolledBack {
		t.Fatalf("second rollback not detected: grace=%+v err=%v", grace, err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	resumed := mustClient(t, cfg)
	if err := resumed.Resume(ctx); err != nil {
		t.Fatalf("Resume after rollback failed: %v", err)
	}
	if grace, err := resumed.Offline(ctx); err != nil || !grace.Allowed || grace.RolledBack {
		t.Fatalf("fresh online Reissue did not reset sticky rollback: grace=%+v err=%v", grace, err)
	}
}
