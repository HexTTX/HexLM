package termauth

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync/atomic"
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
	"gorm.io/gorm"
)

const (
	reissueClaimPrefix  = "term:reissue:claim:"
	reissueAnswerPrefix = "term:reissue:answer:"
)

// legacyZeroIVReissueHits counts session rebuilds authenticated via the legacy zero-IV nonce
// fallback so operators can confirm zero legacy traffic before disabling it in config.
var legacyZeroIVReissueHits atomic.Uint64

// LegacyZeroIVReissueHits returns how many reissue requests were accepted through the legacy
// zero-IV nonce fallback since process startup.
func LegacyZeroIVReissueHits() uint64 {
	return legacyZeroIVReissueHits.Load()
}

// reissueAnswer is the first answer to a session rebuild, kept for the replay window so a resend
// of the same frame gets it again.
type reissueAnswer struct {
	// Nonce is the hex header nonce of the frame it answered.
	Nonce string `json:"nonce"`
	// SrvTime is the response time in Unix milliseconds; the signature covers it.
	SrvTime int64  `json:"srv_time"`
	Payload []byte `json:"payload"`
	// DeviceFingerprint keeps the chain's bound device fingerprint for non-hardkey chains so
	// idempotent retries also enforce device binding when device_id is supplied.
	DeviceFingerprint string `json:"device_fingerprint,omitempty"`
}

// reissue answers session rebuild frames. The frame proves the chain's current reissue key by
// the nonce sealed under it; the key is then turned over and a new session opened on the same
// chain, keeping its hard end. A key that was already turned over comes back in one of two ways:
// the same frame resent within the replay window gets the first answer again, and anything else
// holding it later proves it was copied, which ends the chain.
type reissue struct {
	*Bootstrap
}

// Boot implements termserver.BootHandler.
func (r reissue) Boot(ctx context.Context, req *termserver.BootRequest) termserver.Outcome {
	var body termv1.ReissueReq
	if err := proto.Unmarshal(req.Request.Payload, &body); err != nil || body.GetSoftwareId() == "" ||
		body.GetVersionId() == "" || body.GetReissueKeyId() == "" || len(body.GetNonceCipher()) == 0 {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	if !termserver.WithinWindow(req.Request.Header.Timestamp, req.Now, config.GetTerminalTimeWindow()) {
		return reject(termv1.Status_STATUS_CLOCK_SKEW)
	}
	app, version, refused := r.line(ctx, body.GetSoftwareId(), body.GetVersionId())
	if refused != nil {
		return *refused
	}
	release, ok := r.admission.enterPool(app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, r.admission.retryAt(req.Now, false))
	}
	defer release()
	aad, err := termwire.BootAAD(req.Request.Header.SignedBytes(), body.GetSoftwareId(), body.GetVersionId())
	if err != nil {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	cache := r.cache()
	if cache == nil {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, r.admission.retryAt(req.Now, false))
	}

	chains := services.NewDeviceChainService(r.opts.DB).WithContext(ctx)
	chain, key, err := chains.FindByKeyID(body.GetReissueKeyId(), req.Now)
	var stale *services.StaleReissueKeyError
	switch {
	case errors.As(err, &stale):
		return r.usedKey(ctx, cache, req, app, version, stale, aad, &body)
	case errors.Is(err, services.ErrReissueKeyUnknown), errors.Is(err, services.ErrChainGone):
		// Revoked, expired, disconnected, or never issued: the terminal authenticates again.
		return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
	case err != nil:
		return internalError("session rebuild could not find its chain", err)
	}
	if chain.AppID != app.AppID {
		return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
	}
	if !holdsKey(key, aad, &body, req, app, version) {
		return reject(termv1.Status_STATUS_VERIFY_FAILED)
	}

	claimKey := reissueClaimPrefix + body.GetReissueKeyId()
	claimToken := kit.NewLockToken()
	claimed, err := cache.SetNX(ctx, claimKey, claimToken, bootClaimTTL)
	if err != nil || !claimed {
		// The same key is being turned over right now; a resend is answered once that ends.
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, r.admission.retryAt(req.Now, false))
	}
	defer kit.ReleaseLock(context.WithoutCancel(ctx), cache, claimKey, claimToken)

	release, ok = r.admission.enterLookup(app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, r.admission.retryAt(req.Now, false))
	}
	defer release()
	identity, err := services.NewIdentityService(r.opts.DB).WithContext(ctx).Get(app.AppID, chain.EndUserID)
	if errors.Is(err, services.ErrEndUserNotFound) {
		return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
	}
	if err != nil {
		return internalError("session rebuild could not load the identity", err)
	}
	var deviceFP string
	// Non-hardware-key chains are bound to the machine that opened them; verify device_id when
	// supplied so a copied chain file cannot silently rebuild from another device.
	if identity.EndUser.Mode != models.EndUserModeHardKey {
		var device models.Device
		err := r.db().WithContext(ctx).Where("device_id = ?", chain.DeviceID).Take(&device).Error
		switch {
		case err == nil:
			deviceFP = device.FingerprintHash
		case errors.Is(err, gorm.ErrRecordNotFound):
			if body.GetDeviceId() != "" {
				return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
			}
		default:
			return internalError("session rebuild could not read the device", err)
		}
		if reported := body.GetDeviceId(); reported != "" {
			fp, err := kit.DeviceFingerprint(reported)
			if err != nil || subtle.ConstantTimeCompare([]byte(fp), []byte(deviceFP)) != 1 {
				return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
			}
		}
	}
	if identity.Entitlement.TrialGrant {
		releaseTrial, ok := r.admission.enterTrial(app.AppID)
		if !ok {
			return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, r.admission.retryAt(req.Now, true))
		}
		defer releaseTrial()
	}
	hold, err := services.NewEnforcementService(r.opts.DB).WithContext(ctx).ActiveHold(app.AppID, chain.EndUserID)
	if err != nil {
		return internalError("session rebuild could not read holds", err)
	}
	if hold != nil {
		return reject(termv1.Status_STATUS_MANUAL_HOLD_FROZEN)
	}
	drop, err := services.NewRiskService(r.opts.DB).WithContext(ctx).RunningDrop(app.AppID, chain.EndUserID, req.Now)
	if err != nil {
		return internalError("session rebuild could not read risk enforcement", err)
	}
	if drop != nil {
		return retryAt(termv1.Status_STATUS_RISK_DROPPED, *drop.ExpiresAt)
	}
	keys, err := services.OpenVersionKeys(version)
	if err != nil {
		return internalError("session rebuild could not open a version key", err, zap.String("version_id", version.VersionID))
	}
	rights, err := services.NewLinePolicyService(r.opts.DB).TerminalRightsFor(app, identity, req.Now)
	if err != nil {
		return internalError("session rebuild could not work out the rights", err)
	}
	rb := &rebuild{ctx: ctx, cache: cache, req: req, body: &body, app: app, version: version, keys: keys, chain: chain, key: key, identity: identity, rights: rights, deviceFingerprint: deviceFP}
	if identity.Credential.OrganizationID != nil {
		return r.seated(rb)
	}

	// The chain keeps its ID, device and end when its key turns over, so store the new session
	// first; if shared storage is down, the terminal keeps its current key and can retry cleanly.
	session, err := newSession(app, version, chain.EndUserID, *chain, req.Source, req.Now)
	if err != nil {
		return internalError("session rebuild could not make session keys", err)
	}
	session.Hint = pendingHint(ctx, r.opts.DB, app.AppID, chain.EndUserID)
	session.Throttled = throttled(ctx, r.opts.DB, app.AppID, chain.EndUserID, req.Now)
	session.RightsDigest = RightsDigest(Snapshot(rights))
	// Creating the session replaces the one this chain had.
	if _, err := r.store().Create(session, sessionQuota(app, rights), req.Now); err != nil {
		if errors.Is(err, kit.ErrSharedUnavailable) {
			return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, req.Now.Add(sharedRetry))
		}
		return internalError("session rebuild could not store the session", err)
	}
	issued, err := chains.RotateChain(chain.ChainID, chain.Generation, req.Now)
	if err != nil {
		r.store().EndOne(session.SessionID, termsession.EndInvalidated, req.Now)
		if errors.Is(err, services.ErrChainMoved) || errors.Is(err, services.ErrChainGone) {
			return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
		}
		return internalError("session rebuild could not turn the key over", err)
	}
	return r.answer(rb, session, issued)
}

// rebuild is one session rebuild that passed the checks every identity goes through.
type rebuild struct {
	ctx               context.Context
	cache             Cache
	req               *termserver.BootRequest
	body              *termv1.ReissueReq
	app               *models.App
	version           *models.Version
	keys              *termkeys.VersionKeys
	chain             *models.ReissueCredential
	key               []byte
	identity          *services.Identity
	rights            *services.TerminalRights
	deviceFingerprint string
}

// seated rebuilds the session of an enterprise machine. The seat gate runs before the key turns
// over, so a machine turned away keeps its key and can try again: the organization must be
// enabled, the chain (or, per-user, the person) on its list, and a seat free, which the session
// takes as it is stored.
func (r reissue) seated(rb *rebuild) termserver.Outcome {
	now := rb.req.Now
	orgs := services.NewOrganizationService(r.opts.DB).WithContext(rb.ctx)
	org, err := orgs.ForCredential(rb.app.AppID, &rb.identity.Credential)
	// An organization that is gone has no trail to write to.
	if errors.Is(err, services.ErrOrganizationNotFound) {
		return reject(termv1.Status_STATUS_SEAT_UNASSIGNED)
	}
	if err != nil {
		return internalError("session rebuild could not read the organization", err)
	}
	record := func(outcome string) {
		if err := orgs.RecordGate(org, rb.chain.ChainID, outcome, now); err != nil && kit.Logger != nil {
			kit.Logger.Warn("session rebuild could not record the seat gate", zap.String("organization_id", org.OrganizationID), zap.Error(err))
		}
	}
	if !org.ActiveAt(now) {
		record(models.SeatUnassigned)
		return reject(termv1.Status_STATUS_SEAT_UNASSIGNED)
	}
	listed, err := orgs.Admits(org, rb.chain.EndUserID, rb.chain.ChainID)
	if err != nil {
		return internalError("session rebuild could not read the seat list", err)
	}
	if !listed {
		record(models.SeatUnassigned)
		return reject(termv1.Status_STATUS_SEAT_UNASSIGNED)
	}
	// The chain keeps its ID, device and end when its key turns over, so the session can be made
	// and seated first.
	session, err := newSession(rb.app, rb.version, rb.chain.EndUserID, *rb.chain, rb.req.Source, now)
	if err != nil {
		return internalError("session rebuild could not make session keys", err)
	}
	session.Hint = pendingHint(rb.ctx, r.opts.DB, rb.app.AppID, rb.chain.EndUserID)
	session.Throttled = throttled(rb.ctx, r.opts.DB, rb.app.AppID, rb.chain.EndUserID, now)
	session.RightsDigest = RightsDigest(Snapshot(rb.rights))
	session.OrganizationID = org.OrganizationID
	if services.PerUser(org) {
		session.SeatKey = rb.chain.EndUserID
	}
	_, err = r.store().CreateSeated(session, org.SeatCap, now)
	if errors.Is(err, termsession.ErrSeatPoolFull) {
		record(models.SeatPoolFull)
		return retryAt(termv1.Status_STATUS_SEAT_POOL_FULL, now.Add(seatRetry))
	}
	if errors.Is(err, kit.ErrSharedUnavailable) {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, now.Add(sharedRetry))
	}
	if err != nil {
		return internalError("session rebuild could not store the session", err)
	}
	issued, err := services.NewDeviceChainService(r.opts.DB).WithContext(rb.ctx).RotateChain(rb.chain.ChainID, rb.chain.Generation, now)
	if err != nil {
		r.store().EndOne(session.SessionID, termsession.EndInvalidated, now)
		if errors.Is(err, services.ErrChainMoved) || errors.Is(err, services.ErrChainGone) {
			return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
		}
		return internalError("session rebuild could not turn the key over", err)
	}
	record(models.SeatGranted)
	return r.answer(rb, session, issued)
}

// answer seals the new chain material under the old key, signs it, and keeps it for resends.
func (r reissue) answer(rb *rebuild, session termsession.Session, issued *services.IssuedChain) termserver.Outcome {
	signedHeader := responseHeader(rb.req, rb.req.Now)
	plain, err := envelopePlain(rb.keys, rb.app, session, issued, rb.rights, rb.identity, rb.req.Now)
	if err != nil {
		return internalError("session rebuild could not build its envelope", err)
	}
	// The new chain material is sealed under the old key, never under the new session keys.
	envelope, err := termcrypto.SealReissueEnvelope(rb.key, signedHeader, plain)
	if err != nil {
		return internalError("session rebuild could not seal its envelope", err)
	}
	payload, err := signedResponse(rb.keys, signedHeader, envelope, ReleaseFor(rb.ctx, r.opts.DB, rb.version))
	if err != nil {
		return internalError("session rebuild could not sign its response", err)
	}
	r.remember(rb.ctx, rb.cache, rb.body.GetReissueKeyId(), rb.deviceFingerprint, rb.req, payload)
	if err := services.RecordTerminalPresence(rb.ctx, r.opts.DB, rb.app.AppID, rb.chain.EndUserID, rb.req.Now); err != nil && kit.Logger != nil {
		kit.Logger.Warn("session rebuild could not record presence", zap.Error(err))
	}
	if err := services.QueueSessionOpened(rb.ctx, r.opts.DB, rb.app.AppID, rb.chain.EndUserID, issued.Chain.DeviceID, rb.req.Now); err != nil && kit.Logger != nil {
		kit.Logger.Warn("session rebuild could not queue its event", zap.Error(err))
	}
	services.NewRiskService(r.opts.DB).ObserveAuth(rb.ctx, services.AuthObservation{
		AppID: rb.app.AppID, EndUserID: rb.chain.EndUserID, DeviceID: issued.Chain.DeviceID, Source: rb.req.Source,
		Enterprise: rb.identity.Credential.OrganizationID != nil, Now: rb.req.Now,
	})
	return termserver.Outcome{Result: payload}
}

// holdsKey reports whether the frame's sealed nonce opens under key and matches the header
// nonce, which proves the sender holds the key for this very frame. Accepted legacy zero-IV
// requests increment the sunset counter and emit a warning without logging secret material.
func holdsKey(key, aad []byte, body *termv1.ReissueReq, req *termserver.BootRequest, app *models.App, version *models.Version) bool {
	opened, legacy, err := termcrypto.OpenReissueNonceWithMode(key, aad, body.GetNonceCipher(), config.GetTerminalAllowLegacyZeroIVReissue())
	if err != nil || !bytes.Equal(opened, req.Request.Header.Nonce[:]) {
		return false
	}
	if legacy {
		hits := legacyZeroIVReissueHits.Add(1)
		if kit.Logger != nil {
			kit.Logger.Warn("legacy zero-IV reissue request accepted",
				zap.String("app_id", app.AppID),
				zap.String("version_id", version.VersionID),
				zap.Uint64("legacy_hits", hits))
		}
	}
	return true
}

// remember keeps the answer for at least the configured replay window and twice the request
// timestamp window, so an exact duplicate frame still within the timestamp window never triggers
// chain revocation.
func (r reissue) remember(ctx context.Context, cache Cache, keyID, deviceFP string, req *termserver.BootRequest, payload []byte) {
	nonce := req.Request.Header.Nonce
	answer, err := json.Marshal(reissueAnswer{
		Nonce:             hex.EncodeToString(nonce[:]),
		SrvTime:           req.Now.UnixMilli(),
		Payload:           payload,
		DeviceFingerprint: deviceFP,
	})
	if err == nil {
		ttl := max(config.GetTerminalReissueReplayWindow(), 2*config.GetTerminalTimeWindow())
		err = cache.Set(ctx, reissueAnswerPrefix+keyID, string(answer), ttl)
	}
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("session rebuild could not keep its answer for resends", zap.Error(err))
	}
}

// usedKey answers a frame holding a key its chain already turned over. Holding it has to be
// proven first: a key ID is no secret, and naming one must never end someone else's chain.
func (r reissue) usedKey(ctx context.Context, cache Cache, req *termserver.BootRequest, app *models.App, version *models.Version, stale *services.StaleReissueKeyError, aad []byte, body *termv1.ReissueReq) termserver.Outcome {
	if !holdsKey(stale.Key, aad, body, req, app, version) {
		return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
	}
	var stored string
	err := cache.Get(ctx, reissueAnswerPrefix+body.GetReissueKeyId(), &stored)
	switch {
	case err == nil:
		var answer reissueAnswer
		nonce := req.Request.Header.Nonce
		if json.Unmarshal([]byte(stored), &answer) != nil {
			return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
		}
		if answer.Nonce == hex.EncodeToString(nonce[:]) {
			if reported := body.GetDeviceId(); reported != "" && answer.DeviceFingerprint != "" {
				fp, fpErr := kit.DeviceFingerprint(reported)
				if fpErr != nil || subtle.ConstantTimeCompare([]byte(fp), []byte(answer.DeviceFingerprint)) != 1 {
					return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
				}
			}
			return termserver.Outcome{Result: answer.Payload, SrvTime: time.UnixMilli(answer.SrvTime)}
		}
		// Another frame with a key used moments ago: inside the replay window that is no proof of
		// theft, but past the replay window (while the answer is still retained for exact-frame
		// deduplication across the timestamp window) a fresh nonce proves the old key was copied.
		if req.Now.Sub(time.UnixMilli(answer.SrvTime)) <= config.GetTerminalReissueReplayWindow() {
			return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
		}
	case !kit.IsCacheMiss(err):
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, r.admission.retryAt(req.Now, false))
	}
	// Past the window a turned-over key came back and its holder proved it: it was copied. The
	// chain ends, and so does the session built on it; both sides authenticate again.
	if err := services.NewDeviceChainService(r.opts.DB).WithContext(ctx).RevokeChain(stale.ChainID, req.Now); err != nil {
		return internalError("session rebuild could not revoke a copied chain", err)
	}
	r.store().End(termsession.Match{ChainID: stale.ChainID}, termsession.EndInvalidated, req.Now)
	if kit.Logger != nil {
		kit.Logger.Warn("reissue key reused outside the replay window; chain revoked",
			zap.String("chain_id", stale.ChainID), zap.Int64("generation", stale.Generation), zap.String("source", req.Source))
	}
	return reject(termv1.Status_STATUS_REISSUE_KEY_INVALID)
}
