package services

import (
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupPushTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.PushMessage{}, &models.PushSend{}, &models.ReachSceneText{}, &models.LoginLog{},
		&models.CloudVarEntry{}, &models.CredHostEntry{}, &models.DataHostObject{}, &models.AppFileCleanupTask{}, &models.TelemetryEvent{}))
	t.Cleanup(termsession.SetDefault(termsession.NewMemoryStore()))
	return db
}

func usePushLimits(t *testing.T, maxPending int) {
	t.Helper()
	previous := config.ConfigData
	cfg := config.DefaultConfig()
	cfg.PushMessage.MaxPending = maxPending
	config.ConfigData = cfg
	t.Cleanup(func() { config.ConfigData = previous })
}

func push(appID, endUserID, priority, content string, now time.Time) PushInput {
	return PushInput{AppID: appID, EndUserID: endUserID, Priority: priority, Content: content, Now: now}
}

func requireSkipped(t *testing.T, err error, reason string) {
	t.Helper()
	require.ErrorIs(t, err, ErrPushNotQueued)
	require.Equal(t, reason, PushSkipReason(err))
}

func pendingIDs(t *testing.T, db *gorm.DB, appID, endUserID string) []string {
	t.Helper()
	var ids []string
	require.NoError(t, pendingScope(db, appID, endUserID).Order("created_at").Pluck("msg_id", &ids).Error)
	return ids
}

func TestEnqueueGuardsPromotionalMessages(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	_, err := service.Enqueue(push("line-1", id, models.PushPriorityPromo, "新版上线", identityTestNow))
	require.NoError(t, err)
	// One promotional message a day; a notice is not marketing and does not count.
	_, err = service.Enqueue(push("line-1", id, models.PushPriorityPromo, "限时优惠", identityTestNow.Add(time.Hour)))
	requireSkipped(t, err, PushSkipCapped)
	_, err = service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "账务说明", identityTestNow.Add(time.Hour)))
	require.NoError(t, err)
	_, err = service.Enqueue(push("line-1", id, models.PushPriorityPromo, "限时优惠", identityTestNow.Add(25*time.Hour)))
	require.NoError(t, err)

	// Turning marketing off stops promotional messages, never notices.
	require.NoError(t, NewIdentityService(db).SetPromoOptOut("line-1", id, true))
	_, err = service.Enqueue(push("line-1", id, models.PushPriorityPromo, "再来一条", identityTestNow.Add(72*time.Hour)))
	requireSkipped(t, err, PushSkipOptOut)
	_, err = service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "维护通知", identityTestNow.Add(72*time.Hour)))
	require.NoError(t, err)
}

func TestAWithdrawnPromotionDoesNotUseUpTheDay(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	first, err := service.Enqueue(push("line-1", id, models.PushPriorityPromo, "写错了", identityTestNow))
	require.NoError(t, err)
	require.NoError(t, db.Model(first).Update("withdrawn_at", identityTestNow.Add(time.Minute)).Error)
	_, err = service.Enqueue(push("line-1", id, models.PushPriorityPromo, "改正版", identityTestNow.Add(2*time.Minute)))
	require.NoError(t, err)
}

func TestEnqueueRefusesAFullQueueExceptTheServersOwnNotices(t *testing.T) {
	usePushLimits(t, 2)
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	for i := range 2 {
		_, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "通知", identityTestNow.Add(time.Duration(i)*time.Minute)))
		require.NoError(t, err)
	}
	_, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "第三条", identityTestNow.Add(time.Hour)))
	requireSkipped(t, err, PushSkipFull)
	// A notice the server must give goes past a full queue: saying it is an obligation.
	notice := push("line-1", id, models.PushPriorityMandatory, "处置通知", identityTestNow.Add(time.Hour))
	notice.Scene = "enforce_notice"
	_, err = service.Enqueue(notice)
	require.NoError(t, err)
}

func TestEnqueueRejectsBadMessages(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	for _, content := range []string{"", "   ", strings.Repeat("字", config.DefaultPushMaxChars+1)} {
		_, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, content, identityTestNow))
		require.ErrorIs(t, err, ErrPushContentInvalid)
	}
	_, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, strings.Repeat("字", config.DefaultPushMaxChars), identityTestNow))
	require.NoError(t, err)
	_, err = service.Enqueue(push("line-1", id, "urgent", "你好", identityTestNow))
	require.ErrorIs(t, err, ErrPushPriorityInvalid)
	_, err = service.Enqueue(push("line-2", id, models.PushPriorityMandatory, "别的线", identityTestNow))
	require.ErrorIs(t, err, ErrEndUserNotFound)
}

func TestNextHandsOutNoticesFirstAndAcksSettle(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	other := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	promo, err := service.Enqueue(push("line-1", id, models.PushPriorityPromo, "促销", identityTestNow))
	require.NoError(t, err)
	first, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "通知一", identityTestNow.Add(time.Minute)))
	require.NoError(t, err)
	second, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "通知二", identityTestNow.Add(2*time.Minute)))
	require.NoError(t, err)
	now := identityTestNow.Add(time.Hour)

	for _, want := range []string{first.MsgID, second.MsgID, promo.MsgID} {
		due, err := service.Next("line-1", id, now)
		require.NoError(t, err)
		require.Equal(t, want, due.MsgID)
		// Until acknowledged the same message comes again.
		again, err := service.Next("line-1", id, now)
		require.NoError(t, err)
		require.Equal(t, want, again.MsgID)
		// Someone else's acknowledgement, or an unknown ID, settles nothing.
		require.NoError(t, service.Ack("line-1", other, want, now))
		require.NoError(t, service.Ack("line-1", id, "no-such-message", now))
		require.NoError(t, service.Ack("line-1", id, want, now))
	}
	due, err := service.Next("line-1", id, now)
	require.NoError(t, err)
	require.Nil(t, due)
	require.Empty(t, pendingIDs(t, db, "line-1", id))
}

func TestNextWithdrawsMessagesWhoseMomentPassed(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	entitlement, err := NewEntitlementService(db).ApplyGrant("line-1", id, monthGrant, identityTestNow)
	require.NoError(t, err)

	old, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "一个多月前", identityTestNow))
	require.NoError(t, err)
	promo, err := service.Enqueue(push("line-1", id, models.PushPriorityPromo, "促销", identityTestNow))
	require.NoError(t, err)
	stale := *entitlement.ExpiresAt
	reminder := push("line-1", id, models.PushPriorityPromo, "快到期", identityTestNow.Add(25*time.Hour))
	reminder.Scene, reminder.SceneKey = models.PushSceneExpiryAhead, &stale
	remind, err := service.Enqueue(reminder)
	require.NoError(t, err)

	// A renewal moves the expiry, so the reminder about the old one lapses; marketing turned off
	// withdraws the promotion; the manual notice outlived its lifetime.
	_, err = NewEntitlementService(db).ApplyGrant("line-1", id, monthGrant, identityTestNow.Add(26*time.Hour))
	require.NoError(t, err)
	require.NoError(t, NewIdentityService(db).SetPromoOptOut("line-1", id, true))
	due, err := service.Next("line-1", id, identityTestNow.Add(31*24*time.Hour))
	require.NoError(t, err)
	require.Nil(t, due)
	for _, message := range []*models.PushMessage{old, promo, remind} {
		var stored models.PushMessage
		require.NoError(t, db.Where("msg_id = ?", message.MsgID).Take(&stored).Error)
		require.NotNil(t, stored.WithdrawnAt, message.Content)
		require.Nil(t, stored.AckedAt)
	}
}

func TestAckCountsTheSendOnce(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	send := models.PushSend{SendID: "send-1", AppID: "line-1", SenderAccountID: "owner", Priority: models.PushPriorityMandatory, Content: "通知", CreatedAt: identityTestNow}
	require.NoError(t, db.Create(&send).Error)

	in := push("line-1", id, models.PushPriorityMandatory, "通知", identityTestNow)
	in.SendID = &send.SendID
	message, err := service.Enqueue(in)
	require.NoError(t, err)
	require.NoError(t, service.Ack("line-1", id, message.MsgID, identityTestNow.Add(time.Minute)))
	require.NoError(t, service.Ack("line-1", id, message.MsgID, identityTestNow.Add(2*time.Minute)))

	require.NoError(t, db.Where("send_id = ?", "send-1").Take(&send).Error)
	require.Equal(t, 1, send.SeenCount)
}

func TestTheHintFollowsTheQueue(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	store := termsession.Default()
	for _, sessionID := range []string{"s-1", "s-2"} {
		_, err := store.Create(termsession.Session{
			SessionID: sessionID, AppID: "line-1", EndUserID: id, ChainID: "chain-" + sessionID,
			ExpiresAt: identityTestNow.Add(time.Hour), HardExpiresAt: identityTestNow.Add(time.Hour),
		}, 0, identityTestNow)
		require.NoError(t, err)
	}
	hints := func() []bool {
		var out []bool
		for _, sessionID := range []string{"s-1", "s-2"} {
			session, err := store.Get(sessionID, identityTestNow)
			require.NoError(t, err)
			out = append(out, session.Hint)
		}
		return out
	}

	pending, err := service.HasPending("line-1", id)
	require.NoError(t, err)
	require.False(t, pending)
	message, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "通知", identityTestNow))
	require.NoError(t, err)
	require.Equal(t, []bool{true, true}, hints())
	// Handing the message out keeps the hint on: only the acknowledgement settles it.
	_, err = service.Next("line-1", id, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []bool{true, true}, hints())
	require.NoError(t, service.Ack("line-1", id, message.MsgID, identityTestNow))
	require.Equal(t, []bool{false, false}, hints())
}

func enableSceneText(t *testing.T, db *gorm.DB, appID, scene, content string) {
	t.Helper()
	require.NoError(t, db.Create(&models.ReachSceneText{
		TextID: appID + "-" + scene, AppID: appID, Scene: scene, Enabled: true, Content: content, UpdatedAt: identityTestNow,
	}).Error)
}

func sceneMessages(t *testing.T, db *gorm.DB, scene string) []models.PushMessage {
	t.Helper()
	var messages []models.PushMessage
	require.NoError(t, db.Where("scene = ?", scene).Order("end_user_id").Find(&messages).Error)
	return messages
}

func TestExpiryRemindersGoOutOncePerExpiry(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	entitlements := NewEntitlementService(db)
	enableSceneText(t, db, "line-1", models.PushSceneExpiryAhead, "你的时长将在 {到期时间} 到期，还剩 {剩余天数} 天。")
	now := identityTestNow.Add(27*24*time.Hour + time.Hour)

	monthly := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	bought, err := entitlements.ApplyGrant("line-1", monthly, monthGrant, identityTestNow)
	require.NoError(t, err)
	// A day card bought with the window already open gets no reminder.
	daily := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err = entitlements.ApplyGrant("line-1", daily, Grant{Kind: GrantTime, Tier: models.TimeTierDays, Seconds: day}, now.Add(-time.Hour))
	require.NoError(t, err)
	optedOut := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err = entitlements.ApplyGrant("line-1", optedOut, monthGrant, identityTestNow)
	require.NoError(t, err)
	require.NoError(t, NewIdentityService(db).SetPromoOptOut("line-1", optedOut, true))
	held := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err = entitlements.ApplyGrant("line-1", held, monthGrant, identityTestNow)
	require.NoError(t, err)
	_, err = NewEnforcementService(db).Hold("line-1", held, identityTestNow)
	require.NoError(t, err)
	// A line whose owner wrote no text sends nothing.
	silent := newOAuthIdentity(t, db, "line-2").EndUser.EndUserID
	_, err = entitlements.ApplyGrant("line-2", silent, monthGrant, identityTestNow)
	require.NoError(t, err)

	written, err := service.GenerateSceneReminders(now)
	require.NoError(t, err)
	require.Equal(t, 1, written)
	messages := sceneMessages(t, db, models.PushSceneExpiryAhead)
	require.Len(t, messages, 1)
	require.Equal(t, monthly, messages[0].EndUserID)
	require.Equal(t, models.PushPriorityPromo, messages[0].Priority)
	require.True(t, sameMoment(bought.ExpiresAt, messages[0].SceneKey))
	at := biztime.ToBizTime(*bought.ExpiresAt).Format("2006-01-02 15:04")
	require.Equal(t, "你的时长将在 "+at+" 到期，还剩 3 天。", messages[0].Content)

	// The next scan writes nothing again, even a week later when the quiet period has passed.
	written, err = service.GenerateSceneReminders(now.Add(10 * time.Minute))
	require.NoError(t, err)
	require.Zero(t, written)
	require.Len(t, sceneMessages(t, db, models.PushSceneExpiryAhead), 1)
}

func TestFreezeRemindersSkipShortFreezes(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	entitlements := NewEntitlementService(db)
	enableSceneText(t, db, "line-1", models.PushSceneFreezeEnding, "暂停计时将在 {恢复计时时间} 结束。")

	long := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err := entitlements.ApplyGrant("line-1", long, monthGrant, identityTestNow)
	require.NoError(t, err)
	frozen, err := entitlements.ApplyGrant("line-1", long, freezeGrant(5), daysAfter(identityTestNow, 10))
	require.NoError(t, err)
	short := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err = entitlements.ApplyGrant("line-1", short, monthGrant, identityTestNow)
	require.NoError(t, err)
	_, err = entitlements.ApplyGrant("line-1", short, freezeGrant(1), daysAfter(identityTestNow, 14))
	require.NoError(t, err)

	written, err := service.GenerateSceneReminders(daysAfter(identityTestNow, 14).Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, 1, written)
	messages := sceneMessages(t, db, models.PushSceneFreezeEnding)
	require.Len(t, messages, 1)
	require.Equal(t, long, messages[0].EndUserID)
	require.True(t, sameMoment(frozen.FreezeUntil, messages[0].SceneKey))
	require.Equal(t, "暂停计时将在 "+biztime.ToBizTime(*frozen.FreezeUntil).Format("2006-01-02 15:04")+" 结束。", messages[0].Content)

	// Ending the freeze early withdraws the reminder on the next sweep.
	_, _, err = entitlements.Unfreeze("line-1", long, daysAfter(identityTestNow, 14).Add(2*time.Hour))
	require.NoError(t, err)
	swept, err := service.Sweep(daysAfter(identityTestNow, 14).Add(3 * time.Hour))
	require.NoError(t, err)
	require.Equal(t, 1, swept.Withdrawn)
}

func TestSweepDeletesFinishedMessagesAfterRetention(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	acked, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "早就看过", identityTestNow))
	require.NoError(t, err)
	require.NoError(t, service.Ack("line-1", id, acked.MsgID, identityTestNow.Add(time.Hour)))
	recent, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "刚看过", daysAfter(identityTestNow, 50)))
	require.NoError(t, err)
	require.NoError(t, service.Ack("line-1", id, recent.MsgID, daysAfter(identityTestNow, 50)))
	waiting, err := service.Enqueue(push("line-1", id, models.PushPriorityMandatory, "一直没看", daysAfter(identityTestNow, 20)))
	require.NoError(t, err)

	swept, err := service.Sweep(daysAfter(identityTestNow, 55))
	require.NoError(t, err)
	require.Equal(t, 1, swept.Withdrawn)
	require.EqualValues(t, 1, swept.Deleted)
	var left []string
	require.NoError(t, db.Model(&models.PushMessage{}).Order("created_at").Pluck("msg_id", &left).Error)
	require.Equal(t, []string{waiting.MsgID, recent.MsgID}, left)
}

func TestRenderSceneTextFillsThePlaceholders(t *testing.T) {
	moment := identityTestNow.Add(50 * time.Hour)
	at := biztime.ToBizTime(moment).Format("2006-01-02 15:04")
	require.Equal(t, at+" / 3 / "+at, RenderSceneText("{到期时间} / {剩余天数} / {恢复计时时间}", moment, identityTestNow))
	require.Equal(t, "还剩 0 天", RenderSceneText("还剩 {剩余天数} 天", identityTestNow, identityTestNow.Add(time.Hour)))
}

func TestEraseDropsMessagesAndKeepsTheSendCounts(t *testing.T) {
	db := setupPushTestDB(t)
	service := NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	send := models.PushSend{SendID: "send-1", AppID: "line-1", SenderAccountID: "owner", Priority: models.PushPriorityMandatory,
		Content: "通知", CreatedAt: identityTestNow, EndUserID: &id, TargetCount: 1, QueuedCount: 1}
	require.NoError(t, db.Create(&send).Error)
	in := push("line-1", id, models.PushPriorityMandatory, "通知", identityTestNow)
	in.SendID = &send.SendID
	_, err := service.Enqueue(in)
	require.NoError(t, err)

	require.NoError(t, NewIdentityService(db).Erase("line-1", id, identityTestNow.Add(time.Hour)))
	var count int64
	require.NoError(t, db.Model(&models.PushMessage{}).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Where("send_id = ?", "send-1").Take(&send).Error)
	require.Nil(t, send.EndUserID)
	require.Equal(t, 1, send.QueuedCount)
}
