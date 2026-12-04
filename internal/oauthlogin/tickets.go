// Package oauthlogin carries third-party sign-in between the terminal and the provider: the owner's
// personal sign-in apps, and the identity sources of per-user organizations.
// A terminal gets a ticket and a state; the user authorizes on the provider's page, the provider
// sends the browser back to the callback with a code and the state; the server trades the code for
// the person's ID on that platform with the owner's app secret and marks the ticket; the terminal,
// polling with the ticket, then signs in, signs up or binds.
package oauthlogin

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"hexlm/config"
	"hexlm/internal/kit"
)

// Ticket purposes: a first authentication or a key added inside a session.
const (
	PurposeLogin = "login"
	PurposeBind  = "bind"
)

// Ticket states.
const (
	StatusPending    = "pending"
	StatusAuthorized = "authorized"
	StatusFailed     = "failed"
)

// Failure reasons a ticket and the login log record.
const (
	ReasonDenied         = "oauth_denied"
	ReasonAppUnavailable = "oauth_app_unavailable"
	ReasonExchangeFailed = "oauth_exchange_failed"
	// ReasonIdpUnreachable is an organization's identity source that could not be reached.
	ReasonIdpUnreachable = "idp_unreachable"
)

// PollInterval is how far ahead a pending ticket tells the terminal to ask again.
const PollInterval = 2 * time.Second

const (
	ticketKeyPrefix = "oauth:ticket:"
	stateKeyPrefix  = "oauth:state:"
	claimKeyPrefix  = "oauth:claim:"
	// claimTTL bounds how long a claim outlives a process that died while finishing a ticket.
	claimTTL = 30 * time.Second
)

// ErrTicketsDown reports that tickets cannot be kept, so no third-party sign-in can start.
var ErrTicketsDown = errors.New("oauth ticket store unavailable")

// Cache keeps tickets; the terminal handlers and the callback share it.
type Cache interface {
	SetNX(ctx context.Context, key string, value any, expiration time.Duration) (bool, error)
	Set(ctx context.Context, key string, value any, expiration time.Duration) error
	Get(ctx context.Context, key string, dest any) error
	Delete(ctx context.Context, key string) error
}

// Ticket ties one authorization to the terminal that asked for it. It is no secret and carries no
// identity until the callback fills Subject.
type Ticket struct {
	ID    string `json:"id"`
	State string `json:"state"`
	// AppID is the line; OwnerID owns the sign-in app whose secret trades the code.
	AppID   string `json:"app_id"`
	AppName string `json:"app_name"`
	OwnerID string `json:"owner_id"`
	Issuer  string `json:"issuer"`
	Purpose string `json:"purpose"`
	// DeviceID binds a sign-in ticket to the device that asked; SessionID and EndUserID bind a
	// bind ticket to the session that asked.
	DeviceID  string `json:"device_id,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	EndUserID string `json:"end_user_id,omitempty"`
	// Nonce and Verifier go with an organization's identity source: the nonce its ID token must
	// carry, and the PKCE verifier of the challenge the terminal sent. The verifier never leaves
	// the server.
	Nonce    string `json:"nonce,omitempty"`
	Verifier string `json:"verifier,omitempty"`
	Status   string `json:"status"`
	Subject  string `json:"subject,omitempty"`
	// DisplayName is the name an identity source gave the person.
	DisplayName string    `json:"display_name,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// Tickets stores tickets in the cache for the auth window.
//
// Concurrency: Safe for concurrent use; the cache serializes each key.
type Tickets struct {
	cache  func() Cache
	window func() time.Duration
}

// NewTickets builds the ticket store. A nil cache function uses the process-wide cache.
func NewTickets(cache func() Cache) *Tickets {
	if cache == nil {
		cache = func() Cache {
			if manager := kit.GlobalCacheManager(); manager != nil {
				return manager
			}
			return nil
		}
	}
	return &Tickets{cache: cache, window: config.GetAuthWindow}
}

func randomToken() (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// Issue stores a new pending ticket with a fresh ID and state.
func (t *Tickets) Issue(ctx context.Context, ticket Ticket, now time.Time) (Ticket, error) {
	cache := t.cache()
	if cache == nil {
		return Ticket{}, ErrTicketsDown
	}
	var err error
	if ticket.ID, err = randomToken(); err != nil {
		return Ticket{}, err
	}
	if ticket.State, err = randomToken(); err != nil {
		return Ticket{}, err
	}
	window := t.window()
	ticket.Status, ticket.ExpiresAt = StatusPending, now.Add(window)
	if err := t.save(ctx, cache, ticket, window); err != nil {
		return Ticket{}, err
	}
	if err := cache.Set(ctx, stateKeyPrefix+ticket.State, ticket.ID, window); err != nil {
		return Ticket{}, ErrTicketsDown
	}
	return ticket, nil
}

func (t *Tickets) save(ctx context.Context, cache Cache, ticket Ticket, ttl time.Duration) error {
	raw, err := json.Marshal(ticket)
	if err != nil {
		return err
	}
	if err := cache.Set(ctx, ticketKeyPrefix+ticket.ID, string(raw), ttl); err != nil {
		return ErrTicketsDown
	}
	return nil
}

// Load returns a live ticket, or nil when it is unknown or past its window.
func (t *Tickets) Load(ctx context.Context, id string, now time.Time) (*Ticket, error) {
	cache := t.cache()
	if cache == nil {
		return nil, ErrTicketsDown
	}
	if id == "" {
		return nil, nil
	}
	var raw string
	if err := cache.Get(ctx, ticketKeyPrefix+id, &raw); err != nil {
		if kit.IsCacheMiss(err) {
			return nil, nil
		}
		return nil, ErrTicketsDown
	}
	var ticket Ticket
	if err := json.Unmarshal([]byte(raw), &ticket); err != nil {
		return nil, err
	}
	if !now.Before(ticket.ExpiresAt) {
		return nil, nil
	}
	return &ticket, nil
}

// ByState returns the live ticket a state stands for, or nil.
func (t *Tickets) ByState(ctx context.Context, state string, now time.Time) (*Ticket, error) {
	cache := t.cache()
	if cache == nil {
		return nil, ErrTicketsDown
	}
	if state == "" {
		return nil, nil
	}
	var id string
	if err := cache.Get(ctx, stateKeyPrefix+state, &id); err != nil {
		if kit.IsCacheMiss(err) {
			return nil, nil
		}
		return nil, ErrTicketsDown
	}
	return t.Load(ctx, id, now)
}

// Settle records the outcome of the authorization on a pending ticket: the person's ID on the
// platform, or why there is none. A ticket already settled keeps its first outcome, so a replayed
// callback changes nothing.
func (t *Tickets) Settle(ctx context.Context, ticket *Ticket, subject, reason string, now time.Time) error {
	cache := t.cache()
	if cache == nil {
		return ErrTicketsDown
	}
	claimed, err := cache.SetNX(ctx, claimKeyPrefix+"settle:"+ticket.ID, "1", t.window())
	if err != nil {
		return ErrTicketsDown
	}
	if !claimed {
		return nil
	}
	if subject != "" {
		ticket.Status, ticket.Subject = StatusAuthorized, subject
	} else {
		ticket.Status, ticket.Reason = StatusFailed, reason
	}
	left := ticket.ExpiresAt.Sub(now)
	if left <= 0 {
		return nil
	}
	return t.save(ctx, cache, *ticket, left)
}

// Claim marks a ticket as being finished, so two polls that arrive together cannot both use one
// authorization. The returned release lets a later poll try again, as after a full device quota.
func (t *Tickets) Claim(ctx context.Context, id string) (func(), bool, error) {
	cache := t.cache()
	if cache == nil {
		return nil, false, ErrTicketsDown
	}
	key := claimKeyPrefix + "finish:" + id
	token := kit.NewLockToken()
	claimed, err := cache.SetNX(ctx, key, token, claimTTL)
	if err != nil {
		return nil, false, ErrTicketsDown
	}
	if !claimed {
		return nil, false, nil
	}
	return func() { kit.ReleaseLock(context.WithoutCancel(ctx), cache, key, token) }, true, nil
}

// Consume ends a ticket once its authorization has been used or refused for good.
func (t *Tickets) Consume(ctx context.Context, ticket *Ticket) {
	cache := t.cache()
	if cache == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	_ = cache.Delete(ctx, ticketKeyPrefix+ticket.ID)
	_ = cache.Delete(ctx, stateKeyPrefix+ticket.State)
}
