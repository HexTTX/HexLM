package kit

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// Everything instances share (cache, rate buckets, sessions, gates) goes through one backend: Redis
// when it is configured, process memory otherwise, with one circuit breaker in front of Redis
// (CircuitBreak). A multi-instance server never falls back to memory: while Redis is gone, whatever
// needs shared state is refused. A single server waits W for Redis, then starts over on a fresh
// memory backend, and starts over again on Redis when it comes back, dropping what Redis held.

// ErrSharedUnavailable is shared state that cannot be read or written right now.
var ErrSharedUnavailable = errors.New("shared state is temporarily unavailable")

// SharedKeyPrefix starts every key this server keeps in Redis, so switching back can drop them all.
const SharedKeyPrefix = "hexlm:"

// Breaker states.
const (
	BreakerClosed   = "closed"
	BreakerOpen     = "open"
	BreakerFallback = "fallback"
)

// SharedStatus is how shared state stands, for the system status page.
type SharedStatus struct {
	Backend    string    `json:"backend"`
	Shape      string    `json:"shape"`
	Breaker    string    `json:"breaker"`
	Since      time.Time `json:"breaker_since"`
	InstanceID string    `json:"instance_id"`
}

// SharedEvent is a change of the breaker: opened, fell back to memory, or recovered.
type SharedEvent struct {
	Kind  string
	Shape string
	Err   error
}

// Shared event kinds.
const (
	SharedEventOpened    = "opened"
	SharedEventFallback  = "fallback"
	SharedEventRecovered = "recovered"
)

// SharedOptions configure a backend.
type SharedOptions struct {
	// Client is Redis; nil keeps everything in memory.
	Client     *redis.Client
	Shape      string
	Threshold  int
	Wait       time.Duration
	Probe      time.Duration
	InstanceID string
	// OnEvent hears breaker changes, to raise CircuitBreakTrip.
	OnEvent func(SharedEvent)
}

// SharedBackend chooses between Redis and memory for shared state.
//
// Concurrency: Safe for concurrent use.
type SharedBackend struct {
	opts SharedOptions

	mu       sync.Mutex
	state    string
	since    time.Time
	failures int
	epoch    uint64
	memory   *MemoryCache
	// memCounters are the counters of the memory backend, started over with it.
	memCounters *memoryCounters
	probing     bool
	closed      bool
	stop        chan struct{}
	stopOnce    sync.Once
	// listeners hear every switch between Redis and memory, to drop what they keep in memory.
	listeners []func()
	// recovered hear the breaker closing again, to replay what waited for Redis.
	recovered []func()
}

// NewSharedBackend builds a backend. With Redis it starts closed; a caller that found Redis down at
// start opens it with Fail.
func NewSharedBackend(opts SharedOptions) *SharedBackend {
	if opts.Threshold <= 0 {
		opts.Threshold = 5
	}
	if opts.Wait <= 0 {
		opts.Wait = 30 * time.Second
	}
	if opts.Probe <= 0 {
		opts.Probe = 5 * time.Second
	}
	if opts.Shape == "" {
		opts.Shape = "single"
		if opts.Client != nil {
			opts.Shape = "multi"
		}
	}
	return &SharedBackend{
		opts:   opts,
		state:  BreakerClosed,
		since:  time.Now(),
		memory: NewMemoryCacheWithMax(sharedMemoryItems),
		stop:   make(chan struct{}),
	}
}

// sharedMemoryItems bounds the memory backend; it is the whole state of a single server.
const sharedMemoryItems = 200_000

var (
	sharedMu      sync.RWMutex
	sharedDefault *SharedBackend
)

// Shared returns the process-wide backend, a memory one until InitShared runs.
func Shared() *SharedBackend {
	sharedMu.RLock()
	backend := sharedDefault
	sharedMu.RUnlock()
	if backend != nil {
		return backend
	}
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if sharedDefault == nil {
		sharedDefault = NewSharedBackend(SharedOptions{})
	}
	return sharedDefault
}

// SetShared replaces the process-wide backend and stops the previous one's probing.
func SetShared(backend *SharedBackend) {
	sharedMu.Lock()
	previous := sharedDefault
	sharedDefault = backend
	sharedMu.Unlock()
	if previous != nil && previous != backend {
		previous.Close()
	}
}

// Close stops probing and releases the process-local memory cache cleanup worker.
func (b *SharedBackend) Close() {
	b.stopOnce.Do(func() { close(b.stop) })
	b.mu.Lock()
	b.closed = true
	mem := b.memory
	b.mu.Unlock()
	if mem != nil {
		_ = mem.Close()
	}
}

// OnSwitch registers f to run whenever the backend switches between Redis and memory.
func (b *SharedBackend) OnSwitch(f func()) {
	b.mu.Lock()
	b.listeners = append(b.listeners, f)
	b.mu.Unlock()
}

// OnRecovered registers f to run whenever the breaker closes after being open.
func (b *SharedBackend) OnRecovered(f func()) {
	b.mu.Lock()
	b.recovered = append(b.recovered, f)
	b.mu.Unlock()
}

// Client returns Redis while it serves; nil with no error means memory serves; ErrSharedUnavailable
// means neither may, because the breaker is open.
func (b *SharedBackend) Client() (*redis.Client, error) {
	if b.opts.Client == nil {
		return nil, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case BreakerOpen:
		return nil, ErrSharedUnavailable
	case BreakerFallback:
		return nil, nil
	}
	return b.opts.Client, nil
}

// Memory returns the memory backend in use: the only one without Redis, the fallback with it.
func (b *SharedBackend) Memory() *MemoryCache {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.memory
}

// MemoryPressureStats reports occupancy of the shared memory cache while memory is actively serving.
func (b *SharedBackend) MemoryPressureStats(prefixes ...string) (MemoryCacheStats, bool) {
	b.mu.Lock()
	servingMemory := b.opts.Client == nil || b.state == BreakerFallback
	mem := b.memory
	b.mu.Unlock()
	if !servingMemory || mem == nil {
		return MemoryCacheStats{}, false
	}
	return mem.PressureStats(prefixes...), true
}

// Epoch counts switches; memory kept for one epoch is stale in the next.
func (b *SharedBackend) Epoch() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.epoch
}

// Configured reports whether Redis is configured at all.
func (b *SharedBackend) Configured() bool {
	return b.opts.Client != nil
}

// Status reports how shared state stands.
func (b *SharedBackend) Status() SharedStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	status := SharedStatus{Backend: "memory", Shape: b.opts.Shape, Breaker: BreakerClosed, InstanceID: b.opts.InstanceID}
	if b.opts.Client != nil {
		status.Backend, status.Breaker, status.Since = "redis", b.state, b.since
		if b.state == BreakerFallback {
			status.Backend = "memory"
		}
	}
	return status
}

// isOutage reports whether a Redis error means Redis is unreachable, as opposed to an answer: a
// missing key, a script's own error, or a full Redis refusing a write.
func isOutage(err error) bool {
	if err == nil || errors.Is(err, redis.Nil) || errors.Is(err, context.Canceled) {
		return false
	}
	var answered redis.Error
	return !errors.As(err, &answered)
}

// IsRedisFull reports a write Redis refused because it is out of memory.
func IsRedisFull(err error) bool {
	var answered redis.Error
	return errors.As(err, &answered) && strings.HasPrefix(answered.Error(), "OOM")
}

// Report records how a Redis call went and returns err as the caller should see it: an outage
// becomes ErrSharedUnavailable, a refused write is logged so someone adds memory.
func (b *SharedBackend) Report(err error) error {
	if !isOutage(err) {
		if IsRedisFull(err) && Logger != nil {
			Logger.Error("redis is full and refused a write", zap.Error(err))
		}
		if err == nil || errors.Is(err, redis.Nil) {
			b.mu.Lock()
			if b.state == BreakerClosed {
				b.failures = 0
			}
			b.mu.Unlock()
		}
		if IsRedisFull(err) {
			return ErrSharedUnavailable
		}
		return err
	}
	b.Fail(err)
	return ErrSharedUnavailable
}

// Fail counts one failed call and opens the breaker at the threshold.
func (b *SharedBackend) Fail(err error) {
	b.mu.Lock()
	if b.state != BreakerClosed {
		b.mu.Unlock()
		return
	}
	b.failures++
	if b.failures < b.opts.Threshold {
		b.mu.Unlock()
		return
	}
	b.state, b.since, b.failures = BreakerOpen, time.Now(), 0
	start := !b.probing
	b.probing = true
	b.mu.Unlock()
	if Logger != nil {
		Logger.Error("shared state breaker opened", zap.String("shape", b.opts.Shape), zap.Error(err))
	}
	b.emit(SharedEvent{Kind: SharedEventOpened, Shape: b.opts.Shape, Err: err})
	if start {
		go b.probeLoop()
	}
}

// OpenNow opens the breaker at once, for a server that finds Redis down when it starts.
func (b *SharedBackend) OpenNow(err error) {
	b.mu.Lock()
	b.failures = b.opts.Threshold - 1
	b.mu.Unlock()
	b.Fail(err)
}

func (b *SharedBackend) emit(event SharedEvent) {
	if b.opts.OnEvent != nil {
		b.opts.OnEvent(event)
	}
}

func (b *SharedBackend) probeLoop() {
	ticker := time.NewTicker(b.opts.Probe)
	defer ticker.Stop()
	for {
		select {
		case <-b.stop:
			return
		case <-ticker.C:
			if b.probeOnce() {
				return
			}
		}
	}
}

// probeOnce tries Redis once and moves the breaker; it reports whether probing is over.
func (b *SharedBackend) probeOnce() bool {
	ctx, cancel := context.WithTimeout(context.Background(), b.opts.Probe)
	defer cancel()
	err := b.opts.Client.Ping(ctx).Err()
	b.mu.Lock()
	state, since := b.state, b.since
	b.mu.Unlock()
	if err == nil {
		if state == BreakerFallback {
			// Coming back is a clean slate too: what Redis held from before the fallback would undo
			// whatever was decided in memory meanwhile.
			if dropErr := b.dropRedis(ctx); dropErr != nil {
				return false
			}
		}
		var previousMemory *MemoryCache
		b.mu.Lock()
		if b.closed {
			b.mu.Unlock()
			return true
		}
		switched := b.state == BreakerFallback
		b.state, b.since, b.failures, b.probing = BreakerClosed, time.Now(), 0, false
		if switched {
			b.epoch++
			previousMemory = b.memory
			b.memory = NewMemoryCacheWithMax(sharedMemoryItems)
			b.memCounters = nil
		}
		listeners := append([]func(){}, b.listeners...)
		recovered := append([]func(){}, b.recovered...)
		b.mu.Unlock()
		if previousMemory != nil {
			_ = previousMemory.Close()
		}
		if switched {
			for _, listener := range listeners {
				listener()
			}
		}
		for _, listener := range recovered {
			go listener()
		}
		if Logger != nil {
			Logger.Info("shared state breaker closed", zap.Bool("switched_back", switched))
		}
		b.emit(SharedEvent{Kind: SharedEventRecovered, Shape: b.opts.Shape})
		return true
	}
	if state == BreakerOpen && b.opts.Shape == "single" && time.Since(since) >= b.opts.Wait {
		var previousMemory *MemoryCache
		b.mu.Lock()
		if b.closed {
			b.mu.Unlock()
			return true
		}
		b.state, b.since = BreakerFallback, time.Now()
		b.epoch++
		previousMemory = b.memory
		b.memory = NewMemoryCacheWithMax(sharedMemoryItems)
		b.memCounters = nil
		listeners := append([]func(){}, b.listeners...)
		b.mu.Unlock()
		if previousMemory != nil {
			_ = previousMemory.Close()
		}
		for _, listener := range listeners {
			listener()
		}
		if Logger != nil {
			Logger.Error("shared state fell back to memory", zap.Error(err))
		}
		b.emit(SharedEvent{Kind: SharedEventFallback, Shape: b.opts.Shape, Err: err})
	}
	return false
}

// preservedOnRedisRecoveryPrefixes lists key namespaces that must survive a single-instance
// fallback-to-Redis recovery: security revocations, rate/lockout counters, and active terminal
// sessions. Dropping them would un-revoke tokens, reset abuse controls, and trigger a
// simultaneous re-authentication thundering herd.
var preservedOnRedisRecoveryPrefixes = []string{
	jwtBlacklistKeyPrefix,
	rateLimitKeyPrefix,
	sharedCounterPrefix,
	SharedKeyPrefix + "ts:",
	SharedKeyPrefix + "secret_session:",
}

func shouldPreserveOnRedisRecovery(key string) bool {
	for _, prefix := range preservedOnRedisRecoveryPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// dropRedis removes stale general cache keys left in Redis before a fallback while preserving
// security revocations, rate/lockout counters, and live terminal sessions.
func (b *SharedBackend) dropRedis(ctx context.Context) error {
	iter := b.opts.Client.Scan(ctx, 0, SharedKeyPrefix+"*", 500).Iterator()
	batch := make([]string, 0, 500)
	unlinkBatch := func(keys []string) error {
		if len(keys) == 0 {
			return nil
		}
		if err := b.opts.Client.Unlink(ctx, keys...).Err(); err != nil {
			// Fall back to DEL if an older Redis proxy does not implement UNLINK.
			return b.opts.Client.Del(ctx, keys...).Err()
		}
		return nil
	}
	for iter.Next(ctx) {
		key := iter.Val()
		if shouldPreserveOnRedisRecovery(key) {
			continue
		}
		batch = append(batch, key)
		if len(batch) == cap(batch) {
			if err := unlinkBatch(batch); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if err := iter.Err(); err != nil {
		return err
	}
	return unlinkBatch(batch)
}
