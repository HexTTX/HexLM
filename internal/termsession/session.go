// Package termsession keeps terminal sessions. A session lives only in the store, never in the
// database: losing one costs the terminal a reissue, not data. The store here keeps them in
// process memory; a shared store for several instances can implement the same interface.
package termsession

import (
	"errors"
	"time"
)

// Session is one terminal session: an identity on one device chain, with the keys the frame
// protocol derives from.
type Session struct {
	SessionID string
	AppID     string
	EndUserID string
	VersionID string
	ChainID   string
	DeviceID  string
	// OrganizationID is set on sessions of enterprise identities: each one holds a seat of that
	// organization while it lives.
	OrganizationID string
	// SeatKey is what the session holds its seat by: empty for its chain, as in a shared
	// organization, or its person in a per-user one, where one person's sessions share a seat.
	SeatKey string

	SessionKey []byte
	SignKey    []byte

	IP         string
	DeviceInfo string

	// RateLimit is how many daily requests per minute the session may send, taken from its line
	// when the session is created; 0 uses the platform default.
	RateLimit int

	// Hint is set while the identity has in-client messages waiting; heartbeats carry it so an
	// idle terminal comes to fetch them. It is only a hint: the queue in storage decides.
	Hint bool

	// Throttled is set while the identity runs under a Throttle enforcement; the pipeline then
	// discounts the session's daily rate. Enforcement changes flip it on live sessions.
	Throttled bool

	// RightsDigest identifies the rights snapshot the terminal was last given: the full one when the
	// session was built, then each one a daily response carried. A daily response carries the
	// snapshot only when it no longer matches.
	RightsDigest string

	CreatedAt  time.Time
	LastSeenAt time.Time
	// ExpiresAt is pushed forward by heartbeats, never past HardExpiresAt.
	ExpiresAt time.Time
	// HardExpiresAt is set by the first authentication and inherited by reissues.
	HardExpiresAt time.Time
}

// EndReason says why a session ended before it expired; the terminal is told which.
type EndReason string

// End reasons.
const (
	// EndKicked is a session displaced by a newer login.
	EndKicked EndReason = "kicked"
	// EndDisconnected is a session whose device was taken away from it: an administrator
	// disconnected or unbound the device, a new device took its slot, or the identity's dog was
	// reported lost. Its device chain is revoked with it, so the terminal has to authenticate again.
	EndDisconnected EndReason = "disconnected"
	// EndRevoked is a session ended because what it stood on was withdrawn, such as its version.
	EndRevoked EndReason = "revoked"
	// EndHeld is a session whose identity was put under a manual hold.
	EndHeld EndReason = "held"
	// EndDropped is a session whose identity a risk Drop disconnected.
	EndDropped EndReason = "dropped"
	// EndGateClosed is a session whose line stopped serving terminals.
	EndGateClosed EndReason = "gate_closed"
	// EndInvalidated is a session the protocol gave up on: a sequence number came back with another
	// nonce, or a turned-over reissue key of its chain was used again, which revokes the chain. The
	// terminal rebuilds the session, or signs in again when the chain is gone.
	EndInvalidated EndReason = "invalidated"
	// EndLoggedOut is a session its terminal ended on the way out; the chain stays.
	EndLoggedOut EndReason = "logged_out"
	// EndSeatRevoked is a session whose machine left its organization's list, or whose
	// organization was disabled.
	EndSeatRevoked EndReason = "seat_revoked"
)

// ErrSeatPoolFull is a seated session refused because its organization has every seat taken.
var ErrSeatPoolFull = errors.New("organization seats are all taken")

// ErrNotFound is a session the store does not hold: never created, expired or removed.
var ErrNotFound = errors.New("terminal session not found")

// EndedError is a session that was ended early; it is reported until the session would have
// expired on its own, so the terminal learns why instead of just seeing it gone.
type EndedError struct {
	Reason EndReason
	// AppID and VersionID are those of the session that ended, so a terminal told its version was
	// revoked can be offered the build to install instead.
	AppID     string
	VersionID string
	// RetryAfter, when set, is when the terminal may come back, such as the end of the risk Drop
	// that ended the session.
	RetryAfter time.Time
}

func (e *EndedError) Error() string {
	return "terminal session ended: " + string(e.Reason)
}

// Match selects sessions. Empty fields match everything; a nil AppIDs matches every line, and
// an empty non-nil AppIDs matches none.
type Match struct {
	AppIDs         []string
	EndUserID      string
	VersionID      string
	ChainID        string
	OrganizationID string
}

// Store keeps terminal sessions.
type Store interface {
	// Create stores a session. It first removes any session of the same chain, then, when quota
	// is above zero and the identity already has quota sessions, ends the oldest ones as kicked.
	// It returns the sessions it ended or removed.
	Create(session Session, quota int, now time.Time) ([]Session, error)
	// CreateSeated stores a session of an enterprise identity. Sessions of one organization count
	// against its seats by seat holder: the session of the same chain is replaced, and sessions of
	// one holder take one seat (capped at PerUserSessionCap concurrent sessions per holder when
	// SeatKey is set, kicking the oldest overflow sessions). When other holders already take
	// seatCap seats it returns ErrSeatPoolFull and changes nothing; counting and storing are one
	// step, so two machines cannot both take the last seat.
	CreateSeated(session Session, seatCap int, now time.Time) ([]Session, error)
	// Get returns a live session, ErrNotFound, or *EndedError.
	Get(sessionID string, now time.Time) (Session, error)
	// Touch records a heartbeat: LastSeenAt becomes now and ExpiresAt now plus ttl, capped at
	// HardExpiresAt.
	Touch(sessionID string, now time.Time, ttl time.Duration) (Session, error)
	// NextSeq allocates the next server-to-client sequence number of a session.
	NextSeq(sessionID string) (uint64, error)
	// End ends the matching live sessions for reason and returns how many it ended.
	End(match Match, reason EndReason, now time.Time) int
	// EndWithRetry ends the matching live sessions like End and keeps retryAt with the reason, so
	// the terminal is told when it may come back.
	EndWithRetry(match Match, reason EndReason, retryAt, now time.Time) int
	// EndOne ends one live session for reason and reports whether it existed.
	EndOne(sessionID string, reason EndReason, now time.Time) bool
	// Remove drops the matching sessions and their end records without a trace, for data that is
	// being erased.
	Remove(match Match) int
	// List returns copies of the matching live sessions.
	List(match Match, now time.Time) []Session
	// SetHint sets the message hint of every session of the identity on the line and returns how
	// many sessions it set.
	SetHint(appID, endUserID string, on bool) int
	// SetThrottled sets the throttle flag of every session of the identity on the line and returns
	// how many sessions it set.
	SetThrottled(appID, endUserID string, on bool) int
	// SetRightsDigest records the digest of the rights snapshot a session's terminal was just given.
	// It returns ErrNotFound when the session is gone.
	SetRightsDigest(sessionID, digest string) error
	// Sweep drops expired sessions and end records.
	Sweep(now time.Time) int
}

// SeatHolder is what the session takes its seat by: its seat key, or its chain without one.
func (s Session) SeatHolder() string {
	if s.SeatKey != "" {
		return s.SeatKey
	}
	return s.ChainID
}
