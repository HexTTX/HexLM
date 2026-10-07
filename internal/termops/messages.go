package termops

import (
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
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

// attach puts the message that is due into a successful result. Without one, or when the queue
// cannot be read, the result goes out as it is: the message comes with a later response.
func (d *Dispatcher) attach(c *call, outcome termserver.Outcome) termserver.Outcome {
	if outcome.Status != termv1.Status_STATUS_SUCCESS {
		return outcome
	}
	message, err := services.NewPushService(d.opts.DB).WithContext(c.ctx).Next(c.req.Session.AppID, c.req.Session.EndUserID, c.req.Now)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Warn("daily request could not read pending messages", zap.Error(err))
		}
		return outcome
	}
	if message == nil {
		return outcome
	}
	var daily termv1.DailyResult
	if err := proto.Unmarshal(outcome.Result, &daily); err != nil {
		return internalError("daily request could not reopen its result", err)
	}
	daily.PendingMsg = pendingMsg(message)
	out, err := proto.Marshal(&daily)
	if err != nil {
		return internalError("daily request could not encode its result", err)
	}
	outcome.Result = out
	return outcome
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
