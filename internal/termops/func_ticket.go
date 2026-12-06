package termops

import (
	"errors"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/internal/funcsts"
	"hexlm/internal/services"
	"hexlm/internal/termserver"
)

// funcRetry is how long a client waits before asking again when the vendor's STS is down.
const funcRetry = 30 * time.Second

// funcTicket hands out a temporary credential for one cloud function of the line (FuncTicket).
// The cloud switch pauses it like the other primitives; an unknown function answers 50, a lock the
// identity does not hold 53, a line without an account or a vendor refusal 51, and an STS that
// cannot be reached 65 with a time to retry.
func (d *Dispatcher) funcTicket(c *call) termserver.Outcome {
	app, rights, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	ticket, err := services.NewFuncService(d.opts.DB).WithContext(c.ctx).
		Ticket(c.ctx, app.AppID, c.plain.GetFuncTicket().GetFunctionId(), featuresFrom(rights), c.req.Now)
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
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_FuncTicket{FuncTicket: &termv1.FuncTicketResp{
		Provider: ticket.Provider, Endpoint: ticket.Endpoint, Region: ticket.Region, FunctionName: ticket.FunctionName,
		Credential: map[string]string{
			"AccessKeyId": ticket.Credential.AccessKeyID, "AccessKeySecret": ticket.Credential.AccessKeySecret,
			"SecurityToken": ticket.Credential.SecurityToken,
		},
		ExpiresAt: termserver.UnixMilli(ticket.Credential.Expiration),
	}}})
}
