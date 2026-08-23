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
	"context"
	"encoding/json"
	"errors"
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

var errControlledRMWCacheMiss = errors.New("controlled RMW cache miss")

// controlledRMWCache blocks the first read of one counter key until the test
// releases it. Without the production mutex, a second read observes the same
// missing value before that release. Other cache keys remain independent.
type controlledRMWCache struct {
	mu sync.Mutex

	values map[string]interface{}

	interleavedKey    string
	firstGetSeen      bool
	firstGetStarted   chan struct{}
	secondGetObserved chan struct{}
	releaseFirstGet   chan struct{}
	releaseOnce       sync.Once
}

func newControlledRMWCache(interleavedKey string) *controlledRMWCache {
	return &controlledRMWCache{
		values:            make(map[string]interface{}),
		interleavedKey:    interleavedKey,
		firstGetStarted:   make(chan struct{}),
		secondGetObserved: make(chan struct{}),
		releaseFirstGet:   make(chan struct{}),
	}
}

func (c *controlledRMWCache) Get(_ context.Context, key string, dest interface{}) error {
	c.mu.Lock()
	if key == c.interleavedKey && !c.firstGetSeen {
		c.firstGetSeen = true
		close(c.firstGetStarted)
		c.mu.Unlock()
		<-c.releaseFirstGet
		return errControlledRMWCacheMiss
	}

	value, exists := c.values[key]
	if key == c.interleavedKey && !exists {
		select {
		case <-c.secondGetObserved:
		default:
			close(c.secondGetObserved)
		}
	}
	c.mu.Unlock()

	if !exists {
		return errControlledRMWCacheMiss
	}

	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func (c *controlledRMWCache) Set(_ context.Context, key string, value interface{}, _ time.Duration) error {
	c.mu.Lock()
	c.values[key] = value
	c.mu.Unlock()
	return nil
}

func (c *controlledRMWCache) Delete(_ context.Context, key string) error {
	c.mu.Lock()
	delete(c.values, key)
	c.mu.Unlock()
	return nil
}

func (c *controlledRMWCache) DeleteByPattern(_ context.Context, _ string) error {
	return nil
}

func (c *controlledRMWCache) Exists(_ context.Context, key string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, exists := c.values[key]
	return exists, nil
}

func (c *controlledRMWCache) SetNX(_ context.Context, key string, value interface{}, _ time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.values[key]; exists {
		return false, nil
	}
	c.values[key] = value
	return true, nil
}

func (c *controlledRMWCache) Clear(_ context.Context) error {
	c.mu.Lock()
	c.values = make(map[string]interface{})
	c.mu.Unlock()
	return nil
}

func (c *controlledRMWCache) Close() error {
	return nil
}

func (c *controlledRMWCache) releaseFirstRead() {
	c.releaseOnce.Do(func() {
		close(c.releaseFirstGet)
	})
}

func waitForControlledFirstRead(t *testing.T, cache *controlledRMWCache) {
	t.Helper()

	select {
	case <-cache.firstGetStarted:
	case <-time.After(time.Second):
		t.Fatal("first controlled counter read did not start")
	}
}

func secondControlledReadBeforeRelease(cache *controlledRMWCache) bool {
	select {
	case <-cache.secondGetObserved:
		return true
	case <-time.After(time.Second):
		return false
	}
}

func setupLoginCaptchaLockTestCache(t *testing.T, cache kit.Cache) {
	t.Helper()

	oldRedisEnabled := core.RedisEnabled
	oldRedisClient := core.RedisClient
	oldCoreCache := core.Cache
	oldGlobalCache := kit.GlobalCache

	core.RedisEnabled = false
	core.RedisClient = nil
	core.Cache = nil
	kit.GlobalCache = kit.NewCacheManager(cache, nil)

	t.Cleanup(func() {
		core.RedisEnabled = oldRedisEnabled
		core.RedisClient = oldRedisClient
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

func setupLoginCaptchaLockRedis(t *testing.T, client *redis.Client, cache kit.Cache) {
	t.Helper()

	oldRedisEnabled := core.RedisEnabled
	oldRedisClient := core.RedisClient
	oldCoreCache := core.Cache
	oldGlobalCache := kit.GlobalCache

	core.RedisEnabled = true
	core.RedisClient = client
	core.Cache = nil
	kit.GlobalCache = kit.NewCacheManager(cache, nil)

	t.Cleanup(func() {
		core.RedisEnabled = oldRedisEnabled
		core.RedisClient = oldRedisClient
		core.Cache = oldCoreCache
		kit.GlobalCache = oldGlobalCache
		require.NoError(t, client.Close())
	})
}

func TestSEC013ControlledRMWCacheObservesSecondReadBeforeRelease(t *testing.T) {
	cache := newControlledRMWCache("controlled-rmw-key")
	t.Cleanup(cache.releaseFirstRead)
	firstReadDone := make(chan error, 1)
	secondReadDone := make(chan error, 1)

	go func() {
		var counter loginCaptchaFailCounter
		firstReadDone <- cache.Get(context.Background(), "controlled-rmw-key", &counter)
	}()
	waitForControlledFirstRead(t, cache)

	go func() {
		var counter loginCaptchaFailCounter
		secondReadDone <- cache.Get(context.Background(), "controlled-rmw-key", &counter)
	}()

	require.True(t, secondControlledReadBeforeRelease(cache), "unlocked reads must reach the same missing value before release")
	cache.releaseFirstRead()
	require.ErrorIs(t, <-firstReadDone, errControlledRMWCacheMiss)
	require.ErrorIs(t, <-secondReadDone, errControlledRMWCacheMiss)
}

func TestSEC013IncrementLoginCaptchaFailCounterMemorySerializesReadModifyWrite(t *testing.T) {
	key := "login-captcha-fail-counter"
	cache := newControlledRMWCache(key)
	setupLoginCaptchaLockTestCache(t, cache)

	firstStart := make(chan struct{})
	secondStart := make(chan struct{})
	var firstStartOnce sync.Once
	var secondStartOnce sync.Once
	startFirst := func() {
		firstStartOnce.Do(func() {
			close(firstStart)
		})
	}
	startSecond := func() {
		secondStartOnce.Do(func() {
			close(secondStart)
		})
	}
	results := make(chan int, 2)
	var waitGroup sync.WaitGroup
	waitGroup.Add(2)
	go func() {
		defer waitGroup.Done()
		<-firstStart
		results <- incrementLoginCaptchaFailCounter(key, time.Minute)
	}()
	go func() {
		defer waitGroup.Done()
		<-secondStart
		results <- incrementLoginCaptchaFailCounter(key, time.Minute)
	}()
	done := make(chan struct{})
	go func() {
		waitGroup.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		cache.releaseFirstRead()
		startFirst()
		startSecond()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Errorf("concurrent counter workers did not stop during cleanup")
		}
	})

	startFirst()
	waitForControlledFirstRead(t, cache)
	startSecond()
	secondReadBeforeRelease := secondControlledReadBeforeRelease(cache)
	cache.releaseFirstRead()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("concurrent counter increments did not complete")
	}

	close(results)
	actualResults := make([]int, 0, 2)
	for result := range results {
		actualResults = append(actualResults, result)
	}
	require.False(t, secondReadBeforeRelease, "second read reached the old value before the first write")
	require.ElementsMatch(t, []int{1, 2}, actualResults)

	var counter loginCaptchaFailCounter
	require.NoError(t, core.CacheGet(key, &counter))
	require.Equal(t, 2, counter.Count)
}

func TestSEC013RecordLoginCaptchaFailureLocksUserIPAtThreshold(t *testing.T) {
	username := "login-captcha-user"
	ip := "198.51.100.44"
	userFailKey, userLockKey, _, ipLockKey := buildLoginCaptchaLockKeys(username, ip)
	cache := newControlledRMWCache(userFailKey)
	setupLoginCaptchaLockTestCache(t, cache)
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

	firstStart := make(chan struct{})
	secondStart := make(chan struct{})
	var firstStartOnce sync.Once
	var secondStartOnce sync.Once
	startFirst := func() {
		firstStartOnce.Do(func() {
			close(firstStart)
		})
	}
	startSecond := func() {
		secondStartOnce.Do(func() {
			close(secondStart)
		})
	}
	results := make(chan loginCaptchaLockResult, 2)
	var waitGroup sync.WaitGroup
	waitGroup.Add(2)
	go func() {
		defer waitGroup.Done()
		<-firstStart
		results <- recordLoginCaptchaFailure(username, ip)
	}()
	go func() {
		defer waitGroup.Done()
		<-secondStart
		results <- recordLoginCaptchaFailure(username, ip)
	}()
	done := make(chan struct{})
	go func() {
		waitGroup.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		cache.releaseFirstRead()
		startFirst()
		startSecond()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Errorf("concurrent captcha failure workers did not stop during cleanup")
		}
	})

	startFirst()
	waitForControlledFirstRead(t, cache)
	startSecond()
	secondReadBeforeRelease := secondControlledReadBeforeRelease(cache)
	cache.releaseFirstRead()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent captcha failure records did not complete")
	}

	close(results)
	lockedResults := 0
	for result := range results {
		if result.Locked {
			lockedResults++
			require.Equal(t, 120, result.RetryAfter)
		}
	}
	require.False(t, secondReadBeforeRelease, "second user+IP read reached the old value before the first write")
	require.Equal(t, 1, lockedResults)

	locked := checkLoginCaptchaLock(username, ip)
	require.True(t, locked.Locked)
	require.Positive(t, locked.RetryAfter)
	require.LessOrEqual(t, locked.RetryAfter, 120)

	var userCounter loginCaptchaFailCounter
	require.NoError(t, core.CacheGet(userFailKey, &userCounter))
	require.Equal(t, 2, userCounter.Count)

	userLocked, err := core.CacheExists(userLockKey)
	require.NoError(t, err)
	require.True(t, userLocked)
	ipLocked, err := core.CacheExists(ipLockKey)
	require.NoError(t, err)
	require.False(t, ipLocked)
}

func TestSEC013IncrementLoginCaptchaFailCounterUsesRedisWithoutMemoryFallback(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	setupLoginCaptchaLockRedis(t, client, newControlledRMWCache(""))

	key := "login-captcha-redis-counter"
	require.Equal(t, 1, incrementLoginCaptchaFailCounter(key, time.Minute))
	require.Equal(t, 2, incrementLoginCaptchaFailCounter(key, time.Minute))

	count, err := client.Get(context.Background(), key).Int()
	require.NoError(t, err)
	require.Equal(t, 2, count)
	require.Positive(t, server.TTL(key))
}

func TestSEC013IncrementLoginCaptchaFailCounterReturnsZeroOnRedisErrorWithoutMemoryFallback(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{
		Addr:               server.Addr(),
		MaxRetries:         -1,
		DialerRetries:      1,
		DialerRetryTimeout: time.Nanosecond,
	})
	server.Close()
	setupLoginCaptchaLockRedis(t, client, newControlledRMWCache(""))

	key := "login-captcha-redis-error-counter"
	require.Zero(t, incrementLoginCaptchaFailCounter(key, time.Minute))

	var counter loginCaptchaFailCounter
	require.Error(t, core.CacheGet(key, &counter))
}
