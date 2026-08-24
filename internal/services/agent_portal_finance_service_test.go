/******************************************************************************
 *  File: internal/services/agent_portal_finance_service_test.go
 *  Description: Unit tests for agent_portal_finance_service module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"sync/atomic"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentPortalFinanceServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.SupplyOrder{}))
	return db
}

func createAgentPortalSupplyOrder(t *testing.T, db *gorm.DB, order models.SupplyOrder) {
	t.Helper()
	require.NoError(t, db.Create(&order).Error)
}

func TestAgentPortalFinanceServiceGetSalesStats(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	service := NewAgentPortalFinanceService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	orders := []models.SupplyOrder{
		{OrderNo: "SUP-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "套餐 A", Status: models.SupplyOrderStatusCompleted, TotalPrice: 100, CreatedAt: now},
		{OrderNo: "SUP-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-2", ProductName: "套餐 B", Status: models.SupplyOrderStatusCompleted, TotalPrice: 50, CreatedAt: now},
		{OrderNo: "SUP-3", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "套餐 C", Status: models.SupplyOrderStatusPending, TotalPrice: 25, CreatedAt: now},
		{OrderNo: "SUP-4", UserID: "owner-1", AgentID: "agent-1", AppID: "app-3", ProductName: "套餐 D", Status: models.SupplyOrderStatusCompleted, TotalPrice: 200, CreatedAt: now},
		{OrderNo: "SUP-5", UserID: "owner-1", AgentID: "agent-2", AppID: "app-1", ProductName: "套餐 E", Status: models.SupplyOrderStatusCompleted, TotalPrice: 300, CreatedAt: now},
	}
	for _, order := range orders {
		createAgentPortalSupplyOrder(t, db, order)
	}

	stats, err := service.GetSalesStats("owner-1", "agent-1", []string{"app-1", "app-2"})
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.TotalOrders)
	require.Equal(t, int64(2), stats.CompletedOrders)
	require.Equal(t, int64(1), stats.PendingOrders)
	require.Equal(t, 150.0, stats.TotalSales)
}

func TestAgentPortalFinanceSalesStatsUseOneScopedAggregate(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	service := NewAgentPortalFinanceService(db)
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-SALES-STATS", UserID: "owner", AgentID: "agent", AppID: "app", Status: models.SupplyOrderStatusCompleted, TotalPrice: 10}).Error)

	var queryCount atomic.Int32
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("count_agent_sales_stats_queries", func(*gorm.DB) { queryCount.Add(1) }))
	require.NoError(t, db.Callback().Row().Before("gorm:row").Register("count_agent_sales_stats_rows", func(*gorm.DB) { queryCount.Add(1) }))
	stats, err := service.GetSalesStats("owner", "agent", []string{"app"})
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.CompletedOrders)
	require.Equal(t, int32(1), queryCount.Load())
}

func TestAgentPortalFinanceServiceListSalesRecordsFiltersAndPaginates(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	service := NewAgentPortalFinanceService(db)

	day1 := time.Date(2026, 5, 10, 9, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 5, 11, 9, 0, 0, 0, time.UTC)
	day3 := time.Date(2026, 5, 12, 9, 0, 0, 0, time.UTC)
	day3Midnight := time.Date(2026, 5, 12, 0, 0, 0, 0, time.UTC)
	orders := []models.SupplyOrder{
		{OrderNo: "SUP-ALPHA-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "基础套餐", Status: models.SupplyOrderStatusCompleted, TotalPrice: 100, CreatedAt: day1},
		{OrderNo: "SUP-ALPHA-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "高级套餐", Status: models.SupplyOrderStatusCompleted, TotalPrice: 120, CreatedAt: day2},
		{OrderNo: "SUP-BETA-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "基础套餐", Status: models.SupplyOrderStatusCompleted, TotalPrice: 80, CreatedAt: day3},
		{OrderNo: "SUP-ALPHA-3", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "基础套餐", Status: models.SupplyOrderStatusPending, TotalPrice: 90, CreatedAt: day3},
		{OrderNo: "SUP-BOUNDARY", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "边界套餐", Status: models.SupplyOrderStatusCompleted, TotalPrice: 90, CreatedAt: day3Midnight},
	}
	for _, order := range orders {
		createAgentPortalSupplyOrder(t, db, order)
	}

	start := time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 5, 12, 0, 0, 0, 0, time.UTC)
	result, err := service.ListSalesRecords("owner-1", "agent-1", []string{"app-1"}, AgentPortalSalesFilters{
		Keyword:   "ALPHA",
		Status:    models.SupplyOrderStatusCompleted,
		StartDate: &start,
		EndDate:   &end,
	}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "SUP-ALPHA-2", result.Items[0].OrderNo)

	result, err = service.ListSalesRecords("owner-1", "agent-1", []string{"app-1"}, AgentPortalSalesFilters{
		Keyword:   "ALPHA",
		Status:    models.SupplyOrderStatusCompleted,
		StartDate: &start,
		EndDate:   &end,
	}, 2, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "SUP-ALPHA-1", result.Items[0].OrderNo)

	result, err = service.ListSalesRecords("owner-1", "agent-1", []string{"app-1"}, AgentPortalSalesFilters{
		EndDate: &end,
	}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
}

func TestAgentPortalFinanceServiceGetTotalExpense(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	service := NewAgentPortalFinanceService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	orders := []models.SupplyOrder{
		{OrderNo: "SUP-EXP-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "套餐 A", Status: models.SupplyOrderStatusCompleted, TotalPrice: 100, CreatedAt: now},
		{OrderNo: "SUP-EXP-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "套餐 B", Status: models.SupplyOrderStatusCompleted, TotalPrice: 40, CreatedAt: now},
		{OrderNo: "SUP-EXP-3", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "套餐 C", Status: models.SupplyOrderStatusPending, TotalPrice: 60, CreatedAt: now},
		{OrderNo: "SUP-EXP-4", UserID: "owner-1", AgentID: "agent-2", AppID: "app-1", ProductName: "套餐 D", Status: models.SupplyOrderStatusCompleted, TotalPrice: 500, CreatedAt: now},
	}
	for _, order := range orders {
		createAgentPortalSupplyOrder(t, db, order)
	}

	totalExpense, err := service.GetTotalExpense("owner-1", "agent-1")
	require.NoError(t, err)
	require.Equal(t, 140.0, totalExpense)
}

func TestAgentPortalFinanceServiceBalanceStatsForAppsRejectsOutOfScopeHistory(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	service := NewAgentPortalFinanceService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-scope-stats", UserID: "owner", Balance: 10, AuthorizedApps: models.StringArray{"app-ok"}}).Error)
	for _, order := range []models.SupplyOrder{
		{OrderNo: "scope-ok", UserID: "owner", AgentID: "agent-scope-stats", AppID: "app-ok", Status: models.SupplyOrderStatusCompleted, TotalPrice: 5},
		{OrderNo: "scope-no", UserID: "owner", AgentID: "agent-scope-stats", AppID: "app-no", Status: models.SupplyOrderStatusCompleted, TotalPrice: 999},
	} {
		createAgentPortalSupplyOrder(t, db, order)
	}
	stats, err := service.GetBalanceStatsForApps("owner", "agent-scope-stats", []string{"app-ok"})
	require.NoError(t, err)
	require.Equal(t, 5.0, stats.TotalExpense)
}

func TestAgentPortalFinanceServiceGetBalanceStatsForAppsScopesHistoricalAmounts(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	service := NewAgentPortalFinanceService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-balance-stats", UserID: "owner-1", Name: "余额统计代理", Balance: 88.5}).Error)

	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-STATS-AUTHORIZED", UserID: "owner-1", AgentID: "agent-balance-stats", AppID: "app-authorized", Status: models.SupplyOrderStatusCompleted, TotalPrice: 120},
		{OrderNo: "SUP-STATS-PENDING", UserID: "owner-1", AgentID: "agent-balance-stats", AppID: "app-authorized", Status: models.SupplyOrderStatusPending, TotalPrice: 30},
		{OrderNo: "SUP-STATS-OUTSIDE", UserID: "owner-1", AgentID: "agent-balance-stats", AppID: "app-outside", Status: models.SupplyOrderStatusCompleted, TotalPrice: 999},
		{OrderNo: "SUP-STATS-OTHER", UserID: "owner-1", AgentID: "agent-other", AppID: "app-authorized", Status: models.SupplyOrderStatusCompleted, TotalPrice: 888},
	} {
		createAgentPortalSupplyOrder(t, db, order)
	}

	stats, err := service.GetBalanceStatsForApps("owner-1", "agent-balance-stats", []string{"app-authorized"})
	require.NoError(t, err)
	require.Equal(t, 88.5, stats.Balance)
	require.Equal(t, 120.0, stats.TotalIncome)
	require.Equal(t, 120.0, stats.TotalExpense)

	empty, err := service.GetBalanceStatsForApps("owner-1", "agent-balance-stats", nil)
	require.NoError(t, err)
	require.Zero(t, empty.Balance)
	require.Zero(t, empty.TotalIncome)
	require.Zero(t, empty.TotalExpense)
}

func TestAgentPortalFinanceServiceGetBalanceStatsForAuthorizedAppsUsesCurrentAppScope(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	service := NewAgentPortalFinanceService(db)

	const ownerID = "finance-scope-owner"
	const agentID = "finance-scope-agent"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "finance-scope-enabled", UserID: ownerID, Name: "Enabled", AgentEnabled: true},
		{AppID: "finance-scope-disabled", UserID: ownerID, Name: "Disabled", AgentEnabled: false},
		{AppID: "finance-scope-foreign", UserID: "another-owner", Name: "Foreign", AgentEnabled: true},
	}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "finance-scope-disabled").Update("agent_enabled", false).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        agentID,
		UserID:         ownerID,
		Username:       "finance-scope-agent",
		Balance:        75.5,
		AuthorizedApps: models.StringArray{"finance-scope-enabled", "finance-scope-disabled", "finance-scope-foreign"},
	}).Error)

	for _, order := range []models.SupplyOrder{
		{OrderNo: "FINANCE-SCOPE-ENABLED", UserID: ownerID, AgentID: agentID, AppID: "finance-scope-enabled", Status: models.SupplyOrderStatusCompleted, TotalPrice: 80},
		{OrderNo: "FINANCE-SCOPE-PENDING", UserID: ownerID, AgentID: agentID, AppID: "finance-scope-enabled", Status: models.SupplyOrderStatusPending, TotalPrice: 8},
		{OrderNo: "FINANCE-SCOPE-DISABLED", UserID: ownerID, AgentID: agentID, AppID: "finance-scope-disabled", Status: models.SupplyOrderStatusCompleted, TotalPrice: 300},
		{OrderNo: "FINANCE-SCOPE-FOREIGN", UserID: ownerID, AgentID: agentID, AppID: "finance-scope-foreign", Status: models.SupplyOrderStatusCompleted, TotalPrice: 900},
	} {
		createAgentPortalSupplyOrder(t, db, order)
	}

	stats, err := service.GetBalanceStatsForAuthorizedApps(ownerID, agentID)
	require.NoError(t, err)
	require.Equal(t, 75.5, stats.Balance)
	require.Equal(t, 80.0, stats.TotalIncome)
	require.Equal(t, 80.0, stats.TotalExpense)

	require.NoError(t, db.Create(&models.Agent{AgentID: "finance-scope-empty", UserID: ownerID, Username: "finance-scope-empty", Balance: 999}).Error)
	empty, err := service.GetBalanceStatsForAuthorizedApps(ownerID, "finance-scope-empty")
	require.NoError(t, err)
	require.Zero(t, empty.Balance)
	require.Zero(t, empty.TotalIncome)
	require.Zero(t, empty.TotalExpense)
}

func TestAgentPortalFinanceServiceListBalanceRecords(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	service := NewAgentPortalFinanceService(db)

	oldTime := time.Date(2026, 5, 10, 9, 0, 0, 0, time.UTC)
	newTime := time.Date(2026, 5, 11, 9, 0, 0, 0, time.UTC)
	orders := []models.SupplyOrder{
		{OrderNo: "SUP-BAL-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "基础套餐", Status: models.SupplyOrderStatusCompleted, TotalPrice: 100, CreatedAt: oldTime},
		{OrderNo: "SUP-BAL-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "高级套餐", Status: models.SupplyOrderStatusCompleted, TotalPrice: 200, CreatedAt: newTime},
		{OrderNo: "SUP-BAL-3", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "高级套餐", Status: models.SupplyOrderStatusPending, TotalPrice: 300, CreatedAt: newTime},
	}
	for _, order := range orders {
		createAgentPortalSupplyOrder(t, db, order)
	}

	result, err := service.ListBalanceRecords("owner-1", "agent-1", 88.5, AgentPortalBalanceFilters{
		Keyword: "高级",
		Type:    "expense",
	}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "SUP-BAL-2", result.Items[0].ID)
	require.Equal(t, "expense", result.Items[0].Type)
	require.Equal(t, 200.0, result.Items[0].Amount)
	require.Equal(t, 88.5, result.Items[0].BalanceAfter)
	require.Equal(t, "采购商品: 高级套餐", result.Items[0].Description)

	pageTwo, err := service.ListBalanceRecords("owner-1", "agent-1", 88.5, AgentPortalBalanceFilters{}, 2, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), pageTwo.Total)
	require.Len(t, pageTwo.Items, 1)
	require.Equal(t, "SUP-BAL-1", pageTwo.Items[0].ID)
	require.Equal(t, 288.5, pageTwo.Items[0].BalanceAfter)

	empty, err := service.ListBalanceRecords("owner-1", "agent-1", 88.5, AgentPortalBalanceFilters{Type: "income"}, 1, 20)
	require.NoError(t, err)
	require.Zero(t, empty.Total)
	require.Empty(t, empty.Items)
}

func TestNormalizeAgentPortalFinancePageBoundsOffset(t *testing.T) {
	page, pageSize := normalizeAgentPortalFinancePage(1_000_000, 20)
	require.Equal(t, 501, page)
	require.Equal(t, 20, pageSize)
	require.LessOrEqual(t, (page-1)*pageSize, maxAgentPortalFinancePaginationOffset)
}

func TestAgentPortalFinanceServiceListBalanceRecordsForAppsScopesOrders(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	service := NewAgentPortalFinanceService(db)
	newer := time.Date(2026, 5, 12, 9, 0, 0, 0, time.UTC)
	older := newer.Add(-time.Hour)
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-BAL-SCOPED", UserID: "owner-1", AgentID: "agent-1", AppID: "app-authorized", ProductName: "授权套餐", Status: models.SupplyOrderStatusCompleted, TotalPrice: 100, CreatedAt: newer},
		{OrderNo: "SUP-BAL-OUTSIDE", UserID: "owner-1", AgentID: "agent-1", AppID: "app-outside", ProductName: "越权套餐", Status: models.SupplyOrderStatusCompleted, TotalPrice: 999, CreatedAt: older},
		{OrderNo: "SUP-BAL-PENDING", UserID: "owner-1", AgentID: "agent-1", AppID: "app-authorized", ProductName: "待处理套餐", Status: models.SupplyOrderStatusPending, TotalPrice: 50, CreatedAt: newer},
	} {
		createAgentPortalSupplyOrder(t, db, order)
	}

	result, err := service.ListBalanceRecordsForApps("owner-1", "agent-1", []string{"app-authorized"}, 88.5, AgentPortalBalanceFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "SUP-BAL-SCOPED", result.Items[0].ID)

	empty, err := service.ListBalanceRecordsForApps("owner-1", "agent-1", nil, 88.5, AgentPortalBalanceFilters{}, 1, 20)
	require.NoError(t, err)
	require.Zero(t, empty.Total)
	require.Empty(t, empty.Items)
}

func TestAgentPortalFinanceServiceGetAgentBalanceScopesOwner(t *testing.T) {
	db := setupAgentPortalFinanceServiceTestDB(t)
	service := NewAgentPortalFinanceService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-balance", UserID: "owner-1", Name: "余额代理", Balance: 88.5}).Error)

	balance, err := service.GetAgentBalance("owner-1", "agent-balance")
	require.NoError(t, err)
	require.Equal(t, 88.5, balance)

	_, err = service.GetAgentBalance("owner-2", "agent-balance")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}
