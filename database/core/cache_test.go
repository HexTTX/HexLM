/******************************************************************************
 *  File: database/core/cache_test.go
 *  Description: Unit tests for cache module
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
	"container/list"
	"context"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func setupCacheFacadeTest(t *testing.T) {
	t.Helper()
	oldRedisEnabled := RedisEnabled
	oldRedisClient := RedisClient
	oldMemoryCache := memoryCache
	oldCache := Cache
	oldGlobalCache := kit.GlobalCache

	memoryCache = &MemoryCache{
		items:   make(map[string]*list.Element),
		lruList: list.New(),
		maxSize: 32,
	}
	RedisEnabled = false
	RedisClient = nil
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)

	t.Cleanup(func() {
		_ = kit.GlobalCache.Close()
		kit.GlobalCache = oldGlobalCache
		RedisEnabled = oldRedisEnabled
		RedisClient = oldRedisClient
		memoryCache = oldMemoryCache
		Cache = oldCache
	})
}

func TestMemoryCacheInterfaceRoundTripAndDelete(t *testing.T) {
	setupCacheFacadeTest(t)
	cache := &MemoryCacheInterface{cache: memoryCache}

	require.NoError(t, cache.Set("cache-key", `{"name":"cached","count":2}`, time.Minute))

	raw, err := cache.Get("cache-key")
	require.NoError(t, err)
	require.JSONEq(t, `{"name":"cached","count":2}`, raw)

	require.NoError(t, cache.Delete("cache-key"))
	_, err = cache.Get("cache-key")
	require.Error(t, err)
}

func TestCacheFacadeUsesMemoryCacheWhenRedisDisabled(t *testing.T) {
	setupCacheFacadeTest(t)

	type cachedValue struct {
		Name string `json:"name"`
	}

	require.NoError(t, CacheSet("facade:one", cachedValue{Name: "one"}, time.Minute))
	require.NoError(t, CacheSet("facade:two", cachedValue{Name: "two"}, time.Minute))

	var loaded cachedValue
	require.NoError(t, CacheGet("facade:one", &loaded))
	require.Equal(t, "one", loaded.Name)

	exists, err := CacheExists("facade:one")
	require.NoError(t, err)
	require.True(t, exists)

	require.NoError(t, CacheDeleteByPattern("facade:*"))

	exists, err = CacheExists("facade:one")
	require.NoError(t, err)
	require.False(t, exists)
	exists, err = CacheExists("facade:two")
	require.NoError(t, err)
	require.False(t, exists)
}

func TestCacheFacadeUsesGlobalCacheOwnership(t *testing.T) {
	setupCacheFacadeTest(t)
	previousGlobalCache := kit.GlobalCache
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() {
		_ = kit.GlobalCache.Close()
		kit.GlobalCache = previousGlobalCache
	})

	type cachedValue struct {
		Name string `json:"name"`
	}

	require.NoError(t, CacheSet("facade:global", cachedValue{Name: "global"}, time.Minute))

	var loaded cachedValue
	require.NoError(t, kit.GlobalCache.Get(context.Background(), "facade:global", &loaded))
	require.Equal(t, "global", loaded.Name)
}

func TestInitCacheRejectsMemoryFallbackWhenRedisRequired(t *testing.T) {
	oldConfig := config.ConfigData
	oldCache := Cache
	oldRedisClient := RedisClient
	oldRedisEnabled := RedisEnabled
	oldLogger := kit.Logger
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		Cache = oldCache
		RedisClient = oldRedisClient
		RedisEnabled = oldRedisEnabled
		kit.Logger = oldLogger
	})

	cfg := config.DefaultConfig()
	cfg.Redis.Enabled = true
	cfg.Redis.Required = true
	cfg.Redis.Addr = "127.0.0.1:1"
	config.ConfigData = cfg
	kit.Logger = zap.NewNop()

	InitCache()
	require.NotNil(t, Cache)
	require.Error(t, Cache.Set("security:critical", "value", time.Minute))
}

func TestInitCacheResetsAndClosesRedisStateWhenDisabled(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	require.NoError(t, client.Ping(context.Background()).Err())

	oldConfig := config.ConfigData
	oldCache := Cache
	oldRedisClient := RedisClient
	oldRedisEnabled := RedisEnabled
	oldGlobalCache := kit.GlobalCache
	t.Cleanup(func() {
		if kit.GlobalCache != nil {
			_ = kit.GlobalCache.Close()
		}
		config.ConfigData = oldConfig
		Cache = oldCache
		RedisClient = oldRedisClient
		RedisEnabled = oldRedisEnabled
		kit.GlobalCache = oldGlobalCache
		_ = client.Close()
	})

	config.ConfigData = config.DefaultConfig()
	RedisClient = client
	RedisEnabled = true
	require.NoError(t, kit.InitCacheWithRedisClient(client, true))
	Cache = &globalCacheAdapter{cache: kit.GlobalCache}

	InitCache()

	require.False(t, RedisEnabled)
	require.Nil(t, RedisClient)
	require.Error(t, client.Ping(context.Background()).Err())
	require.NotNil(t, Cache)
	require.NoError(t, Cache.Set("cache:fallback", "value", time.Minute))
	value, err := Cache.Get("cache:fallback")
	require.NoError(t, err)
	require.Equal(t, "value", value)
}
