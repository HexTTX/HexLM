package services

import (
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func addSignals(t *testing.T, db *gorm.DB, appID, endUserID, signalType string, count int, at time.Time) {
	t.Helper()
	for range count {
		owner := endUserID
		require.NoError(t, db.Create(&models.RiskSignal{SignalID: uuid.NewString(), AppID: appID, SignalType: signalType, EndUserID: &owner, OccurredAt: at}).Error)
	}
}

func setupScoreLine(t *testing.T, db *gorm.DB, appID, riskLevel string) {
	t.Helper()
	require.NoError(t, db.AutoMigrate(&models.App{}))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: appID, UserID: "owner-1", Name: appID, RiskLevel: riskLevel}).Error)
}

func TestTheTrustScoreWearsOffAndNamesWhatTookItDown(t *testing.T) {
	now := identityTestNow
	overturned := now
	score := trustScore(100, []models.RiskSignal{
		{SignalType: models.SignalConcurrentDevice, OccurredAt: now},
		{SignalType: models.SignalReqPattern, OccurredAt: now.Add(-84 * time.Hour)},
		{SignalType: models.SignalPaymentRisk, OccurredAt: now, OverturnedAt: &overturned},
		{SignalType: models.SignalGeoJump, OccurredAt: now.Add(-8 * 24 * time.Hour)},
		{SignalType: models.SignalFailStreak, OccurredAt: now},
	}, now)
	require.Equal(t, 83, score.Score, "10 now and half of 15 three and a half days ago; overturned, worn off and unscored count nothing")
	require.Equal(t, models.EnforceTagQuotaAbuse, score.Tag)
	require.Len(t, score.Signals, 2)
	require.Equal(t, 8, score.Signals[1].Deducted, "rounded up for the page")

	bot := trustScore(60, []models.RiskSignal{{SignalType: models.SignalReqPattern, OccurredAt: now}, {SignalType: models.SignalGeoJump, OccurredAt: now}}, now)
	require.Equal(t, 40, bot.Score)
	require.Equal(t, models.EnforceTagBotTraffic, bot.Tag, "the request pattern took off more than the rest")
	clean := trustScore(80, nil, now)
	require.Equal(t, 80, clean.Score)
	require.Empty(t, clean.Tag)
}

func TestTheTiersMoveWithTheLinesRiskLevel(t *testing.T) {
	for _, tc := range []struct {
		score int
		level string
		tier  int
	}{
		{60, "standard", tierNone}, {59, "standard", tierNotify}, {39, "standard", tierRestrict}, {19, "standard", tierDrop},
		{59, "relaxed", tierNone}, {49, "relaxed", tierNotify}, {69, "strict", tierNotify}, {29, "strict", tierDrop},
	} {
		require.Equal(t, tc.tier, scoreTier(tc.score, tc.level), "%d on %s", tc.score, tc.level)
	}
}

func TestTheScoreCycleEnforcesEachHeavierTierOnce(t *testing.T) {
	db := setupRiskTestDB(t)
	setupScoreLine(t, db, "line-1", "standard")
	risk := NewRiskService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	now := identityTestNow
	openRiskSession(t, "line-1", id, "s-quota", now)

	// 100 less five payment risks of 15 is 25: below the restriction line.
	addSignals(t, db, "line-1", id, models.SignalPaymentRisk, 5, now)
	written, err := risk.RunScoreCycle(now)
	require.NoError(t, err)
	require.Equal(t, 1, written)
	var records []models.EnforcementRecord
	require.NoError(t, db.Where("end_user_id = ?", id).Find(&records).Error)
	require.Len(t, records, 1)
	require.Equal(t, models.EnforceRestrictDevice, records[0].Action)
	require.Equal(t, models.EnforceTagQuotaAbuse, records[0].TriggeredByTag)
	notices := pendingNotices(t, db, "line-1", id)
	require.Len(t, notices, 1)
	require.Equal(t, "检测到异常使用，账号暂时不能免费更换新设备，到期后自动恢复。", notices[0].Content)

	written, err = risk.RunScoreCycle(now.Add(5 * time.Minute))
	require.NoError(t, err)
	require.Zero(t, written, "the tier already runs")

	// One more takes it to 10: a drop, which ends the sessions and refuses sign-ins until it ends.
	addSignals(t, db, "line-1", id, models.SignalPaymentRisk, 1, now)
	written, err = risk.RunScoreCycle(now.Add(10 * time.Minute))
	require.NoError(t, err)
	require.Equal(t, 1, written)
	drop, err := risk.RunningDrop("line-1", id, now.Add(11*time.Minute))
	require.NoError(t, err)
	require.NotNil(t, drop)
	require.Equal(t, models.EnforceTagQuotaAbuse, drop.TriggeredByTag)
	_, err = termsession.Default().Get("s-quota", now.Add(11*time.Minute))
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended)
	require.Equal(t, termsession.EndDropped, ended.Reason)
	require.True(t, ended.RetryAfter.Equal(*drop.ExpiresAt), "the terminal is told when the drop runs out")
	none, err := risk.RunningDrop("line-1", id, drop.ExpiresAt.Add(time.Second))
	require.NoError(t, err)
	require.Nil(t, none)

	view, err := risk.TrustScoreOf("line-1", id, now.Add(11*time.Minute))
	require.NoError(t, err)
	require.Equal(t, 10, view.Score)
	require.Len(t, view.Signals, 6)
}

func TestMachineTrafficIsSlowedRatherThanRestricted(t *testing.T) {
	db := setupRiskTestDB(t)
	setupScoreLine(t, db, "line-1", "standard")
	risk := NewRiskService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	now := identityTestNow
	openRiskSession(t, "line-1", id, "s-bot", now)
	addSignals(t, db, "line-1", id, models.SignalReqPattern, 5, now)

	written, err := risk.RunScoreCycle(now)
	require.NoError(t, err)
	require.Equal(t, 1, written)
	throttled, err := risk.Throttled("line-1", id, now)
	require.NoError(t, err)
	require.True(t, throttled)
	require.True(t, liveSession(t, "s-bot", now).Throttled, "live sessions slow down at once")
	notices := pendingNotices(t, db, "line-1", id)
	require.Len(t, notices, 1)
	require.True(t, strings.Contains(notices[0].Content, "被放慢请求"))
}

func TestPaymentRiskCountsRefundsOfTheWindow(t *testing.T) {
	db := setupRiskTestDB(t)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	refund := func(purchasedAt time.Time) string {
		purchase := models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelInApp, EndUserID: &id, ItemType: models.ItemTypeTime,
			ItemCode: models.TimeTierMonth, AmountMinor: 990, Status: models.PurchaseStatusRefunded}
		PreparePurchase(&purchase, purchasedAt)
		require.NoError(t, db.Create(&purchase).Error)
		return purchase.PurchaseID
	}
	now := identityTestNow
	old := refund(now.AddDate(0, 0, -40))
	require.NoError(t, recordPaymentRiskInTx(db, old, now))
	first := refund(now.AddDate(0, 0, -2))
	require.NoError(t, recordPaymentRiskInTx(db, first, now))
	require.Zero(t, countSignals(t, db, id, models.SignalPaymentRisk), "one refund inside the window")
	second := refund(now)
	require.NoError(t, recordPaymentRiskInTx(db, second, now))
	require.EqualValues(t, 1, countSignals(t, db, id, models.SignalPaymentRisk))
	third := refund(now)
	require.NoError(t, recordPaymentRiskInTx(db, third, now.Add(time.Hour)))
	require.EqualValues(t, 1, countSignals(t, db, id, models.SignalPaymentRisk), "once a day")
}

func TestMachineLikeRequestTimingIsSeen(t *testing.T) {
	bar := config.DefaultRiskSignals
	book := &patternBook{sessions: map[string][]time.Time{}}
	start := identityTestNow
	judged := false
	for i := range bar.PatternMinRequests {
		judged = book.add("even", start.Add(time.Duration(i)*10*time.Second), 10*time.Minute, bar)
	}
	require.True(t, judged, "twenty requests ten seconds apart")
	require.Empty(t, book.sessions["even"], "a judged run starts over")

	judged = false
	for i := range bar.PatternMinRequests {
		gap := time.Duration(i*i) * time.Second
		judged = judged || book.add("human", start.Add(gap), 10*time.Minute, bar)
	}
	require.False(t, judged)
	require.InDelta(t, 0, intervalSpread([]time.Time{start, start.Add(time.Second), start.Add(2 * time.Second)}), 1e-9)
}

func TestProvinceJumpsAndCrowdedSourcesAreSeen(t *testing.T) {
	now := identityTestNow
	provinces := &provinceBook{seen: map[string]provinceSeen{}}
	require.False(t, provinces.jumped("a", "上海", now, time.Hour))
	require.False(t, provinces.jumped("a", "上海", now.Add(time.Minute), time.Hour))
	require.True(t, provinces.jumped("a", "广东", now.Add(30*time.Minute), time.Hour))
	require.False(t, provinces.jumped("a", "北京", now.Add(3*time.Hour), time.Hour), "the window passed")

	sources := &sourceBook{sources: map[string]map[string]time.Time{}}
	for i := range 3 {
		require.Equal(t, i+1, sources.count("line|1.2.3.4", string(rune('a'+i)), now, 24*time.Hour))
	}
	require.Equal(t, 3, sources.count("line|1.2.3.4", "a", now.Add(time.Hour), 24*time.Hour), "the same identity counts once")
	require.Equal(t, 1, sources.count("line|1.2.3.4", "d", now.Add(26*time.Hour), 24*time.Hour), "a day later the others are gone")
}

func TestADeviceSharedByTooManyIdentitiesIsSeen(t *testing.T) {
	db := setupRiskTestDB(t)
	var last string
	for range 6 {
		last = newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
		require.NoError(t, db.Create(&models.ReissueCredential{ChainID: uuid.NewString(), ReissueKeyID: uuid.NewString(), EndUserID: last,
			AppID: "line-1", DeviceID: "dev-shared", ExpiresAt: identityTestNow.Add(time.Hour), CreatedAt: identityTestNow}).Error)
	}
	NewRiskService(db).ObserveAuth(t.Context(), AuthObservation{AppID: "line-1", EndUserID: last, DeviceID: "dev-shared", Now: identityTestNow})
	require.EqualValues(t, 1, countSignals(t, db, last, models.SignalLinkDensity))
	enterprise := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	NewRiskService(db).ObserveAuth(t.Context(), AuthObservation{AppID: "line-1", EndUserID: enterprise, DeviceID: "dev-shared", Enterprise: true, Now: identityTestNow})
	require.Zero(t, countSignals(t, db, enterprise, models.SignalLinkDensity), "enterprise identities are not counted")
}
