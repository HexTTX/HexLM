package termops

import (
	"errors"
	"strings"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/internal/services"
	"hexlm/internal/termserver"
)

// appealSubmit files the identity's appeal against one of its enforcement records, or answers the
// one it filed already. Someone else's record answers 50 like a missing one;
// a record that cannot be appealed answers 52. The verdict shows once the result was sent.
func (d *Dispatcher) appealSubmit(c *call) termserver.Outcome {
	request := c.plain.GetAppealSubmit()
	recordID := strings.TrimSpace(request.GetRecordId())
	if recordID == "" {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	appeal, err := services.NewAppealService(d.opts.DB).WithContext(c.ctx).
		Submit(c.req.Session.AppID, c.req.Session.EndUserID, recordID, request.GetReason(), c.req.Now)
	switch {
	case errors.Is(err, services.ErrEnforcementNotFound):
		return reject(termv1.Status_STATUS_RESOURCE_NOT_FOUND)
	case errors.Is(err, services.ErrAppealNotAllowed):
		return reject(termv1.Status_STATUS_APPEAL_NOT_ALLOWED)
	case errors.Is(err, services.ErrAppealReasonInvalid):
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	case err != nil:
		return internalError("appeal could not be filed", err)
	}
	resp := &termv1.AppealSubmitResp{AppealId: appeal.DisplayCode, SubmittedAt: termserver.UnixMilli(appeal.SubmittedAt)}
	if appeal.AcceptedAt != nil {
		resp.AcceptedAt = termserver.UnixMilli(*appeal.AcceptedAt)
	}
	if appeal.RepliedAt != nil {
		resp.RepliedAt, resp.Verdict = termserver.UnixMilli(*appeal.RepliedAt), services.AppealVerdictWord(appeal.Verdict)
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_AppealSubmit{AppealSubmit: resp}})
}
