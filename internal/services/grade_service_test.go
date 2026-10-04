package services

import (
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var gradeLadder = models.AgentRateLadder{
	{ThresholdMinor: 0, RateBps: 500},
	{ThresholdMinor: 100000, RateBps: 800, KeepMinor: 60000},
	{ThresholdMinor: 300000, RateBps: 1000, KeepMinor: 200000},
}

func TestAPeriodMovesUpAtOnceAndDownAfterTwoPeriodsUnderTheKeepLine(t *testing.T) {
	for _, tc := range []struct {
		name     string
		previous models.AgentPeriod
		net      int64
		want     gradeStep
	}{
		{"a first period reaching the second threshold", models.AgentPeriod{}, 150000, gradeStep{grade: 2, rateBps: 800}},
		{"reaching a higher threshold skips straight to it", models.AgentPeriod{Grade: 1}, 350000, gradeStep{grade: 3, rateBps: 1000}},
		{"one period under the keep line counts", models.AgentPeriod{Grade: 3}, 150000, gradeStep{grade: 3, low: 1, rateBps: 1000}},
		{"two in a row take one grade down", models.AgentPeriod{Grade: 3, LowStreak: 1}, 100, gradeStep{grade: 2, rateBps: 800}},
		{"between the keep line and the threshold holds and starts again", models.AgentPeriod{Grade: 3, LowStreak: 1}, 250000, gradeStep{grade: 3, rateBps: 1000}},
		{"going up clears the count", models.AgentPeriod{Grade: 2, LowStreak: 1}, 500000, gradeStep{grade: 3, rateBps: 1000}},
		{"the first grade has no keep line", models.AgentPeriod{Grade: 1}, -500, gradeStep{grade: 1, rateBps: 500, zero: 1}},
		{"a ladder that shrank is read from its top", models.AgentPeriod{Grade: 5}, 250000, gradeStep{grade: 3, rateBps: 1000}},
		{"zero sales for the limit stop the links and start again", models.AgentPeriod{Grade: 1, ZeroStreak: 2}, 0, gradeStep{grade: 1, rateBps: 500, stopLinks: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, nextGrade(tc.previous, gradeLadder, tc.net, 3))
		})
	}
	require.Equal(t, gradeStep{zero: 1}, nextGrade(models.AgentPeriod{}, nil, 0, 3), "no ladder, no grade")
	require.EqualValues(t, 1000, gradeRate(gradeLadder, 7))
	require.EqualValues(t, 500, gradeRate(gradeLadder, 0))
	require.Zero(t, gradeRate(nil, 2))
}

// month is the first instant of a month in the business time zone.
func month(year int, m time.Month) time.Time {
	return time.Date(year, m, 1, 0, 0, 0, 0, biztime.GetBizLocation())
}

// setupGrades is the commission fixture with every agent created in October 2026.
func setupGrades(t *testing.T) *commissionFixture {
	t.Helper()
	f := setupCommission(t)
	require.NoError(t, f.db.Model(&models.Agent{}).Where("1 = 1").Update("created_at", month(2026, 10).Add(time.Hour)).Error)
	return f
}

func (f *commissionFixture) periodsOf(t *testing.T, agentID string) []models.AgentPeriod {
	t.Helper()
	periods, err := NewGradeService(f.db).Periods(agentID)
	require.NoError(t, err)
	return periods
}

func TestTheMonthsNetCountsTheTeamTheirWholesaleAndTheirRefunds(t *testing.T) {
	f := setupGrades(t)
	at := month(2026, 10).AddDate(0, 0, 3)
	sold := createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 2990,
		SoldByAgentID: ptr("agent-zhang"), FulfilledAt: &at})
	createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelInApp, AmountMinor: 990, SoldByAgentID: ptr("agent-zhang"), FulfilledAt: &at})
	createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelWholesale, AmountMinor: 10000, BuyerAgentID: ptr("agent-li"), FulfilledAt: &at})
	createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelIssue, AmountMinor: 0, SoldByAgentID: ptr("agent-zhang"), FulfilledAt: &at})
	november := month(2026, 11).AddDate(0, 0, 2)
	createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 5000, SoldByAgentID: ptr("agent-zhang"), FulfilledAt: &november})
	resolved := at.Add(time.Hour)
	require.NoError(t, f.db.Create(&models.RefundAsk{AskID: "ra-grade", DisplayCode: "GRADE001", PurchaseID: sold.PurchaseID, AppID: "line-1",
		Origin: models.RefundOriginOwner, Status: models.RefundAskRefunded, SubmittedAt: at, ResolvedAt: &resolved}).Error)

	team, err := agentTeam(f.db, "agent-wang")
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"agent-wang", "agent-li", "agent-zhang"}, team)
	for agentID, want := range map[string]int64{"agent-zhang": 990, "agent-li": 10990, "agent-wang": 10990} {
		team, err := agentTeam(f.db, agentID)
		require.NoError(t, err)
		net, err := teamNet(f.db, team, models.CurrencyCNY, month(2026, 10), month(2026, 11))
		require.NoError(t, err)
		require.Equal(t, want, net, agentID)
	}
}

func TestClosingWritesEachFinishedMonthOnceAndStopsLinksAfterMonthsWithoutSales(t *testing.T) {
	f := setupGrades(t)
	grades := NewGradeService(f.db)
	at := month(2026, 10).AddDate(0, 0, 3)
	createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 1200000, SoldByAgentID: ptr("agent-zhang"), FulfilledAt: &at})

	written, err := grades.Close(month(2026, 10).AddDate(0, 0, 20))
	require.NoError(t, err)
	require.Zero(t, written, "October is not over")
	written, err = grades.Close(month(2026, 11).Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, 3, written)
	written, err = grades.Close(month(2026, 11).Add(2 * time.Hour))
	require.NoError(t, err)
	require.Zero(t, written, "a month is written once")

	october := f.periodsOf(t, "agent-zhang")[0]
	require.True(t, october.PeriodStart.Equal(month(2026, 10)))
	require.EqualValues(t, 1200000, october.NetGMVMinor)
	require.Equal(t, 2, october.Grade, "12000 yuan reaches the second threshold")
	require.EqualValues(t, 1000, october.NextRateBps, "zhang's second rung pays 10%")
	require.Equal(t, 2, f.periodsOf(t, "agent-wang")[0].Grade, "his downline's sales count for him")

	// Three empty months stop the links and start the count again.
	written, err = grades.Close(month(2027, 2).Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, 9, written, "November to January for each, in order")
	periods := f.periodsOf(t, "agent-zhang")
	require.Len(t, periods, 4)
	require.Equal(t, []int{0, 2, 1}, []int{periods[0].ZeroStreak, periods[1].ZeroStreak, periods[2].ZeroStreak})
	require.Equal(t, 2, periods[2].Grade, "one month under the keep line holds the grade")
	require.Equal(t, 1, periods[1].Grade, "two in a row take it down")
	require.Equal(t, 1, periods[0].Grade)
	var link models.StoreLink
	require.NoError(t, f.db.Where("store_id = ?", f.agentStore).Take(&link).Error)
	require.Equal(t, models.StoreLinkRetired, link.Status)
}

func TestCommissionsReadTheCurrentGradeOnTheLadderAsItIsNow(t *testing.T) {
	f := setupGrades(t)
	chainRate := func(now time.Time) int64 {
		chain, err := commissionChain(f.db, "agent-zhang", now)
		require.NoError(t, err)
		return chain[0].rateBps
	}
	require.EqualValues(t, 500, chainRate(month(2026, 11)), "the first grade before any period")

	require.NoError(t, f.db.Create(&models.AgentPeriod{PeriodID: uuid.NewString(), AgentID: "agent-zhang", Currency: models.CurrencyCNY,
		NetGMVMinor: 1200000, Grade: 2, NextRateBps: 1000, PeriodStart: month(2026, 10), CreatedAt: month(2026, 11)}).Error)
	require.EqualValues(t, 500, chainRate(month(2026, 10).AddDate(0, 0, 20)), "October's own period does not count in October")
	require.EqualValues(t, 1000, chainRate(month(2026, 11).AddDate(0, 0, 5)))

	ladder := models.AgentRateLadder{{RateBps: 500}, {ThresholdMinor: 1000000, RateBps: 1200, KeepMinor: 500000}}
	require.NoError(t, f.db.Model(&models.AgentTerms{}).Where("agent_id = ?", "agent-zhang").Update("rate_ladder", ladder).Error)
	require.EqualValues(t, 1200, chainRate(month(2026, 11).AddDate(0, 0, 5)), "a ladder change reaches this month's orders")
	require.NoError(t, f.db.Model(&models.AgentTerms{}).Where("agent_id = ?", "agent-zhang").Update("rate_ladder", models.AgentRateLadder{{RateBps: 300}}).Error)
	require.EqualValues(t, 300, chainRate(month(2026, 11).AddDate(0, 0, 5)), "a ladder that shrank pays its top")
}

func TestTheGradePagesShowWhereEachAgentStands(t *testing.T) {
	f := setupGrades(t)
	grades := NewGradeService(f.db)
	require.NoError(t, f.db.Create(&models.AgentPeriod{PeriodID: uuid.NewString(), AgentID: "agent-li", Currency: models.CurrencyCNY,
		NetGMVMinor: 1500000, Grade: 2, NextRateBps: 1300, LowStreak: 1, PeriodStart: month(2026, 10), CreatedAt: month(2026, 11)}).Error)
	at := month(2026, 11).AddDate(0, 0, 2)
	createTestPurchase(t, f.db, models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, AmountMinor: 2990, SoldByAgentID: ptr("agent-zhang"), FulfilledAt: &at})
	now := month(2026, 11).AddDate(0, 0, 9)

	list, err := grades.List("owner-1", GradeFilter{}, now)
	require.NoError(t, err)
	require.Len(t, list.Items, 3)
	require.Equal(t, 3, list.ZeroStreakLimit)
	require.True(t, list.PeriodStart.Equal(month(2026, 11)))
	var li AgentGrade
	for _, item := range list.Items {
		if item.AgentID == "agent-li" {
			li = item
		}
	}
	require.Equal(t, 2, li.Grade)
	require.EqualValues(t, 1300, li.RateBps, "li's second rung on his ladder today")
	require.EqualValues(t, 2990, li.NetMinor, "zhang's sale counts for his upline")
	require.Zero(t, li.OwnMinor)
	require.Nil(t, li.NextThresholdMinor, "the top of a two-rung ladder")
	require.EqualValues(t, 500000, *li.KeepMinor)
	require.Equal(t, 1, li.LowStreak)
	require.True(t, li.GradedPeriod.Equal(month(2026, 10)))

	filtered, err := grades.List("owner-1", GradeFilter{Query: "李四"}, now)
	require.NoError(t, err)
	require.Len(t, filtered.Items, 1)
	_, err = grades.List("owner-1", GradeFilter{Kind: "Boss"}, now)
	require.ErrorIs(t, err, ErrGradeFilterInvalid)
	_, err = grades.OwnerPeriods("owner-2", "agent-li")
	require.ErrorIs(t, err, ErrGradeAgentNotFound)
	periods, err := grades.OwnerPeriods("owner-1", "agent-li")
	require.NoError(t, err)
	require.Len(t, periods, 1)

	var agent models.Agent
	require.NoError(t, f.db.Where("agent_id = ?", "agent-li").Take(&agent).Error)
	card, err := grades.AgentCard(&agent, now)
	require.NoError(t, err)
	require.EqualValues(t, 2990, card.DownlineMinor)
	require.Len(t, card.Ladder, 2)
	require.Len(t, card.Periods, 1)
	require.Empty(t, card.Periods[0].AgentID)
}
