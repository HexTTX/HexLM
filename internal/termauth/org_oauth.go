package termauth

import (
	"errors"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/oidc"
	"hexlm/internal/services"
	"hexlm/internal/termserver"
)

// orgPending answers an organization's sign-in that is not authorized yet. Besides the ticket and
// the state it carries the nonce and the PKCE challenge the client puts into the authorization
// request; the verifier stays on the ticket. The provider's own address is in the client's
// deployment, never in this answer.
func orgPending(a *attempt, ticket *oauthlogin.Ticket, source *services.OrgProviderSecret) termserver.Outcome {
	return termserver.Outcome{Status: termv1.Status_STATUS_AUTH_PENDING, Reject: &termv1.RejectPayload{
		RetryAfter: termserver.UnixMilli(a.now.Add(oauthlogin.PollInterval)),
		Issuer:     source.Provider.Kind, AppId: source.Provider.ClientID, AuthTicket: ticket.ID, State: ticket.State,
		Nonce: ticket.Nonce, CodeChallenge: oidc.ChallengeOf(ticket.Verifier), RedirectUri: services.OAuthCallbackURL(ticket.Issuer),
	}}
}

// orgOAuth serves the third-party shape for an organization's identity source. It follows the
// personal flow: a ticket for this device, 27 until the callback settles it, then the sign-in.
// The first sign-in of a person makes their identity in the organization and puts them on its
// list; the seat gate then runs as for any enterprise identity. A source that cannot be reached
// answers 31.
func (a *attempt) orgOAuth(providerID, ticketID, deviceID string) termserver.Outcome {
	a.log.LoginMethod = "org_oauth"
	release, ok := a.f.admission.enterLookup(a.app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()

	source, err := services.OrgProviderForSignIn(a.f.opts.DB, a.app.AppID, providerID)
	if errors.Is(err, services.ErrOrgProviderNotFound) {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "mode_closed")
	}
	if err != nil {
		return internalError("enterprise sign-in could not read the identity source", err)
	}
	if !source.Organization.ActiveAt(a.now) {
		reason := "org_disabled"
		if source.Organization.Active() {
			reason = "org_expired"
		}
		return a.fail(reject(termv1.Status_STATUS_SEAT_UNASSIGNED), reason)
	}
	tickets := a.f.opts.Tickets
	if ticketID == "" {
		verifier, _, nonce, err := oidc.Challenge()
		if err != nil {
			return internalError("enterprise sign-in could not make a challenge", err)
		}
		ticket, err := tickets.Issue(a.ctx, oauthlogin.Ticket{
			AppID: a.app.AppID, AppName: a.app.Name, OwnerID: a.app.UserID, Issuer: providerID,
			Purpose: oauthlogin.PurposeLogin, DeviceID: deviceID, Nonce: nonce, Verifier: verifier,
		}, a.now)
		if err != nil {
			return internalError("enterprise sign-in could not open a ticket", err)
		}
		return orgPending(a, &ticket, source)
	}
	ticket, err := tickets.Load(a.ctx, ticketID, a.now)
	if err != nil {
		return internalError("enterprise sign-in could not read its ticket", err)
	}
	if ticket == nil || ticket.AppID != a.app.AppID || ticket.Issuer != providerID ||
		ticket.Purpose != oauthlogin.PurposeLogin || ticket.DeviceID != deviceID {
		return reject(termv1.Status_STATUS_AUTH_EXPIRED)
	}
	switch ticket.Status {
	case oauthlogin.StatusPending:
		return orgPending(a, ticket, source)
	case oauthlogin.StatusFailed:
		tickets.Consume(a.ctx, ticket)
		if ticket.Reason == oauthlogin.ReasonIdpUnreachable {
			return a.fail(reject(termv1.Status_STATUS_IDP_UNREACHABLE), ticket.Reason)
		}
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), ticket.Reason)
	}
	done, claimed, err := tickets.Claim(a.ctx, ticket.ID)
	if err != nil {
		return internalError("enterprise sign-in could not claim its ticket", err)
	}
	if !claimed {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, a.now.Add(oauthlogin.PollInterval))
	}
	defer done()
	found, err := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx).MemberSignIn(services.MemberSignInInput{
		App: a.app, Org: &source.Organization, ProviderID: providerID, Subject: ticket.Subject, Name: ticket.DisplayName, Now: a.now,
	})
	if err != nil {
		return internalError("enterprise sign-in could not find or make the member", err)
	}
	a.log.UserID = found.EndUser.EndUserID
	outcome := a.issue(found, deviceID)
	if outcome.Status == termv1.Status_STATUS_SUCCESS {
		tickets.Consume(a.ctx, ticket)
	}
	return outcome
}
