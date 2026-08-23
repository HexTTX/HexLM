/******************************************************************************
 *  File: internal/kit/rate_limiter_memory_test.go
 *  Description: Unit tests for rate_limiter_memory module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-14
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDeriveRateLimiterMemoryEntriesUsesDetectedMemoryOrOverride(t *testing.T) {
	require.Equal(t, 8192, deriveRateLimiterMemoryEntries(1<<30, 0))
	require.Equal(t, 32768, deriveRateLimiterMemoryEntries(4<<30, 0))
	require.Equal(t, 12345, deriveRateLimiterMemoryEntries(1<<30, 12345))
}

func TestTokenBucketStoreSharesCapacityAcrossLimiterRules(t *testing.T) {
	store := newTokenBucketStore(rateLimiterMemorySettings{MaxEntries: 2, EntryTTL: time.Minute, Shards: 2}, false)
	first := newTokenBucketLimiterWithStore(1, 1, MaxBuckets, store)
	second := newTokenBucketLimiterWithStore(1, 1, MaxBuckets, store)

	allowed, err := first.Allow(context.Background(), "ip:198.51.100.1")
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = second.Allow(context.Background(), "ip:198.51.100.2")
	require.NoError(t, err)
	require.True(t, allowed)

	allowed, err = first.Allow(context.Background(), "ip:198.51.100.3")
	require.NoError(t, err)
	require.False(t, allowed, "a new IP must fail closed when the shared state budget is full")
	require.Equal(t, int64(2), store.entryCount.Load())
}

func TestTokenBucketStoreCleanupReleasesSharedCapacity(t *testing.T) {
	store := newTokenBucketStore(rateLimiterMemorySettings{MaxEntries: 1, EntryTTL: time.Minute, Shards: 1}, false)
	limiter := newTokenBucketLimiterWithStore(1, 1, MaxBuckets, store)

	allowed, err := limiter.Allow(context.Background(), "ip:198.51.100.4")
	require.NoError(t, err)
	require.True(t, allowed)

	store.shards[0].mu.Lock()
	for _, bucket := range store.shards[0].buckets {
		bucket.lastUsed.Store(time.Now().Add(-2 * time.Minute).UnixNano())
	}
	store.shards[0].mu.Unlock()
	store.cleanupShard(0, time.Now())

	allowed, err = limiter.Allow(context.Background(), "ip:198.51.100.5")
	require.NoError(t, err)
	require.True(t, allowed, "expired entries must return capacity to the shared store")
}

func TestTokenBucketStoreCleanupShardHandlesWrappedCounter(t *testing.T) {
	store := newTokenBucketStore(rateLimiterMemorySettings{MaxEntries: 1, EntryTTL: time.Minute, Shards: 2}, false)
	require.NotPanics(t, func() {
		store.cleanupShard(uint64(math.MaxUint64), time.Now())
	})
}

func TestRequiredRedisRateLimiterDoesNotUseMemoryFallback(t *testing.T) {
	oldClient := getRateLimiterRedisClient()
	oldRequired := isRateLimiterRedisRequired()
	t.Cleanup(func() {
		SetRateLimiterRedisClient(oldClient, oldClient != nil, oldRequired)
	})

	SetRateLimiterRedisClient(nil, false, true)
	limiter := newTokenBucketRateLimiter(1, 1, "ratelimit:test:required")
	allowed, err := limiter.Allow(context.Background(), "ip:198.51.100.25")
	require.Error(t, err)
	require.False(t, allowed)
}
