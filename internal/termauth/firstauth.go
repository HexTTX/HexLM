// Package termauth answers the bootstrap paths of the terminal protocol. First authentication
// proves an identity with a credential and opens a device chain and a session for it.
package termauth

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termcrypto"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"
	"hexlm/internal/termwire"
	termv1 "hexlm/proto/hexlm/term/v1"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

// bootClaimTTL bounds how long an in-flight mark outlives a process that died mid-bootstrap.
const bootClaimTTL = 30 * time.Second

// Login modes a line can turn on, as apps.login_mode stores them.
const (
	loginModeAccount = "account"
	loginModeCard    = "card"
)

// Claims keeps the in-flight marks that stop one frame from being worked on twice at once.
type Claims interface {
	SetNX(ctx context.Context, key string, value any, expiration time.Duration) (bool, error)
	Delete(ctx context.Context, key string) error
}

// Options wires a FirstAuth. Zero values take the configuration and the process-wide stores; the
// limits are read once, when the handler is built.
type Options struct {
	DB        *gorm.DB
	Store     termsession.Store
	Claims    Claims
	Admission *config.AdmissionLimits
	Backoff   *config.PasswordBackoff
	// Clock measures how long a request has taken, for the miss floor; Sleep waits it out.
	Clock func() time.Time
	Sleep func(ctx context.Context, d time.Duration)
}

// FirstAuth answers first authentication frames: version check, the cap before decryption,
// decryption, replay check, the credential with its admission cap and account gate, then the
// hold, the pin report, the device quota, and a new device chain and session sealed to the
// client's reply key.
//
// Concurrency: Safe for concurrent use.
type FirstAuth struct {
	opts      Options
	admission *admission
	gate      *acctGate
}

// NewFirstAuth builds the handler.
func NewFirstAuth(opts Options) *FirstAuth {
	limits := config.GetAdmissionLimits()
	if opts.Admission != nil {
		limits = *opts.Admission
	}
	backoff := config.GetPasswordBackoff()
	if opts.Backoff != nil {
		backoff = *opts.Backoff
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.Sleep == nil {
		opts.Sleep = sleep
	}
	return &FirstAuth{opts: opts, admission: newAdmission(limits), gate: newAcctGate(backoff)}
}

func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func (f *FirstAuth) store() termsession.Store {
	if f.opts.Store != nil {
		return f.opts.Store
	}
	return termsession.Default()
}

func (f *FirstAuth) claims() Claims {
	if f.opts.Claims != nil {
		return f.opts.Claims
	}
	if manager := kit.GlobalCacheManager(); manager != nil {
		return manager
	}
	return nil
}

// attempt is one first authentication on its way through the checks.
type attempt struct {
	f         *FirstAuth
	ctx       context.Context
	req       *termserver.BootRequest
	now       time.Time
	started   time.Time
	app       *models.App
	version   *models.Version
	keys      *termcrypto.VersionKeys
	plain     *termv1.IdentityPlain
	nonceHash string
	log       models.LoginLog
}

func reject(status termv1.Status) termserver.Outcome {
	return termserver.Outcome{Status: status}
}

func retryAt(status termv1.Status, at time.Time) termserver.Outcome {
	return termserver.Outcome{Status: status, Reject: &termv1.RejectPayload{RetryAfter: termserver.UnixMilli(at)}}
}

func internalError(message string, err error, fields ...zap.Field) termserver.Outcome {
	if kit.Logger != nil {
		kit.Logger.Error(message, append(fields, zap.Error(err))...)
	}
	return reject(termv1.Status_STATUS_INTERNAL_ERROR)
}

// storedID turns an ID as the wire carries it, its groups joined without hyphens, into the form
// the database stores: the prefix, then two groups of four. An ID that already has hyphens is
// taken as it is.
func storedID(wire string) string {
	if strings.Contains(wire, "-") || len(wire) <= 8 {
		return wire
	}
	n := len(wire)
	return wire[:n-8] + "-" + wire[n-8:n-4] + "-" + wire[n-4:]
}

func lineAllows(app *models.App, mode string) bool {
	for _, allowed := range strings.Split(app.LoginMode, ",") {
		if strings.TrimSpace(allowed) == mode {
			return true
		}
	}
	return false
}

// usableReplyKey reports whether the client's reply key is an X25519 point a key envelope can be
// sealed to, so a bad one is refused before anything is written.
func usableReplyKey(raw []byte) bool {
	pub, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return false
	}
	probe, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return false
	}
	_, err = probe.ECDH(pub)
	return err == nil
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	cut := value[:limit]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}

// Boot implements termserver.BootHandler.
func (f *FirstAuth) Boot(ctx context.Context, req *termserver.BootRequest) termserver.Outcome {
	a := &attempt{f: f, ctx: ctx, req: req, now: req.Now, started: f.opts.Clock()}
	var body termv1.FirstAuthReq
	if err := proto.Unmarshal(req.Request.Payload, &body); err != nil ||
		body.GetSoftwareId() == "" || body.GetVersionId() == "" || len(body.GetIdentityCipher()) == 0 {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	if !termserver.WithinWindow(req.Request.Header.Timestamp, a.now, config.GetTerminalBootWindow()) {
		return reject(termv1.Status_STATUS_CLOCK_SKEW)
	}

	app, version, err := services.LoadTerminalLine(f.opts.DB, storedID(body.GetSoftwareId()), storedID(body.GetVersionId()))
	switch {
	case errors.Is(err, services.ErrTerminalLineUnknown):
		return reject(termv1.Status_STATUS_VERSION_UNKNOWN)
	case err != nil:
		return internalError("first authentication could not load its line", err)
	case app.Status != models.AppStatusActive:
		return reject(termv1.Status_STATUS_TENANT_GATE_CLOSED)
	case version.Status != models.VersionStatusActive:
		return reject(termv1.Status_STATUS_VERSION_REVOKED)
	}
	a.app, a.version = app, version
	a.log = models.LoginLog{AppID: app.AppID, IP: req.Source, ClientIP: req.Source, ClientVersion: truncate(version.VersionNumber, 20)}

	release, ok := f.admission.enterPool(app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, f.admission.retryAt(a.now, false))
	}
	defer release()

	if outcome, ok := a.open(&body); !ok {
		return outcome
	}
	claims := f.claims()
	if claims == nil {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, f.admission.retryAt(a.now, false))
	}
	claimKey := "term:boot:" + app.AppID + ":" + a.nonceHash
	claimed, err := claims.SetNX(ctx, claimKey, "1", bootClaimTTL)
	if err != nil {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, f.admission.retryAt(a.now, false))
	}
	if !claimed {
		return reject(termv1.Status_STATUS_REPLAYED)
	}
	defer func() { _ = claims.Delete(context.WithoutCancel(ctx), claimKey) }()
	seen, err := services.NewBootNonceService(f.opts.DB).WithContext(ctx).Seen(app.AppID, a.nonceHash)
	if err != nil {
		return internalError("first authentication could not read the boot nonces", err)
	}
	if seen {
		return reject(termv1.Status_STATUS_REPLAYED)
	}

	switch mode := a.plain.GetMode().(type) {
	case *termv1.IdentityPlain_Account:
		return a.account(mode.Account)
	case *termv1.IdentityPlain_OneCard:
		return a.oneCard(mode.OneCard)
	case nil:
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	default:
		// Hardware keys and third-party sign-in are not served yet.
		return reject(termv1.Status_STATUS_INTERNAL_ERROR)
	}
}

// open decrypts the identity and checks that it belongs to this frame: the inner nonce must be
// the header nonce, since only the inner one is bound to the ciphertext.
func (a *attempt) open(body *termv1.FirstAuthReq) (termserver.Outcome, bool) {
	keys, err := services.OpenVersionKeys(a.version)
	if err != nil {
		return internalError("first authentication could not open a version key", err, zap.String("version_id", a.version.VersionID)), false
	}
	aad, err := termwire.BootAAD(a.req.Request.Header.SignedBytes(), body.GetSoftwareId(), body.GetVersionId())
	if err != nil {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED), false
	}
	raw, err := termcrypto.OpenIdentity(keys.Exchange, aad, body.GetIdentityCipher())
	if err != nil {
		return reject(termv1.Status_STATUS_VERIFY_FAILED), false
	}
	var plain termv1.IdentityPlain
	if err := proto.Unmarshal(raw, &plain); err != nil {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED), false
	}
	if !bytes.Equal(plain.GetInnerNonce(), a.req.Request.Header.Nonce[:]) {
		return reject(termv1.Status_STATUS_VERIFY_FAILED), false
	}
	if !usableReplyKey(plain.GetReplyPub()) {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED), false
	}
	sum := sha256.Sum256(plain.GetInnerNonce())
	a.keys, a.plain, a.nonceHash = keys, &plain, hex.EncodeToString(sum[:])
	return termserver.Outcome{}, true
}

// fail answers a refused sign-in and writes it to the login log.
func (a *attempt) fail(outcome termserver.Outcome, reason string) termserver.Outcome {
	a.log.Status, a.log.ErrorMsg = "failed", reason
	a.writeLog()
	return outcome
}

func (a *attempt) writeLog() {
	a.log.CreatedAt, a.log.UpdatedAt = a.now, a.now
	if err := services.RecordLoginLog(a.f.opts.DB, a.log); err != nil && kit.Logger != nil {
		kit.Logger.Warn("login log write failed", zap.String("app_id", a.app.AppID), zap.Error(err))
	}
}

// padMissFloor holds the answer for an unknown user name until the miss floor since the request
// arrived, so it takes about as long as a password check.
func (a *attempt) padMissFloor() {
	if wait := a.f.gate.backoff.MissFloor - a.f.opts.Clock().Sub(a.started); wait > 0 {
		a.f.opts.Sleep(a.ctx, wait)
	}
}

func (a *attempt) account(identity *termv1.AccountIdentity) termserver.Outcome {
	if identity.GetAcctIntent() != termv1.AcctIntent_ACCT_INTENT_LOGIN {
		// Sign-up and password recovery are not served yet.
		return reject(termv1.Status_STATUS_INTERNAL_ERROR)
	}
	name, password, deviceID := strings.TrimSpace(identity.GetUserName()), identity.GetUserPass(), strings.TrimSpace(identity.GetDeviceId())
	if name == "" || password == "" || deviceID == "" {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	a.log.LoginMethod = "password"
	if !lineAllows(a.app, loginModeAccount) {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "mode_closed")
	}
	release, ok := a.f.admission.account.enter()
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()
	if until, blocked := a.f.gate.wait(a.app.AppID, name, a.req.Source, a.now); blocked {
		return a.fail(retryAt(termv1.Status_STATUS_AUTH_THROTTLED, until), "throttled")
	}

	identities := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx)
	found, err := findAccount(identities, a.app.AppID, name)
	if errors.Is(err, services.ErrEndUserNotFound) {
		a.f.gate.fail(a.app.AppID, name, a.req.Source, a.now)
		a.padMissFloor()
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "unknown_user")
	}
	if err != nil {
		return internalError("first authentication could not look an account up", err)
	}
	// The log names the account by its user name only: a login by email or phone would put a
	// contact the database keeps sealed into the log in plaintext.
	a.log.UserID = found.EndUser.EndUserID
	if found.Credential.UserName != nil {
		a.log.Username = truncate(*found.Credential.UserName, 50)
	}
	matched, err := a.f.admission.hash(a.ctx, func() (bool, error) { return identities.VerifyPassword(found, password) })
	if err != nil {
		return internalError("first authentication could not check a password", err)
	}
	if !matched {
		a.f.gate.fail(a.app.AppID, name, a.req.Source, a.now)
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "wrong_password")
	}
	a.f.gate.pass(a.app.AppID, name, a.req.Source)
	return a.issue(found, deviceID)
}

// findAccount looks an account up by its user name, then by email or phone, which double as
// login names.
func findAccount(identities *services.IdentityService, appID, name string) (*services.Identity, error) {
	found, err := identities.FindByUserName(appID, name)
	if errors.Is(err, services.ErrEndUserNotFound) {
		kind := kit.ContactPhone
		if strings.Contains(name, "@") {
			kind = kit.ContactEmail
		}
		found, err = identities.FindByContact(appID, kind, name)
	}
	if err == nil && found.EndUser.Mode != models.EndUserModeAccount {
		return nil, services.ErrEndUserNotFound
	}
	return found, err
}

// cardUnusable reports the errors that mean a card cannot sign anyone in. They all answer 33, so
// the answer does not tell a redeemed card from a revoked or expired one.
func cardUnusable(err error) bool {
	for _, target := range []error{
		services.ErrEndUserNotFound, services.ErrRedeemCodeNotFound, services.ErrRedeemCodeRedeemed,
		services.ErrRedeemCodeRevoked, services.ErrRedeemCodeExpired, services.ErrFreezeNotApplicable,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

func (a *attempt) oneCard(identity *termv1.OneCardIdentity) termserver.Outcome {
	number, deviceID := strings.TrimSpace(identity.GetCardNumber()), strings.TrimSpace(identity.GetDeviceId())
	if number == "" || deviceID == "" {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	a.log.LoginMethod = "card"
	if !lineAllows(a.app, loginModeCard) {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "mode_closed")
	}
	release, ok := a.f.admission.lookup.enter()
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()

	identities := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx)
	cards := services.NewOrderRedeemCodeService(a.f.opts.DB).WithContext(a.ctx)
	found, err := identities.FindByCardCode(a.app.AppID, number)
	var card *models.RedeemCode
	switch {
	case err == nil:
		if found.EndUser.Mode != models.EndUserModeOneCard {
			return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "unknown_card")
		}
	case errors.Is(err, services.ErrEndUserNotFound):
		// No identity holds the card yet: a card that can still be redeemed opens one.
		card, err = cards.FindCard(a.app.AppID, number)
		if cardUnusable(err) {
			return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "unknown_card")
		}
		if err != nil {
			return internalError("first authentication could not look a card up", err)
		}
		if services.RedeemCodeState(card, a.now) != services.RedeemCodeStateUnused {
			return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "card_unusable")
		}
	default:
		return internalError("first authentication could not look a card identity up", err)
	}

	trial := (card != nil && card.Kind == models.RedeemCodeKindTrial) || (found != nil && found.Entitlement.TrialGrant)
	if trial {
		releaseTrial, ok := a.f.admission.trial.enter()
		if !ok {
			return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, true))
		}
		defer releaseTrial()
	}
	if found == nil {
		found, err = cards.OpenCardIdentity(card, number, a.now)
		if errors.Is(err, services.ErrCardNumberTaken) || errors.Is(err, services.ErrRedeemCodeRedeemed) {
			// Another first login with the same card won the race; sign in to what it opened.
			found, err = identities.FindByCardCode(a.app.AppID, number)
		}
		if cardUnusable(err) {
			return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "card_unusable")
		}
		if err != nil {
			return internalError("first authentication could not open a card identity", err)
		}
	}
	a.log.UserID = found.EndUser.EndUserID
	return a.issue(found, deviceID)
}

// issue runs the checks that follow a proven credential and opens the chain and the session.
func (a *attempt) issue(identity *services.Identity, deviceID string) termserver.Outcome {
	endUserID := identity.EndUser.EndUserID
	hold, err := services.NewEnforcementService(a.f.opts.DB).WithContext(a.ctx).ActiveHold(a.app.AppID, endUserID)
	if err != nil {
		return internalError("first authentication could not read holds", err)
	}
	if hold != nil {
		return a.fail(reject(termv1.Status_STATUS_MANUAL_HOLD_FROZEN), "held")
	}
	if pin := a.plain.GetObservedPin(); pin != "" {
		if kit.Logger != nil {
			kit.Logger.Warn("terminal reported an unexpected certificate",
				zap.String("app_id", a.app.AppID), zap.String("end_user_id", endUserID), zap.String("pin_policy", a.app.PinPolicy))
		}
		if a.app.PinPolicy != "permit" {
			return a.fail(reject(termv1.Status_STATUS_CERT_PIN_REFUSED), "pin_refused")
		}
	}
	rights, err := services.NewLinePolicyService(a.f.opts.DB).TerminalRightsFor(a.app, identity, a.now)
	if err != nil {
		return internalError("first authentication could not work out the rights", err)
	}
	// Recorded before any chain exists, so a replay of an accepted frame never gets one.
	err = services.NewBootNonceService(a.f.opts.DB).WithContext(a.ctx).Record(a.app.AppID, a.nonceHash, a.now)
	if errors.Is(err, services.ErrBootNonceSeen) {
		return reject(termv1.Status_STATUS_REPLAYED)
	}
	if err != nil {
		return internalError("first authentication could not record its nonce", err)
	}

	quota := 0
	if identity.Credential.OrganizationID == nil {
		quota = a.app.DeviceQuota + rights.DeviceBonus
	}
	issued, err := services.NewDeviceChainService(a.f.opts.DB).WithContext(a.ctx).OpenChain(services.OpenChainInput{
		App: a.app, EndUserID: endUserID, DeviceID: deviceID, Now: a.now, Quota: quota,
	})
	if errors.Is(err, services.ErrDeviceQuotaFull) {
		return a.fail(reject(termv1.Status_STATUS_DEVICE_QUOTA_FULL), "device_quota_full")
	}
	if err != nil {
		return internalError("first authentication could not open a device chain", err)
	}
	// The log keeps the device's own ID, never the identifier the terminal reported.
	a.log.DeviceID = issued.Chain.DeviceID
	// From here a failure must hand the device slot back, or the chain would hold it unused.
	abandon := func(message string, err error) termserver.Outcome {
		if revokeErr := services.NewDeviceChainService(a.f.opts.DB).RevokeChain(issued.Chain.ChainID, a.now); revokeErr != nil && kit.Logger != nil {
			kit.Logger.Warn("first authentication could not revoke an unused chain", zap.Error(revokeErr))
		}
		return internalError(message, err)
	}

	session, err := a.newSession(identity, issued)
	if err != nil {
		return abandon("first authentication could not make session keys", err)
	}
	sessionQuota := 0
	if a.app.SessionQuota != nil {
		sessionQuota = *a.app.SessionQuota + rights.SessionBonus
	}
	if _, err := a.f.store().Create(session, sessionQuota, a.now); err != nil {
		return abandon("first authentication could not store the session", err)
	}
	payload, err := a.response(session, issued, rights, identity)
	if err != nil {
		a.f.store().EndOne(session.SessionID, termsession.EndInvalidated, a.now)
		return abandon("first authentication could not seal its response", err)
	}
	if err := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx).TouchLastSeen(a.app.AppID, endUserID, a.now); err != nil && kit.Logger != nil {
		kit.Logger.Warn("first authentication could not record the last sign-in", zap.Error(err))
	}
	a.log.Status = "success"
	a.writeLog()
	return termserver.Outcome{Result: payload}
}

func (a *attempt) newSession(identity *services.Identity, issued *services.IssuedChain) (termsession.Session, error) {
	sessionKey, signKey := make([]byte, termcrypto.SecretSize), make([]byte, termcrypto.SecretSize)
	if _, err := rand.Read(sessionKey); err != nil {
		return termsession.Session{}, err
	}
	if _, err := rand.Read(signKey); err != nil {
		return termsession.Session{}, err
	}
	// The chain's end is the session's hard end: past it the terminal must prove itself again.
	hard := issued.Chain.ExpiresAt
	expires := a.now.Add(services.JitteredTTL(config.GetTerminalSessionTTL()))
	if expires.After(hard) {
		expires = hard
	}
	rate := 0
	if a.app.RateLimitRate != nil {
		rate = *a.app.RateLimitRate
	}
	return termsession.Session{
		SessionID: uuid.NewString(), AppID: a.app.AppID, EndUserID: identity.EndUser.EndUserID,
		VersionID: a.version.VersionID, ChainID: issued.Chain.ChainID, DeviceID: issued.Chain.DeviceID,
		SessionKey: sessionKey, SignKey: signKey, IP: a.req.Source,
		CreatedAt: a.now, LastSeenAt: a.now, ExpiresAt: expires, HardExpiresAt: hard, RateLimit: rate,
	}, nil
}

// response seals the session material to the client's reply key, binding the response header,
// and signs the whole payload with the version key.
func (a *attempt) response(session termsession.Session, issued *services.IssuedChain, rights *services.TerminalRights, identity *services.Identity) ([]byte, error) {
	header := termwire.ResponseHeader{NonceEcho: a.req.Request.Header.Nonce, SrvTime: termserver.UnixMilli(a.now)}
	signedHeader := header.SignedBytes()
	plain, err := proto.Marshal(&termv1.KeyEnvelopePlain{
		SignKey: session.SignKey, SessionKey: session.SessionKey, SessionId: session.SessionID,
		NewReissueKeyId: issued.Chain.ReissueKeyID, NewReissueKey: issued.ReissueKey,
		RightsSnapshot: snapshot(rights), PromoOptOut: identity.EndUser.PromoOptOut,
	})
	if err != nil {
		return nil, err
	}
	envelope, err := termcrypto.SealEnvelope(a.plain.GetReplyPub(), signedHeader, plain)
	if err != nil {
		return nil, err
	}
	payload, err := proto.Marshal(&termv1.FirstAuthResp{KeyEnvelope: envelope})
	if err != nil {
		return nil, err
	}
	return termcrypto.SignBootResp(a.keys.Sign, signedHeader, payload)
}
