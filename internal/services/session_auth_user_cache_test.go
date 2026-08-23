/******************************************************************************
 *  File: internal/services/session_auth_user_cache_test.go
 *  Description: Unit tests for session_auth_user_cache module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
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
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type sessionAuthTestCache struct {
	mu      sync.Mutex
	values  map[string]string
	deleted []string
}

func (c *sessionAuthTestCache) Get(key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	value, ok := c.values[key]
	if !ok {
		return "", gorm.ErrRecordNotFound
	}
	return value, nil
}

func (c *sessionAuthTestCache) Set(key, value string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value
	return nil
}

func (c *sessionAuthTestCache) Delete(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.values, key)
	c.deleted = append(c.deleted, key)
	return nil
}

func TestRefreshSessionAuthUserCacheKeepsEntryOnTransientDatabaseError(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.LicenseUser{}))
	cache := &sessionAuthTestCache{values: map[string]string{
		core.SessionAuthUserCachePrefix + "app:user": `{"user_id":"user","app_id":"app"}`,
	}}
	oldCache := core.Cache
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	require.Nil(t, refreshSessionAuthUserCache(db, "app", "user"))
	require.Empty(t, cache.deleted)
	_, ok := cache.values[core.SessionAuthUserCachePrefix+"app:user"]
	require.True(t, ok)
}

func TestRefreshSessionAuthUserCacheInvalidatesMissingUser(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.LicenseUser{}))
	cache := &sessionAuthTestCache{values: map[string]string{
		core.SessionAuthUserCachePrefix + "app:user": `{"user_id":"user","app_id":"app"}`,
	}}
	oldCache := core.Cache
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })

	require.Nil(t, refreshSessionAuthUserCache(db, "app", "user"))
	require.Equal(t, []string{core.SessionAuthUserCachePrefix + "app:user"}, cache.deleted)
}
