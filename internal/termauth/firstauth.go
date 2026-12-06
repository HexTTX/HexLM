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

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termkeys"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
)

// bootClaimTTL bounds how long an in-flight mark outlives a process that died mid-bootstrap.
const bootClaimTTL = 30 * time.Second

// Login modes a line can turn on, as apps.login_mode stores them.
const (
	loginModeAccount = "account"
	loginModeCard    = "card"
	loginModeHardKey = "hardkey"
)

// firstAuth answers first authentication frames: version check, the cap before decryption,
// decryption, replay check, the credential with its admission cap and account gate, then the
// hold, the pin report, the device quota, and a new device chain and session sealed to the
// client's reply key.
type firstAuth struct {
	*Bootstrap
}

// attempt is one first authentication on its way through the checks.
type attempt struct {
	f              *Bootstrap
	ctx            context.Context
	req            *termserver.BootRequest
	now            time.Time
	started        time.Time
	wireSoftwareID string
	wireVersionID  string
	app            *models.App
	version        *models.Version
	keys           *termkeys.VersionKeys
	plain          *termv1.IdentityPlain
	nonceHash      string
	log            models.LoginLog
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

// Boot implements termserver.BootHandler.
func (f firstAuth) Boot(ctx context.Context, req *termserver.BootRequest) termserver.Outcome {
	a := &attempt{f: f.Bootstrap, ctx: ctx, req: req, now: req.Now, started: f.opts.Clock()}
	var body termv1.FirstAuthReq
	if err := proto.Unmarshal(req.Request.Payload, &body); err != nil ||
		body.GetSoftwareId() == "" || body.GetVersionId() == "" || len(body.GetIdentityCipher()) == 0 {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	if !termserver.WithinWindow(req.Request.Header.Timestamp, a.now, config.GetTerminalBootWindow()) {
		return reject(termv1.Status_STATUS_CLOCK_SKEW)
	}
	a.wireSoftwareID, a.wireVersionID = body.GetSoftwareId(), body.GetVersionId()

	app, version, refused := f.line(ctx, body.GetSoftwareId(), body.GetVersionId())
	if refused != nil {
		return *refused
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
	cache := f.cache()
	if cache == nil {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, f.admission.retryAt(a.now, false))
	}
	claimKey := "term:boot:" + app.AppID + ":" + a.nonceHash
	claimToken := kit.NewLockToken()
	claimed, err := cache.SetNX(ctx, claimKey, claimToken, bootClaimTTL)
	if err != nil {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, f.admission.retryAt(a.now, false))
	}
	if !claimed {
		return reject(termv1.Status_STATUS_REPLAYED)
	}
	defer kit.ReleaseLock(context.WithoutCancel(ctx), cache, claimKey, claimToken)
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
	case *termv1.IdentityPlain_HardKey:
		return a.hardKey(mode.HardKey)
	case *termv1.IdentityPlain_Oauth:
		return a.oauth(mode.Oauth)
	default:
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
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
	raw, err := termkeys.OpenIdentity(keys.Exchange, aad, body.GetIdentityCipher())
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

// account serves the account shape: a sign-in, or one of the steps of sign-up and password
// recovery, which ride the same frame.
func (a *attempt) account(identity *termv1.AccountIdentity) termserver.Outcome {
	switch identity.GetAcctIntent() {
	case termv1.AcctIntent_ACCT_INTENT_LOGIN:
		return a.login(identity)
	case termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE:
		return a.requestCode(identity, models.VerifyPurposeSignup)
	case termv1.AcctIntent_ACCT_INTENT_RECOVER_CODE:
		return a.requestCode(identity, models.VerifyPurposeRecover)
	case termv1.AcctIntent_ACCT_INTENT_SIGNUP:
		return a.signUp(identity)
	case termv1.AcctIntent_ACCT_INTENT_RECOVER:
		return a.recover(identity)
	default:
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
}

func (a *attempt) login(identity *termv1.AccountIdentity) termserver.Outcome {
	name, password, deviceID := strings.TrimSpace(identity.GetUserName()), identity.GetUserPass(), strings.TrimSpace(identity.GetDeviceId())
	if name == "" || password == "" || deviceID == "" {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	a.log.LoginMethod = "password"
	if !lineAllows(a.app, loginModeAccount) {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "mode_closed")
	}
	release, ok := a.f.admission.enterAccount(a.app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()

	identities := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx)
	found, err := findAccount(identities, a.app.AppID, name)
	if errors.Is(err, services.ErrEndUserNotFound) {
		// Unknown names are held back and counted like accounts, so neither tells them apart.
		subject := nameSubject(name)
		if until, blocked := a.f.gate.wait(a.app.AppID, subject, a.req.Source, a.now); blocked {
			return a.fail(retryAt(termv1.Status_STATUS_AUTH_THROTTLED, until), "throttled")
		}
		a.f.gate.fail(a.app.AppID, subject, a.req.Source, a.now)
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
	// A sign-up gift is a trial grant too, and waits in the trial share like a trial card.
	if found.Entitlement.TrialGrant {
		releaseTrial, ok := a.f.admission.enterTrial(a.app.AppID)
		if !ok {
			return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, true))
		}
		defer releaseTrial()
	}
	switch outcome := a.f.CheckPassword(a.ctx, found, password, a.req.Source, a.now); outcome.Status {
	case termv1.Status_STATUS_SUCCESS:
		return a.issue(found, deviceID)
	case termv1.Status_STATUS_AUTH_FAILED:
		return a.fail(outcome, "wrong_password")
	case termv1.Status_STATUS_AUTH_THROTTLED:
		return a.fail(outcome, "throttled")
	default:
		return outcome
	}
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
		services.ErrItemCodeNotRedeemable, services.ErrFeatAlreadyOwned, services.ErrFeatCodesFull,
		services.ErrEditionNotApplicable,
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
	release, ok := a.f.admission.enterLookup(a.app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()

	identities := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx)
	cards := services.NewPurchaseRedeemCodeService(a.f.opts.DB).WithContext(a.ctx)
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
		// A freeze, a feature or rebind codes only add to an identity that already exists; they
		// cannot open one.
		grant, err := services.NewPurchaseGrantResolver(a.f.opts.DB).GrantFor(a.ctx, card.PurchaseID)
		if errors.Is(err, services.ErrItemCodeNotRedeemable) || grant.Kind == services.GrantFreeze || grant.Kind == services.GrantFeat {
			return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "card_not_for_login")
		}
		if err != nil {
			return internalError("first authentication could not read what a card grants", err)
		}
	default:
		return internalError("first authentication could not look a card identity up", err)
	}

	trial := (card != nil && card.Kind == models.RedeemCodeKindTrial) || (found != nil && found.Entitlement.TrialGrant)
	if trial {
		releaseTrial, ok := a.f.admission.enterTrial(a.app.AppID)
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

// hardKey signs a hardware key in. The dog must be registered on the line, report the key version
// it was registered with, and sign the inner nonce, the reply key and the frame's timestamp; every
// failure answers 33, like a wrong password. A copied dog ID without the private key signs nothing,
// and a caught signature is bound to a reply key the thief cannot open envelopes for.
func (a *attempt) hardKey(identity *termv1.HardKeyIdentity) termserver.Outcome {
	dogID := strings.ToLower(strings.TrimSpace(identity.GetDogId()))
	keyVer := strings.ToLower(strings.TrimSpace(identity.GetDogKeyVer()))
	if dogID == "" || keyVer == "" || len(identity.GetDogSig()) == 0 {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	a.log.LoginMethod = "hardkey"
	if !lineAllows(a.app, loginModeHardKey) {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "mode_closed")
	}
	release, ok := a.f.admission.enterLookup(a.app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()

	found, err := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx).FindByDogID(a.app.AppID, dogID)
	if errors.Is(err, services.ErrEndUserNotFound) {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "unknown_dog")
	}
	if err != nil {
		return internalError("first authentication could not look a dog up", err)
	}
	a.log.UserID = found.EndUser.EndUserID
	if found.Credential.DogSerial != nil {
		a.log.Username = truncate(*found.Credential.DogSerial, 50)
	}
	stored := ""
	if found.Credential.DogKeyVer != nil {
		stored = *found.Credential.DogKeyVer
	}
	var message []byte
	switch sigVer := identity.GetSigVersion(); {
	case sigVer <= 1:
		message = termcrypto.DogSignedMessage(a.plain.GetInnerNonce(), a.plain.GetReplyPub(), a.req.Request.Header.Timestamp)
	case sigVer == 2:
		message = termcrypto.DogSignedMessageV2(a.wireSoftwareID, a.wireVersionID, a.plain.GetInnerNonce(), a.plain.GetReplyPub(), a.req.Request.Header.Timestamp)
	default:
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "dog_sig_version")
	}
	// The stored version picks the check: letting the caller pick would let it pick the lock.
	if found.EndUser.Mode != models.EndUserModeHardKey || keyVer != stored ||
		!termkeys.VerifyDogSignature(stored, dogID, message, identity.GetDogSig()) {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "dog_signature")
	}
	return a.issue(found, dogID)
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
	drop, err := services.NewRiskService(a.f.opts.DB).WithContext(a.ctx).RunningDrop(a.app.AppID, endUserID, a.now)
	if err != nil {
		return internalError("first authentication could not read risk enforcement", err)
	}
	if drop != nil {
		return a.fail(retryAt(termv1.Status_STATUS_RISK_DROPPED, *drop.ExpiresAt), "dropped")
	}
	if pin := a.plain.GetObservedPin(); pin != "" {
		if kit.Logger != nil {
			kit.Logger.Warn("terminal reported an unexpected certificate",
				zap.String("app_id", a.app.AppID), zap.String("end_user_id", endUserID), zap.String("pin_policy", a.app.PinPolicy))
		}
		// Kept whatever the policy says: a permitted report is evidence all the same.
		services.NewRiskService(a.f.opts.DB).WithContext(a.ctx).RecordPinMismatch(a.app.AppID, endUserID, pin, a.now)
		if a.app.PinPolicy != "permit" {
			return a.fail(reject(termv1.Status_STATUS_CERT_PIN_REFUSED), "pin_refused")
		}
	}
	orgs := services.NewOrganizationService(a.f.opts.DB).WithContext(a.ctx)
	org, err := orgs.ForCredential(a.app.AppID, &identity.Credential)
	if err != nil && !errors.Is(err, services.ErrOrganizationNotFound) {
		return internalError("first authentication could not read the organization", err)
	}
	// An organization that is gone has no chains to count and no trail to write to.
	if identity.Credential.OrganizationID != nil && org == nil {
		return a.fail(reject(termv1.Status_STATUS_SEAT_UNASSIGNED), "org_disabled")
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

	// A dog is the device: its one chain follows it from machine to machine, so no quota applies.
	// A per-user organization member is capped at one seat's worth of live chains so one member
	// cannot exhaust the organization's whole chain pool.
	quota := 0
	var switching *services.SwitchRequest
	if identity.Credential.OrganizationID == nil && identity.EndUser.Mode != models.EndUserModeHardKey {
		quota = a.app.DeviceQuota + rights.DeviceBonus
		var outcome *termserver.Outcome
		switching, outcome = a.switchRequest(endUserID, quota, rights)
		if outcome != nil {
			return *outcome
		}
	} else if org != nil && services.PerUser(org) {
		quota = models.ChainCapPerSeat
	}
	issued, err := services.NewDeviceChainService(a.f.opts.DB).WithContext(a.ctx).OpenChain(services.OpenChainInput{
		App: a.app, EndUserID: endUserID, DeviceID: deviceID, DeviceLabel: a.plain.GetDeviceLabel(),
		Now: a.now, Quota: quota, Switch: switching, Organization: org,
	})
	switch {
	case errors.Is(err, services.ErrDeviceQuotaFull):
		if org != nil {
			return a.fail(reject(termv1.Status_STATUS_CHAIN_CAP_REACHED), "chain_cap_reached")
		}
		return a.fail(reject(termv1.Status_STATUS_DEVICE_QUOTA_FULL), "device_quota_full")
	case errors.Is(err, services.ErrChainCapReached):
		return a.fail(reject(termv1.Status_STATUS_CHAIN_CAP_REACHED), "chain_cap_reached")
	case err != nil:
		return internalError("first authentication could not open a device chain", err)
	}
	if issued.EvictedChainID != "" {
		// The device switched out loses its session with its chain.
		a.f.store().End(termsession.Match{ChainID: issued.EvictedChainID}, termsession.EndDisconnected, a.now)
	}
	// The log keeps the device's own ID, never the identifier the terminal reported.
	a.log.DeviceID, a.log.DeviceInfo = issued.Chain.DeviceID, issued.Chain.DeviceLabel
	// From here a failure must hand the device slot back, or the chain would hold it unused.
	abandon := func(message string, err error) termserver.Outcome {
		if revokeErr := services.NewDeviceChainService(a.f.opts.DB).AbandonChain(issued.Chain.ChainID, a.now); revokeErr != nil && kit.Logger != nil {
			kit.Logger.Warn("first authentication could not revoke an unused chain", zap.Error(revokeErr))
		}
		return internalError(message, err)
	}
	// An enterprise machine stays registered when the gate turns it away: the list names its chain,
	// or in a per-user organization its person. A disabled organization admits nobody, as if no
	// machine of it were on the list.
	if org != nil {
		// A machine signing in again pushes out its own earlier session, so it never competes with
		// itself for a seat.
		for _, replaced := range issued.ReplacedChainIDs {
			a.f.store().End(termsession.Match{ChainID: replaced}, termsession.EndKicked, a.now)
		}
		if !org.ActiveAt(a.now) {
			a.recordGate(orgs, org, issued.Chain.ChainID, models.SeatUnassigned)
			reason := "org_disabled"
			if org.Active() {
				reason = "org_expired"
			}
			return a.fail(reject(termv1.Status_STATUS_SEAT_UNASSIGNED), reason)
		}
		listed, err := orgs.Admits(org, endUserID, issued.Chain.ChainID)
		if err != nil {
			return abandon("first authentication could not read the seat list", err)
		}
		if !listed {
			a.recordGate(orgs, org, issued.Chain.ChainID, models.SeatUnassigned)
			return a.fail(reject(termv1.Status_STATUS_SEAT_UNASSIGNED), "seat_unassigned")
		}
	}

	session, err := newSession(a.app, a.version, identity.EndUser.EndUserID, issued.Chain, a.req.Source, a.now)
	if err != nil {
		return abandon("first authentication could not make session keys", err)
	}
	session.Hint = pendingHint(a.ctx, a.f.opts.DB, a.app.AppID, identity.EndUser.EndUserID)
	session.Throttled = throttled(a.ctx, a.f.opts.DB, a.app.AppID, identity.EndUser.EndUserID, a.now)
	session.RightsDigest = RightsDigest(Snapshot(rights))
	if org != nil {
		session.OrganizationID = org.OrganizationID
		if services.PerUser(org) {
			session.SeatKey = endUserID
		}
		_, err = a.f.store().CreateSeated(session, org.SeatCap, a.now)
		if errors.Is(err, termsession.ErrSeatPoolFull) {
			a.recordGate(orgs, org, issued.Chain.ChainID, models.SeatPoolFull)
			return a.fail(retryAt(termv1.Status_STATUS_SEAT_POOL_FULL, a.now.Add(seatRetry)), "seat_pool_full")
		}
	} else {
		_, err = a.f.store().Create(session, sessionQuota(a.app, rights), a.now)
	}
	if errors.Is(err, kit.ErrSharedUnavailable) {
		return a.fail(retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, a.now.Add(sharedRetry)), "shared_unavailable")
	}
	if err != nil {
		return abandon("first authentication could not store the session", err)
	}
	if org != nil {
		a.recordGate(orgs, org, issued.Chain.ChainID, models.SeatGranted)
	}
	payload, err := a.response(session, issued, rights, identity)
	if err != nil {
		a.f.store().EndOne(session.SessionID, termsession.EndInvalidated, a.now)
		return abandon("first authentication could not seal its response", err)
	}
	if err := services.RecordTerminalPresence(a.ctx, a.f.opts.DB, a.app.AppID, endUserID, a.now); err != nil && kit.Logger != nil {
		kit.Logger.Warn("first authentication could not record presence", zap.Error(err))
	}
	if err := services.QueueSessionOpened(a.ctx, a.f.opts.DB, a.app.AppID, endUserID, issued.Chain.DeviceID, a.now); err != nil && kit.Logger != nil {
		kit.Logger.Warn("first authentication could not queue its event", zap.Error(err))
	}
	services.NewRiskService(a.f.opts.DB).ObserveAuth(a.ctx, services.AuthObservation{
		AppID: a.app.AppID, EndUserID: endUserID, DeviceID: issued.Chain.DeviceID, Source: a.req.Source, Enterprise: org != nil, Now: a.now,
	})
	a.log.Status = "success"
	a.writeLog()
	return termserver.Outcome{Result: payload}
}

// recordGate writes one decision of the seat gate. Losing it costs a row of the trail, never the
// sign-in.
func (a *attempt) recordGate(orgs *services.OrganizationService, org *models.Organization, chainID, outcome string) {
	if err := orgs.RecordGate(org, chainID, outcome, a.now); err != nil && kit.Logger != nil {
		kit.Logger.Warn("first authentication could not record the seat gate", zap.String("organization_id", org.OrganizationID), zap.Error(err))
	}
}

// switchRequest says how this sign-in may take the slot of the oldest device if the quota is
// full: the user's confirmation, a rebind card handed in, the edition's extra free switches, and
// whether a restriction closes the free ones. A card that cannot be spent counts as none, without
// saying so, so codes cannot be probed.
func (a *attempt) switchRequest(endUserID string, quota int, rights *services.TerminalRights) (*services.SwitchRequest, *termserver.Outcome) {
	if quota <= 0 {
		return nil, nil
	}
	restricted, err := services.NewRiskService(a.f.opts.DB).WithContext(a.ctx).RestrictsFreeSwitch(a.app.AppID, endUserID, a.now)
	if err != nil {
		failed := internalError("first authentication could not read the device restriction", err)
		return nil, &failed
	}
	request := &services.SwitchRequest{Confirmed: a.plain.GetRebindConfirm(), FreeBonus: rights.RebindBonus, Restricted: restricted}
	if code := strings.TrimSpace(a.plain.GetRebindCode()); code != "" {
		card, err := services.FindRebindCard(a.ctx, a.f.opts.DB, a.app.AppID, code, a.now)
		switch {
		case err == nil:
			request.Card = card
		case !cardUnusable(err):
			failed := internalError("first authentication could not look a rebind card up", err)
			return nil, &failed
		}
	}
	return request, nil
}

// response seals the session material to the client's reply key and signs the payload.
func (a *attempt) response(session termsession.Session, issued *services.IssuedChain, rights *services.TerminalRights, identity *services.Identity) ([]byte, error) {
	signedHeader := responseHeader(a.req, a.now)
	plain, err := envelopePlain(a.keys, a.app, session, issued, rights, identity, a.now)
	if err != nil {
		return nil, err
	}
	envelope, err := termkeys.SealEnvelope(a.plain.GetReplyPub(), signedHeader, plain)
	if err != nil {
		return nil, err
	}
	return signedResponse(a.keys, signedHeader, envelope, ReleaseFor(a.ctx, a.f.opts.DB, a.version))
}
