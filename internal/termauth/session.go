package termauth

import (
	"crypto/rand"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termcrypto"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"
	"hexlm/internal/termwire"
	termv1 "hexlm/proto/hexlm/term/v1"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
)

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
		VersionID: version.VersionID, ChainID: chain.ChainID, DeviceID: chain.DeviceID,
		SessionKey: sessionKey, SignKey: signKey, IP: source,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: expires, HardExpiresAt: hard, RateLimit: rate,
	}, nil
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

// envelopePlain is the session material both bootstrap responses seal.
func envelopePlain(session termsession.Session, issued *services.IssuedChain, rights *services.TerminalRights, identity *services.Identity) ([]byte, error) {
	return proto.Marshal(&termv1.KeyEnvelopePlain{
		SignKey: session.SignKey, SessionKey: session.SessionKey, SessionId: session.SessionID,
		NewReissueKeyId: issued.Chain.ReissueKeyID, NewReissueKey: issued.ReissueKey,
		RightsSnapshot: Snapshot(rights), PromoOptOut: identity.EndUser.PromoOptOut,
	})
}

// signedResponse puts a sealed envelope in the response payload and signs the header and the
// payload with the version key.
func signedResponse(keys *termcrypto.VersionKeys, signedHeader, envelope []byte) ([]byte, error) {
	payload, err := proto.Marshal(&termv1.FirstAuthResp{KeyEnvelope: envelope})
	if err != nil {
		return nil, err
	}
	return termcrypto.SignBootResp(keys.Sign, signedHeader, payload)
}
