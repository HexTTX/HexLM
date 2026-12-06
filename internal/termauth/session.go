package termauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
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

	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

// seatRetry is how far ahead SeatPoolFull sets its retry time.
const seatRetry = 30 * time.Second

// sharedRetry is how long a terminal waits when sessions cannot be stored because shared state is
// down.
const sharedRetry = 5 * time.Second

// newSession makes a session on a device chain with fresh keys. The chain's end is the session's
// hard end: first authentication sets it and a rebuild on the same chain inherits it, so past it
// the terminal must prove itself again.
func newSession(app *models.App, version *models.Version, endUserID string, chain models.ReissueCredential, source string, now time.Time) (termsession.Session, error) {
	sessionKey, signKey := make([]byte, termcrypto.SecretSize), make([]byte, termcrypto.SecretSize)
	if _, err := rand.Read(sessionKey); err != nil {
		return termsession.Session{}, err
	}
	if _, err := rand.Read(signKey); err != nil {
		return termsession.Session{}, err
	}
	hard := chain.ExpiresAt
	expires := now.Add(services.JitteredTTL(config.GetTerminalSessionTTL()))
	if expires.After(hard) {
		expires = hard
	}
	rate := 0
	if app.RateLimitRate != nil {
		rate = *app.RateLimitRate
	}
	return termsession.Session{
		SessionID: uuid.NewString(), AppID: app.AppID, EndUserID: endUserID,
		VersionID: version.VersionID, ChainID: chain.ChainID, DeviceID: chain.DeviceID, DeviceInfo: chain.DeviceLabel,
		SessionKey: sessionKey, SignKey: signKey, IP: source,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: expires, HardExpiresAt: hard, RateLimit: rate,
	}, nil
}

// pendingHint reports whether the identity has messages waiting, for the hint a new session starts
// with. A failed read starts it off: the hint only invites a fetch, and the terminal fetches once
// after signing in anyway.
func pendingHint(ctx context.Context, db *gorm.DB, appID, endUserID string) bool {
	pending, err := services.NewPushService(db).WithContext(ctx).HasPending(appID, endUserID)
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("new session could not read pending messages", zap.Error(err))
	}
	return pending
}

// throttled reports whether a Throttle enforcement runs on the identity, for the flag a new session
// starts with. A failed read starts it off: the session then keeps its full rate, as it would
// have before the throttle, and the next enforcement change sets the flag again.
func throttled(ctx context.Context, db *gorm.DB, appID, endUserID string, now time.Time) bool {
	on, err := services.NewRiskService(db).WithContext(ctx).Throttled(appID, endUserID, now)
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("new session could not read the throttle", zap.Error(err))
	}
	return on
}

// sessionQuota is how many sessions the identity may hold at once, or 0 for no cap.
func sessionQuota(app *models.App, rights *services.TerminalRights) int {
	if app.SessionQuota == nil {
		return 0
	}
	return *app.SessionQuota + rights.SessionBonus
}

// responseHeader returns the signed part of a bootstrap response header answering req at now;
// the pipeline writes the same header in front of the payload.
func responseHeader(req *termserver.BootRequest, now time.Time) []byte {
	header := termwire.ResponseHeader{NonceEcho: req.Request.Header.Nonce, SrvTime: termserver.UnixMilli(now)}
	return header.SignedBytes()
}

// minLeaseTTL keeps leases valid across transient jitter even when SessionTTL is configured lower.
const minLeaseTTL = 5 * time.Minute

func wireID(stored string) string {
	return strings.ReplaceAll(stored, "-", "")
}

// SignLeaseFor marshals and signs a short-lived EntitlementLease under the version signing key.
// The lease expires at max(sessionTTL, 5m) from now, clamped to rights.ExpiresAt for time-billed
// or enterprise identities so a lease never outlives the underlying entitlement.
func SignLeaseFor(versionPriv ed25519.PrivateKey, softwareID, versionID, endUserID, sessionID string, hostNonce []byte, rights *services.TerminalRights, now time.Time, sessionTTL time.Duration) ([]byte, []byte, error) {
	leaseTTL := max(sessionTTL, minLeaseTTL)
	exp := now.Add(leaseTTL)
	var snapshot *termv1.RightsSnapshot
	if rights != nil {
		snapshot = Snapshot(rights)
		if (!rights.Personal || rights.TimeBilled) && rights.ExpiresAt != nil && rights.ExpiresAt.Before(exp) {
			exp = *rights.ExpiresAt
			if exp.Before(now) {
				exp = now
			}
		}
	}
	leaseBytes, err := proto.Marshal(&termv1.EntitlementLease{
		SoftwareId:  wireID(softwareID),
		VersionId:   wireID(versionID),
		EndUserId:   endUserID,
		SessionId:   sessionID,
		HostNonce:   hostNonce,
		IssuedAtMs:  termserver.UnixMilli(now),
		ExpiresAtMs: termserver.UnixMilli(exp),
		Rights:      snapshot,
	})
	if err != nil {
		return nil, nil, err
	}
	return leaseBytes, termcrypto.SignLease(versionPriv, leaseBytes), nil
}

// SignGraceGrantFor marshals and signs an offline GraceGrant for a personal hardware-key chain.
// Returns nil slices without error when graceMs is zero.
func SignGraceGrantFor(versionPriv ed25519.PrivateKey, softwareID, versionID, chainID, dogID string, now time.Time, graceMs uint64, rights *services.TerminalRights) ([]byte, []byte, error) {
	if graceMs == 0 {
		return nil, nil, nil
	}
	var snapshot *termv1.RightsSnapshot
	if rights != nil {
		snapshot = Snapshot(rights)
	}
	grantBytes, err := proto.Marshal(&termv1.GraceGrant{
		SoftwareId:    wireID(softwareID),
		VersionId:     wireID(versionID),
		ChainId:       chainID,
		DogId:         dogID,
		AnchorMs:      termserver.UnixMilli(now),
		GraceWindowMs: graceMs,
		Rights:        snapshot,
	})
	if err != nil {
		return nil, nil, err
	}
	return grantBytes, termcrypto.SignGraceGrant(versionPriv, grantBytes), nil
}

// envelopePlain is the session material both bootstrap responses seal.
func envelopePlain(keys *termkeys.VersionKeys, app *models.App, session termsession.Session, issued *services.IssuedChain, rights *services.TerminalRights, identity *services.Identity, now time.Time) ([]byte, error) {
	sessionTTL := config.GetTerminalSessionTTL()
	lease, leaseSig, err := SignLeaseFor(keys.Sign, app.AppID, session.VersionID, session.EndUserID, session.SessionID, nil, rights, now, sessionTTL)
	if err != nil {
		return nil, err
	}
	graceMs := graceWindowMs(app, identity)
	var graceGrant, graceGrantSig []byte
	if graceMs > 0 && identity.Credential.DogID != nil && *identity.Credential.DogID != "" {
		graceGrant, graceGrantSig, err = SignGraceGrantFor(keys.Sign, app.AppID, session.VersionID, session.ChainID, *identity.Credential.DogID, now, graceMs, rights)
		if err != nil {
			return nil, err
		}
	}
	return proto.Marshal(&termv1.KeyEnvelopePlain{
		SignKey: session.SignKey, SessionKey: session.SessionKey, SessionId: session.SessionID,
		NewReissueKeyId: issued.Chain.ReissueKeyID, NewReissueKey: issued.ReissueKey,
		RightsSnapshot: Snapshot(rights), PromoOptOut: identity.EndUser.PromoOptOut,
		GraceWindowMs: graceMs,
		// The terminal paces its heartbeats by these, so a changed configuration reaches terminals
		// already out there on their next bootstrap.
		HeartbeatIntervalMs: uint64(config.GetTerminalHeartbeatInterval().Milliseconds()),
		SessionTtlMs:        uint64(sessionTTL.Milliseconds()),
		Lease:               lease,
		LeaseSig:            leaseSig,
		GraceGrant:          graceGrant,
		GraceGrantSig:       graceGrantSig,
	})
}

// graceWindowMs is the offline grace the terminal is told on every successful bootstrap, so a
// smaller window reaches it without a new sign-in. Only a personal hardware key works offline: its
// credential is on the dog. Enterprise hardware dogs always get zero so offline grace cannot
// bypass online seat caps, and every other mode gets zero even on a line that serves dogs.
func graceWindowMs(app *models.App, identity *services.Identity) uint64 {
	if identity.EndUser.Mode != models.EndUserModeHardKey || identity.Credential.OrganizationID != nil || app.GraceWindowSeconds <= 0 {
		return 0
	}
	return uint64(app.GraceWindowSeconds) * 1000 // #nosec G115 -- positive, checked above
}

// signedResponse puts a sealed envelope, and the build the terminal can install when there is one,
// in the response payload and signs the header and the payload with the version key.
func signedResponse(keys *termkeys.VersionKeys, signedHeader, envelope []byte, offer *termv1.ReleaseOffer) ([]byte, error) {
	payload, err := proto.Marshal(withRelease(&termv1.FirstAuthResp{KeyEnvelope: envelope}, offer))
	if err != nil {
		return nil, err
	}
	return termkeys.SignBootResp(keys.Sign, signedHeader, payload)
}
