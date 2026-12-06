package hexlm

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"sync"
)

// sharedArea is the session state every instance of one software line shares, guarded by the
// instance lock. On Windows it is named shared memory and a named mutex; elsewhere it lives in the
// process and a file lock keeps a second instance out.
type sharedArea interface {
	// lock takes the instance lock, waiting until ctx ends; the returned func releases it.
	lock(ctx context.Context) (func(), error)
	// state is the area's bytes, to be read and written only under the lock.
	state() sharedState
	close() error
}

// sharedState lays out the 320-byte shared area (layout v2). Fields are fixed-width little-endian
// at fixed offsets, session keys are XOR-masked with a per-session random salt, and bytes 0..287
// are authenticated by an HMAC-SHA256 tag in bytes 288..319.
type sharedState struct {
	b      []byte
	ipcKey []byte
}

const (
	sharedMagic  = 0x534D4C48 // "HLMS"
	sharedLayout = 2
	sharedSize   = 320
	sessionIDMax = 126

	sharedKeySize  = 32
	sharedSaltSize = 32
	sharedTagSize  = 32

	sharedMinHeartbeatMs = 1_000
	sharedMaxHeartbeatMs = 3_600_000
	sharedMinTTLMs       = 1_000
	sharedMaxTTLMs       = 86_400_000

	offMagic      = 0
	offLayout     = 4
	offGeneration = 8
	offInstances  = 16
	offActive     = 20
	offSeq        = 24
	offLastBeat   = 32
	offHeartbeat  = 40
	offTTL        = 48
	offReserved   = 56
	offSessionKey = 64
	offSignKey    = 96
	offIDLen      = 128
	offID         = 130
	offSalt       = 256
	offTag        = 288
)

// deriveIPCKey computes the 32-byte shared-memory v2 MAC and masking key for one user SID and
// software line: SHA-256("hexlm/ipc/v2\x00" || userSID || "\x00" || softwareID).
func deriveIPCKey(userSID, softwareID string) []byte {
	h := sha256.New()
	h.Write([]byte("hexlm/ipc/v2\x00"))
	h.Write([]byte(userSID))
	h.Write([]byte{0})
	h.Write([]byte(softwareID))
	return h.Sum(nil)
}

func randomIPCKey() ([]byte, error) {
	key := make([]byte, sharedKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return key, nil
}

func deriveMask(ipcKey []byte, label string, salt []byte) []byte {
	mac := hmac.New(sha256.New, ipcKey)
	mac.Write([]byte(label))
	mac.Write(salt)
	return mac.Sum(nil)
}

func clampU64(v, lo, hi uint64) uint64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s sharedState) u64(off int) uint64      { return binary.LittleEndian.Uint64(s.b[off:]) }
func (s sharedState) put64(off int, v uint64) { binary.LittleEndian.PutUint64(s.b[off:], v) }
func (s sharedState) u32(off int) uint32      { return binary.LittleEndian.Uint32(s.b[off:]) }
func (s sharedState) put32(off int, v uint32) { binary.LittleEndian.PutUint32(s.b[off:], v) }

func (s sharedState) computeTag() []byte {
	mac := hmac.New(sha256.New, s.ipcKey)
	mac.Write(s.b[:offTag])
	return mac.Sum(nil)
}

func (s sharedState) updateTag() {
	if len(s.b) < sharedSize || len(s.ipcKey) != sharedKeySize {
		return
	}
	copy(s.b[offTag:offTag+sharedTagSize], s.computeTag())
}

// verifyTag checks magic, layout v2, and the constant-time HMAC-SHA256 tag over bytes 0..287.
func (s sharedState) verifyTag() bool {
	if len(s.b) < sharedSize || len(s.ipcKey) != sharedKeySize {
		return false
	}
	if s.u32(offMagic) != sharedMagic || s.u32(offLayout) != sharedLayout {
		return false
	}
	want := s.computeTag()
	return hmac.Equal(want, s.b[offTag:offTag+sharedTagSize])
}

func (s sharedState) reset() {
	if len(s.b) < sharedSize {
		return
	}
	clear(s.b[:sharedSize])
	s.put32(offMagic, sharedMagic)
	s.put32(offLayout, sharedLayout)
	s.updateTag()
}

// init lays down an empty authenticated area unless it already carries this magic, layout, and a
// valid HMAC tag.
func (s sharedState) init() {
	if s.verifyTag() {
		return
	}
	s.reset()
}

func (s sharedState) generation() uint64 {
	if !s.verifyTag() {
		return 0
	}
	return s.u64(offGeneration)
}

func (s sharedState) instances() uint32 {
	if !s.verifyTag() {
		return 0
	}
	return s.u32(offInstances)
}

func (s sharedState) active() bool {
	if !s.verifyTag() {
		s.reset()
		return false
	}
	return s.u32(offActive) == 1
}

func (s sharedState) lastBeat() int64 {
	if !s.verifyTag() {
		return 0
	}
	return int64(s.u64(offLastBeat)) // #nosec G115 -- written from an int64
}

func (s sharedState) setInstances(n uint32) {
	if !s.verifyTag() {
		s.reset()
	}
	s.put32(offInstances, n)
	s.updateTag()
}

func (s sharedState) setLastBeat(ms int64) {
	if !s.verifyTag() {
		s.reset()
	}
	s.put64(offLastBeat, uint64(ms)) // #nosec G115 -- stored as bits
	s.updateTag()
}

// nextSeq hands out the next client-to-server sequence number.
func (s sharedState) nextSeq() uint64 {
	if !s.verifyTag() {
		s.reset()
	}
	seq := s.u64(offSeq) + 1
	s.put64(offSeq, seq)
	s.updateTag()
	return seq
}

// session verifies the tag, unmasks the live session keys, and clamps pace fields to safe bounds.
func (s sharedState) session() (id string, sessionKey, signKey []byte, heartbeatMs, ttlMs uint64) {
	if !s.verifyTag() {
		s.reset()
		return "", nil, nil, 0, 0
	}
	if s.u32(offActive) != 1 {
		return "", nil, nil, 0, 0
	}
	salt := s.b[offSalt : offSalt+sharedSaltSize]
	mask0 := deriveMask(s.ipcKey, "mask0", salt)
	mask1 := deriveMask(s.ipcKey, "mask1", salt)
	defer clear(mask0)
	defer clear(mask1)

	sessionKey = make([]byte, sharedKeySize)
	signKey = make([]byte, sharedKeySize)
	for i := range sharedKeySize {
		sessionKey[i] = s.b[offSessionKey+i] ^ mask0[i]
		signKey[i] = s.b[offSignKey+i] ^ mask1[i]
	}
	n := min(int(binary.LittleEndian.Uint16(s.b[offIDLen:])), sessionIDMax)
	return string(s.b[offID : offID+n]),
		sessionKey,
		signKey,
		clampU64(s.u64(offHeartbeat), sharedMinHeartbeatMs, sharedMaxHeartbeatMs),
		clampU64(s.u64(offTTL), sharedMinTTLMs, sharedMaxTTLMs)
}

// setSession publishes a new session to every instance: a new generation, sequence numbers from
// zero, no heartbeat yet, a fresh per-session masking salt, and an updated authentication tag.
func (s sharedState) setSession(id string, sessionKey, signKey []byte, heartbeatMs, ttlMs uint64) {
	if !s.verifyTag() {
		s.reset()
	}
	s.put64(offGeneration, s.u64(offGeneration)+1)
	s.put32(offActive, 1)
	s.put64(offSeq, 0)
	s.put64(offLastBeat, 0)
	s.put64(offHeartbeat, heartbeatMs)
	s.put64(offTTL, ttlMs)
	s.put64(offReserved, 0)

	salt := s.b[offSalt : offSalt+sharedSaltSize]
	if _, err := rand.Read(salt); err != nil {
		panic("hexlm: crypto/rand: " + err.Error())
	}
	mask0 := deriveMask(s.ipcKey, "mask0", salt)
	mask1 := deriveMask(s.ipcKey, "mask1", salt)
	defer clear(mask0)
	defer clear(mask1)

	clear(s.b[offSessionKey : offSessionKey+2*sharedKeySize])
	copy(s.b[offSessionKey:offSessionKey+sharedKeySize], sessionKey)
	copy(s.b[offSignKey:offSignKey+sharedKeySize], signKey)
	for i := range sharedKeySize {
		s.b[offSessionKey+i] ^= mask0[i]
		s.b[offSignKey+i] ^= mask1[i]
	}

	id = id[:min(len(id), sessionIDMax)]
	binary.LittleEndian.PutUint16(s.b[offIDLen:], uint16(len(id))) // #nosec G115 -- capped above
	clear(s.b[offID : offID+sessionIDMax])
	copy(s.b[offID:offID+sessionIDMax], id)
	s.updateTag()
}

// endSession drops the session for every instance, wipes masked keys, ID, and salt, and updates tag.
func (s sharedState) endSession() {
	if !s.verifyTag() {
		s.reset()
		return
	}
	s.put64(offGeneration, s.u64(offGeneration)+1)
	s.put32(offActive, 0)
	s.put64(offSeq, 0)
	s.put64(offLastBeat, 0)
	s.put64(offHeartbeat, 0)
	s.put64(offTTL, 0)
	s.put64(offReserved, 0)
	clear(s.b[offSessionKey:offTag])
	s.updateTag()
}

// isolatedArea keeps session state strictly inside this process without creating any OS-named
// section, mutex, or lock file; used when Config.IsolateSession is enabled.
type isolatedArea struct {
	mu     sync.Mutex
	bytes  []byte
	ipcKey []byte
}

func openIsolatedArea() (sharedArea, error) {
	ipcKey, err := randomIPCKey()
	if err != nil {
		return nil, err
	}
	a := &isolatedArea{
		bytes:  make([]byte, sharedSize),
		ipcKey: ipcKey,
	}
	a.state().init()
	return a, nil
}

func (a *isolatedArea) lock(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	return a.mu.Unlock, nil
}

func (a *isolatedArea) state() sharedState {
	return sharedState{b: a.bytes, ipcKey: a.ipcKey}
}

func (a *isolatedArea) close() error {
	clear(a.bytes)
	clear(a.ipcKey)
	return nil
}

// objectName turns a software line into a name safe for named objects and files.
func objectName(softwareID string) string {
	var b strings.Builder
	for _, r := range softwareID {
		if r < 128 && (r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}
