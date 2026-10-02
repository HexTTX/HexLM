package storeguard

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Counter counts hits per key in fixed windows. A key names its window, so a count never
// outlives it.
type Counter interface {
	// Count returns how many hits key has.
	Count(ctx context.Context, key string) (int, error)
	// Add records a hit on key, which lives for ttl after its first hit, and returns the count.
	Add(ctx context.Context, key string, ttl time.Duration) (int, error)
}

// errCounterFull reports that the memory counter holds as many live keys as it may.
var errCounterFull = errors.New("store rate counter is full")

// redisCounter shares the counts between instances.
type redisCounter struct {
	client *redis.Client
}

func (c redisCounter) Count(ctx context.Context, key string) (int, error) {
	n, err := c.client.Get(ctx, key).Int()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	return n, err
}

func (c redisCounter) Add(ctx context.Context, key string, ttl time.Duration) (int, error) {
	n, err := c.client.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if n == 1 {
		if err := c.client.Expire(ctx, key, ttl).Err(); err != nil {
			return 0, err
		}
	}
	return int(n), nil
}

// memoryCounter keeps the counts of a single instance.
//
// Concurrency: Safe for concurrent use.
type memoryCounter struct {
	mu      sync.Mutex
	entries map[string]memoryCount
	max     int
	now     func() time.Time
}

type memoryCount struct {
	n       int
	expires time.Time
}

func newMemoryCounter(max int, now func() time.Time) *memoryCounter {
	return &memoryCounter{entries: map[string]memoryCount{}, max: max, now: now}
}

func (c *memoryCounter) Count(_ context.Context, key string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || !c.now().Before(entry.expires) {
		return 0, nil
	}
	return entry.n, nil
}

func (c *memoryCounter) Add(_ context.Context, key string, ttl time.Duration) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	entry, ok := c.entries[key]
	if !ok || !now.Before(entry.expires) {
		if len(c.entries) >= c.max {
			for k, e := range c.entries {
				if !now.Before(e.expires) {
					delete(c.entries, k)
				}
			}
			if len(c.entries) >= c.max {
				return 0, errCounterFull
			}
		}
		entry = memoryCount{expires: now.Add(ttl)}
	}
	entry.n++
	c.entries[key] = entry
	return entry.n, nil
}
