package termops

import (
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termserver"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
)

// msgFetch answers an idle terminal that saw the heartbeat hint. The message itself rides along
// like on any other response, so the action has nothing of its own to say.
func (d *Dispatcher) msgFetch(_ *call) termserver.Outcome {
	return result(&termv1.DailyResult{})
}

// sessionEnd answers a terminal on its way out; the pipeline ends the session once the answer is
// sealed, which hands an enterprise seat back at once instead of after the session TTL.
func (d *Dispatcher) sessionEnd(_ *call) termserver.Outcome {
	outcome := result(&termv1.DailyResult{})
	outcome.EndSession = true
	return outcome
}

// ack settles the message the request acknowledges. A failure only means the message rides
// along once more, so it is logged and the request goes on.
func (d *Dispatcher) ack(c *call) {
	msgID := c.plain.GetAckMsgId()
	if msgID == "" {
		return
	}
	err := services.NewPushService(d.opts.DB).WithContext(c.ctx).Ack(c.req.Session.AppID, c.req.Session.EndUserID, msgID, c.req.Now)
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("daily request could not settle an acknowledgement", zap.Error(err))
	}
}

// attach completes a successful result with what rides along on any response: the message that
// is due, and the rights snapshot when it is not the one the terminal holds. Either one that
// cannot be worked out is left for a later response, and the result goes out as it is.
func (d *Dispatcher) attach(c *call, outcome termserver.Outcome) termserver.Outcome {
	if outcome.Status != termv1.Status_STATUS_SUCCESS {
		return outcome
	}
	var daily termv1.DailyResult
	if err := proto.Unmarshal(outcome.Result, &daily); err != nil {
		return internalError("daily request could not reopen its result", err)
	}
	changed := d.attachMessage(c, &daily)
	// A session on its way out gets no snapshot: nothing is left to show it on.
	if !outcome.EndSession {
		var attached bool
		attached, outcome.RightsDigest = d.attachRights(c, &daily)
		changed = changed || attached
	}
	if !changed {
		return outcome
	}
	out, err := proto.Marshal(&daily)
	if err != nil {
		return internalError("daily request could not encode its result", err)
	}
	outcome.Result = out
	return outcome
}

// attachMessage puts the message that is due into the result and reports whether there was one.
func (d *Dispatcher) attachMessage(c *call, daily *termv1.DailyResult) bool {
	// Ordinary daily requests skip push_messages lookup when the session carries no pending hint;
	// explicit fetches and requests carrying an acknowledgement still query for the next message.
	if !c.req.Session.Hint && c.plain.GetAction() != termv1.Action_ACTION_MSG_FETCH && c.plain.GetAckMsgId() == "" {
		return false
	}
	message, err := services.NewPushService(d.opts.DB).WithContext(c.ctx).Next(c.req.Session.AppID, c.req.Session.EndUserID, c.req.Now)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Warn("daily request could not read pending messages", zap.Error(err))
		}
		return false
	}
	if message == nil {
		return false
	}
	daily.PendingMsg = pendingMsg(message)
	return true
}

// attachRights puts the snapshot of what the identity holds now into the result when the session's
// terminal holds another one, and reports whether it did, with the digest of the snapshot the
// result carries. Rights change out of band too (grants, orders fulfilled, time running out, the
// daily level settlement), so every response works the snapshot out again. A result that already
// carries one, from the action or replayed with it, keeps it.
func (d *Dispatcher) attachRights(c *call, daily *termv1.DailyResult) (bool, string) {
	if daily.RightsSnapshot != nil {
		return false, termauth.RightsDigest(daily.RightsSnapshot)
	}
	snapshot := c.snapshot
	if snapshot == nil {
		identity, refused := d.identity(c)
		if refused != nil {
			return false, ""
		}
		var err error
		if snapshot, err = d.rights(c, identity); err != nil {
			if kit.Logger != nil {
				kit.Logger.Warn("daily request could not work out the rights", zap.Error(err))
			}
			return false, ""
		}
	}
	digest := termauth.RightsDigest(snapshot)
	if digest == "" || digest == c.req.Session.RightsDigest {
		return false, ""
	}
	daily.RightsSnapshot = snapshot
	return true, digest
}

// pendingMsg is the wire form of a queued message.
func pendingMsg(message *models.PushMessage) *termv1.PendingMsg {
	priority := termv1.MsgPriority_MSG_PRIORITY_PROMO
	if message.Priority == models.PushPriorityMandatory {
		priority = termv1.MsgPriority_MSG_PRIORITY_MANDATORY
	}
	out := &termv1.PendingMsg{MsgId: message.MsgID, StyleId: message.StyleID, Content: message.Content, Priority: priority}
	if message.RecordID != nil {
		out.RecordId = *message.RecordID
	}
	return out
}
