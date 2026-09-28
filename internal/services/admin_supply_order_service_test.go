/******************************************************************************
 *  File: internal/services/admin_supply_order_service_test.go
 *  Description: Unit tests for admin_supply_order_service module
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
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAdminSupplyOrderServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.Product{}, &models.SupplyOrder{}, &models.BalanceLog{}, &models.Card{}, &models.AgentAuditRecord{}, &models.Order{}, &models.RedeemCode{}, &models.CardFetchRecord{}))
	return db
}

func TestAdminSupplyOrderServiceListAndStats(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	orders := []models.SupplyOrder{
		{OrderNo: "SUP-ALPHA-1", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Alpha Agent", ProductName: "Month", Status: models.SupplyOrderStatusPending, TotalPrice: 10, CreatedAt: now.Add(-time.Hour)},
		{OrderNo: "SUP-ALPHA-2", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Alpha Agent", ProductName: "Year", Status: models.SupplyOrderStatusPending, TotalPrice: 20, CreatedAt: now},
		{OrderNo: "SUP-BETA-1", UserID: "owner-1", AppID: "app-1", AgentID: "agent-2", AgentName: "Beta Agent", ProductName: "Month", Status: models.SupplyOrderStatusCompleted, TotalPrice: 30, CreatedAt: now.Add(time.Hour)},
		{OrderNo: "SUP-APP-2", UserID: "owner-1", AppID: "app-2", AgentID: "agent-1", AgentName: "Alpha Agent", ProductName: "Month", Status: models.SupplyOrderStatusFailed, TotalPrice: 40, CreatedAt: now.Add(2 * time.Hour)},
		{OrderNo: "SUP-APP-2-COMPLETED", UserID: "owner-1", AppID: "app-2", AgentID: "agent-1", AgentName: "Alpha Agent", ProductName: "Year", Status: models.SupplyOrderStatusCompleted, TotalPrice: 50, CreatedAt: now.Add(3 * time.Hour)},
		{OrderNo: "SUP-OTHER", UserID: "owner-2", AppID: "app-1", AgentID: "agent-1", AgentName: "Alpha Agent", ProductName: "Month", Status: models.SupplyOrderStatusProcessing, TotalPrice: 50, CreatedAt: now.Add(3 * time.Hour)},
	}
	for _, order := range orders {
		require.NoError(t, db.Create(&order).Error)
	}

	result, err := service.ListSupplyOrders("owner-1", AdminSupplyOrderFilters{
		AppID:   "app-1",
		AgentID: "agent-1",
		Status:  models.SupplyOrderStatusPending,
		Keyword: "ALPHA",
	}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "SUP-ALPHA-2", result.Items[0].OrderNo)

	stats, err := service.GetSupplyOrderStats("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(2), stats.Pending)
	require.Equal(t, int64(0), stats.Processing)
	require.Equal(t, int64(1), stats.Completed)
	require.Equal(t, int64(0), stats.Failed)
	require.Equal(t, 30.0, stats.TotalAmount)
}

func TestAdminSupplyOrderServiceCreateSupplyOrderDeductsBalanceAndWritesLog(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", UserID: "owner-1", Name: "Agent One", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"app-1"}, DiscountRate: 80, Balance: 500}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-1", AppID: "app-1", Name: "Month", Type: models.ProductTypeTime, Price: 100, TimeValue: 30, Status: models.ProductStatusActive}).Error)

	order, err := service.CreateSupplyOrder("owner-1", AdminCreateSupplyOrderInput{
		AppID:     "app-1",
		AgentID:   "agent-1",
		ProductID: "product-1",
		Quantity:  2,
		Remark:    "manual",
	})
	require.NoError(t, err)
	require.Equal(t, "Agent One", order.AgentName)
	require.Equal(t, "Month", order.ProductName)
	require.Equal(t, models.ProductTypeTime, order.ProductType)
	require.Equal(t, 80.0, order.UnitPrice)
	require.Equal(t, 160.0, order.TotalPrice)
	require.Equal(t, models.SupplyOrderStatusPending, order.Status)

	stored, err := service.GetSupplyOrderByOrderNo("owner-1", order.OrderNo)
	require.NoError(t, err)
	require.Equal(t, order.OrderNo, stored.OrderNo)

	agent, err := service.FindAgentForUser("agent-1", "owner-1")
	require.NoError(t, err)
	require.Equal(t, 340.0, agent.Balance)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ?", "agent-1").First(&balanceLog).Error)
	require.Equal(t, models.BalanceLogTypeConsume, balanceLog.Type)
	require.Equal(t, -160.0, balanceLog.MoneyChange)
	require.Equal(t, 500.0, balanceLog.BeforeMoney)
	require.Equal(t, 340.0, balanceLog.AfterMoney)
	require.Equal(t, "supply_order", balanceLog.RelatedType)
	require.Equal(t, order.OrderNo, balanceLog.RelatedID)
	require.Equal(t, "创建供货订单: manual", balanceLog.Remark)
}

func TestReviewFUL030SupplyDebitLogUsesOrderIdentifier(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	oldGenerate := GenerateSupplyOrderNoForService
	orderNumber := 0
	GenerateSupplyOrderNoForService = func() string {
		orderNumber++
		return fmt.Sprintf("SUP-FUL030-%02d", orderNumber)
	}
	t.Cleanup(func() {
		GenerateSupplyOrderNoForService = oldGenerate
	})

	require.NoError(t, db.Create(&models.Agent{
		AgentID:        "agent-ful030",
		UserID:         "owner-ful030",
		Name:           "Agent FUL-030",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{"app-ful030"},
		DiscountRate:   100,
		Balance:        500,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-ful030",
		AppID:     "app-ful030",
		Name:      "Month",
		Type:      models.ProductTypeTime,
		Price:     100,
		TimeValue: 43200,
		Status:    models.ProductStatusActive,
	}).Error)

	first, err := service.CreateSupplyOrder("owner-ful030", AdminCreateSupplyOrderInput{
		AppID:     "app-ful030",
		AgentID:   "agent-ful030",
		ProductID: "product-ful030",
		Quantity:  1,
	})
	require.NoError(t, err)
	second, err := service.CreateSupplyOrder("owner-ful030", AdminCreateSupplyOrderInput{
		AppID:     "app-ful030",
		AgentID:   "agent-ful030",
		ProductID: "product-ful030",
		Quantity:  1,
	})
	require.NoError(t, err)
	require.NotEqual(t, first.OrderNo, second.OrderNo)

	var debitLogs []models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ? AND related_type = ?", "agent-ful030", "supply_order").Find(&debitLogs).Error)
	require.Len(t, debitLogs, 2)
	var firstDebit, secondDebit models.BalanceLog
	require.NoError(t, db.Where("related_type = ? AND related_id = ?", "supply_order", first.OrderNo).First(&firstDebit).Error)
	require.NoError(t, db.Where("related_type = ? AND related_id = ?", "supply_order", second.OrderNo).First(&secondDebit).Error)
	require.Equal(t, first.OrderNo, firstDebit.RelatedID)
	require.Equal(t, second.OrderNo, secondDebit.RelatedID)

	require.NoError(t, service.CancelSupplyOrder(first, "owner-ful030"))
	var cancelLog models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ? AND related_type = ?", "agent-ful030", "supply_order_cancel").First(&cancelLog).Error)
	require.Equal(t, first.OrderNo, cancelLog.RelatedID)
}

func TestReviewFUL025SupplyOrderRejectsOutOfScopeProducts(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        "agent-ful025",
		UserID:         "owner-ful025",
		Name:           "Agent FUL-025",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{"app-ful025"},
		DiscountRate:   100,
		Balance:        500,
	}).Error)
	require.NoError(t, db.Create(&[]models.Product{
		{ProductID: "product-ful025-active", AppID: "app-ful025", Name: "Active", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
		{ProductID: "product-ful025-foreign", AppID: "app-ful025-other", Name: "Foreign", Type: models.ProductTypeTime, Price: 20, Status: models.ProductStatusActive},
		{ProductID: "product-ful025-inactive", AppID: "app-ful025", Name: "Inactive", Type: models.ProductTypeTime, Price: 30, Status: models.ProductStatusInactive},
	}).Error)

	for _, productID := range []string{"product-ful025-foreign", "product-ful025-inactive", "product-ful025-missing"} {
		order, err := service.CreateSupplyOrder("owner-ful025", AdminCreateSupplyOrderInput{
			AppID:       "app-ful025",
			AgentID:     "agent-ful025",
			ProductID:   productID,
			ProductName: "Forged",
			ProductType: models.ProductTypePoints,
			Quantity:    1,
			UnitPrice:   1,
		})
		require.Nil(t, order, productID)
		require.ErrorIs(t, err, ErrSupplyOrderProductUnavailable, productID)
	}

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-ful025").First(&agent).Error)
	require.Equal(t, 500.0, agent.Balance)

	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)
}

func TestFUL002AdminSupplyOrderServiceRejectsInsufficientBalanceWithoutSideEffects(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-ful002", UserID: "owner-ful002", Name: "Agent FUL-002", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"app-ful002"}, DiscountRate: 100, Balance: 50}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-ful002", AppID: "app-ful002", Name: "Manual", Type: models.ProductTypeTime, TimeValue: 43200, Price: 60, Status: models.ProductStatusActive}).Error)

	order, err := service.CreateSupplyOrder("owner-ful002", AdminCreateSupplyOrderInput{
		AppID:       "app-ful002",
		AgentID:     "agent-ful002",
		ProductID:   "product-ful002",
		ProductName: "Manual",
		ProductType: models.ProductTypeTime,
		Quantity:    1,
		UnitPrice:   60,
	})
	require.Nil(t, order)
	require.ErrorIs(t, err, ErrSupplyOrderInsufficientFunds)
	require.EqualError(t, err, "supply order insufficient funds")

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-ful002").First(&agent).Error)
	require.Equal(t, 50.0, agent.Balance)

	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)
}

func TestAdminSupplyOrderServiceRejectsInvalidCustomUnitPrice(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-invalid-price", UserID: "owner-invalid-price", Name: "Agent", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"app-invalid-price"}, DiscountRate: 100, Balance: 100}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-invalid-price", AppID: "app-invalid-price", Name: "Product", Type: models.ProductTypeTime, TimeValue: 60, Price: 10, Status: models.ProductStatusActive}).Error)
	for _, price := range []float64{-1, math.NaN(), math.Inf(1)} {
		order, err := service.CreateSupplyOrder("owner-invalid-price", AdminCreateSupplyOrderInput{AppID: "app-invalid-price", AgentID: "agent-invalid-price", ProductID: "product-invalid-price", Quantity: 1, UnitPrice: price})
		require.Nil(t, order)
		require.ErrorIs(t, err, ErrSupplyOrderUnitPriceInvalid)
	}
}

func TestFUL017AdminSupplyOrderServiceRejectsOutOfRangeQuantityWithoutSideEffects(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-ful017", UserID: "owner-ful017", Name: "Agent FUL-017", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"app-ful017"}, DiscountRate: 100, Balance: 2000}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-ful017", AppID: "app-ful017", Name: "Manual", Type: models.ProductTypeTime, TimeValue: 43200, Price: 1, Status: models.ProductStatusActive}).Error)

	for _, quantity := range []int{1001, 0} {
		order, err := service.CreateSupplyOrder("owner-ful017", AdminCreateSupplyOrderInput{
			AppID:       "app-ful017",
			AgentID:     "agent-ful017",
			ProductID:   "product-ful017",
			ProductName: "Manual",
			ProductType: models.ProductTypeTime,
			Quantity:    quantity,
			UnitPrice:   1,
		})
		require.Nil(t, order)
		require.EqualError(t, err, "supply order quantity exceeds limit")
	}

	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-ful017").First(&agent).Error)
	require.Equal(t, 2000.0, agent.Balance)

	order, err := service.CreateSupplyOrder("owner-ful017", AdminCreateSupplyOrderInput{
		AppID:       "app-ful017",
		AgentID:     "agent-ful017",
		ProductID:   "product-ful017",
		ProductName: "Manual",
		ProductType: models.ProductTypeTime,
		Quantity:    1000,
		UnitPrice:   1,
	})
	require.NoError(t, err)
	require.Equal(t, 1000, order.Quantity)
}

func TestAdminSupplyOrderServiceCreateSupplyOrderRetriesDuplicateOrderNo(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", UserID: "owner-1", Name: "Agent One", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"app-1"}, DiscountRate: 100, Balance: 500}).Error)
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-DUPLICATE", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent One", ProductName: "Existing", Quantity: 1, Status: models.SupplyOrderStatusPending}).Error)

	oldGenerate := GenerateSupplyOrderNoForService
	attempt := 0
	GenerateSupplyOrderNoForService = func() string {
		attempt++
		return fmt.Sprintf("SUP-DUPLICATE-%02d", attempt)
	}
	t.Cleanup(func() {
		GenerateSupplyOrderNoForService = oldGenerate
	})

	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-DUPLICATE-01", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent One", ProductName: "Existing", Quantity: 1, Status: models.SupplyOrderStatusPending}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-duplicate", AppID: "app-1", Name: "Manual", Type: models.ProductTypeTime, TimeValue: 43200, Price: 50, Status: models.ProductStatusActive}).Error)

	order, err := service.CreateSupplyOrder("owner-1", AdminCreateSupplyOrderInput{
		AppID:       "app-1",
		AgentID:     "agent-1",
		ProductID:   "product-duplicate",
		ProductName: "Manual",
		ProductType: models.ProductTypeTime,
		Quantity:    1,
		UnitPrice:   50,
		Remark:      "retry duplicate",
	})
	require.NoError(t, err)
	require.Equal(t, "SUP-DUPLICATE-02", order.OrderNo)
	require.Equal(t, 2, attempt)

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-1").First(&agent).Error)
	require.Equal(t, 450.0, agent.Balance)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("license_user_id = ?", "agent-1").Count(&balanceLogCount).Error)
	require.Equal(t, int64(1), balanceLogCount)
}

func TestAdminSupplyOrderServiceProcessSupplyOrderMintsWholesaleCards(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	placed := time.Date(2026, 5, 14, 9, 0, 0, 0, time.UTC)
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", UserID: "owner-1", Name: "Agent One", Status: models.AgentStatusActive}).Error)
	order := &models.SupplyOrder{OrderNo: "SUP-PROCESS", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent One", ProductID: "product-1", ProductName: "Month", ProductType: models.ProductTypeTime, TimeValue: 43200, Quantity: 2, UnitPrice: 80, TotalPrice: 160, Status: models.SupplyOrderStatusPending, CreatedAt: placed}
	require.NoError(t, db.Create(order).Error)

	minted, err := service.ProcessSupplyOrder(order, now)
	require.NoError(t, err)
	require.Equal(t, 2, minted)

	var wholesale models.Order
	require.NoError(t, db.Where("order_no = ?", "SUP-PROCESS").Take(&wholesale).Error)
	require.Equal(t, models.OrderSourceWholesale, wholesale.Source)
	require.Equal(t, models.OrderStatusDelivered, wholesale.Status)
	require.Equal(t, "agent-1", *wholesale.AgentID)
	require.Equal(t, 160.0, wholesale.TotalAmount)
	require.EqualValues(t, 16000, wholesale.TotalAmountMinor)
	require.Equal(t, 43200, wholesale.TimeValue)
	require.True(t, placed.Equal(*wholesale.PaidAt), "paid from the agent balance when placed")
	grant, err := NewOrderGrantResolver(db).GrantFor(context.Background(), wholesale.OrderID)
	require.NoError(t, err)
	require.Equal(t, Grant{Kind: GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * day}, grant)

	var cards []models.RedeemCode
	require.NoError(t, db.Where("purchase_id = ?", wholesale.OrderID).Order("created_at, redeem_code_id").Find(&cards).Error)
	require.Len(t, cards, 2)
	for _, card := range cards {
		require.Equal(t, models.RedeemCodeKindPaid, card.Kind)
		require.True(t, now.Add(config.GetRedeemTTL(false)).Equal(card.ExpiresAt))
	}

	var auditCount, fetchCount int64
	require.NoError(t, db.Model(&models.AgentAuditRecord{}).Count(&auditCount).Error)
	require.NoError(t, db.Model(&models.CardFetchRecord{}).Count(&fetchCount).Error)
	require.Zero(t, auditCount, "processing no longer writes a row per card")
	require.Zero(t, fetchCount, "nobody fetched the numbers yet")

	var stored models.SupplyOrder
	require.NoError(t, db.Where("order_id = ?", "SUP-PROCESS").Take(&stored).Error)
	require.Equal(t, models.SupplyOrderStatusCompleted, stored.Status)
	require.Empty(t, stored.Cards, "no card number is stored")
	require.NotNil(t, stored.CompletedAt)

	batches, err := service.Batches([]models.SupplyOrder{stored}, now)
	require.NoError(t, err)
	require.Equal(t, SupplyOrderBatch{BatchID: wholesale.OrderID, Counts: CardBatchCounts{Total: 2, Unused: 2}}, batches["SUP-PROCESS"])

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-1").First(&agent).Error)
	require.Equal(t, 160.0, agent.TotalSales)
	require.Equal(t, 1, agent.TotalOrders)
	require.NotNil(t, agent.LastActive)
}

func TestAgentPortalOrderServiceFetchCodesGivesOnlyRedeemableCardsAndRecordsEachFetch(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	portal := NewAgentPortalOrderService(db)
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", UserID: "owner-1", Name: "Agent One", Status: models.AgentStatusActive}).Error)
	order := &models.SupplyOrder{OrderNo: "SUP-LIVE", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent One", ProductName: "Coins", ProductType: models.ProductTypePoints, PointsValue: 100, Quantity: 3, Status: models.SupplyOrderStatusPending}
	pending := models.SupplyOrder{OrderNo: "SUP-PENDING", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", ProductType: models.ProductTypeTime, TimeValue: 60, Quantity: 1, Status: models.SupplyOrderStatusPending}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&pending).Error)
	_, err := service.ProcessSupplyOrder(order, now)
	require.NoError(t, err)
	fetcher := CardFetchInput{AgentID: "agent-1", AgentName: "Agent One", IP: "10.0.0.1", Now: now}

	first, err := portal.FetchCodes(order, fetcher)
	require.NoError(t, err)
	require.Len(t, first.Codes, 3)
	again, err := portal.FetchCodes(order, fetcher)
	require.NoError(t, err)
	require.Equal(t, first.Codes, again.Codes, "the agent may fetch again while cards stay redeemable")

	result, err := NewOrderRedeemCodeService(db).RevokeByCode("app-1", first.Codes[0], now)
	require.NoError(t, err)
	require.Equal(t, 1, result.Revoked)
	afterRevoke, err := portal.FetchCodes(order, fetcher)
	require.NoError(t, err)
	require.Equal(t, first.Codes[1:], afterRevoke.Codes, "a revoked card is not given out")

	expired, err := portal.FetchCodes(order, CardFetchInput{AgentID: "agent-1", AgentName: "Agent One", Now: now.Add(config.GetRedeemTTL(false))})
	require.NoError(t, err)
	require.Empty(t, expired.Codes, "cards past their deadline are not given out")
	require.Equal(t, afterRevoke.BatchID, expired.BatchID)

	_, err = portal.FetchCodes(&pending, fetcher)
	require.ErrorIs(t, err, ErrSupplyOrderNotMinted)

	var records []models.CardFetchRecord
	require.NoError(t, db.Order("card_count DESC, fetch_id").Find(&records).Error)
	require.Len(t, records, 3, "every fetch that gave numbers is recorded; the empty one is not")
	counts := []int{records[0].CardCount, records[1].CardCount, records[2].CardCount}
	require.Equal(t, []int{3, 3, 2}, counts)
	for _, record := range records {
		require.Equal(t, "owner-1", record.UserID)
		require.Equal(t, "agent-1", record.AgentID)
		require.Equal(t, "Agent One", record.AgentName)
		require.Equal(t, "SUP-LIVE", record.SupplyOrderNo)
		require.Equal(t, first.BatchID, record.PurchaseID)
		require.Equal(t, "Coins", record.ProductName)
		require.Equal(t, "10.0.0.1", record.IP)
	}

	batches, err := service.Batches([]models.SupplyOrder{*order, pending}, now)
	require.NoError(t, err)
	require.Equal(t, CardBatchCounts{Total: 3, Unused: 2, Revoked: 1}, batches["SUP-LIVE"].Counts)
	_, processed := batches["SUP-PENDING"]
	require.False(t, processed, "an order never processed has no batch")
}

func TestAdminSupplyOrderServiceProcessSupplyOrderRefusesCardsNobodyCanUse(t *testing.T) {
	cases := map[string]*models.SupplyOrder{
		"unlimited coins":     {ProductType: models.ProductTypePoints, IsUnlimitedPoints: true},
		"time and coins both": {ProductType: models.ProductTypeCombo, TimeValue: 60, PointsValue: 5},
	}
	for name, order := range cases {
		t.Run(name, func(t *testing.T) {
			db := setupAdminSupplyOrderServiceTestDB(t)
			service := NewAdminSupplyOrderService(db)
			order.OrderNo, order.UserID, order.AppID, order.AgentID = "SUP-UNUSABLE", "owner-1", "app-1", "agent-1"
			order.Quantity, order.Status = 1, models.SupplyOrderStatusPending
			require.NoError(t, db.Create(order).Error)

			_, err := service.ProcessSupplyOrder(order, time.Now())
			require.ErrorIs(t, err, ErrItemCodeInvalid)

			var cardCount, orderCount int64
			require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cardCount).Error)
			require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
			require.Zero(t, cardCount)
			require.Zero(t, orderCount)
		})
	}
}

func TestFUL017AdminSupplyOrderServiceRejectsOversizedStoredOrderBeforeAllocation(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	order := &models.SupplyOrder{
		OrderNo:     "SUP-FUL017-OVERSIZED",
		UserID:      "owner-ful017",
		AppID:       "app-ful017",
		AgentID:     "agent-ful017",
		AgentName:   "Agent FUL-017",
		ProductName: "Month",
		ProductType: models.ProductTypeTime,
		Quantity:    1001,
		Status:      models.SupplyOrderStatusPending,
	}
	require.NoError(t, db.Create(order).Error)

	var minted int
	var processErr error
	require.NotPanics(t, func() {
		minted, processErr = service.ProcessSupplyOrder(order, time.Now())
	})
	require.Zero(t, minted)
	require.EqualError(t, processErr, "supply order quantity exceeds limit")

	var cardCount, auditCount int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cardCount).Error)
	require.NoError(t, db.Model(&models.AgentAuditRecord{}).Count(&auditCount).Error)
	require.Zero(t, cardCount)
	require.Zero(t, auditCount)

	var stored models.SupplyOrder
	require.NoError(t, db.Where("supply_order_id = ?", order.ID).First(&stored).Error)
	require.Equal(t, models.SupplyOrderStatusPending, stored.Status)
}

func TestAdminSupplyOrderServiceProcessSupplyOrderRejectsAlreadyClaimedOrder(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", UserID: "owner-1", Name: "Agent One", Status: models.AgentStatusActive}).Error)
	order := &models.SupplyOrder{OrderNo: "SUP-CLAIM", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent One", ProductName: "Month", ProductType: models.ProductTypeTime, TimeValue: 43200, Quantity: 1, TotalPrice: 80, Status: models.SupplyOrderStatusPending}
	require.NoError(t, db.Create(order).Error)

	minted, err := service.ProcessSupplyOrder(order, now)
	require.NoError(t, err)
	require.Equal(t, 1, minted)

	staleOrder := *order
	staleOrder.Status = models.SupplyOrderStatusPending
	_, err = service.ProcessSupplyOrder(&staleOrder, now.Add(time.Minute))
	require.ErrorIs(t, err, ErrSupplyOrderNotPending)

	var cardCount int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cardCount).Error)
	require.Equal(t, int64(1), cardCount)

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-1").First(&agent).Error)
	require.Equal(t, 80.0, agent.TotalSales)
	require.Equal(t, 1, agent.TotalOrders)
}

func TestAdminSupplyOrderServiceProcessSupplyOrderMarksFailedWhenIssuingFails(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	order := &models.SupplyOrder{OrderNo: "SUP-FAIL", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent One", ProductName: "Month", ProductType: models.ProductTypeTime, TimeValue: 43200, Quantity: 1, Status: models.SupplyOrderStatusPending}
	require.NoError(t, db.Create(order).Error)
	// An order already holding the number makes the wholesale order insert fail.
	require.NoError(t, db.Create(&models.Order{AppID: "app-1", OrderNo: "SUP-FAIL"}).Error)

	_, err := service.ProcessSupplyOrder(order, time.Now())
	require.Error(t, err)

	reloaded, err := service.GetSupplyOrderByOrderNo("owner-1", "SUP-FAIL")
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderStatusFailed, reloaded.Status)
	require.Equal(t, "生成卡密失败", reloaded.AdminRemark)
	var cardCount int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cardCount).Error)
	require.Zero(t, cardCount)
}

func TestAdminSupplyOrderServiceProcessSupplyOrderRollsBackCardsWhenCompletingFails(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	serviceDB := db.Session(&gorm.Session{SkipDefaultTransaction: true})
	service := NewAdminSupplyOrderService(serviceDB)
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", UserID: "owner-1", Name: "Agent One", Status: models.AgentStatusActive}).Error)
	order := &models.SupplyOrder{OrderNo: "SUP-AUDIT-FAIL", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent One", ProductName: "Month", ProductType: models.ProductTypeTime, TimeValue: 43200, Quantity: 1, TotalPrice: 80, Status: models.SupplyOrderStatusPending}
	require.NoError(t, db.Create(order).Error)

	completeErr := errors.New("agent totals update failed")
	callbackName := "test:fail_supply_agent_totals"
	require.NoError(t, serviceDB.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table == "agents" {
			_ = tx.AddError(completeErr)
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, serviceDB.Callback().Update().Remove(callbackName))
	})

	minted, err := service.ProcessSupplyOrder(order, now)
	require.ErrorIs(t, err, completeErr)
	require.Zero(t, minted)

	var cardCount, orderCount int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cardCount).Error)
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Zero(t, cardCount)
	require.Zero(t, orderCount)

	reloaded, err := service.GetSupplyOrderByOrderNo("owner-1", "SUP-AUDIT-FAIL")
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderStatusFailed, reloaded.Status)
	require.Equal(t, "生成卡密失败", reloaded.AdminRemark)
	require.Empty(t, reloaded.Cards)
	require.Nil(t, reloaded.CompletedAt)

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-1").First(&agent).Error)
	require.Zero(t, agent.TotalSales)
	require.Equal(t, 0, agent.TotalOrders)
	require.Nil(t, agent.LastActive)
}

func TestAdminSupplyOrderServiceCancelDeleteAndRetry(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", UserID: "owner-1", Name: "Agent One", Balance: 100}).Error)
	order := &models.SupplyOrder{OrderNo: "SUP-CANCEL", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent One", Quantity: 1, TotalPrice: 60, Status: models.SupplyOrderStatusPending, Remark: "cancel me"}
	require.NoError(t, db.Create(order).Error)

	require.NoError(t, service.CancelSupplyOrder(order, "owner-1"))
	agent, err := service.FindAgentForUser("agent-1", "owner-1")
	require.NoError(t, err)
	require.Equal(t, 160.0, agent.Balance)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_id = ?", "SUP-CANCEL").First(&balanceLog).Error)
	require.Equal(t, models.BalanceLogTypeCompensate, balanceLog.Type)
	require.Equal(t, 60.0, balanceLog.MoneyChange)
	require.Equal(t, 100.0, balanceLog.BeforeMoney)
	require.Equal(t, 160.0, balanceLog.AfterMoney)
	require.Equal(t, "supply_order_cancel", balanceLog.RelatedType)
	require.Equal(t, "取消供货订单退款: cancel me", balanceLog.Remark)

	reloaded, err := service.GetSupplyOrderByOrderNo("owner-1", "SUP-CANCEL")
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderStatusFailed, reloaded.Status)

	require.ErrorIs(t, service.RetrySupplyOrder(reloaded), ErrSupplyOrderRetryNotAllowed)
	require.ErrorIs(t, service.DeleteSupplyOrder(reloaded), ErrSupplyOrderNotDeletable)
	_, err = service.GetSupplyOrderByOrderNo("owner-1", "SUP-CANCEL")
	require.NoError(t, err)
}

func TestReviewFUL026CancelSupplyOrderRejectsStaleOrder(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-ful026", UserID: "owner-ful026", Name: "Agent FUL-026", Balance: 100}).Error)
	order := &models.SupplyOrder{OrderNo: "SUP-FUL026", UserID: "owner-ful026", AppID: "app-ful026", AgentID: "agent-ful026", AgentName: "Agent FUL-026", Quantity: 1, TotalPrice: 60, Status: models.SupplyOrderStatusPending, Remark: "stale cancel"}
	require.NoError(t, db.Create(order).Error)

	var staleOrder models.SupplyOrder
	require.NoError(t, db.Where("order_id = ?", order.OrderNo).First(&staleOrder).Error)

	require.NoError(t, service.CancelSupplyOrder(order, "owner-ful026"))
	require.NoError(t, service.CancelSupplyOrder(&staleOrder, "owner-ful026"))

	agent, err := service.FindAgentForUser("agent-ful026", "owner-ful026")
	require.NoError(t, err)
	require.Equal(t, 160.0, agent.Balance)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_type = ? AND related_id = ?", "supply_order_cancel", order.OrderNo).Count(&balanceLogCount).Error)
	require.Equal(t, int64(1), balanceLogCount)
	reloaded, err := service.GetSupplyOrderByOrderNo("owner-ful026", order.OrderNo)
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderStatusFailed, reloaded.Status)
}

func TestReviewFUL026CancelSupplyOrderRejectsAfterProcessing(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-ful026-process", UserID: "owner-ful026-process", Name: "Agent FUL-026 Process", Balance: 100}).Error)
	order := &models.SupplyOrder{OrderNo: "SUP-FUL026-PROCESS", UserID: "owner-ful026-process", AppID: "app-ful026-process", AgentID: "agent-ful026-process", AgentName: "Agent FUL-026 Process", ProductType: models.ProductTypeTime, TimeValue: 43200, Quantity: 1, TotalPrice: 60, Status: models.SupplyOrderStatusPending}
	require.NoError(t, db.Create(order).Error)

	var staleOrder models.SupplyOrder
	require.NoError(t, db.Where("order_id = ?", order.OrderNo).First(&staleOrder).Error)
	_, err := service.ProcessSupplyOrder(order, time.Date(2026, 7, 30, 19, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	require.ErrorIs(t, service.CancelSupplyOrder(&staleOrder, "owner-ful026-process"), ErrSupplyOrderNotPending)
	agent, err := service.FindAgentForUser("agent-ful026-process", "owner-ful026-process")
	require.NoError(t, err)
	require.Equal(t, 100.0, agent.Balance)

	var balanceLogCount, cardCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_type = ? AND related_id = ?", "supply_order_cancel", order.OrderNo).Count(&balanceLogCount).Error)
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cardCount).Error)
	require.Zero(t, balanceLogCount)
	require.Equal(t, int64(1), cardCount)
	reloaded, err := service.GetSupplyOrderByOrderNo("owner-ful026-process", order.OrderNo)
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderStatusCompleted, reloaded.Status)
}

func TestReviewFUL027DeleteSupplyOrderRejectsStaleCompletedOrder(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-ful027", UserID: "owner-ful027", Name: "Agent FUL-027"}).Error)
	order := &models.SupplyOrder{OrderNo: "SUP-FUL027", UserID: "owner-ful027", AppID: "app-ful027", AgentID: "agent-ful027", AgentName: "Agent FUL-027", ProductType: models.ProductTypeTime, TimeValue: 43200, Quantity: 1, TotalPrice: 60, Status: models.SupplyOrderStatusPending}
	require.NoError(t, db.Create(order).Error)

	var staleOrder models.SupplyOrder
	require.NoError(t, db.Where("order_id = ?", order.OrderNo).First(&staleOrder).Error)
	_, err := service.ProcessSupplyOrder(order, time.Date(2026, 7, 30, 19, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	require.ErrorIs(t, service.DeleteSupplyOrder(&staleOrder), ErrSupplyOrderNotDeletable)
	reloaded, err := service.GetSupplyOrderByOrderNo("owner-ful027", order.OrderNo)
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderStatusCompleted, reloaded.Status)
	require.Empty(t, reloaded.Cards, "no card number is stored")

	var cardCount int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cardCount).Error)
	require.Equal(t, int64(1), cardCount)

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", order.AgentID).First(&agent).Error)
	require.Equal(t, 60.0, agent.TotalSales)
	require.Equal(t, 1, agent.TotalOrders)
}

func TestReviewFUL030DeleteSupplyOrderRechecksCurrentSnapshot(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	current := &models.SupplyOrder{
		OrderNo:     "SUP-FUL030",
		UserID:      "owner-ful030",
		AppID:       "app-ful030",
		AgentID:     "agent-ful030",
		ProductID:   "product-ful030",
		ProductType: models.ProductTypeTime,
		TimeValue:   1440,
		Quantity:    1,
		TotalPrice:  60,
		Status:      models.SupplyOrderStatusFailed,
	}
	require.NoError(t, db.Create(current).Error)

	// Simulate a caller holding an old, incomplete snapshot from before the
	// product and charge fields were written.
	stale := &models.SupplyOrder{
		ID:      current.ID,
		OrderNo: current.OrderNo,
		UserID:  current.UserID,
	}
	require.ErrorIs(t, service.DeleteSupplyOrder(stale), ErrSupplyOrderNotDeletable)

	var preserved models.SupplyOrder
	require.NoError(t, db.Where("order_id = ?", current.OrderNo).First(&preserved).Error)
	require.Equal(t, 60.0, preserved.TotalPrice)
	require.Equal(t, "product-ful030", preserved.ProductID)
}

func TestReviewFUL028RetrySupplyOrderRejectsRefundedCancellation(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-ful028", UserID: "owner-ful028", Name: "Agent FUL-028", Balance: 40}).Error)
	order := &models.SupplyOrder{OrderNo: "SUP-FUL028", UserID: "owner-ful028", AppID: "app-ful028", AgentID: "agent-ful028", AgentName: "Agent FUL-028", Quantity: 1, TotalPrice: 60, Status: models.SupplyOrderStatusPending}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, service.CancelSupplyOrder(order, "owner-ful028"))

	reloaded, err := service.GetSupplyOrderByOrderNo("owner-ful028", order.OrderNo)
	require.NoError(t, err)
	require.ErrorIs(t, service.RetrySupplyOrder(reloaded), ErrSupplyOrderRetryNotAllowed)

	reloaded, err = service.GetSupplyOrderByOrderNo("owner-ful028", order.OrderNo)
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderStatusFailed, reloaded.Status)
	agent, err := service.FindAgentForUser("agent-ful028", "owner-ful028")
	require.NoError(t, err)
	require.Equal(t, 100.0, agent.Balance)

	var cardCount, cancellationLogCount int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cardCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_type = ? AND related_id = ?", "supply_order_cancel", order.OrderNo).Count(&cancellationLogCount).Error)
	require.Zero(t, cardCount)
	require.Equal(t, int64(1), cancellationLogCount)
}

func TestReviewFUL028RetrySupplyOrderAllowsProcessingFailure(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	order := &models.SupplyOrder{OrderNo: "SUP-FUL028-RETRY", UserID: "owner-ful028-retry", AppID: "app-ful028-retry", AgentID: "agent-ful028-retry", AgentName: "Agent FUL-028 Retry", ProductType: models.ProductTypeTime, TimeValue: 43200, Quantity: 1, TotalPrice: 60, Status: models.SupplyOrderStatusFailed, AdminRemark: "生成卡密失败"}
	require.NoError(t, db.Create(order).Error)

	require.NoError(t, service.RetrySupplyOrder(order))
	reloaded, err := service.GetSupplyOrderByOrderNo("owner-ful028-retry", order.OrderNo)
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderStatusPending, reloaded.Status)
}

func TestReviewFUL029CreateSupplyOrderRejectsUnauthorizedAgentApp(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        "agent-ful029",
		UserID:         "owner-ful029",
		Name:           "Agent FUL-029",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{"app-ful029-authorized"},
		DiscountRate:   100,
		Balance:        500,
	}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-ful029", AppID: "app-ful029-unauthorized", Name: "Foreign", Type: models.ProductTypeTime, Price: 20, Status: models.ProductStatusActive}).Error)

	order, err := service.CreateSupplyOrder("owner-ful029", AdminCreateSupplyOrderInput{
		AppID:       "app-ful029-unauthorized",
		AgentID:     "agent-ful029",
		ProductID:   "product-ful029",
		Quantity:    1,
		UnitPrice:   20,
		ProductName: "Foreign",
		ProductType: models.ProductTypeTime,
	})
	require.Nil(t, order)
	require.ErrorIs(t, err, ErrSupplyOrderAgentAppUnauthorized)

	agent, err := service.FindAgentForUser("agent-ful029", "owner-ful029")
	require.NoError(t, err)
	require.Equal(t, 500.0, agent.Balance)
	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)
}

func TestAdminSupplyOrderServiceFreezesProductSnapshotBeforeDebitAndProcessing(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        "agent-snapshot",
		UserID:         "owner-snapshot",
		Name:           "Snapshot Agent",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{"app-snapshot"},
		DiscountRate:   100,
		Balance:        500,
	}).Error)
	product := models.Product{
		ProductID:     "product-snapshot",
		AppID:         "app-snapshot",
		Name:          "Standard",
		Type:          models.ProductTypePoints,
		Price:         20,
		PointsValue:   64,
		CardUsageType: models.CardUsageRecharge,
		Status:        models.ProductStatusActive,
	}
	require.NoError(t, db.Create(&product).Error)

	order, err := service.CreateSupplyOrder("owner-snapshot", AdminCreateSupplyOrderInput{
		AppID:     product.AppID,
		AgentID:   "agent-snapshot",
		ProductID: product.ProductID,
		Quantity:  1,
	})
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderSnapshotReady, order.SnapshotStatus)
	require.Equal(t, models.SupplyOrderSnapshotSourceSelf, order.SnapshotSource)
	require.Equal(t, models.CardUsageRecharge, order.CardUsageType)
	require.Equal(t, 64, order.PointsValue)

	require.NoError(t, db.Model(&models.Product{}).Where("product_id = ?", product.ProductID).Updates(map[string]interface{}{
		"name":            "Mutated",
		"points_value":    512,
		"card_usage_type": models.CardUsageLogin,
	}).Error)

	_, err = service.ProcessSupplyOrder(order, time.Now())
	require.NoError(t, err)
	var wholesale models.Order
	require.NoError(t, db.Where("order_no = ?", order.OrderNo).First(&wholesale).Error)
	require.Equal(t, models.CardUsageRecharge, wholesale.CardUsageType)
	require.Equal(t, 64, wholesale.PointsValue)
	grant, err := NewOrderGrantResolver(db).GrantFor(context.Background(), wholesale.OrderID)
	require.NoError(t, err)
	require.EqualValues(t, 64, grant.Coins, "the cards grant what the order froze, not the product today")
}

func TestAdminSupplyOrderServiceRejectsInvalidProductBeforeDebit(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        "agent-invalid-contract",
		UserID:         "owner-invalid-contract",
		Name:           "Invalid Contract Agent",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{"app-invalid-contract"},
		DiscountRate:   100,
		Balance:        100,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-invalid-contract",
		AppID:     "app-invalid-contract",
		Name:      "Zero Entitlement",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
	}).Error)

	order, err := service.CreateSupplyOrder("owner-invalid-contract", AdminCreateSupplyOrderInput{
		AppID:     "app-invalid-contract",
		AgentID:   "agent-invalid-contract",
		ProductID: "product-invalid-contract",
		Quantity:  1,
	})
	require.Nil(t, order)
	require.ErrorIs(t, err, ErrInvalidProductCardContract)

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-invalid-contract").First(&agent).Error)
	require.Equal(t, 100.0, agent.Balance)
	var orderCount, logCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&logCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, logCount)
}

func TestAdminSupplyOrderServiceRepairsManualReviewSnapshotFromSameApp(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	order := models.SupplyOrder{
		OrderNo:        "SUP-MANUAL-REVIEW",
		UserID:         "owner-manual-review",
		AppID:          "app-manual-review",
		AgentID:        "agent-manual-review",
		AgentName:      "Manual Review Agent",
		Quantity:       1,
		Status:         models.SupplyOrderStatusFailed,
		SnapshotStatus: models.SupplyOrderSnapshotManualReview,
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&[]models.Product{
		{ProductID: "product-repair", AppID: order.AppID, Name: "Two Rebinds", Type: models.ProductTypeUnbind, CardUsageType: models.CardUsageUnbind, UnbindQuota: 2, Status: models.ProductStatusActive},
		{ProductID: "product-foreign", AppID: "app-other", Name: "Foreign", Type: models.ProductTypeTime, TimeValue: 43200, Status: models.ProductStatusActive},
		{ProductID: "product-invalid", AppID: order.AppID, Name: "Invalid", Type: models.ProductTypeTime, Status: models.ProductStatusActive},
	}).Error)

	_, err := service.RepairSupplyOrderSnapshot(&order, order.UserID, "product-foreign")
	require.ErrorIs(t, err, ErrSupplyOrderProductUnavailable)
	_, err = service.RepairSupplyOrderSnapshot(&order, order.UserID, "product-invalid")
	require.ErrorIs(t, err, ErrInvalidProductCardContract)
	require.ErrorIs(t, service.DeleteSupplyOrder(&order), ErrSupplyOrderNotDeletable)
	var preserved models.SupplyOrder
	require.NoError(t, db.Where("order_id = ?", order.OrderNo).First(&preserved).Error)
	require.Equal(t, models.SupplyOrderSnapshotManualReview, preserved.SnapshotStatus)

	repaired, err := service.RepairSupplyOrderSnapshot(&order, order.UserID, "product-repair")
	require.NoError(t, err)
	require.Equal(t, models.SupplyOrderSnapshotReady, repaired.SnapshotStatus)
	require.Equal(t, models.SupplyOrderSnapshotSourceAdminProduct, repaired.SnapshotSource)
	require.Equal(t, models.ProductTypeUnbind, repaired.ProductType)
	require.Equal(t, models.CardUsageUnbind, repaired.CardUsageType)
	require.Equal(t, 2, repaired.UnbindQuota)
	require.NoError(t, service.RetrySupplyOrder(repaired))

	_, err = service.ProcessSupplyOrder(repaired, time.Now())
	require.NoError(t, err)
	var wholesale models.Order
	require.NoError(t, db.Where("order_no = ?", repaired.OrderNo).First(&wholesale).Error)
	require.Equal(t, models.CardUsageUnbind, wholesale.CardUsageType)
	require.Equal(t, 2, wholesale.UnbindQuota)
	var cardCount int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Where("purchase_id = ?", wholesale.OrderID).Count(&cardCount).Error)
	require.EqualValues(t, 1, cardCount)
	_, err = NewOrderGrantResolver(db).GrantFor(context.Background(), wholesale.OrderID)
	require.ErrorIs(t, err, ErrItemCodeNotRedeemable, "rebind cards are spent at first authentication")
}

func TestAdminSupplyOrderServiceManualReviewCannotProcessOrRetryAndCancelIsIdempotent(t *testing.T) {
	db := setupAdminSupplyOrderServiceTestDB(t)
	service := NewAdminSupplyOrderService(db)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-review-cancel", UserID: "owner-review-cancel", Name: "Review Agent", Balance: 40}).Error)
	pending := models.SupplyOrder{
		OrderNo:        "SUP-REVIEW-PENDING",
		UserID:         "owner-review-cancel",
		AppID:          "app-review-cancel",
		AgentID:        "agent-review-cancel",
		AgentName:      "Review Agent",
		Quantity:       1,
		Status:         models.SupplyOrderStatusPending,
		SnapshotStatus: models.SupplyOrderSnapshotManualReview,
	}
	require.NoError(t, db.Create(&pending).Error)
	_, err := service.ProcessSupplyOrder(&pending, time.Now())
	require.ErrorIs(t, err, ErrSupplyOrderSnapshotNotReady)

	failed := models.SupplyOrder{
		OrderNo:        "SUP-REVIEW-FAILED",
		UserID:         "owner-review-cancel",
		AppID:          "app-review-cancel",
		AgentID:        "agent-review-cancel",
		AgentName:      "Review Agent",
		Quantity:       1,
		TotalPrice:     60,
		Status:         models.SupplyOrderStatusFailed,
		SnapshotStatus: models.SupplyOrderSnapshotManualReview,
	}
	require.NoError(t, db.Create(&failed).Error)
	require.ErrorIs(t, service.RetrySupplyOrder(&failed), ErrSupplyOrderRetryNotAllowed)
	require.NoError(t, service.CancelSupplyOrder(&failed, failed.UserID))
	require.NoError(t, service.CancelSupplyOrder(&failed, failed.UserID))

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", failed.AgentID).First(&agent).Error)
	require.Equal(t, 100.0, agent.Balance)
	var cancelLogs, cards int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_type = ? AND related_id = ?", "supply_order_cancel", failed.OrderNo).Count(&cancelLogs).Error)
	require.NoError(t, db.Model(&models.RedeemCode{}).Count(&cards).Error)
	require.Equal(t, int64(1), cancelLogs)
	require.Zero(t, cards)
	_, err = service.RepairSupplyOrderSnapshot(&failed, failed.UserID, "any-product")
	require.ErrorIs(t, err, ErrSupplyOrderSnapshotRepairDenied)
}
