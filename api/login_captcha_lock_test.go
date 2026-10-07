/******************************************************************************
 *  File: api/login_captcha_lock_test.go
 *  Description: Unit tests for login_captcha_lock module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-19
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupLoginCaptchaLockShared points the cache and the counters at one shared backend.
func setupLoginCaptchaLockShared(t *testing.T, backend *kit.SharedBackend) {
	t.Helper()
	oldCoreCache := core.Cache
	oldGlobalCache := kit.GlobalCache
	oldShared := kit.Shared()
	kit.SetShared(backend)
	kit.InitSharedCache(backend)
	core.Cache = nil
	t.Cleanup(func() {
		kit.SetShared(oldShared)
		core.Cache = oldCoreCache
		kit.GlobalCache = oldGlobalCache
	})
}

func setupLoginCaptchaLockTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:login_captcha_lock_test?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			require.NoError(t, sqlDB.Close())
		}
		core.DB = oldDB
	})
	return db
}

func setupLoginCaptchaLockConfigs(t *testing.T) {
	t.Helper()
	db := setupLoginCaptchaLockTestDB(t)
	configs := []models.SystemConfig{
		{ID: "captcha-enabled", Key: models.ConfigLoginCaptchaEnabled, Value: "true", Category: "security"},
		{ID: "captcha-lock-enabled", Key: models.ConfigLoginCaptchaLockEnabled, Value: "true", Category: "security"},
		{ID: "captcha-user-window", Key: models.ConfigLoginCaptchaLockUserIPWindowSeconds, Value: "60", Category: "security"},
		{ID: "captcha-user-fails", Key: models.ConfigLoginCaptchaLockUserIPMaxFails, Value: "2", Category: "security"},
		{ID: "captcha-user-lock", Key: models.ConfigLoginCaptchaLockUserIPLockSeconds, Value: "120", Category: "security"},
		{ID: "captcha-ip-window", Key: models.ConfigLoginCaptchaLockIPWindowSeconds, Value: "60", Category: "security"},
		{ID: "captcha-ip-fails", Key: models.ConfigLoginCaptchaLockIPMaxFails, Value: "10", Category: "security"},
		{ID: "captcha-ip-lock", Key: models.ConfigLoginCaptchaLockIPLockSeconds, Value: "300", Category: "security"},
	}
	for _, config := range configs {
		require.NoError(t, db.Create(&config).Error)
	}
}

func TestSEC013RecordLoginCaptchaFailureLocksUserIPAtThreshold(t *testing.T) {
	username := "login-captcha-user"
	ip := "198.51.100.44"
	_, userLockKey, _, ipLockKey := buildLoginCaptchaLockKeys(username, ip)
	setupLoginCaptchaLockShared(t, kit.NewSharedBackend(kit.SharedOptions{}))
	setupLoginCaptchaLockConfigs(t)

	// Two failures at once count as two: the counter is one atomic step.
	results := make(chan loginCaptchaLockResult, 2)
	var waitGroup sync.WaitGroup
	for range 2 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			results <- recordLoginCaptchaFailure(username, ip)
		}()
	}
	waitGroup.Wait()
	close(results)
	lockedResults := 0
	for result := range results {
		if result.Locked {
			lockedResults++
			require.Equal(t, 120, result.RetryAfter)
		}
	}
	require.Equal(t, 1, lockedResults)

	locked := checkLoginCaptchaLock(username, ip)
	require.True(t, locked.Locked)
	require.Positive(t, locked.RetryAfter)
	require.LessOrEqual(t, locked.RetryAfter, 120)
	userLocked, err := core.CacheExists(userLockKey)
	require.NoError(t, err)
	require.True(t, userLocked)
	ipLocked, err := core.CacheExists(ipLockKey)
	require.NoError(t, err)
	require.False(t, ipLocked)

	clearLoginCaptchaFailureState(username, ip)
	require.False(t, checkLoginCaptchaLock(username, ip).Locked)
}

func TestSEC013LoginCaptchaLockIsSharedThroughRedis(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
	t.Cleanup(backend.Close)
	setupLoginCaptchaLockShared(t, backend)
	setupLoginCaptchaLockConfigs(t)

	key := "login-captcha-redis-counter"
	require.Equal(t, 1, incrementLoginCaptchaFailCounter(key, time.Minute))
	require.Equal(t, 2, incrementLoginCaptchaFailCounter(key, time.Minute))
	require.Positive(t, server.TTL(kit.SharedKeyPrefix+"n:"+key))

	// A lock one instance sets is seen by the check another runs, and a login clears it everywhere.
	require.False(t, recordLoginCaptchaFailure("alice", "203.0.113.9").Locked)
	require.True(t, recordLoginCaptchaFailure("alice", "203.0.113.9").Locked)
	require.True(t, checkLoginCaptchaLock("alice", "203.0.113.9").Locked)
	clearLoginCaptchaFailureState("alice", "203.0.113.9")
	require.False(t, checkLoginCaptchaLock("alice", "203.0.113.9").Locked)
}

func TestSEC013LoginCaptchaLockRefusesWhileSharedStateIsDown(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi", Threshold: 1})
	t.Cleanup(backend.Close)
	setupLoginCaptchaLockShared(t, backend)
	setupLoginCaptchaLockConfigs(t)
	server.Close()

	require.Zero(t, incrementLoginCaptchaFailCounter("login-captcha-down", time.Minute))
	require.True(t, checkLoginCaptchaLock("alice", "203.0.113.9").Unavailable, "an unreadable lock refuses the login")
}
