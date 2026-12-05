package termsession

import (
	"sync"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/internal/kit"
)

// SharedStore keeps sessions wherever the shared backend says: in Redis when it is configured, so
// every instance sees the same sessions and seats; in memory without it; and in a fresh memory store
// after a single server falls back, since Redis's sessions are out of reach and coming back starts
// over too.
//
// Concurrency: Safe for concurrent use.
type SharedStore struct {
	backend *kit.SharedBackend
	redis   *RedisStore

	mu     sync.Mutex
	memory *MemoryStore
	epoch  uint64
}

// NewSharedStore builds the store on backend.
func NewSharedStore(backend *kit.SharedBackend) *SharedStore {
	store := &SharedStore{backend: backend, memory: NewMemoryStore(), epoch: backend.Epoch()}
	if backend.Configured() {
		store.redis = NewRedisStore(backend)
	}
	return store
}

func (s *SharedStore) current() Store {
	if s.redis != nil {
		if client, err := s.backend.Client(); err != nil || client != nil {
			return s.redis
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if epoch := s.backend.Epoch(); epoch != s.epoch {
		s.memory, s.epoch = NewMemoryStore(), epoch
	}
	return s.memory
}

// Create implements Store.
func (s *SharedStore) Create(session Session, quota int, now time.Time) ([]Session, error) {
	return s.current().Create(session, quota, now)
}

// CreateSeated implements Store.
func (s *SharedStore) CreateSeated(session Session, seatCap int, now time.Time) ([]Session, error) {
	return s.current().CreateSeated(session, seatCap, now)
}

// Get implements Store.
func (s *SharedStore) Get(sessionID string, now time.Time) (Session, error) {
	return s.current().Get(sessionID, now)
}

// Touch implements Store.
func (s *SharedStore) Touch(sessionID string, now time.Time, ttl time.Duration) (Session, error) {
	return s.current().Touch(sessionID, now, ttl)
}

// NextSeq implements Store.
func (s *SharedStore) NextSeq(sessionID string) (uint64, error) {
	return s.current().NextSeq(sessionID)
}

// End implements Store.
func (s *SharedStore) End(match Match, reason EndReason, now time.Time) int {
	return s.current().End(match, reason, now)
}

// EndWithRetry implements Store.
func (s *SharedStore) EndWithRetry(match Match, reason EndReason, retryAt, now time.Time) int {
	return s.current().EndWithRetry(match, reason, retryAt, now)
}

// EndOne implements Store.
func (s *SharedStore) EndOne(sessionID string, reason EndReason, now time.Time) bool {
	return s.current().EndOne(sessionID, reason, now)
}

// Remove implements Store.
func (s *SharedStore) Remove(match Match) int {
	return s.current().Remove(match)
}

// List implements Store.
func (s *SharedStore) List(match Match, now time.Time) []Session {
	return s.current().List(match, now)
}

// CryptoSession returns the cached immutable session crypto state when backed by MemoryStore.
func (s *SharedStore) CryptoSession(sessionID string) *termcrypto.Session {
	if provider, ok := s.current().(interface {
		CryptoSession(string) *termcrypto.Session
	}); ok {
		return provider.CryptoSession(sessionID)
	}
	return nil
}

// CountLive counts matching live sessions without cloning when the active store supports it.
func (s *SharedStore) CountLive(match Match, now time.Time) int {
	cur := s.current()
	if counter, ok := cur.(interface{ CountLive(Match, time.Time) int }); ok {
		return counter.CountLive(match, now)
	}
	return len(cur.List(match, now))
}

// CountActiveSince counts live sessions active after cutoff without cloning when supported.
func (s *SharedStore) CountActiveSince(cutoff, now time.Time) int {
	cur := s.current()
	if counter, ok := cur.(interface {
		CountActiveSince(time.Time, time.Time) int
	}); ok {
		return counter.CountActiveSince(cutoff, now)
	}
	count := 0
	for _, session := range cur.List(Match{}, now) {
		if session.LastSeenAt.After(cutoff) {
			count++
		}
	}
	return count
}

// SetHint implements Store.
func (s *SharedStore) SetHint(appID, endUserID string, on bool) int {
	return s.current().SetHint(appID, endUserID, on)
}

// SetThrottled implements Store.
func (s *SharedStore) SetThrottled(appID, endUserID string, on bool) int {
	return s.current().SetThrottled(appID, endUserID, on)
}

// SetRightsDigest implements Store.
func (s *SharedStore) SetRightsDigest(sessionID, digest string) error {
	return s.current().SetRightsDigest(sessionID, digest)
}

// Sweep implements Store.
func (s *SharedStore) Sweep(now time.Time) int {
	return s.current().Sweep(now)
}
