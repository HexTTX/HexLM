package termops

import (
	"errors"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termserver"
)

// maxAttestHostNonceBytes caps the host challenge echoed into an EntitlementLease so an attacker
// cannot inflate signed payloads.
const maxAttestHostNonceBytes = 64

// attest issues a fresh server-signed EntitlementLease for the live session, optionally binding a
// host-supplied challenge nonce. Attestation is a core entitlement check, so the cloud switch does
// not pause it.
func (d *Dispatcher) attest(c *call) termserver.Outcome {
	hostNonce := c.plain.GetAttest().GetHostNonce()
	if len(hostNonce) > maxAttestHostNonceBytes {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	app, err := services.LoadTerminalApp(d.opts.DB, c.req.Session.AppID)
	if errors.Is(err, services.ErrTerminalLineUnknown) {
		return reject(termv1.Status_STATUS_TENANT_GATE_CLOSED)
	}
	if err != nil {
		return internalError("daily action could not load the line", err)
	}
	rights, err := services.NewLinePolicyService(d.opts.DB).TerminalRightsFor(app, identity, c.req.Now)
	if err != nil {
		return internalError("daily action could not work out the rights", err)
	}
	c.snapshot = termauth.Snapshot(rights)

	version, err := services.NewVersionService(d.opts.DB).WithContext(c.ctx).GetVersion(c.req.Session.VersionID)
	if errors.Is(err, services.ErrVersionNotFound) || (err == nil && (version.AppID != app.AppID || version.Status != models.VersionStatusActive)) {
		return reject(termv1.Status_STATUS_VERSION_REVOKED)
	}
	if err != nil {
		return internalError("daily action could not load the session's version", err)
	}
	keys, err := services.OpenVersionKeys(version)
	if err != nil {
		return internalError("daily action could not open the session's version key", err)
	}
	lease, leaseSig, err := termauth.SignLeaseFor(
		keys.Sign, app.AppID, version.VersionID, c.req.Session.EndUserID, c.req.Session.SessionID,
		hostNonce, rights, c.req.Now, config.GetTerminalSessionTTL(),
	)
	if err != nil {
		return internalError("daily action could not sign an entitlement lease", err)
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_Attest{Attest: &termv1.AttestResp{
		Lease:    lease,
		LeaseSig: leaseSig,
	}}})
}
