package hexlm

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"

	"google.golang.org/protobuf/proto"
)

// Identity kinds a device chain remembers, so the SDK knows whether it may sign in again alone.
const (
	kindAccount = "account"
	kindOneCard = "one_card"
	kindHardKey = "hard_key"
	kindOAuth   = "oauth"
)

// Client is one instance of the host's software talking to the server.
//
// Concurrency: safe for concurrent use. Instances of the same software line on one Windows logon
// share a single session through the instance lock; the fields below are this process's view.
type Client struct {
	cfg        Config
	version    termclient.Version
	signPub    ed25519.PublicKey
	http       *http.Client
	pins       *pinGuard // nil without Config.CertPins
	store      Store
	areaMu     sync.RWMutex
	area       sharedArea
	areaClosed bool
	deviceID   string
	jitter     time.Duration

	mu                   sync.Mutex
	closing              bool
	closed               bool
	closeDone            chan struct{}
	gen                  uint64              // generation of the shared session this view was built from
	session              *termclient.Session // nil until a session is adopted
	heartbeat            time.Duration
	sessionTTL           time.Duration
	lastVerifiedMono     time.Time // monotonic timestamp of last cryptographically verified server contact
	seenBeatMs           int64     // last shared-area beat timestamp already accounted for
	verifiedOffsetMs     int64     // server minus local ms from the last verified response
	verifiedSrvTimeMs    int64     // exact server Unix ms from the last verified response
	verifiedLocalMs      int64     // local Unix ms captured alongside verifiedSrvTimeMs
	skewHintMs           int64     // transient unauthenticated offset hint for retries; never persisted
	hasSkewHint          bool
	ack                  string // message to acknowledge on the next request
	shown                map[string]struct{}
	rights               *termv1.RightsSnapshot
	release              *termv1.ReleaseOffer
	lease                []byte
	leaseSig             []byte
	pendingGraceGrant    []byte
	pendingGraceGrantSig []byte
	graceGrantDue        bool
	reported             uint64      // generation whose end the host has heard about
	ending               *SessionEnd // a session end to tell the host once the lock is released
	jittered             bool
	beating              bool
	anchorDue            bool // a verified server time awaits being written to the chain
	savedAt              time.Time
	events               []*termv1.TelemetryEvent // telemetry waiting for the next batch
	teleDue              chan struct{}            // a full telemetry batch is queued; buffered by one
	stop                 chan struct{}
	stopOnce             sync.Once
	done                 chan struct{}
}

// New builds the client for one software line. It fails with ErrAlreadyRunning where instances
// cannot share a session and another one holds the device chain.
func New(cfg Config) (*Client, error) {
	if err := cfg.check(); err != nil {
		return nil, err
	}
	signPub, _, err := termcrypto.ParsePublicKey(cfg.VersionKey)
	if err != nil {
		return nil, err
	}
	pins, err := parsePins(cfg.CertPins)
	if err != nil {
		return nil, err
	}
	dir := cfg.StoreDir
	if dir == "" {
		d, err := defaultDir(objectName(cfg.SoftwareID))
		if err != nil {
			return nil, err
		}
		dir = d
	}
	device := cfg.DeviceID
	if device == "" {
		d, err := deviceID(cfg.SoftwareID, dir)
		if err != nil {
			return nil, err
		}
		device = d
	}
	store := cfg.Store
	if store == nil {
		store = newFileStore(dir, cfg.SoftwareID, device)
	}
	var area sharedArea
	if cfg.IsolateSession {
		area, err = openIsolatedArea()
	} else {
		area, err = openArea(cfg.SoftwareID, dir)
	}
	if err != nil {
		return nil, err
	}
	var httpClient *http.Client
	if cfg.HTTPClient == nil {
		httpClient = &http.Client{Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         (&net.Dialer{Timeout: connectTimeout}).DialContext,
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: connectTimeout,
			// Exceed the 120s default heartbeat cadence so TLS/HTTP2 connections stay warm across pings.
			IdleConnTimeout: 180 * time.Second,
		}}
	} else {
		copied := *cfg.HTTPClient
		httpClient = &copied
	}
	httpClient.CheckRedirect = redirectPolicy(httpClient.CheckRedirect)
	var guard *pinGuard
	if len(pins) > 0 {
		guard, err = newPinGuard(httpClient.Transport, cfg.ServerURL, pins, cfg.pinModeStrict())
		if err != nil {
			_ = area.close()
			return nil, err
		}
		httpClient.Transport = guard
	}
	jitter := cfg.StartJitter
	if jitter == 0 {
		jitter = defaultJitter
	}
	c := &Client{
		cfg:       cfg,
		version:   termclient.Version{SoftwareID: termclient.WireID(cfg.SoftwareID), VersionID: termclient.WireID(cfg.VersionID), PublicKey: cfg.VersionKey},
		signPub:   signPub,
		http:      httpClient,
		pins:      guard,
		store:     store,
		area:      area,
		deviceID:  device,
		jitter:    max(jitter, 0),
		shown:     map[string]struct{}{},
		teleDue:   make(chan struct{}, 1),
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
		closeDone: make(chan struct{}),
	}
	unlock, err := area.lock(context.Background())
	if err != nil {
		_ = area.close()
		return nil, err
	}
	st := area.state()
	st.setInstances(st.instances() + 1)
	unlock()
	return c, nil
}

func isNoRedirectPath(p string) bool {
	return p == "/term" || strings.HasSuffix(p, "/term") ||
		p == "/api/xfer" || strings.HasPrefix(p, "/api/xfer/") || strings.Contains(p, "/api/xfer/")
}

// redirectPolicy refuses all HTTP redirects for protocol frames (/term) and presigned transfer
// endpoints (/api/xfer), and blocks https->http scheme downgrades on release downloads.
func redirectPolicy(prev func(*http.Request, []*http.Request) error) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 {
			if isNoRedirectPath(via[0].URL.Path) || isNoRedirectPath(via[len(via)-1].URL.Path) {
				return http.ErrUseLastResponse
			}
			prevScheme := strings.ToLower(via[len(via)-1].URL.Scheme)
			nextScheme := strings.ToLower(req.URL.Scheme)
			if nextScheme != "https" && nextScheme != "http" {
				return fmt.Errorf("hexlm: refused redirect to disallowed scheme %q", req.URL.Scheme)
			}
			if prevScheme == "https" && nextScheme != "https" {
				return errors.New("hexlm: refused https-to-http redirect downgrade")
			}
		}
		if prev != nil {
			return prev(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
}

// DeviceID is the identifier this client sends for the machine.
func (c *Client) DeviceID() string { return c.deviceID }

// Resume brings back the session: it joins the one another instance holds after verifying it live
// against the server, or rebuilds one from the stored device chain. ErrSignInRequired means the
// host has to sign in.
func (c *Client) Resume(ctx context.Context) error {
	if c.isClosed() {
		return ErrClosed
	}
	for range 2 {
		st, unlock, err := c.lockArea(ctx)
		if err != nil {
			return err
		}
		if !st.active() {
			return c.resumeFromStoreLocked(ctx, st, unlock)
		}
		if err := c.adoptLocked(st); err != nil {
			st.endSession()
			return c.resumeFromStoreLocked(ctx, st, unlock)
		}
		adopted := c.currentSession()
		adoptedGen := st.generation()
		unlock()

		verifyErr := c.verifyAdoptedSession(ctx, adopted, adoptedGen)
		if verifyErr == nil {
			c.startBeating()
			return nil
		}
		c.dropSession()
		// On transport, cancellation, or pin failures, fail closed without clearing a sibling's
		// live shared session.
		if errors.Is(verifyErr, context.Canceled) || errors.Is(verifyErr, context.DeadlineExceeded) ||
			errors.Is(verifyErr, ErrCertPinMismatch) || isNetwork(verifyErr) || errors.Is(verifyErr, errNotFrame) {
			return verifyErr
		}
		st, unlock, err = c.lockArea(ctx)
		if err != nil {
			return err
		}
		if st.active() && st.generation() != adoptedGen {
			// A sibling instance already replaced the stale generation; verify the newer one
			// instead of issuing a redundant chain rotation.
			unlock()
			continue
		}
		if st.active() && st.generation() == adoptedGen {
			st.endSession()
		}
		return c.resumeFromStoreLocked(ctx, st, unlock)
	}
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		return err
	}
	return c.resumeFromStoreLocked(ctx, st, unlock)
}

func (c *Client) resumeFromStoreLocked(ctx context.Context, st sharedState, unlock func()) error {
	record, err := loadChain(c.store)
	if err != nil || record == nil {
		unlock()
		if err == nil {
			err = ErrSignInRequired
		}
		return err
	}
	if err := c.startJitter(ctx); err != nil {
		clear(record.Key)
		unlock()
		return err
	}
	err = c.reissueLocked(ctx, st, record)
	unlock()
	if err == nil {
		c.startBeating()
	}
	return err
}

// verifyAdoptedSession proves an adopted shared-memory session is live and recognized by the
// server via an authenticated Heartbeat before Resume reports success.
func (c *Client) verifyAdoptedSession(ctx context.Context, session *termclient.Session, gen uint64) error {
	skewed := false
	for {
		req, err := session.Heartbeat(c.now())
		if err != nil {
			return err
		}
		body, err := c.post(ctx, req.Frame)
		if err != nil {
			return err
		}
		result, err := session.ReadHeartbeat(req, body)
		if err != nil {
			return err
		}
		if result.Status == termv1.Status_STATUS_SUCCESS {
			c.observe(result.SrvTime)
			if len(result.GraceGrant) > 0 || len(result.GraceGrantSig) > 0 {
				c.absorbGraceGrant(result.GraceGrant, result.GraceGrantSig)
			}
			c.recordSharedBeat(ctx, gen, time.Now().UnixMilli())
			return nil
		}
		if result.Status == termv1.Status_STATUS_CLOCK_SKEW && !skewed {
			skewed = true
			c.calibrate(result.SrvTime)
			continue
		}
		if !result.SrvTime.IsZero() {
			c.calibrate(result.SrvTime)
		}
		return &StatusError{Status: result.Status, Reject: result.Reject, Authenticated: result.Authenticated}
	}
}

// SignIn opens a new device chain with identity and makes its session the one every instance
// uses. A hardware key identity signs through Config.Dog. A refusal is a *StatusError whose
// Reject carries what the host needs next, such as a human check or a third-party ticket.
func (c *Client) SignIn(ctx context.Context, identity *termv1.IdentityPlain) error {
	if c.isClosed() {
		return ErrClosed
	}
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		return err
	}
	err = c.firstAuthLocked(ctx, st, identity)
	unlock()
	if err == nil {
		c.startBeating()
	}
	return err
}

// Do sends one daily request and returns its result. It numbers the request, carries the pending
// message receipt, retries network failures, rebuilds a session the server dropped, and hands
// any message in the answer to OnMessage. Write actions need an OpID, which stays the same across
// retries; a refusal is a *StatusError.
func (c *Client) Do(ctx context.Context, plain *termv1.DailyPlain) (*termv1.DailyResult, error) {
	var skewed, replayed, rebuilt, waited bool
	for try := 0; ; {
		session, gen, seq, err := c.next(ctx)
		if err != nil {
			return nil, err
		}
		ack := c.pendingAck()
		plain.AckMsgId = ack
		raw, err := proto.Marshal(plain)
		if err != nil {
			return nil, err
		}
		req, err := session.DailyAt(c.now(), seq, termclient.NewNonce(), raw, false)
		clear(raw)
		if err != nil {
			return nil, err
		}
		body, err := c.post(ctx, req.Frame)
		if err != nil {
			if c.sessionExpired() {
				c.expireIfOverdue(gen)
				return nil, &StatusError{Status: termv1.Status_STATUS_SESSION_EXPIRED}
			}
			if isNetwork(err) && try < maxNetworkTries {
				try++
				if err := backoff(ctx, try); err != nil {
					return nil, err
				}
				continue
			}
			return nil, err
		}
		result, out, err := session.ReadAct(req, body)
		if err != nil {
			return nil, err
		}
		status := result.Status
		switch {
		case status == termv1.Status_STATUS_SUCCESS:
			c.observe(result.SrvTime)
			c.settleAck(ack)
			c.absorb(out)
			return out, nil
		case status == termv1.Status_STATUS_CLOCK_SKEW && !skewed:
			skewed = true
			c.calibrate(result.SrvTime)
			continue
		case status == termv1.Status_STATUS_REPLAYED && !replayed:
			replayed = true
			continue
		case sessionEnding(status):
			if result.Authenticated || c.cfg.AllowUnauthenticatedRejects {
				c.endSession(gen, status, result.Reject, false)
			} else {
				return nil, termclient.ErrVerify
			}
		case (status == termv1.Status_STATUS_SESSION_EXPIRED || unknownAuthCode(status)) && !rebuilt:
			rebuilt = true
			if err := c.rebuild(ctx, gen); err != nil {
				return nil, err
			}
			continue
		case (status == termv1.Status_STATUS_RATE_LIMITED || status == termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE) && !waited:
			refusal := &StatusError{Status: status, Reject: result.Reject, Authenticated: result.Authenticated}
			if wait := c.retryWait(refusal, result.SrvTime); wait > 0 && wait <= 10*time.Second {
				waited = true
				if err := sleep(ctx, wait); err != nil {
					return nil, err
				}
				continue
			}
		}
		if !result.SrvTime.IsZero() {
			c.calibrate(result.SrvTime)
		}
		return nil, &StatusError{Status: status, Reject: result.Reject, Authenticated: result.Authenticated}
	}
}

// Rights is the last entitlement snapshot the server sent, for display only.
func (c *Client) Rights() *termv1.RightsSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rights
}

// Release is the newest build the server offered at the last bootstrap, or nil.
func (c *Client) Release() *termv1.ReleaseOffer {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.release
}

// LatestLease returns defensive copies of the latest verified server-signed EntitlementLease bytes
// and its Ed25519 signature cached from bootstrap or Attest.
func (c *Client) LatestLease() (lease, sig []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return bytes.Clone(c.lease), bytes.Clone(c.leaseSig)
}

func (c *Client) verifyLease(leaseBytes, leaseSig []byte, checkNonce bool, expectedNonce []byte, checkExpiry bool) (*termv1.EntitlementLease, error) {
	if len(leaseBytes) == 0 || len(leaseSig) == 0 {
		return nil, fmt.Errorf("hexlm: lease or signature is empty: %w", termclient.ErrVerify)
	}
	if !termcrypto.VerifyLease(c.signPub, leaseBytes, leaseSig) {
		return nil, fmt.Errorf("hexlm: lease signature does not verify: %w", termclient.ErrVerify)
	}
	var claims termv1.EntitlementLease
	if err := proto.Unmarshal(leaseBytes, &claims); err != nil {
		return nil, fmt.Errorf("hexlm: lease payload does not decode: %w", err)
	}
	if claims.GetSoftwareId() != c.version.SoftwareID || claims.GetVersionId() != c.version.VersionID {
		return nil, errors.New("hexlm: lease software_id or version_id does not match")
	}
	if checkNonce && !bytes.Equal(claims.GetHostNonce(), expectedNonce) {
		return nil, errors.New("hexlm: lease host_nonce does not match")
	}
	if checkExpiry {
		nowMs := c.now().UnixMilli()
		if nowMs < 0 || claims.GetExpiresAtMs() <= uint64(nowMs) { // #nosec G115 -- non-negative checked on left
			return nil, errors.New("hexlm: lease has expired")
		}
	}
	return &claims, nil
}

func (c *Client) absorbGraceGrant(grantBytes, grantSig []byte) {
	if len(grantBytes) == 0 || len(grantSig) == 0 {
		return
	}
	if !termcrypto.VerifyGraceGrant(c.signPub, grantBytes, grantSig) {
		return
	}
	var grant termv1.GraceGrant
	if err := proto.Unmarshal(grantBytes, &grant); err != nil {
		return
	}
	if grant.GetSoftwareId() != c.version.SoftwareID || grant.GetVersionId() != c.version.VersionID {
		return
	}
	c.mu.Lock()
	c.pendingGraceGrant = bytes.Clone(grantBytes)
	c.pendingGraceGrantSig = bytes.Clone(grantSig)
	c.graceGrantDue = true
	c.mu.Unlock()
}

// Close stops this instance after sending the telemetry it still holds. The last instance to
// close ends the session on the server, which frees an organization seat at once; the device
// chain stays for the next Resume.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		<-c.closeDone
		return nil
	}
	c.closing = true
	beating := c.beating
	c.mu.Unlock()
	defer close(c.closeDone)

	// The heartbeat goroutine stops first, so no background batch is in flight, or cancelled
	// and put back, while the rest of the queue goes out.
	if beating {
		c.stopBeating()
	}
	flushCtx, cancelFlush := context.WithTimeout(context.Background(), 5*time.Second)
	_ = c.Flush(flushCtx)
	cancelFlush()
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()

	// Drain every active in-process user of c.area before unmapping the shared memory section.
	c.areaMu.Lock()
	c.areaClosed = true
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	unlock, err := c.area.lock(ctx)
	if err != nil {
		closeErr := c.area.close()
		c.areaMu.Unlock()
		c.dropSession()
		return errors.Join(err, closeErr)
	}
	st := c.area.state()
	remaining := st.instances()
	if remaining > 0 {
		remaining--
	}
	st.setInstances(remaining)
	c.saveAnchorsLocked(true)
	var session *termclient.Session
	var seq uint64
	if remaining == 0 && st.active() {
		if c.adoptLocked(st) == nil {
			session, seq = c.currentSession(), st.nextSeq()
		}
		st.endSession()
	}
	unlock()
	closeErr := c.area.close()
	c.areaMu.Unlock()
	if session != nil {
		c.sendEnd(ctx, session, seq)
	}
	c.dropSession()
	return closeErr
}

// SignOut ends the session for every instance and forgets the device chain on this machine, so
// the next start asks the host to sign in.
func (c *Client) SignOut(ctx context.Context) error {
	if c.isClosed() {
		return ErrClosed
	}
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		return err
	}
	var session *termclient.Session
	var seq uint64
	if st.active() && c.adoptLocked(st) == nil {
		session, seq = c.currentSession(), st.nextSeq()
	}
	st.endSession()
	err = c.store.Delete()
	unlock()
	if session != nil {
		c.sendEnd(ctx, session, seq)
	}
	c.dropSession()
	return err
}

func (c *Client) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// lockArea holds areaMu for reading while acquiring the shared area lock, ensuring Close cannot
// unmap shared memory or close OS handles while another goroutine is using them.
func (c *Client) lockArea(ctx context.Context) (sharedState, func(), error) {
	c.areaMu.RLock()
	if c.areaClosed {
		c.areaMu.RUnlock()
		return sharedState{}, nil, ErrClosed
	}
	unlock, err := c.area.lock(ctx)
	if err != nil {
		c.areaMu.RUnlock()
		return sharedState{}, nil, err
	}
	return c.area.state(), func() {
		unlock()
		c.areaMu.RUnlock()
	}, nil
}

// next hands out the session and sequence number for one request, rebuilding the session first
// when its sequence numbers run close to the limit.
func (c *Client) next(ctx context.Context) (*termclient.Session, uint64, uint64, error) {
	for range 2 {
		if c.isClosed() {
			return nil, 0, 0, ErrClosed
		}
		st, unlock, err := c.lockArea(ctx)
		if err != nil {
			return nil, 0, 0, err
		}
		if !st.active() {
			unlock()
			c.dropSession()
			return nil, 0, 0, ErrNotSignedIn
		}
		if err := c.adoptLocked(st); err != nil {
			unlock()
			return nil, 0, 0, err
		}
		c.refreshFromSharedBeatLocked(st, time.Now().UnixMilli())
		gen := st.generation()
		if c.sessionExpired() {
			c.endSessionLocked(st, gen, termv1.Status_STATUS_SESSION_EXPIRED, nil, false)
			unlock()
			c.report()
			return nil, 0, 0, &StatusError{Status: termv1.Status_STATUS_SESSION_EXPIRED}
		}
		seq := st.nextSeq()
		session := c.currentSession()
		if seq < termcrypto.SeqLimit-seqHeadroom {
			unlock()
			return session, gen, seq, nil
		}
		err = c.rebuildLocked(ctx, st, gen)
		unlock()
		c.report()
		if err != nil {
			return nil, 0, 0, err
		}
	}
	return nil, 0, 0, errors.New("hexlm: no sequence numbers left after a rebuild")
}

// boundedDurationMs converts a millisecond count into a positive time.Duration without int64 wrap.
func boundedDurationMs(ms uint64, fallback time.Duration) time.Duration {
	if ms == 0 {
		return fallback
	}
	const maxMs = 100 * 365 * 24 * 3600 * 1000
	if ms > maxMs {
		return time.Duration(maxMs) * time.Millisecond
	}
	return time.Duration(ms) * time.Millisecond // #nosec G115 -- bounded above
}

// adoptLocked brings this process's view up to the shared session when its generation moved.
func (c *Client) adoptLocked(st sharedState) error {
	if !st.active() {
		return ErrNotSignedIn
	}
	c.mu.Lock()
	current := c.session != nil && c.gen == st.generation()
	c.mu.Unlock()
	if current {
		return nil
	}
	id, sessionKey, signKey, heartbeatMs, ttlMs := st.session()
	if id == "" || len(sessionKey) == 0 {
		clear(sessionKey)
		clear(signKey)
		return ErrNotSignedIn
	}
	session, err := termclient.NewSession(id, sessionKey, signKey)
	clear(sessionKey)
	clear(signKey)
	if err != nil {
		return err
	}
	session.SetVersionSignPub(c.signPub)
	if c.rightsMissing() {
		if record, err := loadChain(c.store); err == nil && record != nil && len(record.Rights) > 0 {
			var rights termv1.RightsSnapshot
			if proto.Unmarshal(record.Rights, &rights) == nil {
				c.mu.Lock()
				c.rights = &rights
				c.mu.Unlock()
			}
		}
	}
	now := time.Now()
	nowMs := now.UnixMilli()
	heartbeat := boundedDurationMs(heartbeatMs, termclient.DefaultHeartbeatInterval)
	sessionTTL := boundedDurationMs(ttlMs, termclient.DefaultSessionTTL)
	lastBeat := st.lastBeat()
	verifiedMono := now
	seenBeat := int64(0)
	if lastBeat > 0 && nowMs >= lastBeat {
		seenBeat = lastBeat
		age := boundedDurationMs(uint64(nowMs-lastBeat), 0) // #nosec G115 -- lastBeat > 0 and nowMs >= lastBeat
		if age >= sessionTTL {
			verifiedMono = now.Add(-sessionTTL)
		} else {
			verifiedMono = now.Add(-age)
		}
	}
	c.mu.Lock()
	// Published sessions are immutable because concurrent Do/beat callers may still be signing
	// with the previous pointer; dropping the reference lets GC reclaim it safely.
	c.session, c.gen = session, st.generation()
	c.heartbeat = heartbeat
	c.sessionTTL = sessionTTL
	c.seenBeatMs = seenBeat
	c.lastVerifiedMono = verifiedMono
	c.mu.Unlock()
	return nil
}

// refreshFromSharedBeatLocked accounts for a verified heartbeat completed by a sibling instance
// sharing this session, without trusting wall clocks that stood still or jumped backward.
func (c *Client) refreshFromSharedBeatLocked(st sharedState, nowMs int64) {
	last := st.lastBeat()
	if last <= 0 || nowMs < last {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if last == c.seenBeatMs || c.sessionTTL <= 0 {
		return
	}
	age := boundedDurationMs(uint64(nowMs-last), 0) // #nosec G115 -- last > 0 and nowMs >= last
	if age >= c.sessionTTL {
		return
	}
	c.seenBeatMs = last
	c.lastVerifiedMono = time.Now().Add(-age)
}

func (c *Client) sessionExpired() bool {
	c.mu.Lock()
	ttl := c.sessionTTL
	last := c.lastVerifiedMono
	c.mu.Unlock()
	return ttl > 0 && !last.IsZero() && time.Since(last) >= ttl
}

func (c *Client) remainingTTL() (time.Duration, bool) {
	c.mu.Lock()
	ttl := c.sessionTTL
	last := c.lastVerifiedMono
	hasSession := c.session != nil
	c.mu.Unlock()
	if !hasSession || ttl <= 0 || last.IsZero() {
		return 0, false
	}
	return ttl - time.Since(last), true
}

func (c *Client) expireIfOverdue(gen uint64) {
	c.mu.Lock()
	stopping := c.closing || c.closed
	ttl := c.sessionTTL
	last := c.lastVerifiedMono
	c.mu.Unlock()
	if stopping || ttl <= 0 || last.IsZero() || time.Since(last) < ttl {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		return
	}
	if !st.active() || st.generation() != gen {
		unlock()
		return
	}
	c.refreshFromSharedBeatLocked(st, time.Now().UnixMilli())
	if !c.sessionExpired() {
		unlock()
		return
	}
	c.endSessionLocked(st, gen, termv1.Status_STATUS_SESSION_EXPIRED, nil, false)
	unlock()
	c.report()
}

func (c *Client) currentSession() *termclient.Session {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session
}

func (c *Client) rightsMissing() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rights == nil
}

// dropSession releases this process's reference to the current session without mutating it in
// place, so concurrent callers holding the pointer finish signing without racing.
func (c *Client) dropSession() {
	c.mu.Lock()
	c.session = nil
	c.lease = nil
	c.leaseSig = nil
	c.lastVerifiedMono = time.Time{}
	c.seenBeatMs = 0
	c.mu.Unlock()
}

// identityKind names the mode of an identity and fills in the device identifier it carries.
func (c *Client) identityKind(plain *termv1.IdentityPlain) (string, error) {
	switch mode := plain.GetMode().(type) {
	case *termv1.IdentityPlain_Account:
		if mode.Account.DeviceId == "" {
			mode.Account.DeviceId = c.deviceID
		}
		c.labelDevice(plain)
		return kindAccount, nil
	case *termv1.IdentityPlain_OneCard:
		if mode.OneCard.DeviceId == "" {
			mode.OneCard.DeviceId = c.deviceID
		}
		c.labelDevice(plain)
		return kindOneCard, nil
	case *termv1.IdentityPlain_Oauth:
		if mode.Oauth.DeviceId == "" {
			mode.Oauth.DeviceId = c.deviceID
		}
		c.labelDevice(plain)
		return kindOAuth, nil
	case *termv1.IdentityPlain_HardKey:
		if c.cfg.Dog == nil {
			return "", errors.New("hexlm: a hardware key identity needs Config.Dog")
		}
		if mode.HardKey.DogId == "" {
			mode.HardKey.DogId = c.cfg.Dog.PublicKey()
		}
		if mode.HardKey.DogKeyVer == "" {
			mode.HardKey.DogKeyVer = c.cfg.Dog.KeyVer()
		}
		c.labelDevice(plain)
		return kindHardKey, nil
	}
	return "", errors.New("hexlm: identity has no mode")
}

// labelDevice names the device for the console when the host did not: the system, then the
// build's version.
func (c *Client) labelDevice(plain *termv1.IdentityPlain) {
	if plain.DeviceLabel != "" {
		return
	}
	system := map[string]string{"windows": "Windows", "darwin": "macOS", "linux": "Linux"}[runtime.GOOS]
	if system == "" {
		system = runtime.GOOS
	}
	plain.DeviceLabel = system
	if c.cfg.AppVersion != "" {
		plain.DeviceLabel += " · " + c.cfg.AppVersion
	}
}

// firstAuthLocked runs a first authentication and publishes its session. Each network retry is a
// new frame: resending the same one would be taken as a replay.
func (c *Client) firstAuthLocked(ctx context.Context, st sharedState, identity *termv1.IdentityPlain) error {
	plain := proto.CloneOf(identity)
	kind, err := c.identityKind(plain)
	if err != nil {
		return err
	}
	var sign func([]byte) ([]byte, error)
	if kind == kindHardKey {
		sign = c.cfg.Dog.Sign
	}
	skewed := false
	admitTries := 0
	reportPins := c.pins != nil && !c.pins.strict
	if reportPins {
		c.probePins(ctx)
	}
	for try := 1; ; try++ {
		if reportPins {
			plain.ObservedPin = c.pins.observedPin()
		}
		auth, err := termclient.NewHardKeyAuth(c.version, plain, c.now(), sign)
		if err != nil {
			return err
		}
		body, err := c.post(ctx, auth.Frame)
		if err != nil {
			if isNetwork(err) && try < maxNetworkTries {
				if err := backoff(ctx, try); err != nil {
					return err
				}
				continue
			}
			return err
		}
		result, boot, err := auth.Read(body)
		if err != nil {
			return err
		}
		if result.Status == termv1.Status_STATUS_CLOCK_SKEW && !skewed {
			skewed = true
			c.calibrate(result.SrvTime)
			continue
		}
		if result.Status == termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL && admitTries < maxNetworkTries {
			admitTries++
			refusal := &StatusError{Status: result.Status, Reject: result.Reject, Authenticated: result.Authenticated}
			if err := c.sleepRetryAfter(ctx, refusal, result.SrvTime, admitTries); err != nil {
				return err
			}
			continue
		}
		if result.Status != termv1.Status_STATUS_SUCCESS {
			if !result.SrvTime.IsZero() {
				c.calibrate(result.SrvTime)
			}
			return &StatusError{Status: result.Status, Reject: result.Reject, Authenticated: result.Authenticated}
		}
		return c.publishLocked(st, result.SrvTime, boot, kind)
	}
}

// retryWait computes how long to wait until refusal.RetryAfter relative to the server-adjusted clock.
func (c *Client) retryWait(refusal *StatusError, srvTime time.Time) time.Duration {
	if !srvTime.IsZero() {
		c.calibrate(srvTime)
	}
	at := refusal.RetryAfter()
	if at.IsZero() {
		return 0
	}
	return at.Sub(c.now())
}

// sleepRetryAfter honors a bounded server RetryAfter hint and falls back to exponential backoff.
func (c *Client) sleepRetryAfter(ctx context.Context, refusal *StatusError, srvTime time.Time, attempt int) error {
	if wait := c.retryWait(refusal, srvTime); wait > 0 && wait <= 10*time.Second {
		return sleep(ctx, wait)
	}
	return backoff(ctx, attempt)
}

// reissueLocked rebuilds the session from the stored chain. The request nonce is persisted
// before transmission so retries after a lost response or process restart hit the server's
// idempotent replay cache instead of tripping copy detection.
func (c *Client) reissueLocked(ctx context.Context, st sharedState, record *chainRecord) error {
	defer clear(record.Key)
	var nonce [termwire.NonceSize]byte
	if record.PendingReissueKeyID == record.KeyID && len(record.PendingReissueNonce) == termwire.NonceSize {
		copy(nonce[:], record.PendingReissueNonce)
	} else {
		nonce = termclient.NewNonce()
		record.PendingReissueKeyID = record.KeyID
		record.PendingReissueNonce = append([]byte(nil), nonce[:]...)
		if err := saveChain(c.store, record); err != nil {
			return err
		}
	}

	skewed := false
	admitTries := 0
	for {
		reissue, err := termclient.NewReissueWithDeviceAndNonce(c.version, record.KeyID, c.deviceID, record.Key, c.now(), nonce)
		if err != nil {
			return err
		}
		start := time.Now()
		var body []byte
		for try := 1; ; try++ {
			body, err = c.post(ctx, reissue.Frame)
			if err == nil || !isNetwork(err) || try >= maxNetworkTries || time.Since(start) >= reissueReplay {
				break
			}
			if err := backoff(ctx, try); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
		result, boot, err := reissue.Read(body)
		if err != nil {
			return err
		}
		switch result.Status {
		case termv1.Status_STATUS_SUCCESS:
			return c.publishLocked(st, result.SrvTime, boot, record.Kind)
		case termv1.Status_STATUS_REISSUE_KEY_INVALID:
			if !result.Authenticated && !c.cfg.AllowUnauthenticatedRejects {
				return termclient.ErrVerify
			}
			if record.Kind == kindHardKey && c.cfg.Dog != nil {
				return c.firstAuthLocked(ctx, st, &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_HardKey{HardKey: &termv1.HardKeyIdentity{}}})
			}
			_ = c.store.Delete()
			return fmt.Errorf("%w: %w", ErrSignInRequired, &StatusError{Status: result.Status, Reject: result.Reject, Authenticated: result.Authenticated})
		case termv1.Status_STATUS_CLOCK_SKEW:
			if !skewed {
				skewed = true
				c.calibrate(result.SrvTime)
				continue
			}
		case termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL:
			if admitTries < maxNetworkTries {
				admitTries++
				refusal := &StatusError{Status: result.Status, Reject: result.Reject, Authenticated: result.Authenticated}
				if err := c.sleepRetryAfter(ctx, refusal, result.SrvTime, admitTries); err != nil {
					return err
				}
				continue
			}
		}
		if !result.SrvTime.IsZero() {
			c.calibrate(result.SrvTime)
		}
		return &StatusError{Status: result.Status, Reject: result.Reject, Authenticated: result.Authenticated}
	}
}

// publishLocked verifies bootstrap tokens, stores the new chain key (clearing any pending reissue
// nonce), and hands the session to every instance.
func (c *Client) publishLocked(st sharedState, srvTime time.Time, boot *termclient.Bootstrap, kind string) error {
	defer func() {
		clear(boot.SessionKey)
		clear(boot.SignKey)
		boot.Session.Wipe()
	}()
	c.observe(srvTime)

	var verifiedLease, verifiedLeaseSig []byte
	if len(boot.Lease) > 0 || len(boot.LeaseSig) > 0 {
		if _, err := c.verifyLease(boot.Lease, boot.LeaseSig, false, nil, false); err != nil {
			return err
		}
		verifiedLease = bytes.Clone(boot.Lease)
		verifiedLeaseSig = bytes.Clone(boot.LeaseSig)
	}
	var verifiedGrant, verifiedGrantSig []byte
	if len(boot.GraceGrant) > 0 || len(boot.GraceGrantSig) > 0 {
		if !termcrypto.VerifyGraceGrant(c.signPub, boot.GraceGrant, boot.GraceGrantSig) {
			return fmt.Errorf("hexlm: bootstrap grace grant signature does not verify: %w", termclient.ErrVerify)
		}
		var grant termv1.GraceGrant
		if err := proto.Unmarshal(boot.GraceGrant, &grant); err != nil {
			return fmt.Errorf("hexlm: bootstrap grace grant does not decode: %w", err)
		}
		if grant.GetSoftwareId() != c.version.SoftwareID || grant.GetVersionId() != c.version.VersionID {
			return errors.New("hexlm: bootstrap grace grant software_id or version_id does not match")
		}
		verifiedGrant = bytes.Clone(boot.GraceGrant)
		verifiedGrantSig = bytes.Clone(boot.GraceGrantSig)
	}

	c.mu.Lock()
	anchorMs := c.verifiedSrvTimeMs
	offsetMs := c.verifiedOffsetMs
	localMs := c.verifiedLocalMs
	c.mu.Unlock()
	now := time.Now()
	if localMs == 0 {
		localMs = now.UnixMilli()
	}
	record := &chainRecord{
		KeyID: boot.ReissueKeyID, Key: boot.ReissueKey, Kind: kind, GraceMs: boot.GraceWindowMs,
		AnchorMs: anchorMs, OffsetMs: offsetMs, LocalMs: localMs, RolledBack: false,
		GraceGrant: verifiedGrant, GraceGrantSig: verifiedGrantSig,
	}
	if boot.Rights != nil {
		record.Rights, _ = proto.Marshal(boot.Rights)
	}
	if err := saveChain(c.store, record); err != nil {
		return err
	}
	st.setSession(boot.Session.ID, boot.SessionKey, boot.SignKey,
		uint64(boot.HeartbeatInterval.Milliseconds()), uint64(boot.SessionTTL.Milliseconds())) // #nosec G115 -- positive
	c.mu.Lock()
	c.rights, c.release, c.savedAt, c.anchorDue = boot.Rights, boot.Release, now, false
	c.lease, c.leaseSig = verifiedLease, verifiedLeaseSig
	c.pendingGraceGrant, c.pendingGraceGrantSig, c.graceGrantDue = nil, nil, false
	c.mu.Unlock()
	return c.adoptLocked(st)
}

// rebuild replaces a session the server no longer knows. Another instance may have rebuilt it
// already; then this one only adopts the new generation.
func (c *Client) rebuild(ctx context.Context, gen uint64) error {
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		return err
	}
	err = c.rebuildLocked(ctx, st, gen)
	unlock()
	c.report()
	return err
}

func (c *Client) rebuildLocked(ctx context.Context, st sharedState, gen uint64) error {
	if st.active() && st.generation() != gen {
		return c.adoptLocked(st)
	}
	record, err := loadChain(c.store)
	if err == nil && record == nil {
		err = ErrSignInRequired
	}
	if err == nil {
		err = c.reissueLocked(ctx, st, record)
	}
	if err == nil {
		return nil
	}
	var refusal *StatusError
	switch {
	case errors.Is(err, ErrSignInRequired):
		c.endSessionLocked(st, gen, termv1.Status_STATUS_REISSUE_KEY_INVALID, nil, true)
	case errors.As(err, &refusal) && sessionEnding(refusal.Status):
		if refusal.Authenticated || c.cfg.AllowUnauthenticatedRejects {
			c.endSessionLocked(st, gen, refusal.Status, refusal.Reject, false)
		} else {
			return termclient.ErrVerify
		}
	}
	return err
}

// endSession drops a session the server ended and tells the host once per session.
func (c *Client) endSession(gen uint64, status termv1.Status, reject *termv1.RejectPayload, signIn bool) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		return
	}
	c.endSessionLocked(st, gen, status, reject, signIn)
	unlock()
	c.report()
}

func (c *Client) endSessionLocked(st sharedState, gen uint64, status termv1.Status, reject *termv1.RejectPayload, signIn bool) {
	if st.active() && st.generation() == gen {
		st.endSession()
	}
	c.dropSession()
	c.mu.Lock()
	if c.reported != gen && c.cfg.OnSessionEnd != nil {
		c.ending = &SessionEnd{Status: status, Reject: reject, SignInRequired: signIn}
	}
	c.reported = gen
	c.mu.Unlock()
}

// report tells the host about a session end queued under the lock; it runs after the lock is
// released, so the callback may call back into the client.
func (c *Client) report() {
	c.mu.Lock()
	ending := c.ending
	c.ending = nil
	c.mu.Unlock()
	if ending != nil {
		c.cfg.OnSessionEnd(*ending)
	}
}

// sessionEnding lists the codes that end the session for good: a revoked version, a closed gate,
// a newer sign-in, a freeze, and a drop by risk control.
func sessionEnding(s termv1.Status) bool {
	switch s {
	case termv1.Status_STATUS_VERSION_REVOKED, termv1.Status_STATUS_TENANT_GATE_CLOSED, termv1.Status_STATUS_SESSION_KICKED,
		termv1.Status_STATUS_MANUAL_HOLD_FROZEN, termv1.Status_STATUS_RISK_DROPPED:
		return true
	}
	return false
}

// unknownAuthCode is a code in the session range this SDK does not know; the contract says to
// rebuild the session once.
func unknownAuthCode(s termv1.Status) bool {
	_, known := termv1.Status_name[int32(s)]
	return !known && termwire.CategoryOf(s) == termwire.CategoryAuthSession
}

// sendEnd tells the server the session is over, so an organization seat goes back at once. It is
// best effort: a session that is never ended expires on its own.
func (c *Client) sendEnd(ctx context.Context, session *termclient.Session, seq uint64) {
	raw, err := proto.Marshal(&termv1.DailyPlain{Action: termv1.Action_ACTION_SESSION_END,
		Body: &termv1.DailyPlain_SessionEnd{SessionEnd: &termv1.SessionEndReq{}}})
	if err != nil {
		return
	}
	req, err := session.DailyAt(c.now(), seq, termclient.NewNonce(), raw, false)
	if err != nil {
		return
	}
	_, _ = c.post(ctx, req.Frame)
}

// now is the local clock adjusted by any transient skew hint for retries, or otherwise the last
// cryptographically verified server offset.
func (c *Client) now() time.Time {
	c.mu.Lock()
	off := c.verifiedOffsetMs
	if c.hasSkewHint {
		off = c.skewHintMs
	}
	c.mu.Unlock()
	return time.Now().Add(time.Duration(off) * time.Millisecond)
}

// observe records the server time of a cryptographically verified response: it refreshes the
// monotonic contact clock, clears any unauthenticated skew hint, and queues an anchor save.
func (c *Client) observe(srvTime time.Time) {
	now := time.Now()
	localMs := now.UnixMilli()
	srvMs := srvTime.UnixMilli()
	c.mu.Lock()
	c.lastVerifiedMono = now
	c.hasSkewHint = false
	c.skewHintMs = 0
	if !srvTime.IsZero() && srvMs > 0 {
		c.verifiedSrvTimeMs = srvMs
		c.verifiedLocalMs = localMs
		c.verifiedOffsetMs = srvMs - localMs
		c.anchorDue = true
	}
	c.mu.Unlock()
}

// calibrate records a temporary offset hint from an unauthenticated rejection for retrying skewed
// requests and computing RetryAfter waits; it never mutates the verified clock or grace anchor.
func (c *Client) calibrate(srvTime time.Time) {
	if srvTime.IsZero() {
		return
	}
	srvMs := srvTime.UnixMilli()
	if srvMs <= 0 {
		return
	}
	localMs := time.Now().UnixMilli()
	c.mu.Lock()
	c.skewHintMs = srvMs - localMs
	c.hasSkewHint = true
	c.mu.Unlock()
}

// saveAnchorsLocked persists the exact verified server timestamp and snapshot into the stored
// chain, at most once a minute unless forced, and only for hardware-key chains with active grace.
// It never synthesizes an anchor from the local wall clock.
func (c *Client) saveAnchorsLocked(force bool) {
	c.mu.Lock()
	hasGrant := c.graceGrantDue
	due := hasGrant || (c.anchorDue && (force || time.Since(c.savedAt) >= time.Minute))
	srvMs := c.verifiedSrvTimeMs
	offsetMs := c.verifiedOffsetMs
	localMs := c.verifiedLocalMs
	rights := c.rights
	var grantBytes, grantSig []byte
	if hasGrant {
		grantBytes = bytes.Clone(c.pendingGraceGrant)
		grantSig = bytes.Clone(c.pendingGraceGrantSig)
	}
	c.mu.Unlock()
	if !due || (!hasGrant && srvMs <= 0) {
		return
	}
	record, err := loadChain(c.store)
	if err != nil || record == nil || record.Kind != kindHardKey || record.RolledBack || (record.GraceMs == 0 && !hasGrant) {
		if record != nil {
			clear(record.Key)
		}
		return
	}
	defer clear(record.Key)
	if srvMs > 0 && srvMs >= record.AnchorMs {
		record.AnchorMs = srvMs
		record.OffsetMs = offsetMs
		if localMs > record.LocalMs {
			record.LocalMs = localMs
		}
	}
	if hasGrant {
		record.GraceGrant = grantBytes
		record.GraceGrantSig = grantSig
		var parsed termv1.GraceGrant
		if proto.Unmarshal(grantBytes, &parsed) == nil {
			record.GraceMs = parsed.GetGraceWindowMs()
			if parsed.GetAnchorMs() <= math.MaxInt64 && int64(parsed.GetAnchorMs()) >= record.AnchorMs { // #nosec G115 -- range-checked on left
				record.AnchorMs = int64(parsed.GetAnchorMs()) // #nosec G115 -- range-checked above
			}
		}
	}
	if rights != nil {
		record.Rights, _ = proto.Marshal(rights)
	}
	if saveChain(c.store, record) == nil {
		c.mu.Lock()
		if c.verifiedSrvTimeMs == srvMs {
			c.anchorDue = false
		}
		if hasGrant && bytes.Equal(c.pendingGraceGrant, grantBytes) && bytes.Equal(c.pendingGraceGrantSig, grantSig) {
			c.graceGrantDue = false
		}
		c.savedAt = time.Now()
		c.mu.Unlock()
	}
}

// absorb takes what a successful answer carries besides its body: a newer snapshot and a message.
func (c *Client) absorb(out *termv1.DailyResult) {
	if rights := out.GetRightsSnapshot(); rights != nil {
		c.mu.Lock()
		c.rights = rights
		c.mu.Unlock()
	}
	if msg := out.GetPendingMsg(); msg != nil && msg.GetMsgId() != "" {
		c.deliver(msg)
	}
}

// deliver hands a message to the host once per process; once the callback returns, the receipt
// rides on the next request. A message seen before is only acknowledged again.
func (c *Client) deliver(msg *termv1.PendingMsg) {
	c.mu.Lock()
	_, seen := c.shown[msg.GetMsgId()]
	c.shown[msg.GetMsgId()] = struct{}{}
	c.mu.Unlock()
	if !seen && c.cfg.OnMessage != nil {
		c.cfg.OnMessage(Message{ID: msg.GetMsgId(), StyleID: msg.GetStyleId(), Content: msg.GetContent(),
			Priority: msg.GetPriority(), RecordID: msg.GetRecordId()})
	}
	c.mu.Lock()
	c.ack = msg.GetMsgId()
	c.mu.Unlock()
}

func (c *Client) pendingAck() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ack
}

// settleAck clears a receipt the server has taken, unless a newer message replaced it meanwhile.
func (c *Client) settleAck(ack string) {
	c.mu.Lock()
	if c.ack == ack {
		c.ack = ""
	}
	c.mu.Unlock()
}

// fetchMessages takes held messages one at a time until the server has none left.
func (c *Client) fetchMessages(ctx context.Context) {
	for range 20 {
		out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_MSG_FETCH,
			Body: &termv1.DailyPlain_MsgFetch{MsgFetch: &termv1.MsgFetchReq{}}})
		if err != nil || out.GetPendingMsg() == nil {
			return
		}
	}
}

// startJitter waits a random part of StartJitter before the first bootstrap of this process.
func (c *Client) startJitter(ctx context.Context) error {
	c.mu.Lock()
	first := !c.jittered
	c.jittered = true
	c.mu.Unlock()
	if !first || c.jitter <= 0 {
		return nil
	}
	return sleep(ctx, rand.N(c.jitter)) // #nosec G404 -- spreading load needs no secret randomness
}

// startBeating starts the heartbeat loop once a session is in place.
func (c *Client) startBeating() {
	c.mu.Lock()
	if c.beating || c.closed || c.closing {
		c.mu.Unlock()
		return
	}
	c.beating = true
	c.mu.Unlock()
	go c.beatLoop()
}

// stopBeating ends the heartbeat loop and waits until it has returned; it may be called twice.
func (c *Client) stopBeating() {
	c.stopOnce.Do(func() { close(c.stop) })
	<-c.done
}

// beatLoop fetches what the server held while no session was up, then keeps the session alive at
// the pace the server set, each wait spread by a tenth either way. Between heartbeats it sends
// full telemetry batches as Track queues them; after a failed send the rest wait for the next
// heartbeat, so an unreachable server is not retried on every event.
func (c *Client) beatLoop() {
	defer close(c.done)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-c.stop
		cancel()
	}()
	c.fetchMessages(ctx)
	for {
		c.mu.Lock()
		interval := c.heartbeat
		c.mu.Unlock()
		if interval <= 0 {
			interval = termclient.DefaultHeartbeatInterval
		}
		wait := interval*9/10 + rand.N(interval/5+1) // #nosec G404 -- pacing, not secrecy
		if rem, ok := c.remainingTTL(); ok && rem < wait {
			wait = max(rem, 0)
		}
		timer := time.NewTimer(wait)
		held := false
	waiting:
		for {
			select {
			case <-c.stop:
				timer.Stop()
				return
			case <-c.teleDue:
				if !held && c.sendFullBatches() != nil {
					held = true
				}
			case <-timer.C:
				break waiting
			}
		}
		c.beat(ctx)
	}
}

// recordSharedBeat publishes the wall-clock timestamp of a verified heartbeat to peer instances
// and persists pending grace anchors.
func (c *Client) recordSharedBeat(ctx context.Context, gen uint64, nowMs int64) {
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		return
	}
	if st.active() && st.generation() == gen {
		st.setLastBeat(nowMs)
		c.mu.Lock()
		c.seenBeatMs = nowMs
		c.mu.Unlock()
		c.saveAnchorsLocked(false)
	}
	unlock()
}

// beat sends one heartbeat unless another instance sent a verified one recently enough, and
// terminates the session once monotonic time since last verified contact reaches sessionTTL.
func (c *Client) beat(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		return
	}
	if !st.active() || c.adoptLocked(st) != nil {
		unlock()
		return
	}
	nowMs := time.Now().UnixMilli()
	c.refreshFromSharedBeatLocked(st, nowMs)
	gen := st.generation()
	if c.sessionExpired() {
		c.endSessionLocked(st, gen, termv1.Status_STATUS_SESSION_EXPIRED, nil, false)
		unlock()
		c.report()
		return
	}
	c.mu.Lock()
	interval := c.heartbeat
	lastVerified := c.lastVerifiedMono
	c.mu.Unlock()
	// Skip only when the shared beat is recent on both wall and monotonic clocks; a wall-clock
	// rollback (nowMs < last) or frozen wall clock must never suppress heartbeats.
	if last := st.lastBeat(); last != 0 && nowMs >= last && nowMs-last < interval.Milliseconds()*8/10 &&
		!lastVerified.IsZero() && time.Since(lastVerified) < interval*8/10 {
		unlock()
		return
	}
	c.saveAnchorsLocked(false)
	session := c.currentSession()
	unlock()

	if session == nil {
		return
	}
	req, err := session.Heartbeat(c.now())
	if err != nil {
		c.expireIfOverdue(gen)
		return
	}
	beatTimeout := requestTimeout
	if rem, ok := c.remainingTTL(); ok {
		if rem <= 0 {
			c.expireIfOverdue(gen)
			return
		}
		if rem < beatTimeout {
			beatTimeout = rem
		}
	}
	postCtx, postCancel := context.WithTimeout(ctx, beatTimeout)
	body, err := c.post(postCtx, req.Frame)
	postCancel()
	if err != nil {
		c.expireIfOverdue(gen)
		return
	}
	result, err := session.ReadHeartbeat(req, body)
	if err != nil {
		c.expireIfOverdue(gen)
		return
	}
	switch status := result.Status; {
	case status == termv1.Status_STATUS_SUCCESS:
		c.observe(result.SrvTime)
		if len(result.GraceGrant) > 0 || len(result.GraceGrantSig) > 0 {
			c.absorbGraceGrant(result.GraceGrant, result.GraceGrantSig)
		}
		c.recordSharedBeat(ctx, gen, time.Now().UnixMilli())
		if result.HintFlag != 0 {
			c.fetchMessages(ctx)
		}
		_ = c.Flush(ctx)
	case status == termv1.Status_STATUS_CLOCK_SKEW:
		c.calibrate(result.SrvTime)
		c.expireIfOverdue(gen)
	case status == termv1.Status_STATUS_SESSION_EXPIRED || unknownAuthCode(status):
		if c.rebuild(ctx, gen) != nil {
			c.expireIfOverdue(gen)
		}
	case sessionEnding(status):
		if result.Authenticated || c.cfg.AllowUnauthenticatedRejects {
			c.endSession(gen, status, result.Reject, false)
		} else {
			c.expireIfOverdue(gen)
		}
	default:
		c.expireIfOverdue(gen)
	}
}

// netError is a request that never got a frame back: no connection, a timeout, or an HTTP error
// from something in front of the server.
type netError struct{ err error }

func (e *netError) Error() string { return "hexlm: network: " + e.err.Error() }
func (e *netError) Unwrap() error { return e.err }

func isNetwork(err error) bool {
	var ne *netError
	return errors.As(err, &ne)
}

// errNotFrame is the server's HTTP 400: what was sent was not a frame at all.
var errNotFrame = errors.New("hexlm: the server did not take the request as a frame")

// post sends one frame and returns the response frame.
func (c *Client) post(ctx context.Context, frame []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	code, body, err := termclient.Post(ctx, c.http, c.cfg.ServerURL, frame)
	switch {
	case errors.Is(err, ErrCertPinMismatch):
		return nil, ErrCertPinMismatch
	case err != nil:
		return nil, &netError{err}
	case code == http.StatusBadRequest:
		return nil, errNotFrame
	case code != http.StatusOK:
		return nil, &netError{fmt.Errorf("HTTP %d", code)}
	}
	return body, nil
}

// backoff waits before network retry number try: a random time up to a ceiling that starts at a
// second and doubles to a minute.
func backoff(ctx context.Context, try int) error {
	ceiling := backoffCap
	if try < 7 {
		ceiling = min(backoffBase<<(try-1), backoffCap)
	}
	return sleep(ctx, rand.N(ceiling)+time.Millisecond) // #nosec G404 -- spreading load needs no secret randomness
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
