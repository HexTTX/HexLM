package hexlm

import (
	"errors"
	"fmt"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
)

var (
	// ErrSignInRequired means there is no usable device chain: the host shows its sign-in and calls
	// SignIn. It follows a 23 from the server, a chain that was never stored, or a sign-out.
	ErrSignInRequired = errors.New("hexlm: sign-in required")
	// ErrAlreadyRunning means another instance holds this line's device chain on a platform where
	// instances cannot share a session.
	ErrAlreadyRunning = errors.New("hexlm: another instance of this software is running")
	// ErrClosed is a call on a client after Close.
	ErrClosed = errors.New("hexlm: client closed")
	// ErrNotSignedIn is a request made before SignIn or Resume succeeded.
	ErrNotSignedIn = errors.New("hexlm: no session")
	// ErrCertPinMismatch is returned in strict pin mode when the server certificate chain does not
	// match any configured SPKI pin.
	ErrCertPinMismatch = errors.New("hexlm: server certificate did not match any configured pin")
)

// StatusError is a request the server refused. Status is the code; Reject carries what the server
// sent along with it; Authenticated reports whether the rejection passed cryptographic
// verification (session ResponseMAC or RejectPayload.sig).
type StatusError struct {
	Status        termv1.Status
	Reject        *termv1.RejectPayload
	Authenticated bool
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("hexlm: server refused with %d (%s)", int32(e.Status), e.Status)
}

// RetryAfter is when the server suggests trying again, or zero when it gave no time.
func (e *StatusError) RetryAfter() time.Time {
	if ms := e.Reject.GetRetryAfter(); ms > 0 {
		return time.UnixMilli(int64(ms)) // #nosec G115 -- a server time fits
	}
	return time.Time{}
}

// Category is the range the status falls in; unknown codes are handled by their range.
func (e *StatusError) Category() termwire.Category {
	return termwire.CategoryOf(e.Status)
}

// statusOf returns the status of a StatusError in err, or SUCCESS when there is none.
func statusOf(err error) termv1.Status {
	var se *StatusError
	if errors.As(err, &se) {
		return se.Status
	}
	return termv1.Status_STATUS_SUCCESS
}
