package termsession

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// redisPair is two stores on one Redis, as two instances would have.
func redisPair(t *testing.T) (*miniredis.Miniredis, *RedisStore, *RedisStore) {
	t.Helper()
	kittest.InstallServerSecrets()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1, DialTimeout: 200 * time.Millisecond})
	t.Cleanup(func() { _ = client.Close() })
	first := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi", Threshold: 1, Probe: 10 * time.Millisecond})
	second := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi", Threshold: 1, Probe: 10 * time.Millisecond})
	t.Cleanup(first.Close)
	t.Cleanup(second.Close)
	return server, NewRedisStore(first), NewRedisStore(second)
}

func requireEndedIn(t *testing.T, store Store, id string, now time.Time, reason EndReason) {
	t.Helper()
	_, err := store.Get(id, now)
	var ended *EndedError
	if !errors.As(err, &ended) || ended.Reason != reason {
		t.Fatalf("session %s: got %v, want ended %s", id, err, reason)
	}
}

func TestRedisSessionsAreSeenByEveryInstance(t *testing.T) {
	server, a, b := redisPair(t)
	if _, err := a.Create(testSession("s1", "u1", "c1", t0), 0, t0); err != nil {
		t.Fatal(err)
	}
	got, err := b.Get("s1", t0.Add(time.Minute))
	if err != nil || string(got.SignKey) != "sign-key" || string(got.SessionKey) != "session-key" {
		t.Fatalf("the other instance read %+v %v", got, err)
	}
	if strings.Contains(server.Dump(), "session-key") {
		t.Fatal("session keys are kept in the clear")
	}
	touched, err := b.Touch("s1", t0.Add(5*time.Minute), 6*time.Minute)
	if err != nil || !touched.ExpiresAt.Equal(t0.Add(11*time.Minute)) {
		t.Fatalf("touch: %+v %v", touched, err)
	}
	if capped, _ := a.Touch("s1", t0.Add(10*time.Minute), 2*time.Hour); !capped.ExpiresAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("a heartbeat pushed past the hard expiry: %v", capped.ExpiresAt)
	}
	if _, err := a.Get("s1", t0.Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("at the hard expiry: %v", err)
	}
	if _, err := a.Create(testSession("s1", "u1", "c2", t0), 0, t0); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate: %v", err)
	}
}

func TestRedisChainReplacementAndQuotaKicks(t *testing.T) {
	_, a, b := redisPair(t)
	if _, err := a.Create(testSession("old", "u1", "c1", t0), 0, t0); err != nil {
		t.Fatal(err)
	}
	displaced, err := b.Create(testSession("new", "u1", "c1", t0.Add(time.Minute)), 0, t0.Add(time.Minute))
	if err != nil || len(displaced) != 1 || displaced[0].SessionID != "old" {
		t.Fatalf("displaced %+v %v", displaced, err)
	}
	if _, err := a.Get("old", t0.Add(2*time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a rebuilt session reads as gone: %v", err)
	}

	for i, id := range []string{"q1", "q2"} {
		created := t0.Add(time.Duration(i) * time.Minute)
		if _, err := a.Create(testSession(id, "u2", "cq"+id, created), 2, created); err != nil {
			t.Fatal(err)
		}
	}
	displaced, err = b.Create(testSession("q3", "u2", "cq3", t0.Add(2*time.Minute)), 2, t0.Add(2*time.Minute))
	if err != nil || len(displaced) != 1 || displaced[0].SessionID != "q1" {
		t.Fatalf("kicked %+v %v", displaced, err)
	}
	requireEndedIn(t, a, "q1", t0.Add(3*time.Minute), EndKicked)
}

func TestRedisSeatsHoldAcrossInstances(t *testing.T) {
	_, a, b := redisPair(t)
	if _, err := a.CreateSeated(seated("s1", "c1", t0), 2, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateSeated(seated("s2", "c2", t0), 2, t0); err != nil {
		t.Fatal(err)
	}
	// Two machines racing for the last seat on two instances: one gets it.
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i, store := range []*RedisStore{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.CreateSeated(seated("race"+string(rune('a'+i)), "cr"+string(rune('a'+i)), t0), 3, t0)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	full := 0
	for err := range results {
		if errors.Is(err, ErrSeatPoolFull) {
			full++
		}
	}
	if full != 1 {
		t.Fatalf("%d of the two racing machines were refused, want one", full)
	}
	if n := a.End(Match{OrganizationID: "org-1"}, EndSeatRevoked, t0.Add(time.Minute)); n != 3 {
		t.Fatalf("ending the organization ended %d", n)
	}
}

func TestRedisPerUserSeatedSessionsCapConcurrentSessionsPerSeat(t *testing.T) {
	_, a, b := redisPair(t)
	if _, err := a.CreateSeated(perUserSeated("s1", "u1", "c1", t0), 1, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateSeated(perUserSeated("s2", "u1", "c2", t0.Add(time.Minute)), 1, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Another member finds the single seat full and kicks nobody.
	if _, err := b.CreateSeated(perUserSeated("b1", "u2", "cb1", t0.Add(time.Minute)), 1, t0.Add(time.Minute)); !errors.Is(err, ErrSeatPoolFull) {
		t.Fatalf("second member: got %v, want ErrSeatPoolFull", err)
	}
	if _, err := a.Get("s1", t0.Add(time.Minute)); err != nil {
		t.Fatalf("failed seat admission touched s1: %v", err)
	}

	// A third concurrent device for the same member kicks the oldest session across instances.
	displaced, err := a.CreateSeated(perUserSeated("s3", "u1", "c3", t0.Add(2*time.Minute)), 1, t0.Add(2*time.Minute))
	if err != nil || len(displaced) != 1 || displaced[0].SessionID != "s1" {
		t.Fatalf("third device: displaced %+v, err %v", displaced, err)
	}
	requireEndedIn(t, b, "s1", t0.Add(3*time.Minute), EndKicked)
	if _, err := b.Get("s2", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("s2 should stay live: %v", err)
	}
	if _, err := a.Get("s3", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("s3 should stay live: %v", err)
	}

	// Rebuilding an existing chain replaces it cleanly without kicking the sibling device.
	displaced, err = b.CreateSeated(perUserSeated("s2b", "u1", "c2", t0.Add(3*time.Minute)), 1, t0.Add(3*time.Minute))
	if err != nil || len(displaced) != 1 || displaced[0].SessionID != "s2" {
		t.Fatalf("rebuild: displaced %+v, err %v", displaced, err)
	}
	if _, err := a.Get("s2", t0.Add(3*time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("replaced chain session must be gone, not kicked: %v", err)
	}
	if _, err := b.Get("s3", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("rebuild kicked sibling session s3: %v", err)
	}

	// Another seat opens for a second member without disturbing the first.
	if _, err := a.CreateSeated(perUserSeated("b1", "u2", "cb1", t0.Add(3*time.Minute)), 2, t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("second member with free seat: %v", err)
	}
	if got := len(b.List(Match{OrganizationID: "org-1"}, t0.Add(3*time.Minute))); got != 3 {
		t.Fatalf("live org sessions = %d, want 3", got)
	}
}

func TestRedisEndListFlagsAndSequence(t *testing.T) {
	_, a, b := redisPair(t)
	for _, s := range []Session{testSession("s1", "u1", "c1", t0), testSession("s2", "u1", "c2", t0)} {
		if _, err := a.Create(s, 0, t0); err != nil {
			t.Fatal(err)
		}
	}
	s3 := testSession("s3", "u3", "c3", t0)
	s3.AppID, s3.VersionID = "line-2", "v2"
	if _, err := a.Create(s3, 0, t0); err != nil {
		t.Fatal(err)
	}
	if n := len(b.List(Match{}, t0)); n != 3 {
		t.Fatalf("list all: %d", n)
	}
	if n := len(b.List(Match{AppIDs: []string{}}, t0)); n != 0 {
		t.Fatalf("an empty line list matched %d", n)
	}
	if n := len(b.List(Match{AppIDs: []string{"line-1"}}, t0)); n != 2 {
		t.Fatalf("list line-1: %d", n)
	}
	if n := b.SetThrottled("line-1", "u1", true); n != 2 {
		t.Fatalf("throttled %d", n)
	}
	if got, _ := a.Get("s1", t0); !got.Throttled {
		t.Fatal("the throttle flag set on one instance is not seen on the other")
	}

	if seq, err := a.NextSeq("s1"); err != nil || seq != 1 {
		t.Fatalf("first seq %d %v", seq, err)
	}
	if seq, err := b.NextSeq("s1"); err != nil || seq != 2 {
		t.Fatalf("sequence numbers are shared: %d %v", seq, err)
	}
	if _, err := a.NextSeq("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	_ = termcrypto.SeqLimit

	if n := b.End(Match{VersionID: "v2"}, EndRevoked, t0); n != 1 {
		t.Fatalf("end by version: %d", n)
	}
	_, err := a.Get("s3", t0.Add(time.Minute))
	var ended *EndedError
	if !errors.As(err, &ended) || ended.Reason != EndRevoked || ended.AppID != "line-2" || ended.VersionID != "v2" {
		t.Fatalf("ended: %v", err)
	}
	if !a.EndOne("s1", EndKicked, t0) || b.EndOne("s1", EndKicked, t0) {
		t.Fatal("EndOne must end a live session once across instances")
	}
	if n := a.Remove(Match{EndUserID: "u1"}); n != 1 {
		t.Fatalf("remove: %d", n)
	}
	if _, err := b.Get("s2", t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed session leaves a trace: %v", err)
	}
}

func TestRedisEndsKeepTheirRetryTimeAndSessionsTheirRightsDigest(t *testing.T) {
	_, a, b := redisPair(t)
	requireRetryAndRights(t, a, b)
}

func TestRedisSweepClearsTheIndexesOfExpiredSessions(t *testing.T) {
	server, a, _ := redisPair(t)
	now := time.Now()
	short := testSession("s1", "u1", "c1", now)
	short.ExpiresAt, short.HardExpiresAt = now.Add(time.Minute), now.Add(time.Minute)
	if _, err := a.Create(short, 0, now); err != nil {
		t.Fatal(err)
	}
	server.FastForward(2 * time.Minute)
	if n := a.Sweep(now.Add(2 * time.Minute)); n != 1 {
		t.Fatalf("swept %d", n)
	}
	for _, key := range []string{"all", "u:u1", "a:line-1"} {
		if members, _ := server.SMembers(redisSessionPrefix + key); len(members) != 0 {
			t.Fatalf("%s still names %v", key, members)
		}
	}
}

func TestRedisEndsDuringAnOutageAreReplayed(t *testing.T) {
	server, a, b := redisPair(t)
	if _, err := a.Create(testSession("s1", "u1", "c1", time.Now()), 0, time.Now()); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if _, err := b.Get("s1", time.Now()); !errors.Is(err, kit.ErrSharedUnavailable) {
		t.Fatalf("a session read while Redis is down: %v", err)
	}
	if b.EndOne("s1", EndHeld, time.Now()) {
		t.Fatal("an end reported done while Redis is down")
	}
	if err := server.Restart(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := a.Get("s1", time.Now()); err != nil {
			requireEndedIn(t, a, "s1", time.Now(), EndHeld)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the hold decided during the outage was lost")
}

func TestRedisQueuesChangesBeforeBreakerOpensAndRequeuesFailedReplay(t *testing.T) {
	kittest.InstallServerSecrets()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1, DialTimeout: 200 * time.Millisecond})
	t.Cleanup(func() { _ = client.Close() })
	// Threshold > 1 mirrors production: the first Redis error occurs while the breaker is still closed.
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi", Threshold: 3, Probe: 10 * time.Millisecond})
	t.Cleanup(backend.Close)
	store := NewRedisStore(backend)

	now := time.Now()
	for _, s := range []Session{
		testSession("s1", "u1", "c1", now),
		testSession("s2", "u2", "c2", now),
		testSession("s3", "u3", "c3", now),
		testSession("s4", "u4", "c4", now),
	} {
		if _, err := store.Create(s, 0, now); err != nil {
			t.Fatal(err)
		}
	}

	server.Close()
	// EndOne fails before the breaker opens; it must be queued instead of dropped.
	if store.EndOne("s1", EndHeld, now) {
		t.Fatal("EndOne succeeded while Redis was down")
	}
	if backend.Status().Breaker != kit.BreakerClosed {
		t.Fatalf("expected breaker closed after first failure, got %s", backend.Status().Breaker)
	}
	// Additional operations trip the breaker and are queued in order too.
	_ = store.EndWithRetry(Match{EndUserID: "u2"}, EndKicked, time.Time{}, now)
	_ = store.Remove(Match{EndUserID: "u3"})
	_ = store.SetHint("line-1", "u4", true)

	if err := server.Restart(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, err1 := store.Get("s1", time.Now())
		_, err2 := store.Get("s2", time.Now())
		_, err3 := store.Get("s3", time.Now())
		s4, err4 := store.Get("s4", time.Now())
		if err1 != nil && err2 != nil && errors.Is(err3, ErrNotFound) && err4 == nil && s4.Hint {
			requireEndedIn(t, store, "s1", time.Now(), EndHeld)
			requireEndedIn(t, store, "s2", time.Now(), EndKicked)
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	requireEndedIn(t, store, "s1", time.Now(), EndHeld)
	requireEndedIn(t, store, "s2", time.Now(), EndKicked)
	if _, err := store.Get("s3", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("queued Remove was not replayed: %v", err)
	}
	if s4, err := store.Get("s4", time.Now()); err != nil || !s4.Hint {
		t.Fatalf("queued SetHint was not replayed: %+v %v", s4, err)
	}

	// Simulate a replay where the second queued change encounters ErrSharedUnavailable:
	// both the failed change and any remaining changes must be preserved for the next replay.
	var applied []string
	failOnce := true
	store.later(func(*redis.Client) error {
		applied = append(applied, "first")
		return nil
	})
	store.later(func(*redis.Client) error {
		if failOnce {
			failOnce = false
			return kit.ErrSharedUnavailable
		}
		applied = append(applied, "second")
		return nil
	})
	store.later(func(*redis.Client) error {
		applied = append(applied, "third")
		return nil
	})

	store.replay()
	if strings.Join(applied, ",") != "first" {
		t.Fatalf("after interrupted replay got %v, want [first]", applied)
	}
	store.replay()
	if strings.Join(applied, ",") != "first,second,third" {
		t.Fatalf("after second replay got %v, want [first second third]", applied)
	}
}
