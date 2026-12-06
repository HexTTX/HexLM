package termsession

import (
	"errors"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
)

// ErrDuplicate is a session ID the store already holds.
var ErrDuplicate = errors.New("terminal session already exists")

// PerUserSessionCap bounds how many concurrent live sessions one per-user seat holder may keep
// under a single enterprise seat, preventing one member from multiplying a seat across arbitrary
// machines while still allowing common multi-device use (such as desktop and laptop).
const PerUserSessionCap = 2

type memoryEntry struct {
	session Session
	// crypto caches derived AEAD ciphers and response MAC key for this immutable SessionKey.
	crypto *termcrypto.Session
	// lastSeq is the last server-to-client sequence number handed out; 0 means none yet.
	lastSeq uint64
}

type endRecord struct {
	reason     EndReason
	until      time.Time
	appID      string
	versionID  string
	retryAfter time.Time
}

// MemoryStore keeps sessions in process memory, so a restart ends every session at once and
// terminals rebuild them.
//
// Concurrency: Safe for concurrent use; one mutex guards all maps.
type MemoryStore struct {
	mu       sync.RWMutex
	sessions map[string]*memoryEntry        // Guarded by mu: live sessions by ID
	byUser   map[string]map[string]struct{} // Guarded by mu: session IDs by identity
	byChain  map[string]string              // Guarded by mu: session ID by device chain
	byOrg    map[string]map[string]struct{} // Guarded by mu: session IDs by organization, for seats
	ended    map[string]endRecord           // Guarded by mu: why a session ended early, until it would have expired
}

// NewMemoryStore creates an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		sessions: map[string]*memoryEntry{},
		byUser:   map[string]map[string]struct{}{},
		byChain:  map[string]string{},
		byOrg:    map[string]map[string]struct{}{},
		ended:    map[string]endRecord{},
	}
}

func live(s *Session, now time.Time) bool {
	return now.Before(s.ExpiresAt) && now.Before(s.HardExpiresAt)
}

func clone(s Session) Session {
	s.SessionKey = slices.Clone(s.SessionKey)
	s.SignKey = slices.Clone(s.SignKey)
	return s
}

func (m Match) matches(s *Session) bool {
	if m.AppIDs != nil && !slices.Contains(m.AppIDs, s.AppID) {
		return false
	}
	return (m.EndUserID == "" || m.EndUserID == s.EndUserID) &&
		(m.VersionID == "" || m.VersionID == s.VersionID) &&
		(m.ChainID == "" || m.ChainID == s.ChainID) &&
		(m.OrganizationID == "" || m.OrganizationID == s.OrganizationID)
}

// drop removes a session and its index entries; the caller holds mu.
func (m *MemoryStore) drop(id string) *memoryEntry {
	entry, ok := m.sessions[id]
	if !ok {
		return nil
	}
	delete(m.sessions, id)
	if ids := m.byUser[entry.session.EndUserID]; ids != nil {
		delete(ids, id)
		if len(ids) == 0 {
			delete(m.byUser, entry.session.EndUserID)
		}
	}
	if m.byChain[entry.session.ChainID] == id {
		delete(m.byChain, entry.session.ChainID)
	}
	if ids := m.byOrg[entry.session.OrganizationID]; ids != nil {
		delete(ids, id)
		if len(ids) == 0 {
			delete(m.byOrg, entry.session.OrganizationID)
		}
	}
	return entry
}

// end drops a session and remembers why, and when it may come back, until it would have expired;
// the caller holds mu.
func (m *MemoryStore) end(id string, reason EndReason, retryAt time.Time) (Session, bool) {
	entry := m.drop(id)
	if entry == nil {
		return Session{}, false
	}
	until := entry.session.ExpiresAt
	if entry.session.HardExpiresAt.Before(until) {
		until = entry.session.HardExpiresAt
	}
	m.ended[id] = endRecord{reason: reason, until: until, appID: entry.session.AppID, versionID: entry.session.VersionID, retryAfter: retryAt}
	return clone(entry.session), true
}

// Create implements Store.
func (m *MemoryStore) Create(session Session, quota int, now time.Time) ([]Session, error) {
	if session.SessionID == "" || session.EndUserID == "" {
		return nil, errors.New("terminal session needs an ID and an identity")
	}
	crypto, _ := termcrypto.NewSession(session.SessionKey)
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.sessions[session.SessionID]; exists {
		return nil, ErrDuplicate
	}
	var displaced []Session
	// A chain holds one session: the session it rebuilt is replaced, not kicked, because the
	// same terminal holds the new one.
	if session.ChainID != "" {
		if previous, ok := m.byChain[session.ChainID]; ok {
			if entry := m.drop(previous); entry != nil {
				displaced = append(displaced, clone(entry.session))
			}
		}
	}
	if quota > 0 {
		var mine []*memoryEntry
		for id := range m.byUser[session.EndUserID] {
			if entry := m.sessions[id]; entry != nil && entry.session.AppID == session.AppID && live(&entry.session, now) {
				mine = append(mine, entry)
			}
		}
		sort.Slice(mine, func(i, j int) bool { return mine[i].session.CreatedAt.Before(mine[j].session.CreatedAt) })
		for len(mine) >= quota {
			if kicked, ok := m.end(mine[0].session.SessionID, EndKicked, time.Time{}); ok {
				displaced = append(displaced, kicked)
			}
			mine = mine[1:]
		}
	}
	m.store(session, crypto)
	return displaced, nil
}

// CreateSeated implements Store.
func (m *MemoryStore) CreateSeated(session Session, seatCap int, now time.Time) ([]Session, error) {
	if session.SessionID == "" || session.EndUserID == "" || session.OrganizationID == "" || session.ChainID == "" {
		return nil, errors.New("seated terminal session needs an ID, an identity, an organization and a chain")
	}
	crypto, _ := termcrypto.NewSession(session.SessionKey)
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.sessions[session.SessionID]; exists {
		return nil, ErrDuplicate
	}
	holders := map[string]bool{}
	for id := range m.byOrg[session.OrganizationID] {
		entry := m.sessions[id]
		if entry != nil && entry.session.ChainID != session.ChainID && live(&entry.session, now) && entry.session.SeatHolder() != session.SeatHolder() {
			holders[entry.session.SeatHolder()] = true
		}
	}
	if len(holders) >= seatCap {
		return nil, ErrSeatPoolFull
	}
	var displaced []Session
	if previous, ok := m.byChain[session.ChainID]; ok {
		if entry := m.drop(previous); entry != nil {
			displaced = append(displaced, clone(entry.session))
		}
	}
	if session.SeatKey != "" && PerUserSessionCap > 0 {
		var mine []*memoryEntry
		for id := range m.byOrg[session.OrganizationID] {
			if entry := m.sessions[id]; entry != nil && live(&entry.session, now) && entry.session.SeatHolder() == session.SeatHolder() {
				mine = append(mine, entry)
			}
		}
		sort.Slice(mine, func(i, j int) bool {
			if mine[i].session.CreatedAt.Equal(mine[j].session.CreatedAt) {
				return mine[i].session.SessionID < mine[j].session.SessionID
			}
			return mine[i].session.CreatedAt.Before(mine[j].session.CreatedAt)
		})
		for len(mine) >= PerUserSessionCap {
			if kicked, ok := m.end(mine[0].session.SessionID, EndKicked, time.Time{}); ok {
				displaced = append(displaced, kicked)
			}
			mine = mine[1:]
		}
	}
	m.store(session, crypto)
	return displaced, nil
}

// store indexes a new session; the caller holds mu.
func (m *MemoryStore) store(session Session, crypto *termcrypto.Session) {
	m.sessions[session.SessionID] = &memoryEntry{session: clone(session), crypto: crypto}
	if m.byUser[session.EndUserID] == nil {
		m.byUser[session.EndUserID] = map[string]struct{}{}
	}
	m.byUser[session.EndUserID][session.SessionID] = struct{}{}
	if session.ChainID != "" {
		m.byChain[session.ChainID] = session.SessionID
	}
	if session.OrganizationID != "" {
		if m.byOrg[session.OrganizationID] == nil {
			m.byOrg[session.OrganizationID] = map[string]struct{}{}
		}
		m.byOrg[session.OrganizationID][session.SessionID] = struct{}{}
	}
	delete(m.ended, session.SessionID)
}

// lookup returns a live entry or the error for a missing one; the caller holds mu.
func (m *MemoryStore) lookup(id string, now time.Time) (*memoryEntry, error) {
	if entry, ok := m.sessions[id]; ok {
		if live(&entry.session, now) {
			return entry, nil
		}
		m.drop(id)
	}
	if record, ok := m.ended[id]; ok {
		if now.Before(record.until) {
			return nil, &EndedError{Reason: record.reason, AppID: record.appID, VersionID: record.versionID, RetryAfter: record.retryAfter}
		}
		delete(m.ended, id)
	}
	return nil, ErrNotFound
}

// Get implements Store.
func (m *MemoryStore) Get(sessionID string, now time.Time) (Session, error) {
	m.mu.RLock()
	if entry, ok := m.sessions[sessionID]; ok {
		if live(&entry.session, now) {
			out := clone(entry.session)
			m.mu.RUnlock()
			return out, nil
		}
		m.mu.RUnlock()
		m.mu.Lock()
		defer m.mu.Unlock()
		entry, err := m.lookup(sessionID, now)
		if err != nil {
			return Session{}, err
		}
		return clone(entry.session), nil
	}
	if record, ok := m.ended[sessionID]; ok {
		if now.Before(record.until) {
			err := &EndedError{Reason: record.reason, AppID: record.appID, VersionID: record.versionID, RetryAfter: record.retryAfter}
			m.mu.RUnlock()
			return Session{}, err
		}
		m.mu.RUnlock()
		m.mu.Lock()
		defer m.mu.Unlock()
		entry, err := m.lookup(sessionID, now)
		if err != nil {
			return Session{}, err
		}
		return clone(entry.session), nil
	}
	m.mu.RUnlock()
	return Session{}, ErrNotFound
}

// Touch implements Store.
func (m *MemoryStore) Touch(sessionID string, now time.Time, ttl time.Duration) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, err := m.lookup(sessionID, now)
	if err != nil {
		return Session{}, err
	}
	entry.session.LastSeenAt = now
	entry.session.ExpiresAt = now.Add(ttl)
	if entry.session.ExpiresAt.After(entry.session.HardExpiresAt) {
		entry.session.ExpiresAt = entry.session.HardExpiresAt
	}
	return clone(entry.session), nil
}

// NextSeq implements Store. Sequence numbers start at 1 and stop below termcrypto.SeqLimit;
// past it the session must be rebuilt under a new key.
func (m *MemoryStore) NextSeq(sessionID string) (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.sessions[sessionID]
	if !ok {
		return 0, ErrNotFound
	}
	if entry.lastSeq+1 >= termcrypto.SeqLimit {
		return 0, termcrypto.ErrSeqExhausted
	}
	entry.lastSeq++
	return entry.lastSeq, nil
}

// End implements Store.
func (m *MemoryStore) End(match Match, reason EndReason, now time.Time) int {
	return m.EndWithRetry(match, reason, time.Time{}, now)
}

// visitMatches iterates candidate sessions narrowed by the store's secondary indexes.
// Caller must hold mu (read or write lock).
func (m *MemoryStore) visitMatches(match Match, fn func(id string, entry *memoryEntry)) {
	if match.ChainID != "" {
		if id, ok := m.byChain[match.ChainID]; ok {
			if entry := m.sessions[id]; entry != nil && match.matches(&entry.session) {
				fn(id, entry)
			}
		}
		return
	}
	if match.EndUserID != "" {
		for id := range m.byUser[match.EndUserID] {
			if entry := m.sessions[id]; entry != nil && match.matches(&entry.session) {
				fn(id, entry)
			}
		}
		return
	}
	if match.OrganizationID != "" {
		for id := range m.byOrg[match.OrganizationID] {
			if entry := m.sessions[id]; entry != nil && match.matches(&entry.session) {
				fn(id, entry)
			}
		}
		return
	}
	for id, entry := range m.sessions {
		if match.matches(&entry.session) {
			fn(id, entry)
		}
	}
}

// EndWithRetry implements Store.
func (m *MemoryStore) EndWithRetry(match Match, reason EndReason, retryAt, now time.Time) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []string
	m.visitMatches(match, func(id string, entry *memoryEntry) {
		if live(&entry.session, now) {
			ids = append(ids, id)
		}
	})
	count := 0
	for _, id := range ids {
		if _, ok := m.end(id, reason, retryAt); ok {
			count++
		}
	}
	return count
}

// EndOne implements Store.
func (m *MemoryStore) EndOne(sessionID string, reason EndReason, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.lookup(sessionID, now); err != nil {
		return false
	}
	_, ok := m.end(sessionID, reason, time.Time{})
	return ok
}

// Remove implements Store.
func (m *MemoryStore) Remove(match Match) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []string
	m.visitMatches(match, func(id string, _ *memoryEntry) {
		ids = append(ids, id)
	})
	count := 0
	for _, id := range ids {
		m.drop(id)
		delete(m.ended, id)
		count++
	}
	return count
}

// List implements Store.
func (m *MemoryStore) List(match Match, now time.Time) []Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Session
	m.visitMatches(match, func(_ string, entry *memoryEntry) {
		if live(&entry.session, now) {
			out = append(out, clone(entry.session))
		}
	})
	return out
}

// CryptoSession returns the pre-derived immutable crypto state for a live session, or nil if absent.
func (m *MemoryStore) CryptoSession(sessionID string) *termcrypto.Session {
	m.mu.RLock()
	entry := m.sessions[sessionID]
	m.mu.RUnlock()
	if entry == nil {
		return nil
	}
	return entry.crypto
}

// CountLive counts matching live sessions without allocating or cloning session keys.
func (m *MemoryStore) CountLive(match Match, now time.Time) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := 0
	m.visitMatches(match, func(_ string, entry *memoryEntry) {
		if live(&entry.session, now) {
			count++
		}
	})
	return count
}

// CountActiveSince counts live sessions whose LastSeenAt is strictly after cutoff without cloning.
func (m *MemoryStore) CountActiveSince(cutoff, now time.Time) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := 0
	for _, entry := range m.sessions {
		if live(&entry.session, now) && entry.session.LastSeenAt.After(cutoff) {
			count++
		}
	}
	return count
}

// SetHint implements Store.
func (m *MemoryStore) SetHint(appID, endUserID string, on bool) int {
	return m.setFlag(appID, endUserID, func(s *Session) { s.Hint = on })
}

// SetThrottled implements Store.
func (m *MemoryStore) SetThrottled(appID, endUserID string, on bool) int {
	return m.setFlag(appID, endUserID, func(s *Session) { s.Throttled = on })
}

func (m *MemoryStore) setFlag(appID, endUserID string, set func(*Session)) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for id := range m.byUser[endUserID] {
		if entry := m.sessions[id]; entry != nil && entry.session.AppID == appID {
			set(&entry.session)
			count++
		}
	}
	return count
}

// SetRightsDigest implements Store.
func (m *MemoryStore) SetRightsDigest(sessionID, digest string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.sessions[sessionID]
	if !ok {
		return ErrNotFound
	}
	entry.session.RightsDigest = digest
	return nil
}

// Sweep implements Store.
func (m *MemoryStore) Sweep(now time.Time) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for id, entry := range m.sessions {
		if !live(&entry.session, now) {
			m.drop(id)
			count++
		}
	}
	for id, record := range m.ended {
		if !now.Before(record.until) {
			delete(m.ended, id)
		}
	}
	return count
}

var (
	defaultMu    sync.RWMutex
	defaultStore Store = NewMemoryStore()
)

// Default returns the process-wide session store.
func Default() Store {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultStore
}

// SetDefault replaces the process-wide store and returns a function that puts the previous one
// back; tests use it to start from an empty store.
func SetDefault(store Store) (restore func()) {
	defaultMu.Lock()
	previous := defaultStore
	defaultStore = store
	defaultMu.Unlock()
	return func() {
		defaultMu.Lock()
		defaultStore = previous
		defaultMu.Unlock()
	}
}
