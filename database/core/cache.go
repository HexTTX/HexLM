/******************************************************************************
 *  File: database/core/cache.go
 *  Description: Core database for cache, providing CacheInterface and related types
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

package core

import (
	"context"
	"encoding/json"
	"hexlm/config"
	"hexlm/internal/kit"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

var (
	RedisClient  *redis.Client
	RedisEnabled bool
	Cache        CacheInterface // 统一缓存接口
	cacheInitMu  sync.Mutex
)

// CacheInterface 缓存接口
type CacheInterface interface {
	Get(key string) (string, error)
	Set(key string, value string, expiration time.Duration) error
	Delete(key string) error
}

func cacheSetBestEffort(key, value, operation string, expiration time.Duration) {
	if Cache == nil {
		return
	}
	if err := Cache.Set(key, value, expiration); err != nil {
		kit.Logger.Warn("cache write failed", zap.String("operation", operation), zap.Error(err))
	}
}

func cacheDeleteBestEffort(key, operation string) {
	if Cache == nil {
		return
	}
	if err := Cache.Delete(key); err != nil {
		kit.Logger.Warn("cache invalidation failed", zap.String("operation", operation), zap.Error(err))
	}
}

type globalCacheAdapter struct {
	cache kit.Cache
}

func (a *globalCacheAdapter) Get(key string) (string, error) {
	var value string
	err := a.cache.Get(context.Background(), key, &value)
	return value, err
}

func (a *globalCacheAdapter) Set(key string, value string, expiration time.Duration) error {
	return a.cache.Set(context.Background(), key, value, expiration)
}

func (a *globalCacheAdapter) Delete(key string) error {
	return a.cache.Delete(context.Background(), key)
}

// MemoryCacheInterface 内存缓存实现
type MemoryCacheInterface struct {
	cache *MemoryCache
}

func (m *MemoryCacheInterface) Get(key string) (string, error) {
	var result interface{}
	err := MemoryCacheGet(key, &result)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (m *MemoryCacheInterface) Set(key string, value string, expiration time.Duration) error {
	var data interface{}
	if err := json.Unmarshal([]byte(value), &data); err != nil {
		return err
	}
	return MemoryCacheSet(key, data, expiration)
}

func (m *MemoryCacheInterface) Delete(key string) error {
	return MemoryCacheDelete(key)
}

// InitCache 初始化缓存（自动选择Redis或内存缓存）
// 优先使用Redis，如果不可用则使用内存缓存
func InitCache() {
	cacheInitMu.Lock()
	defer cacheInitMu.Unlock()

	// 检查配置文件中是否启用Redis
	if !config.IsRedisEnabled() {
		if config.GetLoggingLevel() == "debug" {
			kit.Logger.Info("redis disabled, using memory cache")
		}
		activateMemoryCache()
		return
	}

	// 从配置文件读取Redis配置
	redisAddr := config.GetRedisAddr()
	redisPassword := config.GetRedisPassword()
	redisDB := config.GetRedisDB()

	// 创建Redis客户端
	client := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPassword,
		DB:       redisDB,
	})

	// 测试连接
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := client.Ping(ctx).Result()
	if err != nil {
		kit.Logger.Warn("redis unavailable, using memory cache", zap.Error(err))
		closeRedisClient(client)
		activateMemoryCache()
		return
	}

	// Redis连接成功
	replaceCacheBackend(client, true)
	initGlobalCacheAdapter()
	if config.GetLoggingLevel() == "debug" {
		kit.Logger.Info("redis connected", zap.String("addr", redisAddr))
	}
}

func activateMemoryCache() {
	replaceCacheBackend(nil, false)
	InitMemoryCache()
	initGlobalCacheAdapter()
}

func replaceCacheBackend(client *redis.Client, enabled bool) {
	previousCache := kit.GlobalCache
	previousClient := RedisClient
	Cache = nil
	kit.GlobalCache = nil
	RedisClient = client
	RedisEnabled = enabled

	if previousCache != nil {
		if err := previousCache.Close(); err != nil {
			kit.Logger.Warn("failed to close previous cache backend", zap.Error(err))
		}
	}
	if previousClient != nil && previousClient != client {
		closeRedisClient(previousClient)
	}
}

func closeRedisClient(client *redis.Client) {
	if client == nil {
		return
	}
	if err := client.Close(); err != nil {
		kit.Logger.Warn("failed to close redis client", zap.Error(err))
	}
}

func initGlobalCacheAdapter() {
	if err := kit.InitCacheWithRedisClientPolicy(RedisClient, RedisEnabled, config.IsRedisRequired()); err != nil {
		kit.Logger.Warn("global cache initialization failed", zap.Error(err))
	}
	if kit.GlobalCache != nil {
		Cache = &globalCacheAdapter{cache: kit.GlobalCache}
	}
}

// CacheGet 从缓存获取数据（自动选择Redis或内存缓存）
func CacheGet(key string, dest interface{}) error {
	if kit.GlobalCache != nil {
		return kit.GlobalCache.Get(context.Background(), key, dest)
	}
	return MemoryCacheGet(key, dest)
}

// CacheSet 设置缓存数据（自动选择Redis或内存缓存）
func CacheSet(key string, value interface{}, expiration time.Duration) error {
	if kit.GlobalCache != nil {
		return kit.GlobalCache.Set(context.Background(), key, value, expiration)
	}
	return MemoryCacheSet(key, value, expiration)
}

// CacheDelete 删除缓存（自动选择Redis或内存缓存）
func CacheDelete(key string) error {
	if kit.GlobalCache != nil {
		return kit.GlobalCache.Delete(context.Background(), key)
	}
	return MemoryCacheDelete(key)
}

// CacheDeleteByPattern 根据模式删除缓存（自动选择Redis或内存缓存）
func CacheDeleteByPattern(pattern string) error {
	if kit.GlobalCache != nil {
		return kit.GlobalCache.DeleteByPattern(context.Background(), pattern)
	}
	return MemoryCacheDeleteByPattern(pattern)
}

// CacheExists 检查缓存是否存在（自动选择Redis或内存缓存）
func CacheExists(key string) (bool, error) {
	if kit.GlobalCache != nil {
		return kit.GlobalCache.Exists(context.Background(), key)
	}
	return MemoryCacheExists(key)
}
