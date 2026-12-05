package hexlm

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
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
	cfg      Config
	version  termclient.Version
	http     *http.Client
	pins     *pinGuard // nil without Config.CertPins
	store    Store
	areaMu   sync.RWMutex
	area     sharedArea
	areaClosed bool
	deviceID string
	jitter   time.Duration
	offsetMs atomic.Int64 // server time minus local time, from the last response

	mu        sync.Mutex
	closing   bool
	closed    bool
	closeDone chan struct{}
	gen       uint64              // generation of the shared session this view was built from
	session   *termclient.Session // nil until a session is adopted
	heartbeat time.Duration
	ack       string // message to acknowledge on the next request
	shown     map[string]struct{}
	rights    *termv1.RightsSnapshot
	release   *termv1.ReleaseOffer
	reported  uint64      // generation whose end the host has heard about
	ending    *SessionEnd // a session end to tell the host once the lock is released
	jittered  bool
	beating   bool
	anchorDue bool // a verified server time awaits being written to the chain
	savedAt   time.Time
	events    []*termv1.TelemetryEvent // telemetry waiting for the next batch
	teleDue   chan struct{}            // a full telemetry batch is queued; buffered by one
	stop      chan struct{}
	stopOnce  sync.Once
	done      chan struct{}
}

// New builds the client for one software line. It fails with ErrAlreadyRunning where instances
// cannot share a session and another one holds the device chain.
func New(cfg Config) (*Client, error) {
	if err := cfg.check(); err != nil {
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
	store := cfg.Store
	if store == nil {
		store = newFileStore(dir, cfg.SoftwareID)
	}
	device := cfg.DeviceID
	if device == "" {
		d, err := deviceID(cfg.SoftwareID, dir)
		if err != nil {
			return nil, err
		}
		device = d
	}
	area, err := openArea(cfg.SoftwareID, dir)
	if err != nil {
		return nil, err
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         (&net.Dialer{Timeout: connectTimeout}).DialContext,
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: connectTimeout,
			// Exceed the 120s default heartbeat cadence so TLS/HTTP2 connections stay warm across pings.
			IdleConnTimeout: 180 * time.Second,
		}}
	}
	var guard *pinGuard
	if len(pins) > 0 {
		guard, err = newPinGuard(httpClient.Transport, cfg.ServerURL, pins)
		if err != nil {
			_ = area.close()
			return nil, err
		}
		wrapped := *httpClient
		wrapped.Transport = guard
		httpClient = &wrapped
	}
	jitter := cfg.StartJitter
	if jitter == 0 {
		jitter = defaultJitter
	}
	c := &Client{
		cfg:      cfg,
		version:  termclient.Version{SoftwareID: termclient.WireID(cfg.SoftwareID), VersionID: termclient.WireID(cfg.VersionID), PublicKey: cfg.VersionKey},
		http:     httpClient,
		pins:     guard,
		store:    store,
		area:     area,
		deviceID: device,
		jitter:   max(jitter, 0),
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

// DeviceID is the identifier this client sends for the machine.
func (c *Client) DeviceID() string { return c.deviceID }

// Resume brings back the session: it joins the one another instance holds, or rebuilds one from
// the stored device chain. ErrSignInRequired means the host has to sign in.
func (c *Client) Resume(ctx context.Context) error {
	if c.isClosed() {
		return ErrClosed
	}
	st, unlock, err := c.lockArea(ctx)
	if err != nil {
		return err
	}
	if st.active() {
		err = c.adoptLocked(st)
		unlock()
		if err == nil {
			c.startBeating()
		}
		return err
	}
	record, err := loadChain(c.store)
	if err != nil || record == nil {
		unlock()
		if err == nil {
			err = ErrSignInRequired
		}
		return err
	}
	if err := c.startJitter(ctx); err != nil {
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
			c.endSession(gen, status, result.Reject, false)
		case (status == termv1.Status_STATUS_SESSION_EXPIRED || unknownAuthCode(status)) && !rebuilt:
			rebuilt = true
			if err := c.rebuild(ctx, gen); err != nil {
				return nil, err
			}
			continue
		case (status == termv1.Status_STATUS_RATE_LIMITED || status == termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE) && !waited:
			refusal := &StatusError{Status: status, Reject: result.Reject}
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
		return nil, &StatusError{Status: status, Reject: result.Reject}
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
		return nil, nil, ErrClosed
	}
	unlock, err := c.area.lock(ctx)
	if err != nil {
		c.areaMu.RUnlock()
		return nil, nil, err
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
		seq, gen := st.nextSeq(), c.gen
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
	id, sessionKey, signKey, heartbeatMs, _ := st.session()
	session, err := termclient.NewSession(id, sessionKey, signKey)
	clear(sessionKey)
	clear(signKey)
	if err != nil {
		return err
	}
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
	c.mu.Lock()
	// Published sessions are immutable because concurrent Do/beat callers may still be signing
	// with the previous pointer; dropping the reference lets GC reclaim it safely.
	c.session, c.gen = session, st.generation()
	c.heartbeat = time.Duration(heartbeatMs) * time.Millisecond // #nosec G115 -- a pace in milliseconds
	if c.heartbeat <= 0 {
		c.heartbeat = termclient.DefaultHeartbeatInterval
	}
	c.mu.Unlock()
	return nil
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
	if c.pins != nil {
		c.probePins(ctx)
	}
	for try := 1; ; try++ {
		if c.pins != nil {
			plain.ObservedPin = c.pins.observedPin()
		}
		auth, err := termclient.NewHardKeyAuth(c.version, plain, c.now(), sign)
		if err != nil {
			return err
		}
		body, err := c.post(ctx, auth.Request.Frame)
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
			refusal := &StatusError{Status: result.Status, Reject: result.Reject}
			if err := c.sleepRetryAfter(ctx, refusal, result.SrvTime, admitTries); err != nil {
				return err
			}
			continue
		}
		if result.Status != termv1.Status_STATUS_SUCCESS {
			if !result.SrvTime.IsZero() {
				c.calibrate(result.SrvTime)
			}
			return &StatusError{Status: result.Status, Reject: result.Reject}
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

// reissueLocked rebuilds the session from the stored chain. A lost answer is resent as the same
// frame while the server still takes it as the same request; 23 means the chain is gone.
func (c *Client) reissueLocked(ctx context.Context, st sharedState, record *chainRecord) error {
	skewed := false
	admitTries := 0
	for {
		reissue, err := termclient.NewReissue(c.version, record.KeyID, record.Key, c.now())
		if err != nil {
			return err
		}
		start := time.Now()
		var body []byte
		for try := 1; ; try++ {
			body, err = c.post(ctx, reissue.Request.Frame)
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
			if record.Kind == kindHardKey && c.cfg.Dog != nil {
				return c.firstAuthLocked(ctx, st, &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_HardKey{HardKey: &termv1.HardKeyIdentity{}}})
			}
			_ = c.store.Delete()
			return fmt.Errorf("%w: %w", ErrSignInRequired, &StatusError{Status: result.Status, Reject: result.Reject})
		case termv1.Status_STATUS_CLOCK_SKEW:
			if !skewed {
				skewed = true
				c.calibrate(result.SrvTime)
				continue
			}
		case termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL:
			if admitTries < maxNetworkTries {
				admitTries++
				refusal := &StatusError{Status: result.Status, Reject: result.Reject}
				if err := c.sleepRetryAfter(ctx, refusal, result.SrvTime, admitTries); err != nil {
					return err
				}
				continue
			}
		}
		if !result.SrvTime.IsZero() {
			c.calibrate(result.SrvTime)
		}
		return &StatusError{Status: result.Status, Reject: result.Reject}
	}
}

// publishLocked stores the new chain key, then hands the session to every instance.
func (c *Client) publishLocked(st sharedState, srvTime time.Time, boot *termclient.Bootstrap, kind string) error {
	defer func() {
		clear(boot.SessionKey)
		clear(boot.SignKey)
		boot.Session.Wipe()
	}()
	c.observe(srvTime)
	now := time.Now()
	record := &chainRecord{
		KeyID: boot.ReissueKeyID, Key: boot.ReissueKey, Kind: kind, GraceMs: boot.GraceWindowMs,
		AnchorMs: srvTime.UnixMilli(), OffsetMs: c.offsetMs.Load(), LocalMs: now.UnixMilli(),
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
		c.endSessionLocked(st, gen, refusal.Status, refusal.Reject, false)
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

// now is the local clock moved by the offset the server's clock showed.
func (c *Client) now() time.Time {
	return time.Now().Add(time.Duration(c.offsetMs.Load()) * time.Millisecond)
}

// observe takes the server time of a verified response: it corrects the clock and moves the
// offline grace anchor.
func (c *Client) observe(srvTime time.Time) {
	c.calibrate(srvTime)
	c.mu.Lock()
	c.anchorDue = true
	c.mu.Unlock()
}

// calibrate corrects the clock from a server time. A rejection's time is unauthenticated, so it
// never moves the grace anchor.
func (c *Client) calibrate(srvTime time.Time) {
	c.offsetMs.Store(srvTime.UnixMilli() - time.Now().UnixMilli())
}

// saveAnchorsLocked writes the latest server time and snapshot into the stored chain, at most once
// a minute unless forced, and only for chains that may work offline. It reloads the chain first:
// another instance may have rotated its key since.
func (c *Client) saveAnchorsLocked(force bool) {
	c.mu.Lock()
	due := c.anchorDue && (force || time.Since(c.savedAt) >= time.Minute)
	rights := c.rights
	c.mu.Unlock()
	if !due {
		return
	}
	record, err := loadChain(c.store)
	if err != nil || record == nil || record.GraceMs == 0 {
		return
	}
	now := time.Now()
	record.OffsetMs = c.offsetMs.Load()
	record.AnchorMs = now.UnixMilli() + record.OffsetMs
	record.LocalMs = max(record.LocalMs, now.UnixMilli())
	if rights != nil {
		record.Rights, _ = proto.Marshal(rights)
	}
	if saveChain(c.store, record) == nil {
		c.mu.Lock()
		c.anchorDue, c.savedAt = false, now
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

// beat sends one heartbeat unless another instance sent one recently enough.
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
	c.mu.Lock()
	interval := c.heartbeat
	c.mu.Unlock()
	nowMs := time.Now().UnixMilli()
	if last := st.lastBeat(); last != 0 && nowMs-last < interval.Milliseconds()*8/10 {
		unlock()
		return
	}
	st.setLastBeat(nowMs)
	c.saveAnchorsLocked(false)
	session, gen := c.currentSession(), st.generation()
	unlock()

	req, err := session.Heartbeat(c.now())
	if err != nil {
		return
	}
	body, err := c.post(ctx, req.Frame)
	if err != nil {
		return
	}
	result, err := session.ReadHeartbeat(req, body)
	if err != nil {
		return
	}
	switch status := result.Status; {
	case status == termv1.Status_STATUS_SUCCESS:
		c.observe(result.SrvTime)
		if result.HintFlag != 0 {
			c.fetchMessages(ctx)
		}
		_ = c.Flush(ctx)
	case status == termv1.Status_STATUS_CLOCK_SKEW:
		c.calibrate(result.SrvTime)
	case status == termv1.Status_STATUS_SESSION_EXPIRED || unknownAuthCode(status):
		_ = c.rebuild(ctx, gen)
	case sessionEnding(status):
		c.endSession(gen, status, result.Reject, false)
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
