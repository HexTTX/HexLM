// Package termauth answers the two bootstrap paths of the terminal protocol. First
// authentication proves an identity with a credential and opens a device chain and a session for
// it; a session rebuild proves the chain's reissue key, turns the key over and opens a new
// session on the same chain. Both paths share one set of admission caps.
package termauth

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Cache keeps in-flight marks, which stop one frame from being worked on twice at once, and the
// first answers of session rebuilds, which a resent frame gets again.
type Cache interface {
	SetNX(ctx context.Context, key string, value any, expiration time.Duration) (bool, error)
	Set(ctx context.Context, key string, value any, expiration time.Duration) error
	Get(ctx context.Context, key string, dest any) error
	Delete(ctx context.Context, key string) error
}

// Options wires a Bootstrap. Zero values take the configuration and the process-wide stores; the
// caps are read once, when it is built.
type Options struct {
	DB        *gorm.DB
	Store     termsession.Store
	Cache     Cache
	Admission *config.AdmissionLimits
	Backoff   *config.PasswordBackoff
	// Clock measures how long a request has taken, for the miss floor; Sleep waits it out.
	Clock func() time.Time
	Sleep func(ctx context.Context, d time.Duration)
	// HumanCheck asks and checks the question of a code request; nil uses the picture check.
	HumanCheck HumanCheck
	// Codes sends sign-up and recovery codes; nil sends them in the background through the
	// owner's own mail or SMS service.
	Codes CodeDelivery
	// Tickets keeps third-party sign-in tickets; nil keeps them in Cache, where the callback finds
	// them too.
	Tickets *oauthlogin.Tickets
}

// Bootstrap holds what the two bootstrap paths share: the admission caps and the account gate.
//
// Concurrency: Safe for concurrent use.
type Bootstrap struct {
	opts      Options
	admission *admission
	gate      *acctGate
}

// New builds the bootstrap paths.
func New(opts Options) *Bootstrap {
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
	if opts.Codes == nil {
		opts.Codes = newBackgroundDelivery(opts.DB)
	}
	b := &Bootstrap{opts: opts, admission: newAdmission(limits), gate: newAcctGate(backoff)}
	if b.opts.HumanCheck == nil {
		b.opts.HumanCheck = imageHumanCheck{cache: b.cache}
	}
	if b.opts.Tickets == nil {
		b.opts.Tickets = oauthlogin.NewTickets(func() oauthlogin.Cache {
			if cache := b.cache(); cache != nil {
				return cache
			}
			return nil
		})
	}
	return b
}

// Tickets returns the third-party sign-in tickets, which in-session binding shares.
func (b *Bootstrap) Tickets() *oauthlogin.Tickets {
	return b.opts.Tickets
}

// CheckPassword checks the password of an account the way first authentication does: behind the
// account gate, whose counts the two share, and inside the password pool. It answers status 0 on
// a match, 33 on a wrong password, which counts against the gate, and 63 with a retry time while
// the gate holds the account back.
func (b *Bootstrap) CheckPassword(ctx context.Context, identity *services.Identity, password, source string, now time.Time) termserver.Outcome {
	appID, subject := identity.EndUser.AppID, idSubject(identity.EndUser.EndUserID)
	if until, blocked := b.gate.wait(appID, subject, source, now); blocked {
		return retryAt(termv1.Status_STATUS_AUTH_THROTTLED, until)
	}
	identities := services.NewIdentityService(b.opts.DB).WithContext(ctx)
	matched, err := b.admission.hashForSource(ctx, source, func() (bool, error) { return identities.VerifyPassword(identity, password) })
	if errors.Is(err, errSourceArgon2Busy) {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, b.admission.retryAt(now, false))
	}
	if err != nil {
		return internalError("password check failed", err)
	}
	if !matched {
		b.gate.fail(appID, subject, source, now)
		return reject(termv1.Status_STATUS_AUTH_FAILED)
	}
	b.gate.pass(appID, subject, source)
	return termserver.Outcome{}
}

// CheckNativeProof checks the identity's own credential before a third-party key is removed: the
// password of an account, the card number of a card identity. It runs behind the same account
// gate as a password and answers the same way: 0 on a match, 33 on a mismatch, which counts
// against the gate, and 63 while the gate holds the identity back.
func (b *Bootstrap) CheckNativeProof(ctx context.Context, identity *services.Identity, proof, source string, now time.Time) termserver.Outcome {
	credential := identity.Credential
	if credential.PasswordHash != nil && *credential.PasswordHash != "" {
		return b.CheckPassword(ctx, identity, proof, source, now)
	}
	if credential.CardNumber == nil {
		return reject(termv1.Status_STATUS_AUTH_FAILED)
	}
	appID, subject := identity.EndUser.AppID, idSubject(identity.EndUser.EndUserID)
	if until, blocked := b.gate.wait(appID, subject, source, now); blocked {
		return retryAt(termv1.Status_STATUS_AUTH_THROTTLED, until)
	}
	hash, err := kit.HashCardCode(strings.TrimSpace(proof))
	if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(*credential.CardNumber)) != 1 {
		b.gate.fail(appID, subject, source, now)
		return reject(termv1.Status_STATUS_AUTH_FAILED)
	}
	b.gate.pass(appID, subject, source)
	return termserver.Outcome{}
}

// FirstAuth returns the handler of first authentication frames.
func (b *Bootstrap) FirstAuth() termserver.BootHandler {
	return firstAuth{b}
}

// Reissue returns the handler of session rebuild frames.
func (b *Bootstrap) Reissue() termserver.BootHandler {
	return reissue{b}
}

// SignReject signs a rejection frame's signed header and payload bytes (without field 17) using
// the Ed25519 signing key of (appID, versionID). Accepts either wire or hyphenated IDs and signs
// even revoked versions so terminals can authenticate STATUS_VERSION_REVOKED notices.
func (b *Bootstrap) SignReject(ctx context.Context, appID, versionID string, headerSigned, bodyWithoutSig []byte) ([]byte, bool) {
	if appID == "" || versionID == "" {
		return nil, false
	}
	storedAppID, storedVersionID := storedID(appID), storedID(versionID)
	version, err := services.NewVersionService(b.opts.DB).WithContext(ctx).GetVersion(storedVersionID)
	if err != nil || version.AppID != storedAppID {
		return nil, false
	}
	keys, err := services.OpenVersionKeys(version)
	if err != nil {
		return nil, false
	}
	return termcrypto.SignReject(keys.Sign, headerSigned, bodyWithoutSig), true
}

// RefreshGraceGrant builds a freshly anchored signed GraceGrant for a personal hardware-key
// session whose line allows offline grace, so heartbeats keep the offline anchor moving forward.
func (b *Bootstrap) RefreshGraceGrant(ctx context.Context, session termsession.Session, now time.Time) ([]byte, []byte) {
	if session.AppID == "" || session.VersionID == "" || session.EndUserID == "" || session.ChainID == "" {
		return nil, nil
	}
	app, err := services.LoadTerminalApp(b.opts.DB, session.AppID)
	if err != nil || app.GraceWindowSeconds <= 0 {
		return nil, nil
	}
	identity, err := services.NewIdentityService(b.opts.DB).WithContext(ctx).Get(session.AppID, session.EndUserID)
	if err != nil {
		return nil, nil
	}
	graceMs := graceWindowMs(app, identity)
	if graceMs == 0 || identity.Credential.DogID == nil || *identity.Credential.DogID == "" {
		return nil, nil
	}
	version, err := services.NewVersionService(b.opts.DB).WithContext(ctx).GetVersion(session.VersionID)
	if err != nil || version.AppID != app.AppID {
		return nil, nil
	}
	keys, err := services.OpenVersionKeys(version)
	if err != nil {
		return nil, nil
	}
	rights, err := services.NewLinePolicyService(b.opts.DB).TerminalRightsFor(app, identity, now)
	if err != nil {
		return nil, nil
	}
	grant, sig, err := SignGraceGrantFor(keys.Sign, app.AppID, version.VersionID, session.ChainID, *identity.Credential.DogID, now, graceMs, rights)
	if err != nil {
		return nil, nil
	}
	return grant, sig
}

// SignLeaseForSession loads the session's version signing key and returns a signed
// EntitlementLease bound to session and hostNonce.
func (b *Bootstrap) SignLeaseForSession(ctx context.Context, session termsession.Session, hostNonce []byte, rights *services.TerminalRights, now time.Time) ([]byte, []byte, error) {
	version, err := services.NewVersionService(b.opts.DB).WithContext(ctx).GetVersion(session.VersionID)
	if err != nil {
		return nil, nil, err
	}
	if version.AppID != session.AppID {
		return nil, nil, services.ErrVersionNotFound
	}
	keys, err := services.OpenVersionKeys(version)
	if err != nil {
		return nil, nil, err
	}
	return SignLeaseFor(keys.Sign, session.AppID, version.VersionID, session.EndUserID, session.SessionID, hostNonce, rights, now, config.GetTerminalSessionTTL())
}

func (b *Bootstrap) db() *gorm.DB {
	if b.opts.DB != nil {
		return b.opts.DB
	}
	return core.ActiveDB()
}

func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func (b *Bootstrap) store() termsession.Store {
	if b.opts.Store != nil {
		return b.opts.Store
	}
	return termsession.Default()
}

func (b *Bootstrap) cache() Cache {
	if b.opts.Cache != nil {
		return b.opts.Cache
	}
	if manager := kit.GlobalCacheManager(); manager != nil {
		return manager
	}
	return nil
}

// line runs the version check both paths start with: the line and version must exist, the line
// must serve terminals and the version must not be revoked. A revoked version is told the build it
// can install instead.
func (b *Bootstrap) line(ctx context.Context, softwareID, versionID string) (*models.App, *models.Version, *termserver.Outcome) {
	app, version, err := services.LoadTerminalLine(b.opts.DB, storedID(softwareID), storedID(versionID))
	var refused termserver.Outcome
	switch {
	case errors.Is(err, services.ErrTerminalLineUnknown):
		refused = reject(termv1.Status_STATUS_VERSION_UNKNOWN)
	case err != nil:
		refused = internalError("bootstrap could not load its line", err)
	case app.Status != models.AppStatusActive:
		refused = reject(termv1.Status_STATUS_TENANT_GATE_CLOSED)
	case version.Status != models.VersionStatusActive:
		refused = termserver.Outcome{Status: termv1.Status_STATUS_VERSION_REVOKED, Reject: termserver.RevokedPayload(ReleaseFor(ctx, b.opts.DB, version))}
	default:
		return app, version, nil
	}
	return nil, nil, &refused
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
