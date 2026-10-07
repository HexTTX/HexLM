package termops

import (
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/internal/services"
	"hexlm/internal/termserver"
)

// inviteInfo answers the identity's "my invites": its code, made the first time it asks, how many
// signed up with it, its rewards and the reward cards it can still redeem.
func (d *Dispatcher) inviteInfo(c *call) termserver.Outcome {
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	info, err := services.NewInviteService(d.opts.DB).Info(identity, c.req.Now)
	if err != nil {
		return internalError("invites could not be read", err)
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_InviteInfo{InviteInfo: &termv1.InviteInfoResp{
		Enabled: info.Enabled, Code: info.Code, Invited: uint32(info.Invited), Rewarded: uint32(info.Rewarded),
		Skipped: uint32(info.Skipped), MonthLeft: uint32(info.MonthLeft), CardCodes: info.Cards,
	}}})
}
