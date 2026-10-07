package termops_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func fetch(ackMsgID string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_MSG_FETCH, AckMsgId: ackMsgID, Body: &termv1.DailyPlain_MsgFetch{MsgFetch: &termv1.MsgFetchReq{}}}
}

func (h *harness) queue(identity *services.Identity, priority, content string) *models.PushMessage {
	h.t.Helper()
	message, err := services.NewPushService(h.db).Enqueue(services.PushInput{
		AppID: lineID, EndUserID: identity.EndUser.EndUserID, Priority: priority, Content: content, Now: h.now,
	})
	require.NoError(h.t, err)
	h.now = h.now.Add(time.Millisecond)
	return message
}

func (h *harness) hint(session *termclient.Session) uint32 {
	h.t.Helper()
	req, err := session.Heartbeat(h.now)
	require.NoError(h.t, err)
	_, frame := h.server.Serve(context.Background(), source, bytes.NewReader(req.Frame))
	result, err := session.ReadHeartbeat(req, frame)
	require.NoError(h.t, err)
	require.Equal(h.t, termv1.Status_STATUS_SUCCESS, result.Status)
	return result.HintFlag
}

func TestAnIdleTerminalFetchesOneMessageAtATime(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)
	require.Zero(t, h.hint(session))

	promotion := h.queue(alice, models.PushPriorityPromo, "新版上线")
	notice := h.queue(alice, models.PushPriorityMandatory, "维护通知")
	require.EqualValues(t, 1, h.hint(session))

	// Fetching changes nothing, so it needs no OpID; the notice comes before the promotion.
	result, body := h.act(session, fetch(""))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Equal(t, notice.MsgID, body.GetPendingMsg().GetMsgId())
	require.Equal(t, "维护通知", body.GetPendingMsg().GetContent())
	require.Equal(t, termv1.MsgPriority_MSG_PRIORITY_MANDATORY, body.GetPendingMsg().GetPriority())
	// Until it is acknowledged it comes again, and the hint stays on.
	_, body = h.act(session, fetch(""))
	require.Equal(t, notice.MsgID, body.GetPendingMsg().GetMsgId())
	require.EqualValues(t, 1, h.hint(session))

	// The acknowledgement rides on the next fetch, which brings the next message.
	_, body = h.act(session, fetch(notice.MsgID))
	require.Equal(t, promotion.MsgID, body.GetPendingMsg().GetMsgId())
	require.Equal(t, termv1.MsgPriority_MSG_PRIORITY_PROMO, body.GetPendingMsg().GetPriority())
	result, body = h.act(session, fetch(promotion.MsgID))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Nil(t, body.GetPendingMsg())
	require.Zero(t, h.hint(session))
}

func TestMessagesRideAlongAndAReplayCarriesTheCurrentOne(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)
	first := h.queue(alice, models.PushPriorityMandatory, "第一条")

	result, body := h.act(session, promo("promo-1", true))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.True(t, body.GetPromoOptOut().GetPromoOptOut())
	require.Equal(t, first.MsgID, body.GetPendingMsg().GetMsgId())

	// The same OpID again replays the first answer, but the message is picked afresh: the first
	// one was acknowledged by this very request, so the second rides along instead.
	second := h.queue(alice, models.PushPriorityMandatory, "第二条")
	retry := promo("promo-1", true)
	retry.AckMsgId = first.MsgID
	result, body = h.act(session, retry)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.True(t, body.GetPromoOptOut().GetPromoOptOut())
	require.Equal(t, second.MsgID, body.GetPendingMsg().GetMsgId())
}

func TestAnAcknowledgementCountsEvenWhenTheActionFails(t *testing.T) {
	h := newHarness(t)
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)
	notice := h.queue(alice, models.PushPriorityMandatory, "通知")

	failing := spend("spend-1", 1000)
	failing.AckMsgId = notice.MsgID
	result, body := h.act(session, failing)
	require.Equal(t, termv1.Status_STATUS_COIN_NOT_ENOUGH, result.Status)
	require.Nil(t, body)
	var stored models.PushMessage
	require.NoError(t, h.db.Take(&stored, "msg_id = ?", notice.MsgID).Error)
	require.NotNil(t, stored.AckedAt)
	require.Zero(t, h.hint(session))
}

func TestAFetchWithStrayFieldsIsRefused(t *testing.T) {
	h := newHarness(t)
	session := h.signIn(h.createAccount("alice", ""))
	stray := &termv1.DailyPlain{Action: termv1.Action_ACTION_MSG_FETCH, Body: &termv1.DailyPlain_Unfreeze{Unfreeze: &termv1.UnfreezeReq{}}}
	result, _ := h.act(session, stray)
	require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, result.Status)
	// An OpID on a read changes nothing; it is ignored rather than refused.
	withOpID := fetch("")
	withOpID.OpId = "not-needed"
	result, _ = h.act(session, withOpID)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
}
