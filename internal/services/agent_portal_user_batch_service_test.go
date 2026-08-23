/******************************************************************************
 *  File: internal/services/agent_portal_user_batch_service_test.go
 *  Description: Unit tests for agent_portal_user_batch_service module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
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
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentPortalUserBatchServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}))
	return db
}

func TestAgentPortalUserServiceCreateUsersBatchInjectsScopeAndQuota(t *testing.T) {
	db := setupAgentPortalUserBatchServiceTestDB(t)
	service := NewAgentPortalUserService(db)

	users, err := service.CreateUsersBatch("agent-batch", map[string]int{"app-batch": 7}, []models.LicenseUser{
		{AppID: "app-batch", AgentID: "attacker", Username: "agent-a", UnbindQuota: 999, Status: models.UserStatusActive},
		{AppID: "app-batch", AgentID: "attacker", Username: "agent-b", UnbindQuota: 999, Status: models.UserStatusActive},
	})
	require.NoError(t, err)
	require.Len(t, users, 2)
	for _, user := range users {
		require.Equal(t, "agent-batch", user.AgentID)
		require.Equal(t, 7, user.UnbindQuota)
	}

	var stored []models.LicenseUser
	require.NoError(t, db.Where("app_id = ?", "app-batch").Find(&stored).Error)
	require.Len(t, stored, 2)
	for _, user := range stored {
		require.Equal(t, "agent-batch", user.AgentID)
		require.Equal(t, 7, user.UnbindQuota)
	}
}

func TestAgentPortalUserServiceCreateUsersBatchIsAtomicAndScoped(t *testing.T) {
	db := setupAgentPortalUserBatchServiceTestDB(t)
	service := NewAgentPortalUserService(db)

	users, err := service.CreateUsersBatch("agent-batch", map[string]int{"app-batch": 7}, []models.LicenseUser{
		{AppID: "app-batch", Username: "created-before-forbidden"},
		{AppID: "app-outside", Username: "outside-scope"},
	})
	require.ErrorIs(t, err, ErrAgentPortalUserForbidden)
	require.Nil(t, users)

	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("username = ?", "created-before-forbidden").Count(&count).Error)
	require.Zero(t, count)
}

func TestAgentPortalUserServiceCreateUsersBatchRollsBackConflict(t *testing.T) {
	db := setupAgentPortalUserBatchServiceTestDB(t)
	service := NewAgentPortalUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{AppID: "app-batch", AgentID: "agent-batch", Username: "already-exists"}).Error)

	_, err := service.CreateUsersBatch("agent-batch", map[string]int{"app-batch": 7}, []models.LicenseUser{
		{AppID: "app-batch", Username: "created-before-conflict"},
		{AppID: "app-batch", Username: "already-exists"},
	})
	require.ErrorIs(t, err, ErrAgentPortalUserConflict)

	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("username = ?", "created-before-conflict").Count(&count).Error)
	require.Zero(t, count)
}
