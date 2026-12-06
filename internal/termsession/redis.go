package termsession

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/internal/kit"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// RedisStore keeps sessions in Redis so every instance sees the same ones: a session, the reason
// it ended, and indexes by identity, line, organization and chain. Each step that reads and writes
// several keys (creating with kicks or seats, touching, ending, flags) runs as one script, so two
// instances cannot both take the last seat or kick the same session twice. Session keys are
// sealed with the storage key. Changes that find Redis down (ends, removals, flags) are kept in
// order and replayed once it is back, so a hold decided during an outage is not lost.
//
// Concurrency: Safe for concurrent use.
type RedisStore struct {
	backend *kit.SharedBackend
	prefix  string

	replayMu   sync.Mutex
	pendingMu  sync.Mutex
	pending    []func(*redis.Client) error
	hasPending atomic.Bool
}

// redisSessionPrefix starts the keys of terminal sessions in Redis.
const redisSessionPrefix = kit.SharedKeyPrefix + "ts:"

// pendingLimit bounds the changes kept while Redis is down; the oldest go first past it.
const pendingLimit = 10_000

// NewRedisStore builds a store on the shared backend's Redis.
func NewRedisStore(backend *kit.SharedBackend) *RedisStore {
	store := &RedisStore{backend: backend, prefix: redisSessionPrefix}
	backend.OnRecovered(store.replay)
	return store
}

// redisSession is a session as Redis keeps it: times in milliseconds for the scripts, keys sealed.
type redisSession struct {
	ID         string `json:"id"`
	App        string `json:"app"`
	User       string `json:"user"`
	Version    string `json:"ver"`
	Chain      string `json:"chain"`
	Device     string `json:"device"`
	Org        string `json:"org"`
	SeatKey    string `json:"seat_key"`
	Holder     string `json:"holder"`
	SessionKey string `json:"session_key"`
	SignKey    string `json:"sign_key"`
	IP         string `json:"ip"`
	DeviceInfo string `json:"device_info"`
	RateLimit  int    `json:"rate_limit"`
	Hint       bool   `json:"hint"`
	Throttled  bool   `json:"throttled"`
	Rights     string `json:"rights"`
	Created    int64  `json:"created"`
	LastSeen   int64  `json:"last_seen"`
	Exp        int64  `json:"exp"`
	Hard       int64  `json:"hard"`
}

type redisEnd struct {
	Reason  string `json:"reason"`
	App     string `json:"app"`
	Version string `json:"ver"`
	Retry   int64  `json:"retry,omitempty"`
}

func ms(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func fromMS(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMilli(v)
}

func sessionAAD(id string) []byte {
	return []byte("hexlm/term-session/v1\x00" + id)
}

func encodeSession(s Session) (string, error) {
	sessionKey, err := kit.SealBound(s.SessionKey, sessionAAD(s.SessionID))
	if err != nil {
		return "", err
	}
	signKey, err := kit.SealBound(s.SignKey, sessionAAD(s.SessionID))
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(redisSession{
		ID: s.SessionID, App: s.AppID, User: s.EndUserID, Version: s.VersionID, Chain: s.ChainID, Device: s.DeviceID,
		Org: s.OrganizationID, SeatKey: s.SeatKey, Holder: s.SeatHolder(), SessionKey: sessionKey, SignKey: signKey,
		IP: s.IP, DeviceInfo: s.DeviceInfo, RateLimit: s.RateLimit, Hint: s.Hint, Throttled: s.Throttled, Rights: s.RightsDigest,
		Created: ms(s.CreatedAt), LastSeen: ms(s.LastSeenAt), Exp: ms(s.ExpiresAt), Hard: ms(s.HardExpiresAt),
	})
	return string(raw), err
}

func decodeSession(raw string) (Session, error) {
	var r redisSession
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return Session{}, err
	}
	sessionKey, err := kit.OpenBound(r.SessionKey, sessionAAD(r.ID))
	if err != nil {
		return Session{}, err
	}
	signKey, err := kit.OpenBound(r.SignKey, sessionAAD(r.ID))
	if err != nil {
		return Session{}, err
	}
	return Session{
		SessionID: r.ID, AppID: r.App, EndUserID: r.User, VersionID: r.Version, ChainID: r.Chain, DeviceID: r.Device,
		OrganizationID: r.Org, SeatKey: r.SeatKey, SessionKey: sessionKey, SignKey: signKey, IP: r.IP, DeviceInfo: r.DeviceInfo,
		RateLimit: r.RateLimit, Hint: r.Hint, Throttled: r.Throttled, RightsDigest: r.Rights, CreatedAt: fromMS(r.Created),
		LastSeenAt: fromMS(r.LastSeen), ExpiresAt: fromMS(r.Exp), HardExpiresAt: fromMS(r.Hard),
	}, nil
}

// luaCommon are the helpers every script shares: loading a session, dropping it with its indexes,
// and ending it with the reason, and when the terminal may come back, kept until it would have
// expired.
const luaCommon = `
local p = ARGV[1]
local now = tonumber(ARGV[2])
local function load(sid)
	local raw = redis.call('GET', p .. 's:' .. sid)
	if not raw then return nil, nil end
	return cjson.decode(raw), raw
end
local function live(s) return now < s.exp and now < s.hard end
local function drop(sid, s)
	redis.call('DEL', p .. 's:' .. sid, p .. 'q:' .. sid, p .. 'x:' .. sid)
	redis.call('SREM', p .. 'u:' .. s.user, sid)
	redis.call('SREM', p .. 'a:' .. s.app, sid)
	redis.call('SREM', p .. 'all', sid)
	if s.org ~= '' then redis.call('SREM', p .. 'o:' .. s.org, sid) end
	if s.chain ~= '' and redis.call('GET', p .. 'c:' .. s.chain) == sid then redis.call('DEL', p .. 'c:' .. s.chain) end
end
local function finish(sid, s, reason, retry)
	drop(sid, s)
	local left = math.min(s.exp, s.hard) - now
	if left > 0 then
		local record = {reason = reason, app = s.app, ver = s.ver}
		if retry and retry > 0 then record.retry = retry end
		redis.call('SET', p .. 'e:' .. sid, cjson.encode(record), 'PX', left)
	end
end
`

// createScript stores a session: it replaces the session of the same chain, then either ends the
// identity's oldest sessions on the line past its quota, or checks the organization's seat cap
// and ends the seat holder's oldest sessions past the per-seat cap when quota is positive.
// ARGV: prefix, now, session, id, quota, seatCap (-1 unseated).
var createScript = redis.NewScript(luaCommon + `
local blob = ARGV[3]
local id = ARGV[4]
local quota = tonumber(ARGV[5])
local seatCap = tonumber(ARGV[6])
local s = cjson.decode(blob)
if redis.call('EXISTS', p .. 's:' .. id) == 1 then return {'dup'} end
local out = {'ok'}
if seatCap >= 0 then
	local holders = {}
	local taken = 0
	for _, sid in ipairs(redis.call('SMEMBERS', p .. 'o:' .. s.org)) do
		local other = load(sid)
		if not other then
			redis.call('SREM', p .. 'o:' .. s.org, sid)
		elseif other.chain ~= s.chain and live(other) and other.holder ~= s.holder and not holders[other.holder] then
			holders[other.holder] = true
			taken = taken + 1
		end
	end
	if taken >= seatCap then return {'full'} end
end
if s.chain ~= '' then
	local previous = redis.call('GET', p .. 'c:' .. s.chain)
	if previous then
		local old, raw = load(previous)
		if old then
			drop(previous, old)
			table.insert(out, raw)
		end
	end
end
if seatCap < 0 and quota > 0 then
	local mine = {}
	for _, sid in ipairs(redis.call('SMEMBERS', p .. 'u:' .. s.user)) do
		local other, raw = load(sid)
		if not other then
			redis.call('SREM', p .. 'u:' .. s.user, sid)
		elseif other.app == s.app and live(other) then
			table.insert(mine, {id = sid, s = other, raw = raw})
		end
	end
	table.sort(mine, function(a, b) return a.s.created < b.s.created end)
	while #mine >= quota do
		local oldest = table.remove(mine, 1)
		finish(oldest.id, oldest.s, 'kicked')
		table.insert(out, oldest.raw)
	end
elseif seatCap >= 0 and quota > 0 then
	local mine = {}
	for _, sid in ipairs(redis.call('SMEMBERS', p .. 'o:' .. s.org)) do
		local other, raw = load(sid)
		if not other then
			redis.call('SREM', p .. 'o:' .. s.org, sid)
		elseif live(other) and other.holder == s.holder then
			table.insert(mine, {id = sid, s = other, raw = raw})
		end
	end
	table.sort(mine, function(a, b)
		if a.s.created == b.s.created then return a.id < b.id end
		return a.s.created < b.s.created
	end)
	while #mine >= quota do
		local oldest = table.remove(mine, 1)
		finish(oldest.id, oldest.s, 'kicked')
		table.insert(out, oldest.raw)
	end
end
local ttl = math.max(s.hard - now, 1)
redis.call('SET', p .. 's:' .. id, blob, 'PX', ttl)
redis.call('SET', p .. 'x:' .. id, cjson.encode({user = s.user, app = s.app, org = s.org, chain = s.chain}))
redis.call('SADD', p .. 'u:' .. s.user, id)
redis.call('SADD', p .. 'a:' .. s.app, id)
redis.call('SADD', p .. 'all', id)
if s.org ~= '' then redis.call('SADD', p .. 'o:' .. s.org, id) end
if s.chain ~= '' then redis.call('SET', p .. 'c:' .. s.chain, id, 'PX', ttl) end
redis.call('DEL', p .. 'e:' .. id)
return out
`)

// touchScript records a heartbeat. ARGV: prefix, now, id, ttl. It answers the session, or the
// end record, or nothing.
var touchScript = redis.NewScript(luaCommon + `
local id = ARGV[3]
local s = load(id)
if s and live(s) then
	s.last_seen = now
	s.exp = math.min(now + tonumber(ARGV[4]), s.hard)
	local raw = cjson.encode(s)
	redis.call('SET', p .. 's:' .. id, raw, 'KEEPTTL')
	return {'ok', raw}
end
if s then drop(id, s) end
local ended = redis.call('GET', p .. 'e:' .. id)
if ended then return {'ended', ended} end
return {'none'}
`)

// seqScript hands out the next server-to-client sequence number. ARGV: prefix, now, id, limit.
var seqScript = redis.NewScript(luaCommon + `
local id = ARGV[3]
if redis.call('EXISTS', p .. 's:' .. id) == 0 then return -1 end
local n = redis.call('INCR', p .. 'q:' .. id)
if n == 1 then redis.call('PEXPIRE', p .. 'q:' .. id, math.max(redis.call('PTTL', p .. 's:' .. id), 1)) end
if n >= tonumber(ARGV[4]) then return -2 end
return n
`)

// endScript ends one live session. ARGV: prefix, now, id, reason, retry (0 none). It answers 1
// when it did.
var endScript = redis.NewScript(luaCommon + `
local id = ARGV[3]
local s = load(id)
if not s then return 0 end
if not live(s) then
	drop(id, s)
	return 0
end
finish(id, s, ARGV[4], tonumber(ARGV[5]))
return 1
`)

// removeScript drops one session and its end record without a trace. ARGV: prefix, now, id.
var removeScript = redis.NewScript(luaCommon + `
local id = ARGV[3]
local s = load(id)
redis.call('DEL', p .. 'e:' .. id)
if not s then return 0 end
drop(id, s)
return 1
`)

// flagScript sets hint or throttled on one session of the line. ARGV: prefix, now, id, app, field,
// value ("1" or "0").
var flagScript = redis.NewScript(luaCommon + `
local id = ARGV[3]
local s = load(id)
if not s or s.app ~= ARGV[4] then return 0 end
s[ARGV[5]] = ARGV[6] == '1'
redis.call('SET', p .. 's:' .. id, cjson.encode(s), 'KEEPTTL')
return 1
`)

// rightsScript records the rights digest of one session. ARGV: prefix, now, id, digest. It answers
// 1 when the session is there.
var rightsScript = redis.NewScript(luaCommon + `
local id = ARGV[3]
local s = load(id)
if not s then return 0 end
s.rights = ARGV[4]
redis.call('SET', p .. 's:' .. id, cjson.encode(s), 'KEEPTTL')
return 1
`)

// reapScript clears the indexes of a session whose key expired. ARGV: prefix, now, id.
var reapScript = redis.NewScript(luaCommon + `
local id = ARGV[3]
if redis.call('EXISTS', p .. 's:' .. id) == 1 then
	local s = load(id)
	if live(s) then return 0 end
	drop(id, s)
	return 1
end
local raw = redis.call('GET', p .. 'x:' .. id)
if raw then
	local x = cjson.decode(raw)
	redis.call('SREM', p .. 'u:' .. x.user, id)
	redis.call('SREM', p .. 'a:' .. x.app, id)
	if x.org ~= '' then redis.call('SREM', p .. 'o:' .. x.org, id) end
	if x.chain ~= '' and redis.call('GET', p .. 'c:' .. x.chain) == id then redis.call('DEL', p .. 'c:' .. x.chain) end
	redis.call('DEL', p .. 'x:' .. id)
end
redis.call('SREM', p .. 'all', id)
return 1
`)

func (r *RedisStore) client() (*redis.Client, error) {
	client, err := r.backend.Client()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, kit.ErrSharedUnavailable
	}
	return client, nil
}

func (r *RedisStore) run(script *redis.Script, args ...any) (any, error) {
	client, err := r.client()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := script.Run(ctx, client, []string{r.prefix}, append([]any{r.prefix}, args...)...).Result()
	if err = r.backend.Report(err); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *RedisStore) create(session Session, quota, seatCap int, now time.Time) ([]Session, error) {
	blob, err := encodeSession(session)
	if err != nil {
		return nil, err
	}
	result, err := r.run(createScript, ms(now), blob, session.SessionID, quota, seatCap)
	if err != nil {
		return nil, err
	}
	answer, _ := result.([]any)
	if len(answer) == 0 {
		return nil, errors.New("terminal session store answered nothing")
	}
	switch answer[0] {
	case "dup":
		return nil, ErrDuplicate
	case "full":
		return nil, ErrSeatPoolFull
	}
	displaced := make([]Session, 0, len(answer)-1)
	for _, raw := range answer[1:] {
		text, _ := raw.(string)
		if s, err := decodeSession(text); err == nil {
			displaced = append(displaced, s)
		}
	}
	return displaced, nil
}

// Create implements Store.
func (r *RedisStore) Create(session Session, quota int, now time.Time) ([]Session, error) {
	if session.SessionID == "" || session.EndUserID == "" {
		return nil, errors.New("terminal session needs an ID and an identity")
	}
	r.flushPending()
	return r.create(session, quota, -1, now)
}

// CreateSeated implements Store.
func (r *RedisStore) CreateSeated(session Session, seatCap int, now time.Time) ([]Session, error) {
	if session.SessionID == "" || session.EndUserID == "" || session.OrganizationID == "" || session.ChainID == "" {
		return nil, errors.New("seated terminal session needs an ID, an identity, an organization and a chain")
	}
	r.flushPending()
	perSeatCap := 0
	if session.SeatKey != "" {
		perSeatCap = PerUserSessionCap
	}
	return r.create(session, perSeatCap, max(seatCap, 0), now)
}

func (r *RedisStore) lookup(answer []any) (Session, error) {
	if len(answer) < 2 {
		return Session{}, ErrNotFound
	}
	text, _ := answer[1].(string)
	switch answer[0] {
	case "ok":
		return decodeSession(text)
	case "ended":
		var record redisEnd
		if err := json.Unmarshal([]byte(text), &record); err != nil {
			return Session{}, err
		}
		return Session{}, &EndedError{Reason: EndReason(record.Reason), AppID: record.App, VersionID: record.Version, RetryAfter: fromMS(record.Retry)}
	}
	return Session{}, ErrNotFound
}

// Get implements Store.
func (r *RedisStore) Get(sessionID string, now time.Time) (Session, error) {
	r.flushPending()
	client, err := r.client()
	if err != nil {
		return Session{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	raws, err := client.MGet(ctx, r.prefix+"s:"+sessionID, r.prefix+"e:"+sessionID).Result()
	if err = r.backend.Report(err); err != nil {
		return Session{}, err
	}
	if text, ok := raws[0].(string); ok {
		session, err := decodeSession(text)
		if err != nil {
			return Session{}, err
		}
		if live(&session, now) {
			return session, nil
		}
	}
	if text, ok := raws[1].(string); ok {
		return r.lookup([]any{"ended", text})
	}
	return Session{}, ErrNotFound
}

// Touch implements Store.
func (r *RedisStore) Touch(sessionID string, now time.Time, ttl time.Duration) (Session, error) {
	r.flushPending()
	result, err := r.run(touchScript, ms(now), sessionID, ttl.Milliseconds())
	if err != nil {
		return Session{}, err
	}
	answer, _ := result.([]any)
	return r.lookup(answer)
}

// NextSeq implements Store.
func (r *RedisStore) NextSeq(sessionID string) (uint64, error) {
	result, err := r.run(seqScript, ms(time.Now()), sessionID, int64(termcrypto.SeqLimit))
	if err != nil {
		return 0, err
	}
	n, _ := result.(int64)
	switch n {
	case -1:
		return 0, ErrNotFound
	case -2:
		return 0, termcrypto.ErrSeqExhausted
	}
	return uint64(n), nil // #nosec G115 -- below SeqLimit
}

// candidates names the sessions a match can only be among, from its narrowest index.
func (r *RedisStore) candidates(client *redis.Client, match Match) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	switch {
	case match.ChainID != "":
		id, err := client.Get(ctx, r.prefix+"c:"+match.ChainID).Result()
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return []string{id}, err
	case match.EndUserID != "":
		return client.SMembers(ctx, r.prefix+"u:"+match.EndUserID).Result()
	case match.OrganizationID != "":
		return client.SMembers(ctx, r.prefix+"o:"+match.OrganizationID).Result()
	case match.AppIDs != nil:
		keys := make([]string, 0, len(match.AppIDs))
		for _, app := range match.AppIDs {
			keys = append(keys, r.prefix+"a:"+app)
		}
		if len(keys) == 0 {
			return nil, nil
		}
		return client.SUnion(ctx, keys...).Result()
	}
	return client.SMembers(ctx, r.prefix+"all").Result()
}

// matching loads the candidates and keeps those the match takes.
func (r *RedisStore) matching(match Match) (*redis.Client, []Session, error) {
	client, err := r.client()
	if err != nil {
		return nil, nil, err
	}
	ids, err := r.candidates(client, match)
	if err = r.backend.Report(err); err != nil {
		return nil, nil, err
	}
	if len(ids) == 0 {
		return client, nil, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = r.prefix + "s:" + id
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raws, err := client.MGet(ctx, keys...).Result()
	if err = r.backend.Report(err); err != nil {
		return nil, nil, err
	}
	var out []Session
	for _, raw := range raws {
		text, ok := raw.(string)
		if !ok {
			continue
		}
		session, err := decodeSession(text)
		if err == nil && match.matches(&session) {
			out = append(out, session)
		}
	}
	return client, out, nil
}

// later keeps a change that found Redis down, to replay once it is back.
func (r *RedisStore) later(change func(*redis.Client) error) {
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	if len(r.pending) >= pendingLimit {
		r.pending = r.pending[1:]
		if kit.Logger != nil {
			kit.Logger.Error("terminal session changes kept during the outage overflowed; the oldest was dropped")
		}
	}
	r.pending = append(r.pending, change)
	r.hasPending.Store(true)
}

// requeueFront puts unfinished replay items back ahead of changes queued after replay began.
func (r *RedisStore) requeueFront(items []func(*redis.Client) error) {
	if len(items) == 0 {
		return
	}
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	combined := make([]func(*redis.Client) error, 0, len(items)+len(r.pending))
	combined = append(combined, items...)
	combined = append(combined, r.pending...)
	if len(combined) > pendingLimit {
		combined = combined[len(combined)-pendingLimit:]
		if kit.Logger != nil {
			kit.Logger.Error("terminal session changes kept during the outage overflowed; the oldest was dropped")
		}
	}
	r.pending = combined
	r.hasPending.Store(true)
}

func (r *RedisStore) flushPending() {
	if r.hasPending.Load() {
		r.replay()
	}
}

func (r *RedisStore) replay() {
	if _, err := r.client(); err != nil {
		return
	}
	r.replayMu.Lock()
	defer r.replayMu.Unlock()
	for {
		r.pendingMu.Lock()
		pending := r.pending
		r.pending = nil
		if len(pending) == 0 {
			r.hasPending.Store(false)
			r.pendingMu.Unlock()
			return
		}
		r.pendingMu.Unlock()
		client, err := r.client()
		if err != nil {
			r.requeueFront(pending)
			return
		}
		for i, change := range pending {
			if err := change(client); err != nil {
				if errors.Is(err, kit.ErrSharedUnavailable) {
					r.requeueFront(pending[i:])
					return
				}
				if kit.Logger != nil {
					kit.Logger.Warn("replaying a terminal session change failed", zap.Error(err))
				}
			}
		}
	}
}

func (r *RedisStore) runOn(client *redis.Client, script *redis.Script, args ...any) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	n, err := script.Run(ctx, client, []string{r.prefix}, append([]any{r.prefix}, args...)...).Int64()
	return n, r.backend.Report(err)
}

// End implements Store. While Redis is down the end is kept and replayed when it is back.
func (r *RedisStore) End(match Match, reason EndReason, now time.Time) int {
	return r.EndWithRetry(match, reason, time.Time{}, now)
}

func (r *RedisStore) endWithRetry(match Match, reason EndReason, retryAt, now time.Time) (int, error) {
	client, sessions, err := r.matching(match)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, session := range sessions {
		if !live(&session, now) {
			continue
		}
		n, err := r.runOn(client, endScript, ms(now), session.SessionID, string(reason), ms(retryAt))
		if err != nil {
			return count, err
		}
		if n == 1 {
			count++
		}
	}
	return count, nil
}

// EndWithRetry implements Store. While Redis is down the end is kept and replayed when it is back.
func (r *RedisStore) EndWithRetry(match Match, reason EndReason, retryAt, now time.Time) int {
	r.flushPending()
	count, err := r.endWithRetry(match, reason, retryAt, now)
	if errors.Is(err, kit.ErrSharedUnavailable) {
		r.later(func(*redis.Client) error {
			_, err := r.endWithRetry(match, reason, retryAt, time.Now())
			return err
		})
	}
	return count
}

func (r *RedisStore) endOne(sessionID string, reason EndReason, now time.Time) (bool, error) {
	client, err := r.client()
	if err != nil {
		return false, err
	}
	n, err := r.runOn(client, endScript, ms(now), sessionID, string(reason), 0)
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// EndOne implements Store.
func (r *RedisStore) EndOne(sessionID string, reason EndReason, now time.Time) bool {
	r.flushPending()
	ended, err := r.endOne(sessionID, reason, now)
	if errors.Is(err, kit.ErrSharedUnavailable) {
		r.later(func(client *redis.Client) error {
			_, err := r.runOn(client, endScript, ms(time.Now()), sessionID, string(reason), 0)
			return err
		})
	}
	return ended
}

func (r *RedisStore) remove(match Match) (int, error) {
	client, sessions, err := r.matching(match)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, session := range sessions {
		n, err := r.runOn(client, removeScript, ms(time.Now()), session.SessionID)
		if err != nil {
			return count, err
		}
		if n == 1 {
			count++
		}
	}
	return count, nil
}

// Remove implements Store.
func (r *RedisStore) Remove(match Match) int {
	r.flushPending()
	count, err := r.remove(match)
	if errors.Is(err, kit.ErrSharedUnavailable) {
		r.later(func(*redis.Client) error {
			_, err := r.remove(match)
			return err
		})
	}
	return count
}

// List implements Store; while Redis is down it lists nothing.
func (r *RedisStore) List(match Match, now time.Time) []Session {
	r.flushPending()
	_, sessions, err := r.matching(match)
	if err != nil {
		return nil
	}
	out := sessions[:0]
	for _, session := range sessions {
		if live(&session, now) {
			out = append(out, session)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

// SetHint implements Store.
func (r *RedisStore) SetHint(appID, endUserID string, on bool) int {
	return r.setFlag(appID, endUserID, "hint", on)
}

// SetThrottled implements Store.
func (r *RedisStore) SetThrottled(appID, endUserID string, on bool) int {
	return r.setFlag(appID, endUserID, "throttled", on)
}

func (r *RedisStore) setFlagOnce(appID, endUserID, field string, on bool) (int, error) {
	value := "0"
	if on {
		value = "1"
	}
	client, err := r.client()
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	ids, err := client.SMembers(ctx, r.prefix+"u:"+endUserID).Result()
	cancel()
	if err = r.backend.Report(err); err != nil {
		return 0, err
	}
	count := 0
	for _, id := range ids {
		n, err := r.runOn(client, flagScript, ms(time.Now()), id, appID, field, value)
		if err != nil {
			return count, err
		}
		if n == 1 {
			count++
		}
	}
	return count, nil
}

func (r *RedisStore) setFlag(appID, endUserID, field string, on bool) int {
	r.flushPending()
	count, err := r.setFlagOnce(appID, endUserID, field, on)
	if errors.Is(err, kit.ErrSharedUnavailable) {
		r.later(func(*redis.Client) error {
			_, err := r.setFlagOnce(appID, endUserID, field, on)
			return err
		})
	}
	return count
}

// SetRightsDigest implements Store. Unlike the flags it is not kept for replay while Redis is down:
// a digest that was not recorded only makes the next daily response carry the snapshot again.
func (r *RedisStore) SetRightsDigest(sessionID, digest string) error {
	result, err := r.run(rightsScript, ms(time.Now()), sessionID, digest)
	if err != nil {
		return err
	}
	if n, _ := result.(int64); n != 1 {
		return ErrNotFound
	}
	return nil
}

// Sweep implements Store: it clears the indexes of sessions whose keys expired in Redis.
func (r *RedisStore) Sweep(now time.Time) int {
	r.flushPending()
	client, err := r.client()
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	count := 0
	iter := client.SScan(ctx, r.prefix+"all", 0, "", 500).Iterator()
	var ids []string
	for iter.Next(ctx) {
		ids = append(ids, iter.Val())
	}
	if r.backend.Report(iter.Err()) != nil {
		return 0
	}
	for _, id := range ids {
		if n, err := r.runOn(client, reapScript, ms(now), id); err == nil && n == 1 {
			count++
		}
	}
	return count
}
