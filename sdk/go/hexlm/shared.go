package hexlm

import (
	"context"
	"encoding/binary"
	"strings"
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

// sharedState lays out the shared area. Fields are fixed-width little-endian at fixed offsets;
// the session ID is a length and up to sessionIDMax bytes.
type sharedState []byte

const (
	sharedMagic  = 0x534D4C48 // "HLMS"
	sharedLayout = 1
	sharedSize   = 256
	sessionIDMax = 126

	offMagic      = 0
	offLayout     = 4
	offGeneration = 8
	offInstances  = 16
	offActive     = 20
	offSeq        = 24
	offLastBeat   = 32
	offHeartbeat  = 40
	offTTL        = 48
	offOffset     = 56
	offSessionKey = 64
	offSignKey    = 96
	offIDLen      = 128
	offID         = 130
)

// init lays down an empty area the first time any instance maps it.
func (s sharedState) init() {
	le := binary.LittleEndian
	if le.Uint32(s[offMagic:]) == sharedMagic && le.Uint32(s[offLayout:]) == sharedLayout {
		return
	}
	clear(s)
	le.PutUint32(s[offMagic:], sharedMagic)
	le.PutUint32(s[offLayout:], sharedLayout)
}

func (s sharedState) u64(off int) uint64      { return binary.LittleEndian.Uint64(s[off:]) }
func (s sharedState) put64(off int, v uint64) { binary.LittleEndian.PutUint64(s[off:], v) }
func (s sharedState) u32(off int) uint32      { return binary.LittleEndian.Uint32(s[off:]) }
func (s sharedState) put32(off int, v uint32) { binary.LittleEndian.PutUint32(s[off:], v) }

func (s sharedState) generation() uint64 { return s.u64(offGeneration) }
func (s sharedState) instances() uint32  { return s.u32(offInstances) }
func (s sharedState) active() bool       { return s.u32(offActive) == 1 }
func (s sharedState) lastBeat() int64    { return int64(s.u64(offLastBeat)) } // #nosec G115 -- written from an int64
func (s sharedState) offset() int64      { return int64(s.u64(offOffset)) }   // #nosec G115 -- written from an int64

func (s sharedState) setInstances(n uint32) { s.put32(offInstances, n) }
func (s sharedState) setLastBeat(ms int64)  { s.put64(offLastBeat, uint64(ms)) } // #nosec G115 -- stored as bits
func (s sharedState) setOffset(ms int64)    { s.put64(offOffset, uint64(ms)) }   // #nosec G115 -- stored as bits

// nextSeq hands out the next client-to-server sequence number.
func (s sharedState) nextSeq() uint64 {
	seq := s.u64(offSeq) + 1
	s.put64(offSeq, seq)
	return seq
}

// session reads the live session: its ID, keys and pace.
func (s sharedState) session() (id string, sessionKey, signKey []byte, heartbeatMs, ttlMs uint64) {
	n := int(binary.LittleEndian.Uint16(s[offIDLen:]))
	n = min(n, sessionIDMax)
	return string(s[offID : offID+n]),
		append([]byte(nil), s[offSessionKey:offSessionKey+32]...),
		append([]byte(nil), s[offSignKey:offSignKey+32]...),
		s.u64(offHeartbeat), s.u64(offTTL)
}

// setSession publishes a new session to every instance: a new generation, sequence numbers from
// zero, and no heartbeat yet.
func (s sharedState) setSession(id string, sessionKey, signKey []byte, heartbeatMs, ttlMs uint64) {
	s.put64(offGeneration, s.generation()+1)
	s.put32(offActive, 1)
	s.put64(offSeq, 0)
	s.put64(offLastBeat, 0)
	s.put64(offHeartbeat, heartbeatMs)
	s.put64(offTTL, ttlMs)
	copy(s[offSessionKey:offSessionKey+32], sessionKey)
	copy(s[offSignKey:offSignKey+32], signKey)
	id = id[:min(len(id), sessionIDMax)]
	binary.LittleEndian.PutUint16(s[offIDLen:], uint16(len(id))) // #nosec G115 -- capped above
	copy(s[offID:offID+sessionIDMax], id)
}

// endSession drops the session for every instance and wipes its keys.
func (s sharedState) endSession() {
	s.put64(offGeneration, s.generation()+1)
	s.put32(offActive, 0)
	clear(s[offSessionKey : offID+sessionIDMax])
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
