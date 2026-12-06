package services

import (
	"context"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// levelTestNow is early on Monday 5 October 2026 in business time; the day to settle is Sunday the
// 4th, and the week Monday 28 September to that Sunday.
var levelTestNow = time.Date(2026, 10, 5, 1, 0, 0, 0, biztime.GetBizLocation())

func levelTestDay(month time.Month, day int) time.Time {
	return time.Date(2026, month, day, 0, 0, 0, 0, biztime.GetBizLocation()).UTC()
}

func levelTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LevelPolicy{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.LevelCredit{},
		&models.LevelTrial{}, &models.EditionBase{}, &models.Edition{}, &models.TelemetryEvent{}, &models.Purchase{}))
	require.NoError(t, db.Create(&models.App{AppID: "line-1", Name: "绘图工坊", BillingMode: models.BillingModeTime}).Error)
	return db
}

// levelTestPolicy is a step curve to 1000 points: 0 · 250 · 500 · 750 · 1000.
func levelTestPolicy() models.LevelPolicy {
	return models.LevelPolicy{
		AppID: "line-1", LevelCount: 5, Strategy: models.LevelStrategyStep, TelemetryScoring: true,
		NormalPoints: 1, NormalMonthlyCap: 3, AdvancedPoints: 5, AdvancedMonthlyCap: 100,
		YuanPerPoint: 1, RenewalPoints: 50, SeniorityMonths: 1, SeniorityPoints: 7, PointsCap: 1000,
		DailyActivePoints: 2, WeeklyActivePoints: 10, ActiveMonthlyCap: 100,
		LapseResetDays: 7, HoldDays: 30, IdleDecayDays: 30, IdleDecayPercent: 10,
	}
}

func TestLevelThresholdsFollowTheStrategyCurve(t *testing.T) {
	policy := DefaultLevelPolicy("line-1")
	require.Equal(t, []int64{0, 380, 1060, 1950, 3000}, LevelThresholds(&policy))
	policy.Strategy = models.LevelStrategyStep
	require.Equal(t, []int64{0, 750, 1500, 2250, 3000}, LevelThresholds(&policy))
	policy.Strategy, policy.LevelCount, policy.PointsCap = models.LevelStrategyAccelerate, 3, 6000
	require.Equal(t, []int64{0, 1500, 6000}, LevelThresholds(&policy))

	thresholds := []int64{0, 250, 500}
	require.Equal(t, 2, levelFor(thresholds, 499))
	require.Equal(t, 3, levelFor(thresholds, 500))
	gap, ok := nextLevelGap(thresholds, 499)
	require.True(t, ok)
	require.EqualValues(t, 1, gap)
	_, ok = nextLevelGap(thresholds, 500)
	require.False(t, ok, "the top level has no next one")
}

func TestPaymentsAreKeptOnlyOnLinesWithLevelsAndRenewalsAreToldApart(t *testing.T) {
	db := levelTestDB(t)
	now := levelTestNow
	running, lapsed := now.Add(48*time.Hour), now.AddDate(0, 0, -10)

	require.NoError(t, recordLevelCreditInTx(db, levelCreditInput{appID: "line-1", endUserID: "alice", purchaseID: "p-0", paidMinor: 990, timeGrant: true}, now))
	var count int64
	require.NoError(t, db.Model(&models.LevelCredit{}).Count(&count).Error)
	require.Zero(t, count, "a line without user levels keeps no payments")

	policy := levelTestPolicy()
	require.NoError(t, db.Create(&policy).Error)
	for _, c := range []struct {
		purchase string
		before   *models.Entitlement
		renewal  bool
	}{
		{"p-1", &models.Entitlement{ExpiresAt: &running, ActiveTier: models.TimeTierMonth}, true},
		{"p-2", &models.Entitlement{ExpiresAt: &lapsed, ActiveTier: models.TimeTierMonth}, false},
		{"p-3", nil, false},
	} {
		require.NoError(t, recordLevelCreditInTx(db, levelCreditInput{appID: "line-1", endUserID: "alice", purchaseID: c.purchase, paidMinor: 990, timeGrant: true, before: c.before}, now))
		var credit models.LevelCredit
		require.NoError(t, db.Where("purchase_id = ?", c.purchase).Take(&credit).Error)
		require.Equal(t, c.renewal, credit.Renewal, c.purchase)
	}

	// A store card earns its share of what its order paid; a console or wholesale card earns nothing.
	require.NoError(t, db.Create(&[]models.Purchase{
		{PurchaseID: "store-1", AppID: "line-1", DisplayCode: "S1", ItemType: models.ItemTypeTime, ItemCode: "Mont", Channel: models.PurchaseChannelStore,
			AmountMinor: 3000, Currency: "CNY", Status: models.PurchaseStatusFulfilled, PurchasedAt: now},
		{PurchaseID: "sale-1", AppID: "line-1", DisplayCode: "W1", ItemType: models.ItemTypeTime, ItemCode: "Mont", Channel: models.PurchaseChannelWholesale,
			AmountMinor: 3000, Currency: "CNY", Status: models.PurchaseStatusFulfilled, PurchasedAt: now},
	}).Error)
	cards := []models.RedeemCode{}
	for i := 0; i < 3; i++ {
		cards = append(cards, models.RedeemCode{RedeemCodeID: uuid.NewString(), AppID: "line-1", PurchaseID: "store-1", Kind: models.RedeemCodeKindPaid,
			CodeHash: uuid.NewString(), ExpiresAt: now.AddDate(1, 0, 0), CreatedAt: now})
	}
	wholesale := models.RedeemCode{RedeemCodeID: uuid.NewString(), AppID: "line-1", PurchaseID: "sale-1", Kind: models.RedeemCodeKindPaid,
		CodeHash: uuid.NewString(), ExpiresAt: now.AddDate(1, 0, 0), CreatedAt: now}
	require.NoError(t, db.Create(&cards).Error)
	require.NoError(t, db.Create(&wholesale).Error)
	require.NoError(t, recordCardCreditInTx(db, &cards[0], "bob", Grant{Kind: GrantTime}, nil, now))
	require.NoError(t, recordCardCreditInTx(db, &wholesale, "bob", Grant{Kind: GrantTime}, nil, now))
	var bobs []models.LevelCredit
	require.NoError(t, db.Where("end_user_id = ?", "bob").Find(&bobs).Error)
	require.Len(t, bobs, 1)
	require.EqualValues(t, 1000, bobs[0].PaidMinor)

	require.NoError(t, revokeLevelCreditsInTx(db, "store-1", now))
	require.NoError(t, db.Where("end_user_id = ?", "bob").Take(&bobs[0]).Error)
	require.NotNil(t, bobs[0].RevokedAt)
}

func TestAnIdentityIsMarkedOnlineOncePerDay(t *testing.T) {
	db := levelTestDB(t)
	for i := 0; i < 3; i++ {
		require.NoError(t, MarkActive(context.Background(), db, "line-1", "mark-user", levelTestNow.Add(time.Duration(i)*time.Minute)))
	}
	require.NoError(t, MarkActive(context.Background(), db, "line-1", "mark-user", levelTestNow.AddDate(0, 0, 1)))
	var days []models.ActiveDay
	require.NoError(t, db.Where("end_user_id = ?", "mark-user").Order("day").Find(&days).Error)
	require.Len(t, days, 2)
	require.True(t, days[0].Day.Equal(levelDay(levelTestNow)))
}

func TestTheDailySettlementAddsTakesBackAndSetsLevels(t *testing.T) {
	db := levelTestDB(t)
	policy := levelTestPolicy()
	require.NoError(t, db.Create(&policy).Error)
	require.NoError(t, db.Create(&models.EditionBase{AppID: "line-1", FeatCodes: "basic"}).Error)
	require.NoError(t, db.Create(&[]models.Edition{
		{EditionID: "ed-pro", AppID: "line-1", Rank: 1, Code: "pro", Name: "专业版", Kind: models.EditionKindSale, FeatCodes: "export", TrialLevel: 2, TrialDays: 3},
		{EditionID: "ed-lab", AppID: "line-1", Rank: 2, Code: "lab", Name: "内测版", Kind: models.EditionKindBeta, FeatCodes: "lab", BetaMinLevel: 2},
	}).Error)
	require.NoError(t, db.Create(&models.TierFeatureMap{MapID: "map-1", AppID: "line-1", Tier: models.TimeTierMonth, FeatCodes: "cloud", UpdatedAt: levelTestNow}).Error)
	require.NoError(t, db.Create(&models.Pricing{PriceID: "price-1", AppID: "line-1", ItemType: models.ItemTypeFeatCode, ItemCode: "Feat:watermark",
		AmountMinor: 990, Currency: "CNY", Channels: "Store", CreatedAt: levelTestNow, UpdatedAt: levelTestNow}).Error)

	day := levelTestDay(time.October, 4)
	longAgo := levelTestNow.AddDate(-1, 0, 0)
	yesterday := day.Add(10 * time.Hour)
	idleSince := day.AddDate(0, 0, -30).Add(10 * time.Hour)
	seniorSince := levelTestDay(time.September, 4)
	expires := levelTestNow.AddDate(0, 0, 30)
	heldUntil := day.AddDate(0, 0, 10)
	gone := day.AddDate(0, 0, -5)
	require.NoError(t, db.Create(&[]models.EndUser{
		{EndUserID: "alice", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: longAgo, LastSeenAt: &yesterday, SeniorSince: &seniorSince},
		{EndUserID: "bob", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: longAgo, LastSeenAt: &yesterday},
		{EndUserID: "carol", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: longAgo, LastSeenAt: &idleSince, LevelPoints: 500, Level: 3, LevelHeldUntil: &gone},
		{EndUserID: "dave", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: longAgo, LastSeenAt: &yesterday, LevelPoints: 800, Level: 4, LevelHeldUntil: &heldUntil},
	}).Error)
	org := "org-1"
	require.NoError(t, db.Create(&models.Credential{CredentialID: "cred-bob", AppID: "line-1", EndUserID: "bob", OrganizationID: &org}).Error)
	require.NoError(t, db.Create(&models.Entitlement{EntitlementID: "ent-alice", AppID: "line-1", EndUserID: "alice", ActiveTier: models.TimeTierMonth,
		ExpiresAt: &expires, CreatedAt: longAgo, UpdatedAt: longAgo}).Error)

	// Alice: the whole week online; uses of features she holds, of one nobody sells, and of ones
	// sold that she does not hold; two payments, one a renewal; a month of seniority.
	for back := 0; back < 7; back++ {
		require.NoError(t, db.Create(&models.ActiveDay{EndUserID: "alice", Day: day.AddDate(0, 0, -back), AppID: "line-1"}).Error)
		require.NoError(t, db.Create(&models.ActiveDay{EndUserID: "bob", Day: day.AddDate(0, 0, -back), AppID: "line-1"}).Error)
	}
	at := day.Add(9 * time.Hour)
	uses := []struct {
		code   string
		offset time.Duration
	}{
		{"basic", 0}, {"basic", 30 * time.Second}, {"cloud", 0},
		{"free_thing", 0}, {"free_thing", 2 * time.Minute}, {"free_thing", 4 * time.Minute}, {"free_thing", 6 * time.Minute}, {"free_thing", 8 * time.Minute},
		{"watermark", 0}, {"lab", 0},
	}
	for _, use := range uses {
		require.NoError(t, db.Create(&models.TelemetryEvent{EventID: uuid.NewString(), AppID: "line-1", EndUserID: "alice", EventType: "use",
			FeatCode: use.code, Extra: "{}", OccurredAt: at.Add(use.offset), IngestedAt: at.Add(use.offset)}).Error)
	}
	require.NoError(t, db.Create(&[]models.LevelCredit{
		{CreditID: "c-renew", AppID: "line-1", EndUserID: "alice", PurchaseID: "p-1", PaidMinor: 1990, Renewal: true, CreatedAt: at},
		{CreditID: "c-big", AppID: "line-1", EndUserID: "alice", PurchaseID: "p-2", PaidMinor: 30000, CreatedAt: at},
		// Dave's refunded payment takes back what it earned when it was settled.
		{CreditID: "c-refund", AppID: "line-1", EndUserID: "dave", PurchaseID: "p-3", PaidMinor: 20000, Points: 200, CreatedAt: day.AddDate(0, 0, -3),
			SettledDay: ptrTime(day.AddDate(0, 0, -3)), RevokedAt: &at},
	}).Error)

	service := NewLevelService(db)
	require.NoError(t, service.SettleDay(&policy, day, levelTestNow))

	ledger := func(id string) *models.LevelLedger {
		var row models.LevelLedger
		if err := db.Where("end_user_id = ?", id).Take(&row).Error; err != nil {
			return nil
		}
		return &row
	}
	user := func(id string) models.EndUser {
		var row models.EndUser
		require.NoError(t, db.Where("end_user_id = ?", id).Take(&row).Error)
		return row
	}

	// Alice: advanced 2 uses (basic once a minute, cloud by her tier) = 10; normal capped at 3;
	// sold codes she lacks count nothing; active 2 + 10; payments 19 + 50 and 300; seniority 7.
	row := ledger("alice")
	require.NotNil(t, row)
	require.EqualValues(t, 10, row.AdvancedEarned)
	require.EqualValues(t, 3, row.NormalEarned)
	require.EqualValues(t, 12, row.ActiveEarned)
	require.EqualValues(t, 10+3+12+69+300+7, row.Earned)
	require.EqualValues(t, 401, row.Balance)
	require.Equal(t, 2, row.Level)
	alice := user("alice")
	require.EqualValues(t, 401, alice.LevelPoints)
	require.Equal(t, 2, alice.Level)
	require.True(t, alice.LevelHeldUntil.Equal(day.AddDate(0, 0, 31)), "a rise holds the level for the hold days")
	var trial models.LevelTrial
	require.NoError(t, db.Where("end_user_id = ?", "alice").Take(&trial).Error)
	require.Equal(t, "ed-pro", trial.EditionID)
	require.True(t, trial.EndsAt.Equal(levelTestNow.AddDate(0, 0, 3)))
	var renew models.LevelCredit
	require.NoError(t, db.Where("credit_id = ?", "c-renew").Take(&renew).Error)
	require.EqualValues(t, 69, renew.Points)
	require.NotNil(t, renew.SettledDay)

	// Bob holds an enterprise credential and takes no part.
	require.Nil(t, ledger("bob"))

	// Carol was idle 30 days and loses 10%; her hold is over, so she falls to the level her points reach.
	row = ledger("carol")
	require.NotNil(t, row)
	require.EqualValues(t, 50, row.Deducted)
	require.EqualValues(t, 450, row.Balance)
	require.Equal(t, 2, user("carol").Level)

	// Dave's refund takes 200 back, but his hold keeps his level.
	row = ledger("dave")
	require.NotNil(t, row)
	require.EqualValues(t, 200, row.Deducted)
	require.Equal(t, 4, row.Level)
	require.Equal(t, 4, user("dave").Level)
	var refunded models.LevelCredit
	require.NoError(t, db.Where("credit_id = ?", "c-refund").Take(&refunded).Error)
	require.NotNil(t, refunded.DeductedDay)

	// A second run of the same day changes nothing.
	require.NoError(t, service.SettleDay(&policy, day, levelTestNow))
	var rows int64
	require.NoError(t, db.Model(&models.LevelLedger{}).Count(&rows).Error)
	require.EqualValues(t, 3, rows)
	require.EqualValues(t, 401, user("alice").LevelPoints)

	// What Alice holds now: the trial edition's codes, and the beta edition's at level 2.
	rights, err := NewLinePolicyService(db).TerminalRightsFor(&models.App{AppID: "line-1", BillingMode: models.BillingModeTime},
		&Identity{EndUser: user("alice"), Entitlement: models.Entitlement{EndUserID: "alice", ActiveTier: models.TimeTierMonth, ExpiresAt: &expires}}, levelTestNow)
	require.NoError(t, err)
	require.Equal(t, []string{"basic", "cloud", "export", "lab"}, rights.FeatCodes)
	require.EqualValues(t, 99, *rights.NextLevelGap)

	view, err := service.IdentityLevel("line-1", "alice")
	require.NoError(t, err)
	require.True(t, view.Enabled)
	require.Equal(t, []LevelTrialView{{EditionName: "专业版", EndsAt: trial.EndsAt}}, view.Trials)
	require.Len(t, view.Ledger, 1)
	enterprise, err := service.IdentityLevel("line-1", "bob")
	require.NoError(t, err)
	require.False(t, enterprise.Enabled)
}

func TestSettlementCatchesUpAtMostAWeekAndStartsWithYesterday(t *testing.T) {
	db := levelTestDB(t)
	policy := levelTestPolicy()
	require.NoError(t, db.Create(&policy).Error)
	service := NewLevelService(db)

	settled, err := service.SettleDue(levelTestNow)
	require.NoError(t, err)
	require.Equal(t, 1, settled, "a line that just turned levels on starts with yesterday")
	settled, err = service.SettleDue(levelTestNow.Add(time.Hour))
	require.NoError(t, err)
	require.Zero(t, settled)

	long := levelTestDay(time.September, 1)
	require.NoError(t, db.Model(&models.LevelPolicy{}).Where("app_id = ?", "line-1").Update("settled_through", long).Error)
	settled, err = service.SettleDue(levelTestNow)
	require.NoError(t, err)
	require.Equal(t, levelCatchUpDays, settled)
	var stored models.LevelPolicy
	require.NoError(t, db.Take(&stored).Error)
	require.True(t, levelDay(*stored.SettledThrough).Equal(levelTestDay(time.October, 4)))
}

func TestRenewalPointsSkipZeroPaymentAndRespectMonthlyCap(t *testing.T) {
	db := levelTestDB(t)
	policy := levelTestPolicy()
	policy.RenewalPoints = 50
	policy.YuanPerPoint = 1
	require.NoError(t, db.Create(&policy).Error)

	day1 := levelTestDay(time.October, 2)
	day3 := levelTestDay(time.October, 4)
	nextMonthDay := levelTestDay(time.November, 2)
	running := day1.AddDate(0, 0, 10)
	longAgo := day1.AddDate(-1, 0, 0)

	require.NoError(t, db.Create(&models.EndUser{
		EndUserID: "farmer", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: longAgo,
	}).Error)
	require.NoError(t, db.Create(&models.Entitlement{
		EntitlementID: "ent-farmer", AppID: "line-1", EndUserID: "farmer",
		ActiveTier: models.TimeTierMonth, ExpiresAt: &running, CreatedAt: longAgo, UpdatedAt: longAgo,
	}).Error)

	// Zero-payment renewal must not be flagged as a renewal and must earn zero renewal points.
	require.NoError(t, recordLevelCreditInTx(db, levelCreditInput{
		appID: "line-1", endUserID: "farmer", purchaseID: "p-free", paidMinor: 0, timeGrant: true,
		before: &models.Entitlement{ExpiresAt: &running, ActiveTier: models.TimeTierMonth},
	}, day1.Add(time.Hour)))
	var freeCredit models.LevelCredit
	require.NoError(t, db.Take(&freeCredit, "purchase_id = ?", "p-free").Error)
	require.False(t, freeCredit.Renewal, "zero-payment purchases must not earn RenewalPoints")

	// Even if a zero-payment row has Renewal=true directly in storage, settlement must skip RenewalPoints.
	require.NoError(t, db.Create(&models.LevelCredit{
		CreditID: "c-free-forced", AppID: "line-1", EndUserID: "farmer", PurchaseID: "p-free-2",
		PaidMinor: 0, Renewal: true, CreatedAt: day1.Add(2 * time.Hour),
	}).Error)

	// Four paid micro-renewals (100 fen = 1 point each) on day1: only the first 2 earn RenewalPoints.
	for i := range 4 {
		require.NoError(t, db.Create(&models.LevelCredit{
			CreditID: "c-d1-" + string(rune('1'+i)), AppID: "line-1", EndUserID: "farmer",
			PurchaseID: "p-d1-" + string(rune('1'+i)), PaidMinor: 100, Renewal: true,
			CreatedAt: day1.Add(time.Duration(3+i) * time.Hour),
		}).Error)
	}
	service := NewLevelService(db)
	require.NoError(t, service.SettleDay(&policy, day1, day1.AddDate(0, 0, 1)))

	var farmer models.EndUser
	require.NoError(t, db.Take(&farmer, "end_user_id = ?", "farmer").Error)
	// 4 spend points + 2 * 50 renewal points = 104 (zero-payment credits earn 0; 3rd & 4th earn spend only).
	require.EqualValues(t, 104, farmer.LevelPoints)

	// Another paid renewal later in the same business month gets spend points only, no RenewalPoints.
	require.NoError(t, db.Create(&models.LevelCredit{
		CreditID: "c-d3-1", AppID: "line-1", EndUserID: "farmer", PurchaseID: "p-d3-1",
		PaidMinor: 100, Renewal: true, CreatedAt: day3.Add(time.Hour),
	}).Error)
	require.NoError(t, service.SettleDay(&policy, day3, day3.AddDate(0, 0, 1)))
	require.NoError(t, db.Take(&farmer, "end_user_id = ?", "farmer").Error)
	require.EqualValues(t, 105, farmer.LevelPoints, "monthly renewal cap holds across days in the same month")

	// Next business month resets the monthly renewal cap.
	require.NoError(t, db.Create(&models.LevelCredit{
		CreditID: "c-next-1", AppID: "line-1", EndUserID: "farmer", PurchaseID: "p-next-1",
		PaidMinor: 100, Renewal: true, CreatedAt: nextMonthDay.Add(time.Hour),
	}).Error)
	require.NoError(t, service.SettleDay(&policy, nextMonthDay, nextMonthDay.AddDate(0, 0, 1)))
	require.NoError(t, db.Take(&farmer, "end_user_id = ?", "farmer").Error)
	require.EqualValues(t, 156, farmer.LevelPoints, "next month earns 1 spend + 50 renewal points again")
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
