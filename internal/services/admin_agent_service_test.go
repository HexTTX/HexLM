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
		&models.OperationLog{},
		&models.Purchase{},
		&models.StoreLink{},
	))
	return db
}

func TestAdminAgentServiceListAndStats(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	require.NoError(t, db.Create(&[]models.Agent{
		{AgentID: "agent-list-1", UserID: "admin-agent", Name: "Alpha", Contact: "Alice", Phone: "13800000001", Username: "agent_alpha", Status: models.AgentStatusActive, Level: models.AgentLevelGold},
		{AgentID: "agent-list-2", UserID: "admin-agent", Name: "Beta", Contact: "Bob", Phone: "13800000002", Username: "agent_beta", Status: models.AgentStatusPending, Level: models.AgentLevelBronze},
		{AgentID: "agent-other", UserID: "other-admin", Name: "Other", Username: "agent_other", Status: models.AgentStatusInactive, Level: models.AgentLevelGold},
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

	require.NoError(t, db.Create(&models.OperationLog{LogID: "operation-agent-delete", UserID: "admin-agent", Module: "agent", Action: "update", TargetID: "agent-delete", Success: true}).Error)
	agentID := "agent-delete"
	sold := createTestPurchase(t, db, models.Purchase{AppID: "app-delete", Channel: models.PurchaseChannelIssue, SoldByAgentID: &agentID})
	bought := createTestPurchase(t, db, models.Purchase{AppID: "app-delete", Channel: models.PurchaseChannelWholesale, AmountMinor: 9900, BuyerAgentID: &agentID})

	require.NoError(t, service.DeleteAgentCascade(reloaded))

	_, err = service.GetAgentForUser("agent-delete", "admin-agent")
	require.Error(t, err)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("target_id = ?", "agent-delete").Count(&logCount).Error)
	require.Equal(t, int64(0), logCount)

	// Purchases credited to the agent outlive the account: their cards are still out there.
	var purchaseIDs []string
	require.NoError(t, db.Model(&models.Purchase{}).Order("purchase_id").Pluck("purchase_id", &purchaseIDs).Error)
	require.ElementsMatch(t, []string{sold.PurchaseID, bought.PurchaseID}, purchaseIDs)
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

func TestAdminAgentServiceCreateOperationLog(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)

	require.NoError(t, service.CreateOperationLog(&models.OperationLog{
		LogID:    "operation-agent-update",
		UserID:   "admin-agent",
		Module:   "agent",
		Action:   "update",
		TargetID: "agent-update",
		Success:  true,
	}))

	var operationLog models.OperationLog
	require.NoError(t, db.Where("log_id = ?", "operation-agent-update").First(&operationLog).Error)
	require.Equal(t, "update", operationLog.Action)
	require.Equal(t, "agent-update", operationLog.TargetID)
}
