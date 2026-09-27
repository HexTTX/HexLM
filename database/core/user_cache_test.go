/******************************************************************************
 *  File: database/core/user_cache_test.go
 *  Description: Unit tests for user_cache module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupUserCacheTest(t *testing.T) *testCache {
	t.Helper()
	oldDB := DB
	oldCache := Cache

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.LicenseUser{}, &models.User{}, &models.Agent{}))
	DB = db
	cache := &testCache{values: map[string]string{}}
	Cache = cache

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		DB = oldDB
		Cache = oldCache
	})

	return cache
}

func TestGetAdminInfoCachesAndRefreshDeletesEntry(t *testing.T) {
	cache := setupUserCacheTest(t)
	require.NoError(t, DB.Create(&models.User{
		UserID:       "admin-cache",
		Username:     "admin",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
	}).Error)

	admin, err := GetAdminInfo("admin-cache")
	require.NoError(t, err)
	require.Equal(t, "admin", admin.Username)
	require.NotEmpty(t, cache.values[AdminCachePrefix+"admin-cache"])

	RefreshAdminCache("admin-cache")
	require.Contains(t, cache.deleted, AdminCachePrefix+"admin-cache")
}

func TestGetAgentInfoCachesAndRefreshDeletesEntry(t *testing.T) {
	cache := setupUserCacheTest(t)
	require.NoError(t, DB.Create(&models.Agent{
		AgentID:  "agent-cache",
		UserID:   "owner",
		Name:     "Agent",
		Username: "agent",
		Status:   models.AgentStatusActive,
	}).Error)

	agent, err := GetAgentInfo("agent-cache")
	require.NoError(t, err)
	require.Equal(t, "agent", agent.Username)
	require.NotEmpty(t, cache.values[AgentCachePrefix+"agent-cache"])

	RefreshAgentCache("agent-cache")
	require.Contains(t, cache.deleted, AgentCachePrefix+"agent-cache")
}
