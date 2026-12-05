package kit

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrSharedFull is a memory backend holding as many live counters as it may; callers treat the
// count as over its limit.
var ErrSharedFull = errors.New("shared counters are full")

// sharedCounterPrefix starts the keys of counters kept in Redis.
const sharedCounterPrefix = SharedKeyPrefix + "n:"

// sharedCounterLimit bounds the counters a memory backend keeps.
const sharedCounterLimit = 200_000

// sharedIncrScript adds one and starts the window on the first hit, in one step, so two instances
// cannot both see a fresh key and leave it without an expiry.
var sharedIncrScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return n
`)

// memoryCounters are the counters of a memory backend.
//
// Concurrency: Safe for concurrent use.
type memoryCounters struct {
	mu      sync.Mutex
	entries map[string]memoryCounterEntry
}

type memoryCounterEntry struct {
	n       int64
	expires time.Time
}

func (c *memoryCounters) add(key string, by int64, ttl time.Duration, now time.Time) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]memoryCounterEntry{}
	}
	entry, ok := c.entries[key]
	if !ok || !now.Before(entry.expires) {
		if len(c.entries) >= sharedCounterLimit {
			for k, e := range c.entries {
				if !now.Before(e.expires) {
					delete(c.entries, k)
				}
			}
			if len(c.entries) >= sharedCounterLimit {
				return 0, ErrSharedFull
			}
		}
		entry = memoryCounterEntry{expires: now.Add(ttl)}
	}
	entry.n += by
	c.entries[key] = entry
	return entry.n, nil
}

func (c *memoryCounters) get(key string, now time.Time) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || !now.Before(entry.expires) {
		return 0
	}
	return entry.n
}

func (c *memoryCounters) del(key string) {
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

func (b *SharedBackend) counters() *memoryCounters {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.memCounters == nil {
		b.memCounters = &memoryCounters{}
	}
	return b.memCounters
}

// Incr adds one to key, whose window of ttl starts at its first hit, and returns the count.
func (b *SharedBackend) Incr(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	client, err := b.Client()
	if err != nil {
		return 0, err
	}
	if client == nil {
		return b.counters().add(key, 1, ttl, time.Now())
	}
	n, err := sharedIncrScript.Run(ctx, client, []string{sharedCounterPrefix + key}, ttl.Milliseconds()).Int64()
	if err = b.Report(err); err != nil {
		return 0, err
	}
	return n, nil
}

// Count returns how many hits key has in its current window.
func (b *SharedBackend) Count(ctx context.Context, key string) (int64, error) {
	client, err := b.Client()
	if err != nil {
		return 0, err
	}
	if client == nil {
		return b.counters().get(key, time.Now()), nil
	}
	n, err := client.Get(ctx, sharedCounterPrefix+key).Int64()
	if errors.Is(err, redis.Nil) {
		_ = b.Report(nil)
		return 0, nil
	}
	if err = b.Report(err); err != nil {
		return 0, err
	}
	return n, nil
}

// Forget drops key's count.
func (b *SharedBackend) Forget(ctx context.Context, key string) error {
	client, err := b.Client()
	if err != nil {
		return err
	}
	if client == nil {
		b.counters().del(key)
		return nil
	}
	return b.Report(client.Del(ctx, sharedCounterPrefix+key).Err())
}

// TTL returns how long key's window has left; zero when it has none.
func (b *SharedBackend) TTL(ctx context.Context, key string) (time.Duration, error) {
	client, err := b.Client()
	if err != nil {
		return 0, err
	}
	if client == nil {
		counters := b.counters()
		counters.mu.Lock()
		entry, ok := counters.entries[key]
		counters.mu.Unlock()
		if !ok {
			return 0, nil
		}
		if left := time.Until(entry.expires); left > 0 {
			return left, nil
		}
		return 0, nil
	}
	left, err := client.PTTL(ctx, sharedCounterPrefix+key).Result()
	if err = b.Report(err); err != nil {
		return 0, err
	}
	if left < 0 {
		return 0, nil
	}
	return left, nil
}
