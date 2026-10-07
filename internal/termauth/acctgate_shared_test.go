package termauth

import (
	"testing"
	"time"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestAccountBackoffIsSharedThroughRedis(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
	previousShared, previousCache := kit.Shared(), kit.GlobalCacheManager()
	kit.SetShared(backend)
	kit.SetGlobalCacheManager(kit.NewSharedCacheManager(backend))
	t.Cleanup(func() {
		kit.SetShared(previousShared)
		kit.SetGlobalCacheManager(previousCache)
	})

	backoff := config.PasswordBackoff{Window: 15 * time.Minute, SourceThreshold: 2, AccountThreshold: 5, Base: 30 * time.Second, Max: 15 * time.Minute}
	first, second := newAcctGate(backoff), newAcctGate(backoff)
	now := time.Now()
	first.fail("line", "name:alice", "203.0.113.5", now)
	second.fail("line", "name:alice", "203.0.113.5", now)
	until, waiting := first.wait("line", "name:alice", "203.0.113.5", now)
	if !waiting || until.Sub(now) < 29*time.Second || until.Sub(now) > 31*time.Second {
		t.Fatalf("failures counted on two instances did not add up: %v %v", until, waiting)
	}
	if _, waiting := second.wait("line", "name:alice", "198.51.100.1", now); waiting {
		t.Fatal("another source was held back before the account threshold")
	}
	second.pass("line", "name:alice", "203.0.113.5")
	if _, waiting := first.wait("line", "name:alice", "203.0.113.5", now); waiting {
		t.Fatal("a right password on one instance did not clear the source count on the other")
	}
}
