/******************************************************************************
 *  File: internal/services/admin_agent_service_test.go
 *  Description: Unit tests for admin_agent_service module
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
	"math"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAdminAgentServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.User{},
		&models.Agent{},
		&models.AgentAuditRecord{},
		&models.SupplyOrder{},
		&models.Card{},
		&models.LicenseUser{},
		&models.OperationLog{},
		&models.BalanceLog{},
		&models.SalesRecord{},
		&models.Order{},
	))
	return db
}

func TestAdminAgentServiceListAndStats(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	require.NoError(t, db.Create(&[]models.Agent{
		{AgentID: "agent-list-1", UserID: "admin-agent", Name: "Alpha", Contact: "Alice", Phone: "13800000001", Username: "agent_alpha", Status: models.AgentStatusActive, Level: models.AgentLevelGold, TotalSales: 100},
		{AgentID: "agent-list-2", UserID: "admin-agent", Name: "Beta", Contact: "Bob", Phone: "13800000002", Username: "agent_beta", Status: models.AgentStatusPending, Level: models.AgentLevelBronze, TotalSales: 50},
		{AgentID: "agent-other", UserID: "other-admin", Name: "Other", Username: "agent_other", Status: models.AgentStatusInactive, Level: models.AgentLevelGold, TotalSales: 999},
	}).Error)

	agents, total, err := service.ListAgents(context.Background(), AdminAgentListParams{
		UserID:   "admin-agent",
		Status:   models.AgentStatusActive,
		Level:    models.AgentLevelGold,
		Keyword:  "Ali",
		Page:     1,
		PageSize: 20,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, agents, 1)
	require.Equal(t, "agent-list-1", agents[0].AgentID)

	stats, err := service.GetStats(context.Background(), "admin-agent")
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.Total)
	require.Equal(t, int64(1), stats.Active)
	require.Equal(t, int64(0), stats.Inactive)
	require.Equal(t, int64(1), stats.Pending)
	require.Equal(t, 150.0, stats.TotalSales)
}

func TestAdminAgentServiceListAgentsHonorsCanceledContext(t *testing.T) {
	service := NewAdminAgentService(setupAdminAgentServiceTestDB(t))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := service.ListAgents(ctx, AdminAgentListParams{UserID: "admin-agent", Page: 1, PageSize: 20})
	require.ErrorIs(t, err, context.Canceled)
}

func TestAdminAgentServiceUsernameConflictCreateAndUpdate(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-login-conflict",
		Username:     "admin_name",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
	}).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:      "agent-existing",
		UserID:       "admin-agent",
		Name:         "Existing",
		Username:     "agent_existing",
		PasswordHash: "hash",
		Status:       models.AgentStatusActive,
	}).Error)

	conflicted, err := service.HasConflictingLoginUsername("admin_name", "")
	require.NoError(t, err)
	require.True(t, conflicted)

	conflicted, err = service.HasConflictingLoginUsername("agent_existing", "agent-existing")
	require.NoError(t, err)
	require.False(t, conflicted)

	agent := &models.Agent{
		AgentID:      "agent-create",
		UserID:       "admin-agent",
		Name:         "Create",
		Username:     "agent_create",
		PasswordHash: "hash",
		Status:       models.AgentStatusPending,
	}
	require.NoError(t, service.CreateAgent(agent))

	require.NoError(t, service.UpdateAgent(agent, map[string]interface{}{"name": "Updated", "status": models.AgentStatusActive}))
	reloaded, err := service.GetAgentForUser("agent-create", "admin-agent")
	require.NoError(t, err)
	require.Equal(t, "Updated", reloaded.Name)
	require.Equal(t, models.AgentStatusActive, reloaded.Status)
}

func TestAdminAgentServiceDeleteCascadeAndStatus(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	agent := &models.Agent{
		AgentID:      "agent-delete",
		UserID:       "admin-agent",
		Name:         "Delete",
		Username:     "agent_delete",
		PasswordHash: "hash",
		Status:       models.AgentStatusPending,
	}
	require.NoError(t, db.Create(agent).Error)
	require.NoError(t, service.UpdateAgentStatus(agent, models.AgentStatusActive))

	reloaded, err := service.GetAgentForUser("agent-delete", "admin-agent")
	require.NoError(t, err)
	require.Equal(t, models.AgentStatusActive, reloaded.Status)

	require.NoError(t, db.Create(&models.AgentAuditRecord{RecordID: "audit-agent-delete", CardID: "card-agent-delete", CardCode: "CARDAGENTDELETE", AppID: "app-delete", AgentID: "agent-delete", UserID: "admin-agent"}).Error)
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "supply-agent-delete", AppID: "app-delete", AgentID: "agent-delete", UserID: "admin-agent"}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "card-agent-delete", AppID: "app-delete", AgentID: "agent-delete", Code: "CARDAGENTDELETE", Type: "day"}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "license-agent-delete", AppID: "app-delete", AgentID: "agent-delete", Username: "agent-user", PasswordHash: "hash", Status: models.UserStatusActive}).Error)
	require.NoError(t, db.Create(&models.OperationLog{LogID: "operation-agent-delete", UserID: "admin-agent", Module: "agent", Action: "update", TargetID: "agent-delete", Success: true}).Error)
	require.NoError(t, db.Create(&models.BalanceLog{LogID: "balance-agent-delete", AppID: "", UserID: "admin-agent", LicenseUserID: "agent-delete", Username: "Delete", Type: models.BalanceLogTypeRecharge}).Error)
	require.NoError(t, db.Create(&models.SalesRecord{RecordID: "sales-agent-delete", AppID: "app-delete", UserID: "admin-agent", BuyerType: "agent", BuyerID: "agent-delete"}).Error)
	agentID := "agent-delete"
	require.NoError(t, db.Create(&models.Order{OrderID: "order-agent-delete", AppID: "app-delete", OrderNo: "ORDER-AGENT-DELETE", AgentID: &agentID, Status: models.OrderStatusCancelled}).Error)

	require.NoError(t, service.DeleteAgentCascade(reloaded))

	_, err = service.GetAgentForUser("agent-delete", "admin-agent")
	require.Error(t, err)

	var auditRecordCount int64
	require.NoError(t, db.Model(&models.AgentAuditRecord{}).Where("agent_id = ?", "agent-delete").Count(&auditRecordCount).Error)
	require.Equal(t, int64(0), auditRecordCount)

	var supplyOrderCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Where("agent_id = ?", "agent-delete").Count(&supplyOrderCount).Error)
	require.Equal(t, int64(0), supplyOrderCount)

	var cardCount int64
	require.NoError(t, db.Model(&models.Card{}).Where("agent_id = ?", "agent-delete").Count(&cardCount).Error)
	require.Equal(t, int64(0), cardCount)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("target_id = ?", "agent-delete").Count(&logCount).Error)
	require.Equal(t, int64(0), logCount)

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Where("agent_id = ?", "agent-delete").Count(&orderCount).Error)
	require.Equal(t, int64(0), orderCount)
}

func TestAdminAgentServiceUpdateStatusClearsAgentInfoCache(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	oldDB := core.DB
	oldCache := core.Cache
	oldRedisEnabled := core.RedisEnabled
	oldRedisClient := core.RedisClient
	t.Cleanup(func() {
		core.DB = oldDB
		core.Cache = oldCache
		core.RedisEnabled = oldRedisEnabled
		core.RedisClient = oldRedisClient
	})
	core.DB = db
	core.RedisEnabled = false
	core.RedisClient = nil
	core.InitMemoryCache()
	core.Cache = &core.MemoryCacheInterface{}

	agent := &models.Agent{
		AgentID:      "agent-status-cache",
		UserID:       "admin-agent",
		Name:         "Status Cache",
		Username:     "agent_status_cache",
		PasswordHash: "hash",
		Status:       models.AgentStatusActive,
	}
	require.NoError(t, db.Create(agent).Error)
	require.NoError(t, core.CacheSet(core.AgentCachePrefix+agent.AgentID, *agent, time.Minute))

	require.NoError(t, service.UpdateAgentStatus(agent, models.AgentStatusInactive))

	cachedAgent, err := core.GetAgentInfo(agent.AgentID)
	require.NoError(t, err)
	require.Equal(t, models.AgentStatusInactive, cachedAgent.Status)
}

func TestAdminAgentServiceRechargeAndOperationLog(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	agent := &models.Agent{
		AgentID:      "agent-recharge",
		UserID:       "admin-agent",
		Name:         "Recharge",
		Username:     "agent_recharge",
		PasswordHash: "hash",
		Status:       models.AgentStatusActive,
		Balance:      20,
	}
	require.NoError(t, db.Create(agent).Error)

	result, err := service.RechargeAgent(agent, "admin-agent", 30, "top up")
	require.NoError(t, err)
	require.Equal(t, 20.0, result.OldBalance)
	require.Equal(t, 50.0, result.NewBalance)

	reloaded, err := service.GetAgentForUser("agent-recharge", "admin-agent")
	require.NoError(t, err)
	require.Equal(t, 50.0, reloaded.Balance)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ?", "agent-recharge").First(&balanceLog).Error)
	require.Equal(t, 30.0, balanceLog.MoneyChange)
	require.Equal(t, "top up", balanceLog.Remark)

	require.NoError(t, service.CreateOperationLog(&models.OperationLog{
		LogID:    "operation-agent-recharge",
		UserID:   "admin-agent",
		Module:   "agent",
		Action:   "recharge",
		TargetID: "agent-recharge",
		Success:  true,
	}))

	var operationLog models.OperationLog
	require.NoError(t, db.Where("log_id = ?", "operation-agent-recharge").First(&operationLog).Error)
	require.Equal(t, "recharge", operationLog.Action)
}

func TestAdminAgentServiceAcceptsZeroAmountRecharge(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	agent := &models.Agent{
		AgentID: "agent-zero-recharge",
		UserID:  "admin-agent",
		Name:    "Zero Recharge",
		Status:  models.AgentStatusActive,
		Balance: 0,
	}
	require.NoError(t, db.Create(agent).Error)

	result, err := service.RechargeAgent(agent, "admin-agent", 0, "no-op")
	require.NoError(t, err)
	require.Equal(t, 0.0, result.OldBalance)
	require.Equal(t, 0.0, result.NewBalance)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ?", agent.AgentID).First(&balanceLog).Error)
	require.Equal(t, 0.0, balanceLog.MoneyChange)
}

func TestAdminAgentServiceRejectsInvalidRechargeAmounts(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	agent := &models.Agent{AgentID: "agent-invalid-recharge", UserID: "admin-agent", Name: "Invalid", Balance: 10}
	require.NoError(t, db.Create(agent).Error)
	for _, amount := range []float64{-1, math.NaN(), math.Inf(1)} {
		result, err := service.RechargeAgent(agent, "admin-agent", amount, "invalid")
		require.ErrorIs(t, err, ErrAdminAgentRechargeAmountInvalid)
		require.Zero(t, result)
	}
	var stored models.Agent
	require.NoError(t, db.First(&stored, "agent_id = ?", agent.AgentID).Error)
	require.Equal(t, 10.0, stored.Balance)
}

func TestFUL018StaleAgentRechargePreservesAllCredits(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	agent := &models.Agent{
		AgentID:  "agent-ful018",
		UserID:   "admin-agent",
		Name:     "FUL018 Recharge",
		Username: "agent_ful018",
		Status:   models.AgentStatusActive,
		Balance:  20,
	}
	require.NoError(t, db.Create(agent).Error)

	staleSnapshot := *agent
	_, err := service.RechargeAgent(agent, "admin-agent", 30, "first credit")
	require.NoError(t, err)
	_, err = service.RechargeAgent(&staleSnapshot, "admin-agent", 30, "second credit")
	require.NoError(t, err)

	var storedAgent models.Agent
	require.NoError(t, db.Where("agent_id = ?", agent.AgentID).First(&storedAgent).Error)
	require.Equal(t, 80.0, storedAgent.Balance)

	var balanceLogs []models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ?", agent.AgentID).Order("created_at ASC").Find(&balanceLogs).Error)
	require.Len(t, balanceLogs, 2)
	require.Equal(t, 60.0, balanceLogs[0].MoneyChange+balanceLogs[1].MoneyChange)
	require.ElementsMatch(t, []float64{20, 50}, []float64{balanceLogs[0].BeforeMoney, balanceLogs[1].BeforeMoney})
	require.ElementsMatch(t, []float64{50, 80}, []float64{balanceLogs[0].AfterMoney, balanceLogs[1].AfterMoney})
}
