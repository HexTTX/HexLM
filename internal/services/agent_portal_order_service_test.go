/******************************************************************************
 *  File: internal/services/agent_portal_order_service_test.go
 *  Description: Unit tests for agent_portal_order_service module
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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentPortalOrderServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.App{}, &models.Product{}, &models.SupplyOrder{}, &models.BalanceLog{}))
	return db
}

func TestAgentPortalOrderServiceListProductsFiltersActiveKeywordAndSorts(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", AuthorizedApps: models.StringArray{"app-1"}}
	require.NoError(t, db.Create(agent).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-1", UserID: "owner-1", Name: "App", AgentEnabled: true, Status: "active"}).Error)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	products := []models.Product{
		{ProductID: "product-later", AppID: "app-1", Name: "Alpha Later", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 2, CreatedAt: now.Add(time.Hour)},
		{ProductID: "product-first-new", AppID: "app-1", Name: "Alpha New", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 1, CreatedAt: now.Add(2 * time.Hour)},
		{ProductID: "product-first-old", AppID: "app-1", Name: "Alpha Old", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 1, CreatedAt: now},
		{ProductID: "product-inactive", AppID: "app-1", Name: "Alpha Hidden", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusInactive, SortOrder: 0},
		{ProductID: "product-other-app", AppID: "app-2", Name: "Alpha Other", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 0},
		{ProductID: "product-other-name", AppID: "app-1", Name: "Beta", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 0},
	}
	for _, product := range products {
		require.NoError(t, db.Create(&product).Error)
	}
	result, err := service.ListProducts(agent, "app-1", "Alpha")
	require.NoError(t, err)
	require.Len(t, result, 3)
	require.Equal(t, "product-first-new", result[0].ProductID)
	require.Equal(t, "product-first-old", result[1].ProductID)
	require.Equal(t, "product-later", result[2].ProductID)
}

func TestAgentPortalOrderServiceListProductsRejectsUnauthorizedAgent(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	service := NewAgentPortalOrderService(db)
	require.NoError(t, db.Create(&models.App{AppID: "app-1", UserID: "owner-1", Name: "App", AgentEnabled: true, Status: "active"}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-1", AppID: "app-1", Name: "Product", Status: models.ProductStatusActive}).Error)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", AuthorizedApps: models.StringArray{"other-app"}}
	require.NoError(t, db.Create(agent).Error)
	_, err := service.ListProducts(agent, "app-1", "")
	require.ErrorIs(t, err, ErrAgentPortalOrderAppUnauthorized)
}

func TestAgentPortalOrderServiceGetProductStats(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	products := []models.Product{
		{ProductID: "product-active", AppID: "app-1", Name: "Active", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
		{ProductID: "product-inactive", AppID: "app-1", Name: "Inactive", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusInactive},
		{ProductID: "product-soldout", AppID: "app-1", Name: "Soldout", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusSoldout},
		{ProductID: "product-other", AppID: "app-2", Name: "Other", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
	}
	for _, product := range products {
		require.NoError(t, db.Create(&product).Error)
	}
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-STATS-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductID: "product-active", Quantity: 2, TotalPrice: 18, Status: models.SupplyOrderStatusCompleted}).Error)
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-STATS-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductID: "product-inactive", Quantity: 3, TotalPrice: 27, Status: models.SupplyOrderStatusPending}).Error)
	// Another agent's completed volume on the same line never counts toward agent-1's figures.
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-STATS-OTHER", UserID: "owner-1", AgentID: "agent-2", AppID: "app-1", ProductID: "product-active", Quantity: 50, TotalPrice: 450, Status: models.SupplyOrderStatusCompleted}).Error)
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-STATS-LINE-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-2", ProductID: "product-other", Quantity: 7, TotalPrice: 63, Status: models.SupplyOrderStatusCompleted}).Error)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", AuthorizedApps: models.StringArray{"app-1"}}

	stats, err := service.GetProductStats(agent, "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(1), stats.Active)
	require.Equal(t, int64(1), stats.Inactive)
	require.Equal(t, int64(1), stats.Soldout)
	require.Equal(t, int64(2), stats.TotalSold)
	require.Equal(t, 18.0, stats.TotalRevenue)

	other, err := service.GetProductStats(&models.Agent{AgentID: "agent-2", UserID: "owner-1"}, "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(50), other.TotalSold)
	require.Equal(t, 450.0, other.TotalRevenue)

	_, err = service.GetProductStats(nil, "app-1")
	require.ErrorIs(t, err, ErrAgentPortalOrderAppUnauthorized)
}

func TestAgentPortalOrderServiceListProductsShowsOnlyTheAgentsOwnSoldCount(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", AuthorizedApps: models.StringArray{"app-1"}}
	require.NoError(t, db.Create(agent).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-1", UserID: "owner-1", Name: "App", AgentEnabled: true, Status: "active"}).Error)
	// The stored sold count is the whole line's shop sales; the agent must not see it.
	require.NoError(t, db.Create(&models.Product{ProductID: "product-month", AppID: "app-1", Name: "Month", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, Sold: 900}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-year", AppID: "app-1", Name: "Year", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, Sold: 400}).Error)
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-SOLD-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductID: "product-month", Quantity: 4, Status: models.SupplyOrderStatusCompleted},
		{OrderNo: "SUP-SOLD-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductID: "product-month", Quantity: 6, Status: models.SupplyOrderStatusCompleted},
		{OrderNo: "SUP-SOLD-PENDING", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductID: "product-year", Quantity: 3, Status: models.SupplyOrderStatusPending},
		{OrderNo: "SUP-SOLD-OTHER", UserID: "owner-1", AgentID: "agent-2", AppID: "app-1", ProductID: "product-year", Quantity: 80, Status: models.SupplyOrderStatusCompleted},
	} {
		require.NoError(t, db.Create(&order).Error)
	}

	products, err := service.ListProducts(agent, "app-1", "")
	require.NoError(t, err)
	sold := map[string]int{}
	for _, product := range products {
		sold[product.ProductID] = product.Sold
	}
	require.Equal(t, map[string]int{"product-month": 10, "product-year": 0}, sold)
}

func TestAgentPortalOrderServiceListSupplyOrdersFiltersAndPaginates(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	orders := []models.SupplyOrder{
		{OrderNo: "SUP-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "Alpha Month", Status: models.SupplyOrderStatusPending, TotalPrice: 10, CreatedAt: now.Add(-time.Hour)},
		{OrderNo: "SUP-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "Alpha Year", Status: models.SupplyOrderStatusPending, TotalPrice: 20, CreatedAt: now},
		{OrderNo: "SUP-3", UserID: "owner-1", AgentID: "agent-1", AppID: "app-2", ProductName: "Alpha Other App", Status: models.SupplyOrderStatusPending, TotalPrice: 30, CreatedAt: now.Add(time.Hour)},
		{OrderNo: "SUP-4", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "Beta", Status: models.SupplyOrderStatusCompleted, TotalPrice: 40, CreatedAt: now.Add(2 * time.Hour)},
		{OrderNo: "SUP-5", UserID: "owner-1", AgentID: "agent-2", AppID: "app-1", ProductName: "Alpha Other Agent", Status: models.SupplyOrderStatusPending, TotalPrice: 50, CreatedAt: now.Add(3 * time.Hour)},
	}
	for _, order := range orders {
		require.NoError(t, db.Create(&order).Error)
	}

	result, err := service.ListSupplyOrders("owner-1", "agent-1", []string{"app-1"}, AgentPortalSupplyOrderFilters{
		Status:  models.SupplyOrderStatusPending,
		Keyword: "Alpha",
	}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "SUP-2", result.Items[0].OrderNo)

	empty, err := service.ListSupplyOrders("owner-1", "agent-1", nil, AgentPortalSupplyOrderFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(0), empty.Total)
	require.Empty(t, empty.Items)

	for _, pagination := range [][2]int{{0, 0}, {-1, -1}, {1, maxServicePageSize + 1}} {
		result, err := service.ListSupplyOrders("owner-1", "agent-1", []string{"app-1"}, AgentPortalSupplyOrderFilters{
			Status:  models.SupplyOrderStatusPending,
			Keyword: "Alpha",
		}, pagination[0], pagination[1])
		require.NoError(t, err)
		require.Len(t, result.Items, 2)
	}
}

func TestAgentPortalOrderServiceGetSupplyOrderStats(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	orders := []models.SupplyOrder{
		{OrderNo: "SUP-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "A", Status: models.SupplyOrderStatusPending, TotalPrice: 10},
		{OrderNo: "SUP-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", ProductName: "B", Status: models.SupplyOrderStatusProcessing, TotalPrice: 20},
		{OrderNo: "SUP-3", UserID: "owner-1", AgentID: "agent-1", AppID: "app-2", ProductName: "C", Status: models.SupplyOrderStatusCompleted, TotalPrice: 30},
		{OrderNo: "SUP-4", UserID: "owner-1", AgentID: "agent-1", AppID: "app-2", ProductName: "D", Status: models.SupplyOrderStatusFailed, TotalPrice: 40},
		{OrderNo: "SUP-5", UserID: "owner-1", AgentID: "agent-2", AppID: "app-1", ProductName: "E", Status: models.SupplyOrderStatusCompleted, TotalPrice: 50},
	}
	for _, order := range orders {
		require.NoError(t, db.Create(&order).Error)
	}

	stats, err := service.GetSupplyOrderStats("owner-1", "agent-1", []string{"app-1", "app-2"})
	require.NoError(t, err)
	require.Equal(t, int64(4), stats.Total)
	require.Equal(t, int64(1), stats.Pending)
	require.Equal(t, int64(1), stats.Processing)
	require.Equal(t, int64(1), stats.Completed)
	require.Equal(t, int64(1), stats.Failed)
	require.Equal(t, 30.0, stats.TotalAmount)
}

func TestAgentPortalSupplyOrderStatsUseOneScopedAggregateAndIndex(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-STATS", UserID: "owner", AgentID: "agent", AppID: "app", Status: models.SupplyOrderStatusCompleted, TotalPrice: 10}).Error)

	var plan []struct{ Detail string }
	require.NoError(t, db.Raw("EXPLAIN QUERY PLAN SELECT * FROM supply_orders WHERE user_id = ? AND agent_id = ? AND app_id = ? ORDER BY created_at DESC LIMIT 20", "owner", "agent", "app").Scan(&plan).Error)
	details := make([]string, 0, len(plan))
	for _, row := range plan {
		details = append(details, row.Detail)
	}
	require.Contains(t, strings.Join(details, " "), "idx_supply_orders_user_agent_app_created")

	var queryCount atomic.Int32
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("count_supply_order_stats_queries", func(*gorm.DB) { queryCount.Add(1) }))
	require.NoError(t, db.Callback().Row().Before("gorm:row").Register("count_supply_order_stats_rows", func(*gorm.DB) { queryCount.Add(1) }))
	stats, err := service.GetSupplyOrderStats("owner", "agent", []string{"app"})
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.Completed)
	require.Equal(t, int32(1), queryCount.Load())
}

func TestAgentPortalOrderServiceCreateSupplyOrderRejectsInvalidInputs(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-inactive", AppID: "app-1", Name: "Inactive", Type: models.ProductTypeTime, Price: 100, Status: models.ProductStatusInactive}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-active", AppID: "app-1", Name: "Active", Type: models.ProductTypeTime, Price: 100, TimeValue: 43200, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", UserID: "owner-1", Username: "agent1", Name: "Agent", Balance: 50, DiscountRate: 80}).Error)

	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", Name: "Agent", Balance: 50, DiscountRate: 80}
	_, err := service.CreateSupplyOrder(agent, AgentPortalCreateSupplyOrderRequest{AppID: "app-1", ProductID: "product-inactive", Quantity: 1})
	require.ErrorIs(t, err, ErrAgentPortalOrderProductUnavailable)

	agent.DiscountRate = 0
	_, err = service.CreateSupplyOrder(agent, AgentPortalCreateSupplyOrderRequest{AppID: "app-1", ProductID: "product-active", Quantity: 1})
	require.ErrorIs(t, err, ErrAgentPortalOrderInvalidDiscount)

	agent.DiscountRate = 80
	_, err = service.CreateSupplyOrder(agent, AgentPortalCreateSupplyOrderRequest{AppID: "app-1", ProductID: "product-active", Quantity: 1})
	require.ErrorIs(t, err, ErrAgentPortalOrderInsufficientFunds)
}

func TestAgentPortalOrderServiceCreateSupplyOrderCreatesOrderAndBalanceLog(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-active", AppID: "app-1", Name: "Month", Type: models.ProductTypeTime, Price: 100, TimeValue: 43200, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", UserID: "owner-1", Username: "agent1", Name: "Agent", Balance: 500, DiscountRate: 80}).Error)

	// The caller's balance is stale; the ledger must use the value read from the
	// row that was actually debited.
	agent := &models.Agent{AgentID: "agent-1", UserID: "owner-1", Name: "Agent", Balance: 999, DiscountRate: 80}
	order, err := service.CreateSupplyOrder(agent, AgentPortalCreateSupplyOrderRequest{
		AppID:     "app-1",
		ProductID: "product-active",
		Quantity:  2,
		Remark:    "need cards",
	})
	require.NoError(t, err)
	require.Equal(t, "agent-1", order.AgentID)
	require.Equal(t, "Month", order.ProductName)
	require.Equal(t, 80.0, order.UnitPrice)
	require.Equal(t, 160.0, order.TotalPrice)
	require.Equal(t, models.SupplyOrderStatusPending, order.Status)
	require.Equal(t, models.SupplyOrderSnapshotReady, order.SnapshotStatus)
	require.Equal(t, models.SupplyOrderSnapshotSourceSelf, order.SnapshotSource)
	require.Equal(t, models.CardUsageLogin, order.CardUsageType)
	require.Equal(t, 43200, order.TimeValue)

	var storedAgent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-1").First(&storedAgent).Error)
	require.Equal(t, 340.0, storedAgent.Balance)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_id = ?", order.OrderNo).First(&balanceLog).Error)
	require.Equal(t, models.BalanceLogTypeConsume, balanceLog.Type)
	require.Equal(t, -160.0, balanceLog.MoneyChange)
	require.Equal(t, 500.0, balanceLog.BeforeMoney)
	require.Equal(t, 340.0, balanceLog.AfterMoney)
	require.Equal(t, "agent_supply_order", balanceLog.RelatedType)
}

func TestAgentPortalOrderServiceRejectsInvalidProductContractBeforeDebit(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-invalid-contract", AppID: "app-invalid-contract", Name: "Invalid", Type: models.ProductTypeTime, Price: 20, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-invalid-contract", UserID: "owner-invalid-contract", Name: "Agent", Balance: 100, DiscountRate: 100}).Error)
	agent := &models.Agent{AgentID: "agent-invalid-contract", UserID: "owner-invalid-contract", Name: "Agent", Balance: 100, DiscountRate: 100}

	order, err := service.CreateSupplyOrder(agent, AgentPortalCreateSupplyOrderRequest{AppID: "app-invalid-contract", ProductID: "product-invalid-contract", Quantity: 1})
	require.Nil(t, order)
	require.ErrorIs(t, err, ErrInvalidProductCardContract)

	var stored models.Agent
	require.NoError(t, db.Where("agent_id = ?", agent.AgentID).First(&stored).Error)
	require.Equal(t, 100.0, stored.Balance)
	var orderCount, logCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&logCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, logCount)
}

func TestFUL017AgentPortalOrderServiceRejectsOutOfRangeQuantityWithoutSideEffects(t *testing.T) {
	db := setupAgentPortalOrderServiceTestDB(t)
	service := NewAgentPortalOrderService(db)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-ful017", AppID: "app-ful017", Name: "Month", Type: models.ProductTypeTime, Price: 1, TimeValue: 43200, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-ful017", UserID: "owner-ful017", Name: "Agent FUL-017", Balance: 2000, DiscountRate: 100}).Error)

	agent := &models.Agent{AgentID: "agent-ful017", UserID: "owner-ful017", Name: "Agent FUL-017", Balance: 2000, DiscountRate: 100}
	for _, quantity := range []int{1001, 0} {
		order, err := service.CreateSupplyOrder(agent, AgentPortalCreateSupplyOrderRequest{
			AppID:     "app-ful017",
			ProductID: "product-ful017",
			Quantity:  quantity,
		})
		require.Nil(t, order)
		require.EqualError(t, err, "supply order quantity exceeds limit")
	}

	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)

	var storedAgent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-ful017").First(&storedAgent).Error)
	require.Equal(t, 2000.0, storedAgent.Balance)

	order, err := service.CreateSupplyOrder(agent, AgentPortalCreateSupplyOrderRequest{
		AppID:     "app-ful017",
		ProductID: "product-ful017",
		Quantity:  1000,
	})
	require.NoError(t, err)
	require.Equal(t, 1000, order.Quantity)
}
