package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func sendTo(endUserID, priority, content string) PushSendInput {
	return PushSendInput{AppID: "line-1", SenderAccountID: "owner", EndUserID: endUserID, Priority: priority, Content: content, Now: identityTestNow}
}

func sendFiltered(status, mode, priority, content string) PushSendInput {
	return PushSendInput{AppID: "line-1", SenderAccountID: "owner", Status: status, Mode: mode, Priority: priority, Content: content, Now: identityTestNow}
}

func TestSendToOneIdentityRecordsTheSendOrRefusesIt(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	send, err := service.Send(sendTo(id, models.PushPriorityPromo, "新版上线"))
	require.NoError(t, err)
	require.Equal(t, id, *send.EndUserID)
	require.Equal(t, 1, send.TargetCount)
	require.Equal(t, 1, send.QueuedCount)
	require.Empty(t, send.Filter)
	var message models.PushMessage
	require.NoError(t, db.Where("send_id = ?", send.SendID).Take(&message).Error)
	require.Equal(t, "新版上线", message.Content)

	// A guard that keeps the message back refuses the send and leaves no record of it.
	_, err = service.Send(sendTo(id, models.PushPriorityPromo, "再来一条"))
	requireSkipped(t, err, PushSkipCapped)
	var sends int64
	require.NoError(t, db.Model(&models.PushSend{}).Count(&sends).Error)
	require.EqualValues(t, 1, sends)

	_, err = service.Send(sendTo("someone-else", models.PushPriorityMandatory, "你好"))
	require.ErrorIs(t, err, ErrEndUserNotFound)
	_, err = service.Send(sendTo(id, models.PushPriorityMandatory, ""))
	require.ErrorIs(t, err, ErrPushContentInvalid)
}

func TestAFilteredSendQueuesWhatItCanAndCountsTheRest(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	entitlements := NewEntitlementService(db)

	active := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	optedOut := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	capped := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	held := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	expired := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	for _, id := range []string{active, optedOut, capped, held} {
		_, err := entitlements.ApplyGrant("line-1", id, monthGrant, identityTestNow.Add(-time.Hour))
		require.NoError(t, err)
	}
	require.NoError(t, NewIdentityService(db).SetPromoOptOut("line-1", optedOut, true))
	_, err := service.Enqueue(push("line-1", capped, models.PushPriorityPromo, "早些时候", identityTestNow.Add(-time.Hour)))
	require.NoError(t, err)
	_, err = NewEnforcementService(db).Hold("line-1", held, identityTestNow.Add(-time.Hour))
	require.NoError(t, err)

	promo := sendFiltered(EndUserStateActive, "", models.PushPriorityPromo, "限时优惠")
	preview, err := service.Preview(promo)
	require.NoError(t, err)
	require.Equal(t, PushSendCounts{Target: 4, Queued: 1, SkipOptOut: 1, SkipCapped: 1, SkipHeld: 1}, *preview)

	send, err := service.Send(promo)
	require.NoError(t, err)
	require.Equal(t, 4, send.TargetCount)
	require.Equal(t, 1, send.QueuedCount)
	require.Equal(t, [4]int{1, 1, 0, 1}, [4]int{send.SkipOptOut, send.SkipCapped, send.SkipFull, send.SkipHeld})
	status, mode, ok := SendFilter(send)
	require.True(t, ok)
	require.Equal(t, EndUserStateActive, status)
	require.Empty(t, mode)
	require.Len(t, pendingIDs(t, db, "line-1", active), 1)
	require.Empty(t, pendingIDs(t, db, "line-1", expired))

	// A notice to the whole line passes the marketing guards; only the held identity is skipped.
	notice, err := service.Send(sendFiltered("", "", models.PushPriorityMandatory, "维护通知"))
	require.NoError(t, err)
	require.Equal(t, 5, notice.TargetCount)
	require.Equal(t, 4, notice.QueuedCount)
	require.Equal(t, 1, notice.SkipHeld)

	_, err = service.Send(sendFiltered(EndUserFilterHeld, "", models.PushPriorityMandatory, "给冻结的人"))
	require.ErrorIs(t, err, ErrPushFilterInvalid)
	_, err = service.Send(sendFiltered("", "robot", models.PushPriorityMandatory, "给机器人"))
	require.ErrorIs(t, err, ErrPushFilterInvalid)
}

func TestWithdrawTakesBackOnlyWhatNobodySaw(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	seen := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	unseen := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	send, err := service.Send(sendFiltered("", "", models.PushPriorityMandatory, "写错了"))
	require.NoError(t, err)
	require.Equal(t, 2, send.QueuedCount)
	due, err := service.Next("line-1", seen, identityTestNow)
	require.NoError(t, err)
	require.NoError(t, service.Ack("line-1", seen, due.MsgID, identityTestNow))

	withdrawn, err := service.Withdraw("line-1", send.SendID, identityTestNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, 1, withdrawn)
	require.Empty(t, pendingIDs(t, db, "line-1", unseen))
	stored, err := service.GetSend(send.SendID)
	require.NoError(t, err)
	require.NotNil(t, stored.WithdrawnAt)
	require.Equal(t, 1, stored.SeenCount)

	_, err = service.Withdraw("line-1", send.SendID, identityTestNow.Add(2*time.Minute))
	require.ErrorIs(t, err, ErrPushSendNotFound)
	_, err = service.Withdraw("line-2", "no-such-send", identityTestNow)
	require.ErrorIs(t, err, ErrPushSendNotFound)
}

func TestListSendsNewestFirst(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	for i, content := range []string{"一", "二", "三"} {
		in := sendTo(id, models.PushPriorityMandatory, content)
		in.Now = identityTestNow.Add(time.Duration(i) * time.Minute)
		_, err := service.Send(in)
		require.NoError(t, err)
	}
	sends, total, err := service.ListSends("line-1", 1, 2)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Equal(t, []string{"三", "二"}, []string{sends[0].Content, sends[1].Content})
	sends, _, err = service.ListSends("line-2", 1, 20)
	require.NoError(t, err)
	require.Empty(t, sends)
}

func TestSceneTextsKeepTheirRules(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)

	texts, err := service.SceneTexts("line-1")
	require.NoError(t, err)
	require.Len(t, texts, 5, "the appeal result keeps one text for each verdict")
	require.Equal(t, models.PushSceneExpiryAhead, texts[0].Scene)
	require.False(t, texts[0].Enabled)
	require.Empty(t, texts[0].Content)
	// The enforcement notice must be said, so it is on even before the owner writes a word.
	require.Equal(t, models.PushSceneEnforceNotice, texts[2].Scene)
	require.True(t, texts[2].Enabled)
	require.Empty(t, texts[2].Content)

	saved, err := service.SaveSceneText("line-1", models.PushSceneExpiryAhead, "", true, "将在 {到期时间} 到期，还剩 {剩余天数} 天", identityTestNow)
	require.NoError(t, err)
	require.True(t, saved.Enabled)
	_, err = service.SaveSceneText("line-1", models.PushSceneExpiryAhead, "", true, "将在 {到期时间} 到期，还剩 {剩余天数} 天。", identityTestNow.Add(time.Minute))
	require.NoError(t, err)
	texts, err = service.SceneTexts("line-1")
	require.NoError(t, err)
	require.Equal(t, "将在 {到期时间} 到期，还剩 {剩余天数} 天。", texts[0].Content)

	// The freeze scene does not know the expiry's placeholders.
	_, err = service.SaveSceneText("line-1", models.PushSceneFreezeEnding, "", true, "{到期时间} 恢复", identityTestNow)
	var unknown *SceneTextPlaceholderError
	require.ErrorAs(t, err, &unknown)
	require.Equal(t, "{到期时间}", unknown.Placeholder)
	_, err = service.SaveSceneText("line-1", models.PushSceneFreezeEnding, "", true, "  ", identityTestNow)
	require.ErrorIs(t, err, ErrSceneTextEmptyOn)
	_, err = service.SaveSceneText("line-1", models.PushSceneAppealResult, "", false, "申诉", identityTestNow)
	require.ErrorIs(t, err, ErrSceneUnknown, "the appeal result needs its verdict")
	_, err = service.SaveSceneText("line-1", "no_such_scene", "", false, "申诉", identityTestNow)
	require.ErrorIs(t, err, ErrSceneUnknown)
	approved, err := service.SaveSceneText("line-1", models.PushSceneAppealResult, models.AppealVerdictApproved, false, "申诉 {申诉号} 已通过", identityTestNow)
	require.NoError(t, err)
	require.True(t, approved.Enabled, "the appeal result must be said")
	require.Equal(t, models.AppealVerdictApproved, approved.Variant)

	// The enforcement notice cannot be turned off; a blank body puts the default back.
	notice, err := service.SaveSceneText("line-1", models.PushSceneEnforceNotice, "", false, "到 {到期时间} 前不能免费换机", identityTestNow)
	require.NoError(t, err)
	require.True(t, notice.Enabled)
	_, err = service.SaveSceneText("line-1", models.PushSceneEnforceNotice, "", true, "{剩余天数}", identityTestNow)
	require.ErrorAs(t, err, &unknown)
	notice, err = service.SaveSceneText("line-1", models.PushSceneEnforceNotice, "", false, " ", identityTestNow)
	require.NoError(t, err)
	require.True(t, notice.Enabled)
	require.Empty(t, notice.Content)

	// A blank body removes the text, which turns the scene off.
	_, err = service.SaveSceneText("line-1", models.PushSceneExpiryAhead, "", false, "", identityTestNow)
	require.NoError(t, err)
	var rows int64
	require.NoError(t, db.Model(&models.ReachSceneText{}).Where("scene <> ?", models.PushSceneAppealResult).Count(&rows).Error)
	require.Zero(t, rows)
}
