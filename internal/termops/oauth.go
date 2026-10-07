package termops

import (
	"errors"
	"slices"
	"strings"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termserver"
)

// oauthBind adds a third-party key to the identity of the session. It polls like a third-party
// sign-in: 27 until the callback settles the ticket, then the key is added. The OpID keeps only
// the final answer, since a pending answer is not settled. Hardware keys and shared enterprise
// accounts take no personal key: the dog is the license, and a shared account would stay open to
// whoever bound it after they leave.
func (d *Dispatcher) oauthBind(c *call) termserver.Outcome {
	request := c.plain.GetOauthBind()
	issuer, ticketID := strings.TrimSpace(request.GetProviderId()), strings.TrimSpace(request.GetAuthTicket())
	if issuer == "" {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	if identity.Credential.OrganizationID != nil {
		return reject(termv1.Status_STATUS_SHARED_CRED_LOCKED)
	}
	if identity.EndUser.Mode == models.EndUserModeHardKey || !slices.Contains(services.OAuthIssuers, issuer) {
		return reject(termv1.Status_STATUS_AUTH_FAILED)
	}
	app, err := services.LoadTerminalApp(d.opts.DB, c.req.Session.AppID)
	if err != nil {
		return internalError("binding could not load the line", err)
	}
	offer, _, err := services.NewLinePolicyService(d.opts.DB).ScanOffer(app, issuer)
	if err != nil {
		return internalError("binding could not read the line's scan platforms", err)
	}
	if offer == nil {
		return reject(termv1.Status_STATUS_AUTH_FAILED)
	}
	identities := services.NewIdentityService(d.opts.DB).WithContext(c.ctx)
	bindings, err := identities.OAuthBindings(c.req.Session.AppID, c.req.Session.EndUserID)
	if err != nil {
		return internalError("binding could not list the keys", err)
	}
	if slices.ContainsFunc(bindings, func(b services.OAuthBindingView) bool { return b.Issuer == issuer }) {
		return bound(true)
	}

	tickets := d.opts.Tickets
	if ticketID == "" {
		ticket, err := tickets.Issue(c.ctx, oauthlogin.Ticket{
			AppID: app.AppID, AppName: app.Name, OwnerID: app.UserID, Issuer: issuer, Purpose: oauthlogin.PurposeBind,
			SessionID: c.req.Session.SessionID, EndUserID: c.req.Session.EndUserID,
		}, c.req.Now)
		if err != nil {
			return internalError("binding could not open a ticket", err)
		}
		return termauth.AuthPending(&ticket, offer, "", c.req.Now)
	}
	ticket, err := tickets.Load(c.ctx, ticketID, c.req.Now)
	if err != nil {
		return internalError("binding could not read its ticket", err)
	}
	if ticket == nil || ticket.AppID != app.AppID || ticket.Issuer != issuer || ticket.Purpose != oauthlogin.PurposeBind ||
		ticket.SessionID != c.req.Session.SessionID || ticket.EndUserID != c.req.Session.EndUserID {
		return reject(termv1.Status_STATUS_AUTH_EXPIRED)
	}
	switch ticket.Status {
	case oauthlogin.StatusPending:
		return termauth.AuthPending(ticket, offer, "", c.req.Now)
	case oauthlogin.StatusFailed:
		tickets.Consume(c.ctx, ticket)
		return reject(termv1.Status_STATUS_AUTH_FAILED)
	}
	done, claimed, err := tickets.Claim(c.ctx, ticket.ID)
	if err != nil {
		return internalError("binding could not claim its ticket", err)
	}
	if !claimed {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, c.req.Now.Add(oauthlogin.PollInterval))
	}
	defer done()
	err = identities.BindOAuth(services.BindOAuthInput{
		App: app, EndUserID: c.req.Session.EndUserID, Issuer: issuer, Subject: ticket.Subject, Now: c.req.Now,
	})
	switch {
	case errors.Is(err, services.ErrOAuthSubjectTaken):
		tickets.Consume(c.ctx, ticket)
		return reject(termv1.Status_STATUS_SUBJECT_TAKEN)
	case errors.Is(err, services.ErrOAuthAlreadyBound):
		tickets.Consume(c.ctx, ticket)
		return bound(true)
	case err != nil:
		return internalError("binding could not add the key", err)
	}
	tickets.Consume(c.ctx, ticket)
	return bound(false)
}

func bound(already bool) termserver.Outcome {
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_OauthBind{OauthBind: &termv1.OAuthBindResp{AlreadyBound: already}}})
}

// oauthUnbind removes the key of one provider. An identity with its own password or card must
// prove it first, behind the account gate, so the way back in is known to work; an identity with
// no credential of its own may drop a key while another remains, never the last one. Sessions and
// devices stay, as after a password change. A provider with no key answers success: there is
// nothing left to remove.
func (d *Dispatcher) oauthUnbind(c *call) termserver.Outcome {
	request := c.plain.GetOauthUnbind()
	issuer := strings.TrimSpace(request.GetProviderId())
	if issuer == "" {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	identities := services.NewIdentityService(d.opts.DB).WithContext(c.ctx)
	bindings, err := identities.OAuthBindings(c.req.Session.AppID, c.req.Session.EndUserID)
	if err != nil {
		return internalError("unbinding could not list the keys", err)
	}
	if !slices.ContainsFunc(bindings, func(b services.OAuthBindingView) bool { return b.Issuer == issuer }) {
		return result(&termv1.DailyResult{})
	}
	if services.HasNativeCredential(identity.Credential) {
		if d.opts.Passwords == nil {
			return internalError("daily action has no password check", errors.New("no password checker configured"))
		}
		if checked := d.opts.Passwords.CheckNativeProof(c.ctx, identity, request.GetNativeProof(), c.req.Source, c.req.Now); checked.Status != termv1.Status_STATUS_SUCCESS {
			return checked
		}
	}
	err = identities.UnbindOAuth(c.req.Session.AppID, c.req.Session.EndUserID, issuer)
	switch {
	case errors.Is(err, services.ErrOAuthLastKey):
		return reject(termv1.Status_STATUS_LAST_KEY_LOCKED)
	case err != nil && !errors.Is(err, services.ErrOAuthBindingNotFound):
		return internalError("unbinding could not remove the key", err)
	}
	return result(&termv1.DailyResult{})
}

// oauthList lists the keys of the session's identity.
func (d *Dispatcher) oauthList(c *call) termserver.Outcome {
	bindings, err := services.NewIdentityService(d.opts.DB).WithContext(c.ctx).OAuthBindings(c.req.Session.AppID, c.req.Session.EndUserID)
	if err != nil {
		return internalError("daily action could not list the keys", err)
	}
	list := &termv1.OAuthListResp{}
	for _, binding := range bindings {
		list.Bindings = append(list.Bindings, &termv1.OAuthBindingInfo{ProviderId: binding.Issuer, BoundAt: termserver.UnixMilli(binding.BoundAt)})
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_OauthList{OauthList: list}})
}
