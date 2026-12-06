package termops

import (
	"errors"
	"strings"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/funcsts"
	"hexlm/internal/services"
	"hexlm/internal/termserver"

	"google.golang.org/protobuf/proto"
)

// funcRetry is how long a client waits before asking again when the vendor's STS is down.
const funcRetry = 30 * time.Second

// funcCallerTokenTTL bounds the lifetime of a signed per-user FuncCallerClaims token so a leaked
// invocation token cannot outlive a short call window even while the shared STS credential lasts.
const funcCallerTokenTTL = 120 * time.Second

// funcTicket hands out a temporary credential for one cloud function of the line (FuncTicket).
// The cloud switch pauses it like the other primitives; an unknown function answers 50, a lock the
// identity does not hold 53, a line without an account or a vendor refusal 51, and an STS that
// cannot be reached 65 with a time to retry.
func (d *Dispatcher) funcTicket(c *call) termserver.Outcome {
	app, rights, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	functionID := strings.TrimSpace(c.plain.GetFuncTicket().GetFunctionId())
	ticket, err := services.NewFuncService(d.opts.DB).WithContext(c.ctx).
		Ticket(c.ctx, app.AppID, functionID, featuresFrom(rights), c.req.Now)
	var vendorRefused *funcsts.RefusedError
	switch {
	case errors.Is(err, services.ErrFuncNotFound):
		return reject(termv1.Status_STATUS_RESOURCE_NOT_FOUND)
	case errors.Is(err, services.ErrCloudFeatureLocked):
		return reject(termv1.Status_STATUS_FEATURE_LOCKED)
	case errors.Is(err, services.ErrFuncAccountMissing), errors.As(err, &vendorRefused):
		return reject(termv1.Status_STATUS_FUNC_TICKET_REFUSED)
	case errors.Is(err, services.ErrFuncUnreachable):
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, c.req.Now.Add(funcRetry))
	case err != nil:
		return internalError("daily action could not hand out a function credential", err)
	}
	callerToken, callerTokenSig, err := d.signFuncCallerToken(c, app, functionID, rights, ticket.Credential.Expiration)
	if err != nil {
		return internalError("daily action could not sign a function caller token", err)
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_FuncTicket{FuncTicket: &termv1.FuncTicketResp{
		Provider: ticket.Provider, Endpoint: ticket.Endpoint, Region: ticket.Region, FunctionName: ticket.FunctionName,
		Credential: map[string]string{
			"AccessKeyId": ticket.Credential.AccessKeyID, "AccessKeySecret": ticket.Credential.AccessKeySecret,
			"SecurityToken": ticket.Credential.SecurityToken,
		},
		ExpiresAt:      termserver.UnixMilli(ticket.Credential.Expiration),
		CallerToken:    callerToken,
		CallerTokenSig: callerTokenSig,
	}}})
}

// signFuncCallerToken signs per-user caller claims with the session's version Ed25519 key.
// Synthetic sessions without a seeded version row skip signing gracefully.
func (d *Dispatcher) signFuncCallerToken(c *call, app *models.App, functionID string, rights *services.TerminalRights, credExp time.Time) ([]byte, []byte, error) {
	if c.req.Session.VersionID == "" {
		return nil, nil, nil
	}
	version, err := services.NewVersionService(d.opts.DB).WithContext(c.ctx).GetVersion(c.req.Session.VersionID)
	if errors.Is(err, services.ErrVersionNotFound) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if version.AppID != app.AppID {
		return nil, nil, nil
	}
	keys, err := services.OpenVersionKeys(version)
	if err != nil {
		return nil, nil, err
	}
	exp := c.req.Now.Add(funcCallerTokenTTL)
	if !credExp.IsZero() && credExp.Before(exp) {
		exp = credExp
	}
	if exp.Before(c.req.Now) {
		exp = c.req.Now
	}
	claimsBytes, err := proto.Marshal(&termv1.FuncCallerClaims{
		SoftwareId:  strings.ReplaceAll(app.AppID, "-", ""),
		VersionId:   strings.ReplaceAll(version.VersionID, "-", ""),
		FunctionId:  functionID,
		EndUserId:   c.req.Session.EndUserID,
		SessionId:   c.req.Session.SessionID,
		FeatCodes:   rights.FeatCodes,
		IssuedAtMs:  termserver.UnixMilli(c.req.Now),
		ExpiresAtMs: termserver.UnixMilli(exp),
	})
	if err != nil {
		return nil, nil, err
	}
	return claimsBytes, termcrypto.SignFuncCallerToken(keys.Sign, claimsBytes), nil
}
