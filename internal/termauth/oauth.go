package termauth

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"
	"hexlm/internal/termserver"
)

// AuthPending answers a third-party flow whose authorization is not done yet: the ticket to poll
// with, what the client needs to build the authorization request, and when to ask again. The
// personal providers take no nonce and no PKCE, so only the state goes out with them.
func AuthPending(ticket *oauthlogin.Ticket, app *services.OAuthAppSecret, agreementURL string, now time.Time) termserver.Outcome {
	return termserver.Outcome{Status: termv1.Status_STATUS_AUTH_PENDING, Reject: &termv1.RejectPayload{
		RetryAfter: termserver.UnixMilli(now.Add(oauthlogin.PollInterval)),
		Issuer:     ticket.Issuer, AppId: app.AppID, AuthTicket: ticket.ID, State: ticket.State,
		RedirectUri: services.OAuthCallbackURL(ticket.Issuer), AgreementUrl: agreementURL,
	}}
}

// oauth serves the third-party shape. Without a ticket it opens one for this device; with one it
// answers 27 until the callback has settled it, then signs in the identity holding the key, or
// signs a new one up where scan sign-up is open. A ticket that is unknown, expired or asked for by
// another device answers 28.
func (a *attempt) oauth(identity *termv1.OAuthIdentity) termserver.Outcome {
	issuer, ticketID := strings.TrimSpace(identity.GetProviderId()), strings.TrimSpace(identity.GetAuthTicket())
	deviceID := strings.TrimSpace(identity.GetDeviceId())
	if issuer == "" || deviceID == "" {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	a.log.LoginMethod = "oauth"
	if services.IsOrgProviderID(issuer) {
		return a.orgOAuth(issuer, ticketID, deviceID)
	}
	if !slices.Contains(services.OAuthIssuers, issuer) {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "mode_closed")
	}
	a.log.LoginMethod = issuer
	release, ok := a.f.admission.enterLookup(a.app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()

	offer, policy, err := services.NewLinePolicyService(a.f.opts.DB).ScanOffer(a.app, issuer)
	if err != nil {
		return internalError("third-party sign-in could not read the line's scan platforms", err)
	}
	if offer == nil {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "mode_closed")
	}
	agreementURL := ""
	if services.ScanSignupOpen(a.app, policy) {
		agreementURL = policy.AgreementURL
	}
	tickets := a.f.opts.Tickets
	if ticketID == "" {
		ticket, err := tickets.Issue(a.ctx, oauthlogin.Ticket{
			AppID: a.app.AppID, AppName: a.app.Name, OwnerID: a.app.UserID, Issuer: issuer,
			Purpose: oauthlogin.PurposeLogin, DeviceID: deviceID,
		}, a.now)
		if err != nil {
			return internalError("third-party sign-in could not open a ticket", err)
		}
		return AuthPending(&ticket, offer, agreementURL, a.now)
	}
	ticket, err := tickets.Load(a.ctx, ticketID, a.now)
	if err != nil {
		return internalError("third-party sign-in could not read its ticket", err)
	}
	if ticket == nil || ticket.AppID != a.app.AppID || ticket.Issuer != issuer ||
		ticket.Purpose != oauthlogin.PurposeLogin || ticket.DeviceID != deviceID {
		return reject(termv1.Status_STATUS_AUTH_EXPIRED)
	}
	switch ticket.Status {
	case oauthlogin.StatusPending:
		return AuthPending(ticket, offer, agreementURL, a.now)
	case oauthlogin.StatusFailed:
		tickets.Consume(a.ctx, ticket)
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), ticket.Reason)
	}
	return a.oauthFinish(ticket, policy, deviceID, identity.GetInviteCode())
}

// oauthFinish uses an authorized ticket once. A sign-in refused for a full device quota keeps the
// ticket, so the terminal can confirm the switch and send it again without scanning again.
func (a *attempt) oauthFinish(ticket *oauthlogin.Ticket, policy models.SignupPolicy, deviceID, inviteCode string) termserver.Outcome {
	tickets := a.f.opts.Tickets
	done, claimed, err := tickets.Claim(a.ctx, ticket.ID)
	if err != nil {
		return internalError("third-party sign-in could not claim its ticket", err)
	}
	if !claimed {
		// Another poll with the same ticket is finishing it right now.
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, a.now.Add(oauthlogin.PollInterval))
	}
	defer done()

	identities := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx)
	found, err := identities.FindByOAuth(a.app.AppID, ticket.Issuer, ticket.Subject)
	switch {
	case errors.Is(err, services.ErrEndUserNotFound):
		if !services.ScanSignupOpen(a.app, policy) {
			tickets.Consume(a.ctx, ticket)
			return a.fail(reject(termv1.Status_STATUS_SIGNUP_CLOSED), "signup_closed")
		}
		a.log.LoginMethod = "signup"
		found, _, err = identities.ScanSignUp(services.ScanSignUpInput{App: a.app, Issuer: ticket.Issuer, Subject: ticket.Subject, InviteCode: inviteCode, Now: a.now})
		if errors.Is(err, services.ErrOAuthSubjectTaken) {
			// Another sign-up with the same account won the race; sign in to what it opened.
			found, err = identities.FindByOAuth(a.app.AppID, ticket.Issuer, ticket.Subject)
		}
		if err != nil {
			return internalError("third-party sign-up could not create the identity", err)
		}
	case err != nil:
		return internalError("third-party sign-in could not look a key up", err)
	}
	a.log.UserID = found.EndUser.EndUserID
	if found.Entitlement.TrialGrant {
		releaseTrial, ok := a.f.admission.enterTrial(a.app.AppID)
		if !ok {
			return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, true))
		}
		defer releaseTrial()
	}
	outcome := a.issue(found, deviceID)
	if outcome.Status == termv1.Status_STATUS_SUCCESS {
		tickets.Consume(a.ctx, ticket)
	}
	return outcome
}
