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
		&models.Purchase{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{},
		&models.StoreLink{},
		&models.App{},
		&models.AgentTerms{},
		&models.AgentProgram{},
	))
	return db
}

func TestAdminAgentServiceListFiltersAndViews(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	upline := "agent-list-1"
	require.NoError(t, db.Create(&[]models.Agent{
		{AgentID: "agent-list-1", UserID: "admin-agent", Name: "Alpha", Contact: "Alice", Phone: "13800000001", Username: "agent_alpha", Status: models.AgentStatusActive, Kind: models.AgentKindWholesaler},
		{AgentID: "agent-list-2", UserID: "admin-agent", Name: "Beta", Contact: "Bob", Phone: "13800000002", Username: "agent_beta", Status: models.AgentStatusPending, ParentAgentID: &upline},
		{AgentID: "agent-other", UserID: "other-admin", Name: "Other", Username: "agent_other", Status: models.AgentStatusInactive, Kind: models.AgentKindWholesaler},
	}).Error)
	discount := int64(8000)
	require.NoError(t, db.Create(&models.AgentTerms{AgentID: "agent-list-1", RateLadder: models.AgentRateLadder{{RateBps: 500}}, WholesaleDiscountBps: &discount, UpdatedAt: time.Now()}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-list", Name: "Paint", UserID: "admin-agent"}).Error)
	activeKey := "app-list:agent-list-1"
	require.NoError(t, db.Create(&[]models.StoreLink{
		{StoreID: "store-list-1", AppID: "app-list", AgentID: &upline, Status: models.StoreLinkActive, ActiveKey: &activeKey, CreatedAt: time.Now()},
		{StoreID: "store-list-0", AppID: "app-list", AgentID: &upline, Status: models.StoreLinkRetired, CreatedAt: time.Now()},
	}).Error)

	agents, err := service.ListAgents(context.Background(), AdminAgentListParams{
		UserID: "admin-agent", Status: models.AgentStatusActive, Kind: models.AgentKindWholesaler, Keyword: "Ali",
	})
	require.NoError(t, err)
	require.Len(t, agents, 1)
	alpha := agents[0]
	require.Equal(t, "agent-list-1", alpha.ID)
	require.Equal(t, 1, alpha.ChildCount)
	require.Equal(t, models.AgentRateLadder{{RateBps: 500}}, alpha.RateLadder)
	require.EqualValues(t, 8000, *alpha.WholesaleDiscountBps)
	require.Equal(t, []AgentLinkLine{{AppID: "app-list", Name: "Paint"}}, alpha.LinkLines, "only the current link counts")

	agents, err = service.ListAgents(context.Background(), AdminAgentListParams{UserID: "admin-agent", Keyword: "agent_beta"})
	require.NoError(t, err)
	require.Len(t, agents, 1, "the login name is searched too")
	beta := agents[0]
	require.Equal(t, "Alpha", beta.ParentName, "the upline is named even when the filter leaves him out")
	require.Equal(t, models.AgentRateLadder{}, beta.RateLadder, "an agent without terms has an empty ladder")
	require.Equal(t, []AgentLinkLine{}, beta.LinkLines)

	agents, err = service.ListAgents(context.Background(), AdminAgentListParams{UserID: "admin-agent"})
	require.NoError(t, err)
	require.Len(t, agents, 2, "another owner's agents never show")
}

func TestAdminAgentServiceListAgentsHonorsCanceledContext(t *testing.T) {
	service := NewAdminAgentService(setupAdminAgentServiceTestDB(t))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := service.ListAgents(ctx, AdminAgentListParams{UserID: "admin-agent"})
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
	require.NoError(t, service.CreateAgent(agent, AgentTermsInput{}, time.Now()))
	require.Equal(t, models.AgentKindPromoter, agent.Kind, "a new agent is a promoter unless told otherwise")

	require.NoError(t, service.UpdateAgent(agent, map[string]any{"name": "Updated", "status": models.AgentStatusActive}, AgentChange{}, time.Now()))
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

	// The audit trail of the agent outlives him.
	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("target_id = ?", "agent-delete").Count(&logCount).Error)
	require.Equal(t, int64(1), logCount)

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
