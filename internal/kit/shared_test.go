package kit

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func sharedRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1, DialTimeout: 200 * time.Millisecond})
	t.Cleanup(func() { _ = client.Close() })
	return server, client
}

func TestSharedBackendWithoutRedisKeepsEverythingInMemory(t *testing.T) {
	backend := NewSharedBackend(SharedOptions{InstanceID: "a"})
	t.Cleanup(backend.Close)
	client, err := backend.Client()
	require.NoError(t, err)
	require.Nil(t, client)
	require.Equal(t, SharedStatus{Backend: "memory", Shape: "single", Breaker: BreakerClosed, InstanceID: "a"}, backend.Status())

	ctx := context.Background()
	n, err := backend.Incr(ctx, "hits", time.Minute)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	n, err = backend.Count(ctx, "hits")
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
}

func TestMultiInstanceBreakerRefusesInsteadOfFallingBack(t *testing.T) {
	server, client := sharedRedis(t)
	var events atomic.Int32
	backend := NewSharedBackend(SharedOptions{
		Client: client, Shape: "multi", Threshold: 2, Wait: 10 * time.Millisecond, Probe: 20 * time.Millisecond,
		OnEvent: func(SharedEvent) { events.Add(1) },
	})
	t.Cleanup(backend.Close)
	cache := NewSharedCacheManager(backend)
	ctx := context.Background()
	require.NoError(t, cache.Set(ctx, "k", "v", time.Minute))
	require.EqualValues(t, 1, mustCount(t, backend, ctx), "counts live in Redis")

	server.Close()
	require.ErrorIs(t, cache.Set(ctx, "k", "v", time.Minute), ErrSharedUnavailable)
	require.ErrorIs(t, cache.Set(ctx, "k", "v", time.Minute), ErrSharedUnavailable)
	require.Equal(t, BreakerOpen, backend.Status().Breaker)
	// Long past W, a multi-instance server still refuses: per-instance state would split the limits.
	time.Sleep(100 * time.Millisecond)
	require.Equal(t, BreakerOpen, backend.Status().Breaker)
	_, err := backend.Incr(ctx, "hits", time.Minute)
	require.ErrorIs(t, err, ErrSharedUnavailable)
	limiter := newTokenBucketRateLimiter(10, 1, rateLimitKeyPrefix+"test")
	SetShared(backend)
	t.Cleanup(func() { SetShared(nil) })
	allowed, err := limiter.Allow(ctx, "ip")
	require.ErrorIs(t, err, ErrSharedUnavailable)
	require.False(t, allowed)

	require.NoError(t, server.Restart())
	require.Eventually(t, func() bool { return backend.Status().Breaker == BreakerClosed }, time.Second, 10*time.Millisecond)
	require.NoError(t, cache.Set(ctx, "k", "v", time.Minute))
	require.EqualValues(t, 2, events.Load(), "opened and recovered")
}

func mustCount(t *testing.T, backend *SharedBackend, ctx context.Context) int64 {
	t.Helper()
	n, err := backend.Incr(ctx, "hits", time.Minute)
	require.NoError(t, err)
	return n
}

func TestSingleServerFallsBackAfterWaitingAndStartsOverOnReturn(t *testing.T) {
	server, client := sharedRedis(t)
	var mu sync.Mutex
	var kinds []string
	backend := NewSharedBackend(SharedOptions{
		Client: client, Shape: "single", Threshold: 1, Wait: 30 * time.Millisecond, Probe: 10 * time.Millisecond,
		OnEvent: func(event SharedEvent) {
			mu.Lock()
			kinds = append(kinds, event.Kind)
			mu.Unlock()
		},
	})
	t.Cleanup(backend.Close)
	var switches atomic.Int32
	backend.OnSwitch(func() { switches.Add(1) })
	cache := NewSharedCacheManager(backend)
	ctx := context.Background()
	require.NoError(t, cache.Set(ctx, "before", "redis", time.Hour))

	server.Close()
	require.ErrorIs(t, cache.Set(ctx, "k", "v", time.Minute), ErrSharedUnavailable, "the first wait is unavailable, not memory")
	require.Eventually(t, func() bool { return backend.Status().Breaker == BreakerFallback }, time.Second, 5*time.Millisecond)
	require.Equal(t, "memory", backend.Status().Backend)
	require.NoError(t, cache.Set(ctx, "during", "memory", time.Hour))

	// Coming back drops what Redis held from before: it would undo what memory decided meanwhile.
	require.NoError(t, server.Restart())
	require.Eventually(t, func() bool { return backend.Status().Breaker == BreakerClosed }, time.Second, 5*time.Millisecond)
	var value string
	require.Error(t, cache.Get(ctx, "before", &value))
	require.Error(t, cache.Get(ctx, "during", &value))
	require.EqualValues(t, 2, switches.Load())
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []string{SharedEventOpened, SharedEventFallback, SharedEventRecovered}, kinds)
}

func TestARedisAnswerIsNotAnOutage(t *testing.T) {
	_, client := sharedRedis(t)
	backend := NewSharedBackend(SharedOptions{Client: client, Shape: "multi", Threshold: 1})
	t.Cleanup(backend.Close)
	cache := NewSharedCacheManager(backend)
	var value string
	for range 3 {
		require.True(t, IsCacheMiss(cache.Get(context.Background(), "missing", &value)))
	}
	require.Equal(t, BreakerClosed, backend.Status().Breaker, "a missing key is an answer")
}

func TestSharedCountersAreOneCountAcrossInstances(t *testing.T) {
	server, client := sharedRedis(t)
	first := NewSharedBackend(SharedOptions{Client: client, Shape: "multi"})
	second := NewSharedBackend(SharedOptions{Client: client, Shape: "multi"})
	t.Cleanup(first.Close)
	t.Cleanup(second.Close)
	ctx := context.Background()
	_, err := first.Incr(ctx, "hits", time.Minute)
	require.NoError(t, err)
	n, err := second.Incr(ctx, "hits", time.Minute)
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
	left, err := first.TTL(ctx, "hits")
	require.NoError(t, err)
	require.Positive(t, left)
	server.FastForward(2 * time.Minute)
	n, err = second.Count(ctx, "hits")
	require.NoError(t, err)
	require.Zero(t, n, "the window expires with its first hit")
}
