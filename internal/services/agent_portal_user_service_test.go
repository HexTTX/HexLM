/******************************************************************************
 *  File: internal/services/agent_portal_user_service_test.go
 *  Description: Unit tests for agent_portal_user_service module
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
	"sync/atomic"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentPortalUserServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}, &models.UserStorage{}))
	return db
}

func TestAgentPortalUserServiceListUsersFiltersAndPaginates(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", BillingMode: "time"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-2", UserID: "owner-1", Name: "App 2", BillingMode: "points"}).Error)

	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	users := []models.LicenseUser{
		{UserID: "user-1", AppID: "app-1", AgentID: "agent-1", Username: "alpha-old", Email: "old@example.com", Status: models.UserStatusActive, BalanceTime: 10, CreatedAt: now.Add(-time.Hour)},
		{UserID: "user-2", AppID: "app-1", AgentID: "agent-1", Username: "alpha-new", Email: "new@example.com", Status: models.UserStatusActive, BalanceTime: 10, CreatedAt: now},
		{UserID: "user-expired", AppID: "app-1", AgentID: "agent-1", Username: "alpha-expired", Status: models.UserStatusActive, BalanceTime: 0, CreatedAt: now.Add(time.Hour)},
		{UserID: "user-other-agent", AppID: "app-1", AgentID: "agent-2", Username: "alpha-other-agent", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "user-other-app", AppID: "app-3", AgentID: "agent-1", Username: "alpha-other-app", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "user-hidden", AppID: "app-1", AgentID: "agent-1", Username: "alpha-hidden", Status: models.UserStatusHidden, BalanceTime: 10},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}

	result, err := service.ListUsers("agent-1", []string{"app-1", "app-2"}, AgentPortalUserFilters{
		Status:  models.UserStatusActive,
		Keyword: "alpha",
	}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "user-2", result.Items[0].UserID)

	expired, err := service.ListUsers("agent-1", []string{"app-1"}, AgentPortalUserFilters{Status: models.UserStatusExpired}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), expired.Total)
	require.Equal(t, "user-expired", expired.Items[0].UserID)

	for _, pagination := range [][2]int{{0, 0}, {-1, -1}, {1, maxServicePageSize + 1}} {
		result, err := service.ListUsers("agent-1", []string{"app-1", "app-2"}, AgentPortalUserFilters{
			Status:  models.UserStatusActive,
			Keyword: "alpha",
		}, pagination[0], pagination[1])
		require.NoError(t, err)
		require.Len(t, result.Items, 2)
	}
}

func TestAgentPortalUserServiceCreateUser(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "existing", AppID: "app-1", AgentID: "agent-1", Username: "taken"}).Error)

	created, err := service.CreateUser(models.LicenseUser{AppID: "app-1", AgentID: "agent-1", Username: "new-user", Status: models.UserStatusActive})
	require.NoError(t, err)
	require.NotEmpty(t, created.UserID)
	require.Equal(t, "new-user", created.Username)

	_, err = service.CreateUser(models.LicenseUser{AppID: "app-1", AgentID: "agent-1", Username: "taken"})
	require.ErrorIs(t, err, ErrAgentPortalUserConflict)
}

func TestAgentPortalUserServiceCreateUserMapsConcurrentDuplicate(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)

	callbackName := "test:agent_user_create_duplicate"
	inserted := false
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		user, ok := tx.Statement.Dest.(*models.LicenseUser)
		if inserted || !ok || user.Username != "race-user" {
			return
		}
		inserted = true
		require.NoError(t, tx.Session(&gorm.Session{SkipHooks: true}).Create(&models.LicenseUser{AppID: user.AppID, Username: user.Username, Status: models.UserStatusActive}).Error)
	}))
	t.Cleanup(func() { require.NoError(t, db.Callback().Create().Remove(callbackName)) })

	_, err := service.CreateUser(models.LicenseUser{AppID: "app-1", AgentID: "agent-1", Username: "race-user"})
	require.ErrorIs(t, err, ErrAgentPortalUserConflict)
}

func TestAgentPortalUserServiceCreateUsersBatchForAgentRechecksCurrentAuthorization(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}))
	service := NewAgentPortalUserService(db)

	const ownerID = "agent-batch-owner"
	const agentID = "agent-batch-agent"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "agent-batch-enabled", UserID: ownerID, Name: "Enabled", AgentEnabled: true, DefaultUnbindQuota: 7},
		{AppID: "agent-batch-disabled", UserID: ownerID, Name: "Disabled", AgentEnabled: false},
		{AppID: "agent-batch-foreign", UserID: "another-owner", Name: "Foreign", AgentEnabled: true},
	}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "agent-batch-disabled").Update("agent_enabled", false).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        agentID,
		UserID:         ownerID,
		Username:       "agent-batch-agent",
		AuthorizedApps: models.StringArray{"agent-batch-enabled", "agent-batch-disabled", "agent-batch-foreign"},
	}).Error)

	created, err := service.CreateUsersBatchForAgent(agentID, ownerID, []models.LicenseUser{{
		AppID: "agent-batch-enabled", Username: "authorized-user", Status: models.UserStatusActive,
	}})
	require.NoError(t, err)
	require.Len(t, created, 1)
	require.Equal(t, agentID, created[0].AgentID)
	require.Equal(t, 7, created[0].UnbindQuota)

	for _, input := range []models.LicenseUser{
		{AppID: "agent-batch-disabled", Username: "disabled-user", Status: models.UserStatusActive},
		{AppID: "agent-batch-foreign", Username: "foreign-user", Status: models.UserStatusActive},
		{AppID: "agent-batch-unassigned", Username: "unassigned-user", Status: models.UserStatusActive},
	} {
		_, err := service.CreateUsersBatchForAgent(agentID, ownerID, []models.LicenseUser{input})
		require.ErrorIs(t, err, ErrAgentPortalUserForbidden, input.AppID)
	}

	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("agent_id = ?", agentID).Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func TestAgentPortalUserServiceUpdateUserForAgentRechecksCurrentAuthorization(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}))
	service := NewAgentPortalUserService(db)

	const ownerID = "agent-update-owner"
	const agentID = "agent-update-agent"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "agent-update-enabled", UserID: ownerID, Name: "Enabled", AgentEnabled: true},
		{AppID: "agent-update-disabled", UserID: ownerID, Name: "Disabled", AgentEnabled: false},
		{AppID: "agent-update-foreign", UserID: "another-owner", Name: "Foreign", AgentEnabled: true},
		{AppID: "agent-update-unassigned", UserID: ownerID, Name: "Unassigned", AgentEnabled: true},
	}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "agent-update-disabled").Update("agent_enabled", false).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        agentID,
		UserID:         ownerID,
		Username:       "agent-update-agent",
		AuthorizedApps: models.StringArray{"agent-update-enabled", "agent-update-disabled", "agent-update-foreign"},
	}).Error)
	for _, user := range []models.LicenseUser{
		{UserID: "agent-update-enabled-user", AppID: "agent-update-enabled", AgentID: agentID, Username: "enabled-user", Email: "enabled@example.com", Status: models.UserStatusActive},
		{UserID: "agent-update-disabled-user", AppID: "agent-update-disabled", AgentID: agentID, Username: "disabled-user", Email: "disabled@example.com", Status: models.UserStatusActive},
		{UserID: "agent-update-foreign-user", AppID: "agent-update-foreign", AgentID: agentID, Username: "foreign-user", Email: "foreign@example.com", Status: models.UserStatusActive},
		{UserID: "agent-update-unassigned-user", AppID: "agent-update-unassigned", AgentID: agentID, Username: "unassigned-user", Email: "unassigned@example.com", Status: models.UserStatusActive},
	} {
		require.NoError(t, db.Create(&user).Error)
	}

	updated, err := service.UpdateUserForAgent(agentID, ownerID, "agent-update-enabled-user", map[string]interface{}{"email": "updated@example.com"})
	require.NoError(t, err)
	require.Equal(t, "updated@example.com", updated.Email)

	for _, userID := range []string{"agent-update-disabled-user", "agent-update-foreign-user", "agent-update-unassigned-user"} {
		_, err := service.UpdateUserForAgent(agentID, ownerID, userID, map[string]interface{}{"email": "blocked@example.com"})
		require.ErrorIs(t, err, ErrAgentPortalUserForbidden, userID)
	}

	var blocked models.LicenseUser
	require.NoError(t, db.First(&blocked, "user_id = ?", "agent-update-disabled-user").Error)
	require.Equal(t, "disabled@example.com", blocked.Email)
}

func TestAgentPortalUserServiceNormalizesIntegerBalanceUpdates(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "balance-normalization-user", AppID: "balance-normalization-app", AgentID: "balance-normalization-agent",
		Username: "balance-normalization-user", Status: models.UserStatusActive,
	}).Error)

	updated, err := service.UpdateUser("balance-normalization-agent", "balance-normalization-user", map[string]interface{}{
		"balance_time": 71, "balance_points": int64(19),
	})
	require.NoError(t, err)
	require.Equal(t, 71, updated.BalanceTime)
	require.Equal(t, 19, updated.BalancePoints)

	for _, updates := range []map[string]interface{}{
		{"balance_time": -1},
		{"balance_points": int64(-1)},
		{"balance_time": int32(1)},
		{"balance_points": float64(1)},
	} {
		_, err := service.UpdateUser("balance-normalization-agent", "balance-normalization-user", updates)
		require.ErrorIs(t, err, ErrAgentPortalUserInvalidUpdate)
	}

	var stored models.LicenseUser
	require.NoError(t, db.First(&stored, "user_id = ?", "balance-normalization-user").Error)
	require.Equal(t, 71, stored.BalanceTime)
	require.Equal(t, 19, stored.BalancePoints)
}

func TestAgentPortalUserServiceGetAndUpdateUser(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-1", AppID: "app-1", AgentID: "agent-1", Username: "u1", Email: "old@example.com"}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-2", AppID: "app-1", AgentID: "agent-2", Username: "u2"}).Error)

	user, err := service.GetUser("agent-1", "user-1")
	require.NoError(t, err)
	require.Equal(t, "u1", user.Username)

	updated, err := service.UpdateUser("agent-1", "user-1", map[string]interface{}{"email": "new@example.com", "balance_time": 42, "balance_points": 7, "vip_level": 2, "unbind_quota": 3})
	require.NoError(t, err)
	require.Equal(t, "new@example.com", updated.Email)
	require.Equal(t, 42, updated.BalanceTime)
	require.Equal(t, 7, updated.BalancePoints)
	require.Equal(t, 2, updated.VipLevel)
	require.Equal(t, 3, updated.UnbindQuota)

	_, err = service.GetUser("agent-1", "user-2")
	require.ErrorIs(t, err, ErrAgentPortalUserNotFound)
}

func TestAgentPortalUserServiceDeleteUserCleansRelatedData(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-delete", AppID: "app-1", AgentID: "agent-1", Username: "delete-me"}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-delete", AppID: "app-1", UserID: "user-delete", SessionToken: "token-delete"}).Error)
	require.NoError(t, db.Create(&models.UserStorage{ID: "storage-delete", AppID: "app-1", LicenseUserID: "user-delete", Key: "settings", Value: "{}"}).Error)

	require.NoError(t, service.DeleteUser("agent-1", "user-delete"))

	var userCount, sessionCount, storageCount int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", "user-delete").Count(&userCount).Error)
	require.NoError(t, db.Model(&models.Session{}).Where("user_id = ?", "user-delete").Count(&sessionCount).Error)
	require.NoError(t, db.Model(&models.UserStorage{}).Where("license_user_id = ?", "user-delete").Count(&storageCount).Error)
	require.Equal(t, int64(0), userCount)
	require.Equal(t, int64(0), sessionCount)
	require.Equal(t, int64(0), storageCount)
}

func TestAgentPortalUserServiceDeleteUserRejectsOtherAgentUser(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-other-agent", AppID: "app-1", AgentID: "agent-2", Username: "other-agent-user"}).Error)

	err := service.DeleteUser("agent-1", "user-other-agent")
	require.ErrorIs(t, err, ErrAgentPortalUserNotFound)

	var stored models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-other-agent").First(&stored).Error)
	require.Equal(t, "agent-2", stored.AgentID)
}

func TestAgentPortalUserServiceBatchUpdateUsersValidatesScopeAndAction(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-1", AppID: "app-1", AgentID: "agent-1", Username: "u1"}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-2", AppID: "app-2", AgentID: "agent-1", Username: "u2"}).Error)

	err := service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: "ban", UserIDs: []string{"user-1", "user-2"}})
	require.ErrorIs(t, err, ErrAgentPortalUserForbidden)

	err = service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: "unknown", UserIDs: []string{"user-1"}})
	require.ErrorIs(t, err, ErrAgentPortalUserUnknownAction)

	err = service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: "freeze", UserIDs: []string{"user-1", "user-1"}})
	require.NoError(t, err)
}

func TestAgentPortalUserServiceRejectsNegativeBatchEntitlements(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-negative", AppID: "app-1", AgentID: "agent-1", Username: "negative", BalanceTime: 10, BalancePoints: 10}).Error)
	for _, action := range []string{"add_time", "add_points", "deduct_time", "deduct_points"} {
		err := service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: action, UserIDs: []string{"user-negative"}, Value: -1})
		require.ErrorIs(t, err, ErrAgentPortalUserBatchValue, action)
	}
	var stored models.LicenseUser
	require.NoError(t, db.First(&stored, "user_id = ?", "user-negative").Error)
	require.Equal(t, 10, stored.BalanceTime)
	require.Equal(t, 10, stored.BalancePoints)
}

func TestAgentPortalUserServiceRejectsInvalidDirectUpdates(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-invalid-update", AppID: "app-1", AgentID: "agent-1", Username: "invariant", BalanceTime: 10}).Error)
	for _, updates := range []map[string]interface{}{
		{"email": 1},
		{"balance_time": int64(-1)},
		{"balance_points": int64(-1)},
		{"unbind_quota": -1},
		{"status": "unknown"},
		{"password_hash": "changed"},
	} {
		_, err := service.UpdateUser("agent-1", "user-invalid-update", updates)
		require.ErrorIs(t, err, ErrAgentPortalUserInvalidUpdate)
	}
	var stored models.LicenseUser
	require.NoError(t, db.First(&stored, "user_id = ?", "user-invalid-update").Error)
	require.Equal(t, 10, stored.BalanceTime)
}

func TestAgentPortalUserServiceStatusAndSessionRevocationRollBackTogether(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-status-rollback", AppID: "app-1", AgentID: "agent-1", Username: "rollback", Status: models.UserStatusActive}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-status-rollback", AppID: "app-1", UserID: "user-status-rollback", SessionToken: "token-status-rollback", Status: models.SessionStatusOnline}).Error)

	sessionUpdateErr := errors.New("session update failed")
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("test:agent_portal_session_update_failure", func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "sessions" {
			_ = tx.AddError(sessionUpdateErr)
		}
	}))

	_, err := service.UpdateUser("agent-1", "user-status-rollback", map[string]interface{}{"status": models.UserStatusBanned})
	require.ErrorIs(t, err, sessionUpdateErr)

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-status-rollback").First(&user).Error)
	require.Equal(t, models.UserStatusActive, user.Status)
	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-status-rollback").First(&session).Error)
	require.Equal(t, models.SessionStatusOnline, session.Status)
}

func TestAgentPortalUserServiceStopsBatchWriteWhenCacheTargetLookupFails(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "user-cache-target-failure", AppID: "app-1", AgentID: "agent-1", Username: "cache-target", Status: models.UserStatusActive,
	}).Error)

	var userQueryCount atomic.Int32
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("fail_cache_target_lookup", func(tx *gorm.DB) {
		if tx.Statement.Table == "license_users" && userQueryCount.Add(1) == 2 {
			_ = tx.AddError(errors.New("cache target lookup failed"))
		}
	}))

	err := service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{
		Action: "ban", UserIDs: []string{"user-cache-target-failure"},
	})
	require.EqualError(t, err, "cache target lookup failed")

	var stored models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-cache-target-failure").First(&stored).Error)
	require.Equal(t, models.UserStatusActive, stored.Status)
}

func TestAgentPortalUserServiceBatchUpdateUsersAppliesMutations(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	users := []models.LicenseUser{
		{UserID: "user-1", AppID: "app-1", AgentID: "agent-1", Username: "u1", BalanceTime: 10, BalancePoints: 5, Status: models.UserStatusActive},
		{UserID: "user-2", AppID: "app-1", AgentID: "agent-1", Username: "u2", BalanceTime: 3, BalancePoints: 1, Status: models.UserStatusActive},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}

	require.NoError(t, service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: "freeze", UserIDs: []string{"user-1", "user-2"}}))
	var frozenCount int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("status = ?", models.UserStatusFrozen).Count(&frozenCount).Error)
	require.Equal(t, int64(2), frozenCount)

	require.NoError(t, service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: "deduct_time", UserIDs: []string{"user-1", "user-2"}, Value: 8}))
	var user1, user2 models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user1).Error)
	require.NoError(t, db.Where("user_id = ?", "user-2").First(&user2).Error)
	require.Equal(t, 2, user1.BalanceTime)
	require.Equal(t, 0, user2.BalanceTime)

	require.NoError(t, service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: "add_points", UserIDs: []string{"user-1"}, Value: 7}))
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user1).Error)
	require.Equal(t, 12, user1.BalancePoints)

	require.NoError(t, service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: "delete", UserIDs: []string{"user-1", "user-2"}}))
	var remaining int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Count(&remaining).Error)
	require.Equal(t, int64(0), remaining)
}

func TestAgentPortalUserServiceRuntimeChangesRevokeSessionsAndCaches(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })

	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&[]models.LicenseUser{
		{UserID: "user-status", AppID: "app-1", AgentID: "agent-1", Username: "status", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "user-batch", AppID: "app-1", AgentID: "agent-1", Username: "batch", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "user-delete", AppID: "app-1", AgentID: "agent-1", Username: "delete", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "user-password", AppID: "app-1", AgentID: "agent-1", Username: "password", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "user-deduct", AppID: "app-1", AgentID: "agent-1", Username: "deduct", Status: models.UserStatusActive, BalanceTime: 10},
	}).Error)
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "session-status", AppID: "app-1", UserID: "user-status", SessionToken: "token-status", Status: models.SessionStatusOnline},
		{SessionID: "session-batch", AppID: "app-1", UserID: "user-batch", SessionToken: "token-batch", Status: models.SessionStatusOnline},
		{SessionID: "session-delete", AppID: "app-1", UserID: "user-delete", SessionToken: "token-delete", Status: models.SessionStatusOnline},
		{SessionID: "session-password", AppID: "app-1", UserID: "user-password", SessionToken: "token-password", Status: models.SessionStatusOnline},
		{SessionID: "session-deduct", AppID: "app-1", UserID: "user-deduct", SessionToken: "token-deduct", Status: models.SessionStatusOnline},
	}).Error)

	_, err := service.UpdateUser("agent-1", "user-status", map[string]interface{}{"status": models.UserStatusBanned})
	require.NoError(t, err)
	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-status").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-status")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-1:user-status")

	cache.deleted = nil
	require.NoError(t, service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: "freeze", UserIDs: []string{"user-batch"}}))
	session = models.Session{}
	require.NoError(t, db.Where("session_id = ?", "session-batch").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-batch")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-1:user-batch")

	cache.deleted = nil
	require.NoError(t, service.BatchUpdateUsers("agent-1", []string{"app-1"}, AgentPortalBatchUserUpdateRequest{Action: "deduct_time", UserIDs: []string{"user-deduct"}, Value: 8}))
	session = models.Session{}
	require.NoError(t, db.Where("session_id = ?", "session-deduct").First(&session).Error)
	require.Equal(t, models.SessionStatusOnline, session.Status)
	require.NotContains(t, cache.deleted, core.SessionCachePrefix+"token-deduct")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-1:user-deduct")

	cache.deleted = nil
	require.NoError(t, service.UpdatePasswordHash("agent-1", "user-password", "hash-value"))
	session = models.Session{}
	require.NoError(t, db.Where("session_id = ?", "session-password").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-password")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-1:user-password")

	cache.deleted = nil
	require.NoError(t, service.DeleteUser("agent-1", "user-delete"))
	var sessionCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("user_id = ?", "user-delete").Count(&sessionCount).Error)
	require.Zero(t, sessionCount)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-delete")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-1:user-delete")
}

func TestAgentPortalUserServicePasswordAndManualResetCode(t *testing.T) {
	db := setupAgentPortalUserServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-1", AppID: "app-1", AgentID: "agent-1", Username: "u1"}).Error)

	require.NoError(t, service.UpdatePasswordHash("agent-1", "user-1", "hash-value"))
	expiresAt := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, service.SetManualResetCode("agent-1", "user-1", "abcd1234", expiresAt))

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "user-1").First(&user).Error)
	require.Equal(t, "hash-value", user.PasswordHash)
	require.NotContains(t, user.PendingVerifyCode, "abcd1234")
	require.NotNil(t, user.PendingVerifyExpires)
	require.Equal(t, expiresAt, *user.PendingVerifyExpires)
	require.Equal(t, 0, user.ResetFailCount)
	require.Nil(t, user.ResetLockedUntil)
}

func TestAgentPortalUserServiceWithContextNilReturnsSelf(t *testing.T) {
	svc := NewAgentPortalUserService(setupAgentPortalUserServiceTestDB(t))
	require.Same(t, svc, svc.WithContext(nil)) //nolint:staticcheck // verifies nil context preserves the base service
	require.NotSame(t, svc, svc.WithContext(context.Background()))
}
