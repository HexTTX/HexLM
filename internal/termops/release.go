package termops

import (
	"errors"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termserver"
)

// releaseCheck answers with the newest build the terminal can install over the one its session
// signed in with, the "check for updates" of a client and the only way a terminal that never
// restarts hears of one. It is not a cloud primitive, so the cloud switch does not pause it.
func (d *Dispatcher) releaseCheck(c *call) termserver.Outcome {
	version, err := services.NewVersionService(d.opts.DB).WithContext(c.ctx).GetVersion(c.req.Session.VersionID)
	if errors.Is(err, services.ErrVersionNotFound) {
		// Deleted while the session lived: such a version is revoked first, which ends the session.
		return result(&termv1.DailyResult{Body: &termv1.DailyResult_ReleaseCheck{ReleaseCheck: &termv1.ReleaseOffer{}}})
	}
	if err != nil {
		return internalError("daily action could not load the session's version", err)
	}
	offer := termauth.ReleaseFor(c.ctx, d.opts.DB, version)
	if offer == nil {
		offer = &termv1.ReleaseOffer{}
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_ReleaseCheck{ReleaseCheck: offer}})
}
