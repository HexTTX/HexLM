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
