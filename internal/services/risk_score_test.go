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

	// Enterprise identities also record link-density signals for admin audit visibility while
	// remaining exempt from automated score enforcement.
	enterprise := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	NewRiskService(db).ObserveAuth(t.Context(), AuthObservation{AppID: "line-1", EndUserID: enterprise, DeviceID: "dev-shared", Enterprise: true, Now: identityTestNow})
	require.EqualValues(t, 1, countSignals(t, db, enterprise, models.SignalLinkDensity))
}

func TestLinkDensityWeightCanReachNotifyAndRestrictTiers(t *testing.T) {
	require.Equal(t, 15, config.DefaultRiskScore.LinkDensity)
	require.Equal(t, 15, config.GetRiskScore().LinkDensity)

	now := identityTestNow
	daily := make([]models.RiskSignal, 0, 7)
	for day := range 7 {
		daily = append(daily, models.RiskSignal{
			SignalType: models.SignalLinkDensity,
			OccurredAt: now.Add(-time.Duration(day) * 24 * time.Hour),
		})
	}
	// Under 7-day linear decay, 7 daily hits deduct 15*(7+6+5+4+3+2+1)/7 = 60 -> score 40.
	sevenDays := trustScore(config.DefaultRiskScore.StartAccount, daily, now)
	require.Equal(t, 40, sevenDays.Score)
	require.Equal(t, tierNotify, scoreTier(sevenDays.Score, "standard"))
	require.Equal(t, tierRestrict, scoreTier(sevenDays.Score, "strict"))

	// Even 5 daily hits drop a fresh account below NotifyBelow (60) and trigger EnforceNotify.
	db := setupRiskTestDB(t)
	setupScoreLine(t, db, "line-link", "standard")
	id := newOAuthIdentity(t, db, "line-link").EndUser.EndUserID
	for day := range 5 {
		addSignals(t, db, "line-link", id, models.SignalLinkDensity, 1, now.Add(-time.Duration(day)*24*time.Hour))
	}
	risk := NewRiskService(db)
	view, err := risk.TrustScoreOf("line-link", id, now)
	require.NoError(t, err)
	require.Less(t, view.Score, config.DefaultRiskScore.NotifyBelow)

	written, err := risk.RunScoreCycle(now)
	require.NoError(t, err)
	require.Equal(t, 1, written)
	var record models.EnforcementRecord
	require.NoError(t, db.Where("end_user_id = ?", id).Take(&record).Error)
	require.Equal(t, models.EnforceNotify, record.Action)
}

func TestMachineLikeDetectionCatchesJitteredPollingAndSustainedBursts(t *testing.T) {
	bar := config.DefaultRiskSignals
	start := identityTestNow

	// Uniform +/-20% jittered polling around 10s ([8s, 12s], CV ~0.13 >= 0.1) evades CV-only
	// detection but clusters inside [0.75*median, 1.25*median] and is caught by 2*PatternMinRequests.
	jitterBook := &patternBook{sessions: map[string][]time.Time{}}
	jitterGaps := []time.Duration{
		8000 * time.Millisecond, 12000 * time.Millisecond, 8500 * time.Millisecond,
		11500 * time.Millisecond, 9000 * time.Millisecond, 11000 * time.Millisecond,
		9500 * time.Millisecond, 10500 * time.Millisecond, 10000 * time.Millisecond,
	}
	jitterTimes := make([]time.Time, 0, 2*bar.PatternMinRequests)
	cur := start
	judged := false
	for i := range 2 * bar.PatternMinRequests {
		jitterTimes = append(jitterTimes, cur)
		if jitterBook.add("jitter-bot", cur, 10*time.Minute, bar) {
			judged = true
		}
		cur = cur.Add(jitterGaps[i%len(jitterGaps)])
	}
	require.GreaterOrEqual(t, intervalSpread(jitterTimes), bar.PatternMaxCV, "fixture must evade CV-only check")
	require.True(t, judged, "+/-20% jittered bot polling must be detected")
	require.Empty(t, jitterBook.sessions["jitter-bot"], "a judged run starts over")

	// Sustained high-rate burst (>= PatternMinRequests with avg interval < 1.5s) is caught even
	// with uneven jittered gaps whose CV exceeds 0.1.
	burstBook := &patternBook{sessions: map[string][]time.Time{}}
	burstGaps := []time.Duration{400 * time.Millisecond, 1200 * time.Millisecond, 600 * time.Millisecond, 1400 * time.Millisecond}
	cur = start
	judged = false
	for i := range bar.PatternMinRequests {
		if burstBook.add("burst-bot", cur, 10*time.Minute, bar) {
			judged = true
		}
		cur = cur.Add(burstGaps[i%len(burstGaps)])
	}
	require.True(t, judged, "sustained high-rate burst must be detected")

	// Irregular human-like traffic over 45 requests (spread across varied pauses) is not flagged.
	humanBook := &patternBook{sessions: map[string][]time.Time{}}
	humanGaps := []time.Duration{
		2 * time.Second, 18 * time.Second, 5 * time.Second, 31 * time.Second, 3 * time.Second,
		11 * time.Second, 27 * time.Second, 4 * time.Second, 14 * time.Second, 40 * time.Second,
	}
	cur = start
	judged = false
	for i := range 45 {
		if humanBook.add("human-long", cur, 10*time.Minute, bar) {
			judged = true
		}
		cur = cur.Add(humanGaps[i%len(humanGaps)])
	}
	require.False(t, judged, "irregular human-like intervals must not trigger")
}

func TestObserveOnlineUsesStricterLineSessionQuota(t *testing.T) {
	db := setupRiskTestDB(t)
	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))

	require.NoError(t, db.AutoMigrate(&models.App{}))
	quotaTwo := 2
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "line-strict-cap", UserID: "owner-1", Name: "strict-cap", RiskLevel: "standard", SessionQuota: &quotaTwo,
	}).Error)
	quotaTen := 10
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "line-wide-cap", UserID: "owner-1", Name: "wide-cap", RiskLevel: "standard", SessionQuota: &quotaTen,
	}).Error)

	risk := NewRiskService(db)
	now := identityTestNow

	// Strict line (SessionQuota=2 < global DeviceCap=4): 3 live sessions must trigger the signal.
	strictUser := newOAuthIdentity(t, db, "line-strict-cap").EndUser.EndUserID
	for i := range 3 {
		openRiskSession(t, "line-strict-cap", strictUser, "strict-s-"+uuid.NewString(), now.Add(time.Duration(i)*time.Second))
	}
	risk.ObserveOnline(termsession.Session{AppID: "line-strict-cap", EndUserID: strictUser, SessionID: "s-obs"}, now)
	require.EqualValues(t, 1, countSignals(t, db, strictUser, models.SignalConcurrentDevice))

	// Wide line (SessionQuota=10 > global DeviceCap=4): global cap of 4 still bounds the signal.
	wideUser := newOAuthIdentity(t, db, "line-wide-cap").EndUser.EndUserID
	for i := range 5 {
		openRiskSession(t, "line-wide-cap", wideUser, "wide-s-"+uuid.NewString(), now.Add(time.Duration(i)*time.Second))
	}
	risk.ObserveOnline(termsession.Session{AppID: "line-wide-cap", EndUserID: wideUser, SessionID: "s-obs-w"}, now)
	require.EqualValues(t, 1, countSignals(t, db, wideUser, models.SignalConcurrentDevice))
}

func TestObserveSessionSourceDetectsIPDriftAndProvinceJump(t *testing.T) {
	db := setupRiskTestDB(t)
	risk := NewRiskService(db)
	now := identityTestNow

	originalRegions := ipRegionServices
	ipRegionServices = newIPRegionRegistry(func() (*IPRegionService, error) {
		return newIPRegionService(&fakeIPRegionLookup{regions: map[string]string{
			"198.51.100.1": "中国|上海市|上海市|电信|CN",
			"198.51.100.2": "中国|上海市|上海市|电信|CN",
			"198.51.100.3": "中国|上海市|上海市|电信|CN",
			"198.51.100.4": "中国|上海市|上海市|电信|CN",
			"203.0.113.10": "中国|上海市|上海市|电信|CN",
			"203.0.113.20": "中国|广东省|深圳市|电信|CN",
		}}), nil
	})
	require.NoError(t, ipRegionServices.Init())
	t.Cleanup(func() { ipRegionServices = originalRegions })

	// 1) IP drift on a single session: same IP / same IPv6 /64 is ignored; 3 distinct drifted
	// sources inside GeoWindowMinutes trigger SignalGeoJump.
	driftUser := newOAuthIdentity(t, db, "line-drift").EndUser.EndUserID
	driftSess := termsession.Session{
		SessionID: "sess-drift-" + uuid.NewString(),
		AppID:     "line-drift",
		EndUserID: driftUser,
		IP:        "198.51.100.1",
	}
	risk.ObserveSessionSource(driftSess, "198.51.100.1", now)
	risk.ObserveSessionSource(driftSess, "198.51.100.2", now.Add(time.Minute))
	risk.ObserveSessionSource(driftSess, "198.51.100.3", now.Add(2*time.Minute))
	require.Zero(t, countSignals(t, db, driftUser, models.SignalGeoJump), "fewer than 3 drifted sources")
	risk.ObserveSessionSource(driftSess, "198.51.100.4", now.Add(3*time.Minute))
	require.EqualValues(t, 1, countSignals(t, db, driftUser, models.SignalGeoJump))

	// 2) Mid-session cross-province jump from Shanghai (recorded at sign-in) to Guangdong.
	jumpUser := newOAuthIdentity(t, db, "line-drift").EndUser.EndUserID
	risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-drift", EndUserID: jumpUser, Source: "203.0.113.10", Now: now})
	jumpSess := termsession.Session{
		SessionID: "sess-jump-" + uuid.NewString(),
		AppID:     "line-drift",
		EndUserID: jumpUser,
		IP:        "203.0.113.10",
	}
	risk.ObserveSessionSource(jumpSess, "203.0.113.20", now.Add(15*time.Minute))
	require.EqualValues(t, 1, countSignals(t, db, jumpUser, models.SignalGeoJump))
}

func TestEnterprisePerUserSignalsAreObservedWithoutAutomatedEnforcement(t *testing.T) {
	db := setupRiskTestDB(t)
	setupScoreLine(t, db, "line-ent", "standard")
	require.NoError(t, db.AutoMigrate(&models.Organization{}))
	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))

	now := identityTestNow
	perUserOrg := models.Organization{
		OrganizationID: "org-per-user", AppID: "line-ent", Name: "Acme PerUser",
		SeatCap: 10, MemberMode: models.OrgMemberPerUser, Status: models.OrgStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}
	sharedOrg := models.Organization{
		OrganizationID: "org-shared", AppID: "line-ent", Name: "Acme Shared",
		SeatCap: 10, MemberMode: models.OrgMemberShared, Status: models.OrgStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, db.Create(&perUserOrg).Error)
	require.NoError(t, db.Create(&sharedOrg).Error)

	// Per-user enterprise identity: ObserveOnline, ObserveDaily, ObserveSessionSource, and
	// ObserveAuth all write RiskSignal rows for admin visibility, but RunScoreCycle never enforces.
	entID := newOAuthIdentity(t, db, "line-ent").EndUser.EndUserID
	require.NoError(t, db.Model(&models.Credential{}).Where("end_user_id = ?", entID).
		Update("organization_id", perUserOrg.OrganizationID).Error)

	risk := NewRiskService(db)
	for i := range 5 {
		_, err := store.Create(termsession.Session{
			SessionID: "ent-s-" + uuid.NewString(), AppID: "line-ent", EndUserID: entID,
			OrganizationID: perUserOrg.OrganizationID, SeatKey: entID, ChainID: "chain-" + uuid.NewString(),
			CreatedAt: now.Add(time.Duration(i) * time.Second), LastSeenAt: now,
			ExpiresAt: now.Add(time.Hour), HardExpiresAt: now.Add(time.Hour),
		}, 0, now)
		require.NoError(t, err)
	}
	entSession := termsession.Session{
		SessionID: "ent-obs-" + uuid.NewString(), AppID: "line-ent", EndUserID: entID,
		OrganizationID: perUserOrg.OrganizationID, SeatKey: entID, IP: "198.51.100.1",
	}
	risk.ObserveOnline(entSession, now)
	require.EqualValues(t, 1, countSignals(t, db, entID, models.SignalConcurrentDevice))

	risk.ObserveSessionSource(entSession, "198.51.100.2", now.Add(time.Minute))
	risk.ObserveSessionSource(entSession, "198.51.100.3", now.Add(2*time.Minute))
	risk.ObserveSessionSource(entSession, "198.51.100.4", now.Add(3*time.Minute))
	require.EqualValues(t, 1, countSignals(t, db, entID, models.SignalGeoJump))

	// Even with heavy signals driving the score to 0, RunScoreCycle must not enforce on enterprise.
	addSignals(t, db, "line-ent", entID, models.SignalPaymentRisk, 8, now)
	view, err := risk.TrustScoreOf("line-ent", entID, now)
	require.NoError(t, err)
	require.Zero(t, view.Score)

	written, err := risk.RunScoreCycle(now)
	require.NoError(t, err)
	require.Zero(t, written)
	var enforcements int64
	require.NoError(t, db.Model(&models.EnforcementRecord{}).Where("end_user_id = ?", entID).Count(&enforcements).Error)
	require.Zero(t, enforcements, "enterprise identities must never receive automated score enforcement")

	// Shared-credential enterprise org with SeatCap=10 must not false-positive at 5 live sessions.
	sharedID := newOAuthIdentity(t, db, "line-ent").EndUser.EndUserID
	require.NoError(t, db.Model(&models.Credential{}).Where("end_user_id = ?", sharedID).
		Update("organization_id", sharedOrg.OrganizationID).Error)
	for i := range 5 {
		_, err := store.Create(termsession.Session{
			SessionID: "shared-s-" + uuid.NewString(), AppID: "line-ent", EndUserID: sharedID,
			OrganizationID: sharedOrg.OrganizationID, ChainID: "chain-" + uuid.NewString(),
			CreatedAt: now.Add(time.Duration(i) * time.Second), LastSeenAt: now,
			ExpiresAt: now.Add(time.Hour), HardExpiresAt: now.Add(time.Hour),
		}, 0, now)
		require.NoError(t, err)
	}
	risk.ObserveOnline(termsession.Session{
		SessionID: "shared-obs", AppID: "line-ent", EndUserID: sharedID, OrganizationID: sharedOrg.OrganizationID,
	}, now)
	require.Zero(t, countSignals(t, db, sharedID, models.SignalConcurrentDevice))
}
