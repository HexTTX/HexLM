package services

import (
	"fmt"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// agentDashboardNow is an hour after the identities of seedAgentScope were created.
var agentDashboardNow = identityTestNow.Add(time.Hour)

// agentDashboardProvinces gives each identity of seedAgentScope a province of its own, so a region
// count names exactly whose login records it read.
func agentDashboardProvinces(f agentScopeFixture) map[string]string {
	return map[string]string{
		f.trial: "广东省", f.wholesale: "浙江省", f.mixed: "江苏省",
		f.otherAgent: "北京", f.store: "上海", f.nobody: "四川省", f.secondLine: "湖北省",
	}
}

// seedAgentDashboard makes every identity of seedAgentScope active, online and logged in from an IP
// of its own during the last hour, and serves the IP regions from a fake lookup.
func seedAgentDashboard(t *testing.T, db *gorm.DB, f agentScopeFixture) {
	t.Helper()
	regions := map[string]string{}
	sessionStore := useSessionStore(t)
	i := 0
	for id, province := range agentDashboardProvinces(f) {
		i++
		appID := "line-1"
		if id == f.secondLine {
			appID = "line-2"
		}
		ip := fmt.Sprintf("192.0.2.%d", i)
		regions[ip] = "中国|" + province + "|城市|电信|CN"
		require.NoError(t, db.Model(&models.EndUser{}).Where("end_user_id = ?", id).Update("last_seen_at", agentDashboardNow.Add(-time.Minute)).Error)
		seedTerminalSessions(t, sessionStore, models.Session{
			SessionID: "session-" + id, AppID: appID, UserID: id,
			Status: models.SessionStatusOnline, LastHeartbeatAt: agentDashboardNow.Add(-time.Minute),
		})
		require.NoError(t, db.Create(&models.LoginLog{AppID: appID, UserID: id, IP: ip, CreatedAt: agentDashboardNow.Add(-10 * time.Minute)}).Error)
	}

	original := ipRegionServices
	ipRegionServices = newIPRegionRegistry(func() (*IPRegionService, error) {
		return newIPRegionService(&fakeIPRegionLookup{regions: regions}), nil
	})
	require.NoError(t, ipRegionServices.Init())
	t.Cleanup(func() { ipRegionServices = original })
}

func trendTotals(t *testing.T, trends TrendResponse, err error) [3]int64 {
	t.Helper()
	require.NoError(t, err)
	var totals [3]int64
	for _, point := range trends.Points {
		totals[0] += point.Requests
		totals[1] += point.Users
		totals[2] += point.IPs
	}
	return totals
}

func regionNames(t *testing.T, result RegionDistributionResponse, err error) map[string]int64 {
	t.Helper()
	require.NoError(t, err)
	names := map[string]int64{}
	for _, region := range result.Regions {
		names[region.Name] = region.Count
	}
	return names
}

func TestAgentDashboardUserStatsCountOnlyTheAgentsCustomers(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	f := seedAgentScope(t, db)
	seedAgentDashboard(t, db, f)
	service := NewDashboardService(db)

	// The owner's line counts all six identities on line-1.
	owner, err := service.GetUserStats([]string{"line-1"}, "24h", agentDashboardNow)
	require.NoError(t, err)
	require.Equal(t, UserStatsResponse{TotalUsers: 6, ActiveUsers: 6, NewUsers: 6, OnlineUsers: 6}, owner)

	// agent-a brought in trial, wholesale and mixed; agent-b's customer, the store's customer and
	// the identity with no card are left out.
	mine, err := service.GetAgentUserStats([]string{"line-1"}, "agent-a", "24h", agentDashboardNow)
	require.NoError(t, err)
	require.Equal(t, UserStatsResponse{TotalUsers: 3, ActiveUsers: 3, NewUsers: 3, OnlineUsers: 3}, mine)

	// His second line adds the customer he brought in there.
	bothLines, err := service.GetAgentUserStats([]string{"line-1", "line-2"}, "agent-a", "24h", agentDashboardNow)
	require.NoError(t, err)
	require.Equal(t, UserStatsResponse{TotalUsers: 4, ActiveUsers: 4, NewUsers: 4, OnlineUsers: 4}, bothLines)

	other, err := service.GetAgentUserStats([]string{"line-1"}, "agent-b", "24h", agentDashboardNow)
	require.NoError(t, err)
	require.Equal(t, UserStatsResponse{TotalUsers: 1, ActiveUsers: 1, NewUsers: 1, OnlineUsers: 1}, other)

	nobody, err := service.GetAgentUserStats([]string{"line-1"}, "", "24h", agentDashboardNow)
	require.NoError(t, err)
	require.Equal(t, UserStatsResponse{}, nobody)
}

func TestAgentDashboardTrendsReadOnlyTheAgentsCustomersLogins(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	f := seedAgentScope(t, db)
	seedAgentDashboard(t, db, f)
	service := NewDashboardService(db)

	owner, err := service.GetTrends([]string{"line-1"}, "1h", agentDashboardNow)
	require.Equal(t, [3]int64{6, 6, 6}, trendTotals(t, owner, err))

	mine, err := service.GetAgentTrends([]string{"line-1"}, "agent-a", "1h", agentDashboardNow)
	require.Equal(t, [3]int64{3, 3, 3}, trendTotals(t, mine, err))

	bothLines, err := service.GetAgentTrends([]string{"line-1", "line-2"}, "agent-a", "1h", agentDashboardNow)
	require.Equal(t, [3]int64{4, 4, 4}, trendTotals(t, bothLines, err))

	other, err := service.GetAgentTrends([]string{"line-1"}, "agent-b", "1h", agentDashboardNow)
	require.Equal(t, [3]int64{1, 1, 1}, trendTotals(t, other, err))

	nobody, err := service.GetAgentTrends([]string{"line-1"}, "", "1h", agentDashboardNow)
	require.Equal(t, [3]int64{0, 0, 0}, trendTotals(t, nobody, err))
}

func TestAgentDashboardRegionsReadOnlyTheAgentsCustomersLogins(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	f := seedAgentScope(t, db)
	seedAgentDashboard(t, db, f)
	service := NewDashboardService(db)

	owner, err := service.GetRegionDistribution([]string{"line-1"}, "1h", "domestic", agentDashboardNow)
	require.Equal(t, map[string]int64{"广东省": 1, "浙江省": 1, "江苏省": 1, "北京": 1, "上海": 1, "四川省": 1}, regionNames(t, owner, err))

	mine, err := service.GetAgentRegionDistribution([]string{"line-1"}, "agent-a", "1h", "domestic", agentDashboardNow)
	require.Equal(t, map[string]int64{"广东省": 1, "浙江省": 1, "江苏省": 1}, regionNames(t, mine, err))
	require.Equal(t, int64(3), mine.Total)

	// The province drill-down keeps the same scope.
	drill, err := service.GetAgentRegionDistribution([]string{"line-1"}, "agent-a", "1h", "domestic", agentDashboardNow, "北京")
	require.Equal(t, map[string]int64{}, regionNames(t, drill, err))

	other, err := service.GetAgentRegionDistribution([]string{"line-1"}, "agent-b", "1h", "domestic", agentDashboardNow)
	require.Equal(t, map[string]int64{"北京": 1}, regionNames(t, other, err))

	nobody, err := service.GetAgentRegionDistribution([]string{"line-1"}, "", "1h", "domestic", agentDashboardNow)
	require.Equal(t, map[string]int64{}, regionNames(t, nobody, err))
}

// The agent's own dashboard counts (orders, sales, customers, cards) were already his; this pins
// that another agent's orders and cards and the owner's shop customers stay out.
func TestAgentPortalDashboardStatsExcludeOtherAgentsAndTheOwner(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SupplyOrder{}))
	seedAgentScope(t, db)
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-DASH-A", UserID: "owner-1", AgentID: "agent-a", AppID: "line-1", Quantity: 1, TotalPrice: 30, Status: models.SupplyOrderStatusCompleted, CreatedAt: identityTestNow},
		{OrderNo: "SUP-DASH-A-PENDING", UserID: "owner-1", AgentID: "agent-a", AppID: "line-1", Quantity: 1, TotalPrice: 30, Status: models.SupplyOrderStatusPending, CreatedAt: identityTestNow},
		{OrderNo: "SUP-DASH-B", UserID: "owner-1", AgentID: "agent-b", AppID: "line-1", Quantity: 9, TotalPrice: 900, Status: models.SupplyOrderStatusCompleted, CreatedAt: identityTestNow},
	} {
		require.NoError(t, db.Create(&order).Error)
	}
	agent := &models.Agent{AgentID: "agent-a", UserID: "owner-1", AuthorizedApps: models.StringArray{"line-1"}}

	stats, err := NewAgentPortalService(db).GetDashboardStats(agent, []string{"line-1"}, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.TotalOrders)
	require.Equal(t, int64(1), stats.PendingOrders)
	require.Equal(t, int64(1), stats.CompletedOrders)
	require.Equal(t, 30.0, stats.MonthSales)
	// trial, wholesale and mixed; not agent-b's customer nor the store's.
	require.Equal(t, int64(3), stats.UserCount)
	// card-trial, card-wholesale and card-mixed-trial on line-1.
	require.Equal(t, int64(3), stats.CardCount)
	require.Len(t, stats.RecentOrders, 2)
}
