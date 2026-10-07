package termserver

import (
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func useSharedRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
	previous := kit.Shared()
	kit.SetShared(backend)
	t.Cleanup(func() { kit.SetShared(previous) })
	return server
}

func TestSourceGateAndStreaksAreSharedThroughRedis(t *testing.T) {
	server := useSharedRedis(t)
	now := time.Now()
	first, second := newSrcGate(), newSrcGate()
	first.fail("203.0.113.5", now, 3)
	second.fail("203.0.113.5", now, 3)
	if _, blocked := first.blocked("203.0.113.5", now); blocked {
		t.Fatal("blocked before the threshold")
	}
	first.fail("203.0.113.5", now, 3)
	until, blocked := second.blocked("203.0.113.5", now)
	if !blocked || until.Sub(now) > srcGateBlock || until.Sub(now) < srcGateBlock-time.Minute {
		t.Fatalf("the other instance does not see the block: %v %v", until, blocked)
	}
	server.FastForward(srcGateBlock + time.Second)
	if _, blocked := first.blocked("203.0.113.5", now); blocked {
		t.Fatal("the block outlived itself")
	}

	a, b := newFailStreaks(), newFailStreaks()
	if a.fail("s1", now, 3) || b.fail("s1", now, 3) {
		t.Fatal("judged before the threshold")
	}
	if !a.fail("s1", now, 3) {
		t.Fatal("a streak split across instances never reached the threshold")
	}
	b.fail("s1", now, 3)
	a.clear("s1")
	if b.fail("s1", now, 2) {
		t.Fatal("a cleared streak kept counting")
	}
}
