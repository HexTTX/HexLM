package termops

import (
	"errors"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termserver"

	"google.golang.org/protobuf/proto"
)

// identity loads the identity of the session. One that is gone ends the session's use: the
// terminal rebuilds and is refused there.
func (d *Dispatcher) identity(c *call) (*services.Identity, *termserver.Outcome) {
	identity, err := services.NewIdentityService(d.opts.DB).WithContext(c.ctx).Get(c.req.Session.AppID, c.req.Session.EndUserID)
	if errors.Is(err, services.ErrEndUserNotFound) {
		refused := reject(termv1.Status_STATUS_SESSION_EXPIRED)
		return nil, &refused
	}
	if err != nil {
		refused := internalError("daily action could not load the identity", err)
		return nil, &refused
	}
	return identity, nil
}

// rights works out the snapshot of what the identity holds now and keeps it on the call, so the
// response reuses it.
func (d *Dispatcher) rights(c *call, identity *services.Identity) (*termv1.RightsSnapshot, error) {
	app, err := services.LoadTerminalApp(d.opts.DB, c.req.Session.AppID)
	if err != nil {
		return nil, err
	}
	rights, err := services.NewLinePolicyService(d.opts.DB).TerminalRightsFor(app, identity, c.req.Now)
	if err != nil {
		return nil, err
	}
	c.snapshot = termauth.Snapshot(rights)
	return c.snapshot, nil
}

func result(message *termv1.DailyResult) termserver.Outcome {
	out, err := proto.Marshal(message)
	if err != nil {
		return internalError("daily action could not encode its result", err)
	}
	return termserver.Outcome{Result: out}
}

// cardRefused reports the errors that mean a card cannot be redeemed here. They all answer 42,
// so the answer does not tell an unknown card from a redeemed, revoked or expired one, and a
// card that does not apply to this identity is left unspent for someone it does apply to. A
// rebind card is not redeemed at all: it is handed in with a sign-in on a new device.
func cardRefused(err error) bool {
	for _, target := range []error{
		services.ErrRedeemCodeNotFound, services.ErrRedeemCodeRedeemed, services.ErrRedeemCodeRevoked,
		services.ErrRedeemCodeExpired, services.ErrFreezeNotApplicable, services.ErrItemCodeNotRedeemable,
		services.ErrFeatAlreadyOwned, services.ErrFeatCodesFull, services.ErrEditionNotApplicable,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

// redeem spends a card on the identity of the session and answers with what it now holds.
func (d *Dispatcher) redeem(c *call) termserver.Outcome {
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	// An enterprise identity's time is its organization's; a card would add time nobody reads.
	if identity.Credential.OrganizationID != nil {
		return reject(termv1.Status_STATUS_SHARED_CRED_LOCKED)
	}
	redeemed, err := services.NewPurchaseRedeemCodeService(d.opts.DB).WithContext(c.ctx).Redeem(services.RedeemInput{
		AppID: c.req.Session.AppID, Code: c.plain.GetRedeem().GetCardCode(), EndUserID: c.req.Session.EndUserID, Now: c.req.Now,
	})
	if cardRefused(err) {
		return reject(termv1.Status_STATUS_REDEEM_INVALID)
	}
	if err != nil {
		return internalError("daily action could not redeem a card", err)
	}
	identity.Entitlement = redeemed.Entitlement
	snapshot, err := d.rights(c, identity)
	if err != nil {
		return internalError("daily action could not work out the rights", err)
	}
	return result(&termv1.DailyResult{RightsSnapshot: snapshot})
}

// coinSpend takes coins off in one conditional write: all of the amount or nothing, never below
// zero, and at most once per OpID even across a restart, since the spend row is unique by it.
func (d *Dispatcher) coinSpend(c *call) termserver.Outcome {
	amount := c.plain.GetCoinSpend().GetAmount()
	if amount <= 0 {
		// A negative amount through "enough balance" arithmetic would top the balance up.
		return reject(termv1.Status_STATUS_AMOUNT_INVALID)
	}
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	spent, err := services.NewEntitlementService(d.opts.DB).WithContext(c.ctx).DeductCoins(services.CoinDeductInput{
		AppID: c.req.Session.AppID, EndUserID: c.req.Session.EndUserID, OpID: c.plain.GetOpId(), Amount: amount, Now: c.req.Now,
	})
	switch {
	case errors.Is(err, services.ErrCoinSpendOpIDConflict):
		return reject(termv1.Status_STATUS_OP_ID_CONFLICT)
	case errors.Is(err, services.ErrInsufficientCoins):
		return reject(termv1.Status_STATUS_COIN_NOT_ENOUGH)
	case errors.Is(err, services.ErrCoinAmountInvalid):
		return reject(termv1.Status_STATUS_AMOUNT_INVALID)
	case errors.Is(err, services.ErrOpIDInvalid):
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	case err != nil:
		return internalError("daily action could not spend coins", err)
	}
	identity.Entitlement.CoinBalance = spent.Balance
	snapshot, err := d.rights(c, identity)
	if err != nil {
		return internalError("daily action could not work out the rights", err)
	}
	return result(&termv1.DailyResult{
		RightsSnapshot: snapshot,
		Body:           &termv1.DailyResult_CoinSpend{CoinSpend: &termv1.CoinSpendResp{CoinBalance: spent.Balance}},
	})
}

// changePass sets a new password after the old one is proven. It changes the password only:
// bindings stay, and sessions already running are not ended.
func (d *Dispatcher) changePass(c *call) termserver.Outcome {
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	if identity.Credential.OrganizationID != nil {
		// A shared enterprise password belongs to every machine on the seat list; only the owner
		// or the organization's admin resets it. A per-user member's account is their own.
		org, err := services.NewOrganizationService(d.opts.DB).WithContext(c.ctx).ForCredential(c.req.Session.AppID, &identity.Credential)
		if err != nil && !errors.Is(err, services.ErrOrganizationNotFound) {
			return internalError("daily action could not read the organization", err)
		}
		if !services.PerUser(org) {
			return reject(termv1.Status_STATUS_SHARED_CRED_LOCKED)
		}
	}
	if d.opts.Passwords == nil {
		return internalError("daily action has no password check", errors.New("no password checker configured"))
	}
	request := c.plain.GetChangePass()
	if checked := d.opts.Passwords.CheckPassword(c.ctx, identity, request.GetOldPass(), c.req.Source, c.req.Now); checked.Status != termv1.Status_STATUS_SUCCESS {
		return checked
	}
	if kit.ValidateAccountPassword(request.GetNewPass()) != nil {
		return reject(termv1.Status_STATUS_PASSWORD_REJECTED)
	}
	err := services.NewIdentityService(d.opts.DB).WithContext(c.ctx).ResetPassword(c.req.Session.AppID, c.req.Session.EndUserID, request.GetNewPass(), c.req.Now)
	if errors.Is(err, services.ErrPasswordNotApplicable) {
		return reject(termv1.Status_STATUS_AUTH_FAILED)
	}
	if err != nil {
		return internalError("daily action could not change a password", err)
	}
	return result(&termv1.DailyResult{})
}

// promoOptOut turns marketing messages off or back on for the identity of the session.
func (d *Dispatcher) promoOptOut(c *call) termserver.Outcome {
	optOut := c.plain.GetPromoOptOut().GetOptOut()
	err := services.NewIdentityService(d.opts.DB).WithContext(c.ctx).SetPromoOptOut(c.req.Session.AppID, c.req.Session.EndUserID, optOut)
	if errors.Is(err, services.ErrEndUserNotFound) {
		return reject(termv1.Status_STATUS_SESSION_EXPIRED)
	}
	if err != nil {
		return internalError("daily action could not set the marketing switch", err)
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_PromoOptOut{PromoOptOut: &termv1.PromoOptOutResp{PromoOptOut: optOut}}})
}

// unfreeze ends the running freeze early and takes the unused frozen time back off the expiry.
// With nothing frozen it changes nothing and answers zero, so a tap just as the freeze ends is no
// error either; the snapshot then rides along only when it changed, as on any response.
func (d *Dispatcher) unfreeze(c *call) termserver.Outcome {
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	updated, unused, err := services.NewEntitlementService(d.opts.DB).WithContext(c.ctx).Unfreeze(c.req.Session.AppID, c.req.Session.EndUserID, c.req.Now)
	switch {
	case errors.Is(err, services.ErrNotFrozen):
		// Nothing changed, so the snapshot is left to the response, which compares it with the one
		// the terminal holds; working it out here saves loading the identity again there.
		if _, err := d.rights(c, identity); err != nil {
			return internalError("daily action could not work out the rights", err)
		}
		return result(&termv1.DailyResult{Body: &termv1.DailyResult_Unfreeze{Unfreeze: &termv1.UnfreezeResp{}}})
	case err != nil:
		return internalError("daily action could not end a freeze", err)
	}
	identity.Entitlement = *updated
	snapshot, err := d.rights(c, identity)
	if err != nil {
		return internalError("daily action could not work out the rights", err)
	}
	return result(&termv1.DailyResult{
		RightsSnapshot: snapshot,
		Body:           &termv1.DailyResult_Unfreeze{Unfreeze: &termv1.UnfreezeResp{UnusedMs: uint64(unused.Milliseconds())}}, // #nosec G115 -- a freeze never runs backwards
	})
}
