package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupAppealTest scores an identity of line-1 down to 25 with five payment risks and returns it
// with the over-quota restriction the cycle wrote.
func setupAppealTest(t *testing.T) (*gorm.DB, string, models.EnforcementRecord) {
	t.Helper()
	db := setupRiskTestDB(t)
	setupScoreLine(t, db, "line-1", "standard")
	require.NoError(t, db.AutoMigrate(&models.Appeal{}, &models.User{}, &models.Agent{}))
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	addSignals(t, db, "line-1", id, models.SignalPaymentRisk, 5, identityTestNow)
	_, err := NewRiskService(db).RunScoreCycle(identityTestNow)
	require.NoError(t, err)
	var record models.EnforcementRecord
	require.NoError(t, db.Where("end_user_id = ? AND triggered_by_tag = ?", id, models.EnforceTagQuotaAbuse).Take(&record).Error)
	return db, id, record
}

func TestAnAppealIsFiledOncePerOverQuotaRecord(t *testing.T) {
	db, id, record := setupAppealTest(t)
	appeals := NewAppealService(db)
	now := identityTestNow.Add(time.Hour)

	_, err := appeals.Submit("line-1", id, record.RecordID, "  ", now)
	require.ErrorIs(t, err, ErrAppealReasonInvalid)
	stranger := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err = appeals.Submit("line-1", stranger, record.RecordID, "不是我", now)
	require.ErrorIs(t, err, ErrEnforcementNotFound, "someone else's record reads as missing")
	anomaly, err := NewRiskService(db).ApplyFailStreak("line-1", stranger, now)
	require.NoError(t, err)
	_, err = appeals.Submit("line-1", stranger, anomaly.RecordID, "误判", now)
	require.ErrorIs(t, err, ErrAppealNotAllowed, "protocol anomalies have no appeal")

	appeal, err := appeals.Submit("line-1", id, record.RecordID, "家里两台电脑在用", now)
	require.NoError(t, err)
	require.Equal(t, AppealStageAccept, AppealStage(appeal))
	require.Equal(t, 25, appeal.ScoreThen, "the score the enforcement was judged at")
	signals, err := appeals.AppealSignals(appeal)
	require.NoError(t, err)
	require.Len(t, signals, 5)
	again, err := appeals.Submit("line-1", id, record.RecordID, "改个说法", now.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, appeal.AppealID, again.AppealID)
	require.Equal(t, "家里两台电脑在用", again.Reason, "the first reason stands")
}

func TestAnApprovedAppealOverturnsItsSignalsAndReleasesTheRecord(t *testing.T) {
	db, id, record := setupAppealTest(t)
	appeals := NewAppealService(db)
	now := identityTestNow.Add(time.Hour)
	appeal, err := appeals.Submit("line-1", id, record.RecordID, "家里两台电脑在用", now)
	require.NoError(t, err)

	require.ErrorIs(t, appeals.Resolve(appeal, models.AppealVerdictApproved, "owner-1", now), ErrAppealStage, "accept first")
	require.ErrorIs(t, appeals.Reply(appeal, "owner-1", now), ErrAppealStage)
	require.NoError(t, appeals.Accept(appeal, "owner-1", now))
	require.Equal(t, AppealStageResolve, AppealStage(appeal))
	require.ErrorIs(t, appeals.Accept(appeal, "owner-1", now), ErrAppealStage, "once")

	require.NoError(t, appeals.Resolve(appeal, models.AppealVerdictApproved, "owner-1", now.Add(time.Minute)))
	require.Equal(t, AppealStageReply, AppealStage(appeal))
	var released models.EnforcementRecord
	require.NoError(t, db.Take(&released, "record_id = ?", record.RecordID).Error)
	require.Equal(t, models.EnforceStatusReleased, released.Status)
	score, err := NewRiskService(db).TrustScoreOf("line-1", id, now.Add(2*time.Minute))
	require.NoError(t, err)
	require.Equal(t, 100, score.Score, "the overturned signals no longer count")
	signals, err := appeals.AppealSignals(appeal)
	require.NoError(t, err)
	require.True(t, signals[0].Overturned)

	// The result goes out in the neutral words for the verdict, and the appeal is done.
	require.NoError(t, appeals.Reply(appeal, "owner-1", now.Add(2*time.Minute)))
	require.Equal(t, AppealStageDone, AppealStage(appeal))
	var result models.PushMessage
	require.NoError(t, db.Where("end_user_id = ? AND scene = ?", id, models.PushSceneAppealResult).Take(&result).Error)
	require.Equal(t, DefaultAppealApprovedText, result.Content)
	require.Equal(t, models.PushPriorityMandatory, result.Priority)
	require.ErrorIs(t, appeals.Reply(appeal, "owner-1", now.Add(3*time.Minute)), ErrAppealStage)
}

func TestARejectedAppealKeepsTheEnforcementAndSaysSoInTheOwnersWords(t *testing.T) {
	db, id, record := setupAppealTest(t)
	appeals := NewAppealService(db)
	_, err := NewPushService(db).SaveSceneText("line-1", models.PushSceneAppealResult, models.AppealVerdictRejected, true, "申诉 {申诉号} 没有通过", identityTestNow)
	require.NoError(t, err)
	now := identityTestNow.Add(time.Hour)
	appeal, err := appeals.Submit("line-1", id, record.RecordID, "理由", now)
	require.NoError(t, err)
	require.NoError(t, appeals.Accept(appeal, "owner-1", now))
	require.NoError(t, appeals.Resolve(appeal, models.AppealVerdictRejected, "owner-1", now))
	var kept models.EnforcementRecord
	require.NoError(t, db.Take(&kept, "record_id = ?", record.RecordID).Error)
	require.Equal(t, models.EnforceStatusActive, kept.Status)
	require.NoError(t, appeals.Reply(appeal, "owner-1", now))
	var result models.PushMessage
	require.NoError(t, db.Where("end_user_id = ? AND scene = ?", id, models.PushSceneAppealResult).Take(&result).Error)
	require.Equal(t, "申诉 "+appeal.DisplayCode+" 没有通过", result.Content)
}

func TestTheConsoleListsAppealsByStageAndFindsThemByCode(t *testing.T) {
	db, id, record := setupAppealTest(t)
	appeals := NewAppealService(db)
	appeal, err := appeals.Submit("line-1", id, record.RecordID, "家里两台电脑在用", identityTestNow)
	require.NoError(t, err)
	list := func(stage, keyword string) []AppealView {
		t.Helper()
		items, total, err := appeals.List(AppealListFilter{AppIDs: []string{"line-1"}, Stage: stage, Keyword: keyword, Now: identityTestNow})
		require.NoError(t, err)
		require.EqualValues(t, len(items), total)
		return items
	}
	waiting := list(AppealStageAccept, "")
	require.Len(t, waiting, 1)
	require.Equal(t, appeal.DisplayCode, waiting[0].Code)
	require.Equal(t, models.EnforceRestrictDevice, waiting[0].Action)
	require.NotNil(t, waiting[0].User)
	require.Empty(t, list(AppealStageResolve, ""))
	require.Len(t, list("", appeal.DisplayCode), 1)
	require.Empty(t, list("", "nobody"))
	_, _, err = appeals.List(AppealListFilter{AppIDs: []string{"line-1"}, Stage: "lost"})
	require.ErrorIs(t, err, ErrAppealFilterInvalid)

	found, err := appeals.Find([]string{"line-1"}, "", appeal.DisplayCode)
	require.NoError(t, err)
	require.Equal(t, appeal.AppealID, found.AppealID)
	_, err = appeals.Find([]string{"line-1"}, "agent-zhang", appeal.DisplayCode)
	require.ErrorIs(t, err, ErrAppealNotFound, "not the agent's customer")
	require.NoError(t, db.Create(&models.User{UserID: "owner-1", Username: "owner", DisplayName: "会长甲"}).Error)
	require.NoError(t, appeals.Accept(found, "owner-1", identityTestNow))
	detail, err := appeals.Detail(found, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, "会长甲", detail.AcceptedBy)
	require.Equal(t, 25, detail.ScoreThen)
	require.Len(t, detail.Signals, 5)
}
