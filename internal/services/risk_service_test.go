package services

import (
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRiskTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupPushTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Purchase{}))
	core.InitMemoryCache()
	return db
}

// openRiskSession puts a session of the identity in the default store that stays live for a few
// days, so tests can move the clock across enforcement windows without heartbeats.
func openRiskSession(t *testing.T, appID, endUserID, sessionID string, now time.Time) {
	t.Helper()
	_, err := termsession.Default().Create(termsession.Session{
		SessionID: sessionID, AppID: appID, EndUserID: endUserID, ChainID: "chain-" + sessionID,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(72 * time.Hour), HardExpiresAt: now.Add(72 * time.Hour),
	}, 0, now)
	require.NoError(t, err)
}

func liveSession(t *testing.T, sessionID string, now time.Time) termsession.Session {
	t.Helper()
	session, err := termsession.Default().Get(sessionID, now)
	require.NoError(t, err)
	return session
}

func countSignals(t *testing.T, db *gorm.DB, endUserID, signalType string) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&models.RiskSignal{}).Where("end_user_id = ? AND signal_type = ?", endUserID, signalType).Count(&count).Error)
	return count
}

func pendingNotices(t *testing.T, db *gorm.DB, appID, endUserID string) []models.PushMessage {
	t.Helper()
	var notices []models.PushMessage
	require.NoError(t, pendingScope(db, appID, endUserID).Where("scene = ?", models.PushSceneEnforceNotice).Find(&notices).Error)
	return notices
}

func TestAFirstFailStreakRestrictsFreeSwitchesAndTellsTheIdentity(t *testing.T) {
	db := setupRiskTestDB(t)
	risk, push := NewRiskService(db), NewPushService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err := push.Enqueue(PushInput{AppID: "line-1", EndUserID: id, Priority: models.PushPriorityMandatory, Content: "维护通知", Now: identityTestNow})
	require.NoError(t, err)

	now := identityTestNow.Add(time.Hour)
	record, err := risk.ApplyFailStreak("line-1", id, now)
	require.NoError(t, err)
	require.Equal(t, models.EnforceRestrictDevice, record.Action)
	require.Equal(t, models.EnforceTagProtocolAnomaly, record.TriggeredByTag)
	require.Equal(t, models.EnforceStatusActive, record.Status)
	require.NotNil(t, record.ExpiresAt)
	require.True(t, record.ExpiresAt.Equal(now.Add(24*time.Hour)), "restrict_hours runs from the judgment")
	require.EqualValues(t, 1, countSignals(t, db, id, models.SignalFailStreak), "one judgment, one signal")
	restricted, err := risk.RestrictsFreeSwitch("line-1", id, now)
	require.NoError(t, err)
	require.True(t, restricted)

	// The notice goes before every other message, in the neutral words, and an acknowledgement
	// does not make it go away while the restriction runs.
	next, err := push.Next("line-1", id, now)
	require.NoError(t, err)
	require.Equal(t, models.PushSceneEnforceNotice, next.Scene)
	require.Equal(t, record.RecordID, *next.RecordID)
	require.True(t, next.SceneKey.Equal(now))
	require.Equal(t, "检测到异常使用，账号暂时不能免费更换新设备，到期后自动恢复。", next.Content)
	require.NoError(t, push.Ack("line-1", id, next.MsgID, now))
	again, err := push.Next("line-1", id, now.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, next.MsgID, again.MsgID)

	// Once the record stops running the notice is withdrawn on the way.
	require.NoError(t, db.Model(&models.EnforcementRecord{}).Where("record_id = ?", record.RecordID).Update("status", models.EnforceStatusExpired).Error)
	after, err := push.Next("line-1", id, now.Add(2*time.Minute))
	require.NoError(t, err)
	require.Equal(t, "维护通知", after.Content)
	require.Empty(t, pendingNotices(t, db, "line-1", id))
}

func TestTheEnforcementNoticeUsesTheOwnersWords(t *testing.T) {
	db := setupRiskTestDB(t)
	_, err := NewPushService(db).SaveSceneText("line-1", models.PushSceneEnforceNotice, "", true, "{到期时间} 之前不能免费换机", identityTestNow)
	require.NoError(t, err)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	record, err := NewRiskService(db).ApplyFailStreak("line-1", id, identityTestNow)
	require.NoError(t, err)
	notices := pendingNotices(t, db, "line-1", id)
	require.Len(t, notices, 1)
	require.Equal(t, RenderSceneText("{到期时间} 之前不能免费换机", *record.ExpiresAt, identityTestNow), notices[0].Content)
	require.NotContains(t, notices[0].Content, "{")
}

func TestARepeatWithinSevenDaysRevokesEveryChainAndSession(t *testing.T) {
	db := setupRiskTestDB(t)
	risk := NewRiskService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	day := 24 * 3600
	app := &models.App{AppID: "line-1", ReissueTTLSeconds: &day}
	chains := NewDeviceChainService(db)
	openRiskSession(t, "line-1", id, "s0", identityTestNow)
	first, err := risk.ApplyFailStreak("line-1", id, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, models.EnforceRestrictDevice, first.Action)
	require.Equal(t, id, liveSession(t, "s0", identityTestNow).EndUserID, "a restriction leaves sessions alone")

	repeatAt := identityTestNow.Add(6 * 24 * time.Hour)
	openTestChain(t, chains, app, id, "pc-1", repeatAt.Add(-time.Hour))
	openTestChain(t, chains, app, id, "pc-2", repeatAt.Add(-time.Hour))
	openRiskSession(t, "line-1", id, "s1", repeatAt.Add(-time.Hour))
	second, err := risk.ApplyFailStreak("line-1", id, repeatAt)
	require.NoError(t, err)
	require.Equal(t, models.EnforceRevoke, second.Action)
	require.Nil(t, second.ExpiresAt, "a revoke runs until the owner releases it")
	live, err := chains.CountLiveChains(id, identityTestNow.Add(6*24*time.Hour+time.Minute))
	require.NoError(t, err)
	require.Zero(t, live)
	_, err = termsession.Default().Get("s1", identityTestNow.Add(6*24*time.Hour))
	var ended *termsession.EndedError
	require.True(t, errors.As(err, &ended))
	require.Equal(t, termsession.EndDisconnected, ended.Reason)
	require.Len(t, pendingNotices(t, db, "line-1", id), 1, "a revoke sends no notice of its own")

	// While the revoke runs another streak revokes again instead of stacking a record.
	openTestChain(t, chains, app, id, "pc-3", identityTestNow.Add(7*24*time.Hour))
	third, err := risk.ApplyFailStreak("line-1", id, identityTestNow.Add(7*24*time.Hour+time.Minute))
	require.NoError(t, err)
	require.Equal(t, second.RecordID, third.RecordID)
	live, err = chains.CountLiveChains(id, identityTestNow.Add(7*24*time.Hour+2*time.Minute))
	require.NoError(t, err)
	require.Zero(t, live)
	var revokes int64
	require.NoError(t, db.Model(&models.EnforcementRecord{}).Where("end_user_id = ? AND action = ?", id, models.EnforceRevoke).Count(&revokes).Error)
	require.EqualValues(t, 1, revokes)
	require.EqualValues(t, 3, countSignals(t, db, id, models.SignalFailStreak))
}

func TestAnOffenceOlderThanSevenDaysIsAFirstOffenceAgain(t *testing.T) {
	db := setupRiskTestDB(t)
	risk := NewRiskService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err := risk.ApplyFailStreak("line-1", id, identityTestNow)
	require.NoError(t, err)
	later, err := risk.ApplyFailStreak("line-1", id, identityTestNow.Add(7*24*time.Hour+time.Second))
	require.NoError(t, err)
	require.Equal(t, models.EnforceRestrictDevice, later.Action)
}

func TestAFailStreakOfAnErasedIdentityDoesNothing(t *testing.T) {
	db := setupRiskTestDB(t)
	record, err := NewRiskService(db).ApplyFailStreak("line-1", "gone", identityTestNow)
	require.NoError(t, err)
	require.Nil(t, record)
	require.Zero(t, countSignals(t, db, "gone", models.SignalFailStreak))
}

func TestStepDownTurnsARestrictionIntoAThrottleThatEnds(t *testing.T) {
	db := setupRiskTestDB(t)
	risk := NewRiskService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	openRiskSession(t, "line-1", id, "s1", identityTestNow)
	restriction, err := risk.ApplyFailStreak("line-1", id, identityTestNow)
	require.NoError(t, err)
	hold, err := NewEnforcementService(db).Hold("line-1", id, identityTestNow)
	require.NoError(t, err)

	result, err := risk.StepDown(identityTestNow.Add(24*time.Hour - time.Second))
	require.NoError(t, err)
	require.Zero(t, result)

	stepAt := identityTestNow.Add(24 * time.Hour)
	result, err = risk.StepDown(stepAt)
	require.NoError(t, err)
	require.Equal(t, StepDownResult{SteppedDown: 1}, result)
	var records []models.EnforcementRecord
	require.NoError(t, db.Where("end_user_id = ?", id).Order("occurred_at").Order("action").Find(&records).Error)
	require.Len(t, records, 3)
	byAction := map[string]models.EnforcementRecord{}
	for _, record := range records {
		byAction[record.Action] = record
	}
	require.Equal(t, models.EnforceStatusDegraded, byAction[models.EnforceRestrictDevice].Status)
	require.Equal(t, models.EnforceStatusActive, byAction[models.EnforceHold].Status, "a hold never runs out")
	throttle := byAction[models.EnforceThrottle]
	require.Equal(t, models.EnforceStatusActive, throttle.Status)
	require.Equal(t, models.EnforceTagProtocolAnomaly, throttle.TriggeredByTag)
	require.True(t, throttle.OccurredAt.Equal(stepAt))
	require.True(t, throttle.ExpiresAt.Equal(stepAt.Add(6*time.Hour)))
	require.True(t, liveSession(t, "s1", stepAt).Throttled, "live sessions slow down at once")
	require.Empty(t, pendingNotices(t, db, "line-1", id), "the restriction's notice goes with it")
	restricted, err := risk.RestrictsFreeSwitch("line-1", id, stepAt)
	require.NoError(t, err)
	require.False(t, restricted)

	result, err = risk.StepDown(stepAt.Add(6 * time.Hour))
	require.NoError(t, err)
	require.Equal(t, StepDownResult{Expired: 1}, result)
	require.NoError(t, db.Take(&throttle, "record_id = ?", throttle.RecordID).Error)
	require.Equal(t, models.EnforceStatusExpired, throttle.Status)
	require.False(t, liveSession(t, "s1", stepAt.Add(6*time.Hour)).Throttled)
	require.NotEqual(t, restriction.RecordID, hold.RecordID)
}

func TestOwnersReleaseRiskRecordsButNotHolds(t *testing.T) {
	db := setupRiskTestDB(t)
	risk := NewRiskService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	other := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	openRiskSession(t, "line-1", id, "s1", identityTestNow)
	restriction, err := risk.ApplyFailStreak("line-1", id, identityTestNow)
	require.NoError(t, err)
	hold, err := NewEnforcementService(db).Hold("line-1", id, identityTestNow)
	require.NoError(t, err)

	_, err = risk.ReleaseRecord("line-1", id, hold.RecordID, identityTestNow)
	require.ErrorIs(t, err, ErrEnforcementNotReleasable, "a hold is released by thawing it")
	_, err = risk.ReleaseRecord("line-1", id, "missing", identityTestNow)
	require.ErrorIs(t, err, ErrEnforcementNotFound)
	_, err = risk.ReleaseRecord("line-1", other, restriction.RecordID, identityTestNow)
	require.ErrorIs(t, err, ErrEnforcementNotFound, "a record is only reached through its own identity")

	released, err := risk.ReleaseRecord("line-1", id, restriction.RecordID, identityTestNow.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, models.EnforceStatusReleased, released.Status)
	require.True(t, released.ReleasedAt.Equal(identityTestNow.Add(time.Hour)))
	require.Empty(t, pendingNotices(t, db, "line-1", id))
	_, err = risk.ReleaseRecord("line-1", id, restriction.RecordID, identityTestNow.Add(time.Hour))
	require.ErrorIs(t, err, ErrEnforcementNotReleasable)
	result, err := risk.StepDown(identityTestNow.Add(48 * time.Hour))
	require.NoError(t, err)
	require.Zero(t, result, "a released record never steps down")

	// Releasing a throttle lets live sessions run at full rate again.
	expires := identityTestNow.Add(2 * time.Hour)
	owner := id
	throttle := models.EnforcementRecord{
		RecordID: "throttle-1", EndUserID: &owner, AppID: "line-1", Action: models.EnforceThrottle,
		TriggeredByTag: models.EnforceTagProtocolAnomaly, OccurredAt: identityTestNow, ExpiresAt: &expires, Status: models.EnforceStatusActive,
	}
	require.NoError(t, db.Create(&throttle).Error)
	termsession.Default().SetThrottled("line-1", id, true)
	_, err = risk.ReleaseRecord("line-1", id, throttle.RecordID, identityTestNow.Add(time.Hour))
	require.NoError(t, err)
	require.False(t, liveSession(t, "s1", identityTestNow.Add(time.Hour)).Throttled)
}

func TestRevokingAUsedRebindCardRestrictsItsUserOnce(t *testing.T) {
	db := setupRiskTestDB(t)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	rebind := createTestPurchase(t, db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeRebind, ItemCode: "ReBind", Quantity: 3, AmountMinor: 1500})
	cards := NewPurchaseRedeemCodeService(db)
	minted, err := cards.Mint(MintInput{AppID: "line-1", PurchaseID: rebind.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: 3, ExpiresAt: identityTestNow.Add(24 * time.Hour), Now: identityTestNow})
	require.NoError(t, err)
	for _, minted := range minted[:2] {
		card, err := cards.FindCard("line-1", minted.Code)
		require.NoError(t, err)
		require.NoError(t, spendRebindCard(db, card, id, identityTestNow))
	}

	result, err := cards.RevokeBatch("line-1", rebind.PurchaseID, identityTestNow.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, RevokeResult{Revoked: 3, Restricted: 1}, *result, "two used cards, one restriction; nothing to take back")
	var record models.EnforcementRecord
	require.NoError(t, db.Take(&record, "end_user_id = ? AND triggered_by_tag = ?", id, models.EnforceTagCardRevoke).Error)
	require.Equal(t, models.EnforceRestrictDevice, record.Action)
	require.Nil(t, record.ExpiresAt, "it runs until the owner releases it")
	require.Empty(t, pendingNotices(t, db, "line-1", id), "the owner's own act needs no notice")

	risk := NewRiskService(db)
	stepped, err := risk.StepDown(identityTestNow.Add(365 * 24 * time.Hour))
	require.NoError(t, err)
	require.Zero(t, stepped)
	_, err = risk.ReleaseRecord("line-1", id, record.RecordID, identityTestNow.Add(2*time.Hour))
	require.NoError(t, err)
	restricted, err := risk.RestrictsFreeSwitch("line-1", id, identityTestNow.Add(2*time.Hour))
	require.NoError(t, err)
	require.False(t, restricted)
}

func TestSignalsAreKeptForTheRetentionAndPinsFitTheColumn(t *testing.T) {
	db := setupRiskTestDB(t)
	risk := NewRiskService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	risk.RecordPinMismatch("line-1", id, strings.Repeat("a", 200), identityTestNow)
	risk.RecordPinMismatch("line-1", id, "sha256/fresh", identityTestNow.Add(80*24*time.Hour))
	var signals []models.RiskSignal
	require.NoError(t, db.Where("end_user_id = ?", id).Order("occurred_at").Find(&signals).Error)
	require.Len(t, signals, 2)
	require.Len(t, *signals[0].ReportedPin, maxReportedPinBytes)
	require.Nil(t, signals[0].DeviceID)

	deleted, err := risk.SweepSignals(identityTestNow.Add(91 * 24 * time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	require.EqualValues(t, 1, countSignals(t, db, id, models.SignalPinMismatch))
}

func TestQueuedSignalsWaitForTheWriterAndOverflowIsWrittenInline(t *testing.T) {
	db := setupRiskTestDB(t)
	risk := NewRiskService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	riskSignals.setRunning(true)
	t.Cleanup(func() {
		riskSignals.setRunning(false)
		riskSignals.take(signalQueueSize)
	})

	risk.RecordPinMismatch("line-1", id, "sha256/queued", identityTestNow)
	require.Zero(t, countSignals(t, db, id, models.SignalPinMismatch), "a running writer takes it off the request path")
	for range signalQueueSize {
		riskSignals.offer(models.RiskSignal{SignalID: "filler"})
	}
	risk.RecordPinMismatch("line-1", id, "sha256/overflow", identityTestNow)
	require.EqualValues(t, 1, countSignals(t, db, id, models.SignalPinMismatch), "a full queue never drops a signal")

	queued := riskSignals.take(signalWriteBatch)
	require.Equal(t, "sha256/queued", *queued[0].ReportedPin)
	writeSignals(db, queued[:1])
	require.EqualValues(t, 2, countSignals(t, db, id, models.SignalPinMismatch))
}
