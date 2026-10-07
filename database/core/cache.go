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
	var result string
	if err := MemoryCacheGet(key, &result); err != nil {
		return "", err
	}
	return result, nil
}

func (m *MemoryCacheInterface) Set(key string, value string, expiration time.Duration) error {
	return MemoryCacheSet(key, value, expiration)
}

func (m *MemoryCacheInterface) Delete(key string) error {
	return MemoryCacheDelete(key)
}

// SharedEvents hears breaker changes of the shared backend; bootstrap points it at the alerts.
var SharedEvents func(kit.SharedEvent)

// InitCache builds the shared backend: memory without Redis; with Redis, Redis behind the circuit
// breaker. A Redis that does not answer at start opens the breaker instead of falling back, so a
// multi-instance server refuses shared work until Redis comes and a single one waits W first.
func InitCache() {
	cacheInitMu.Lock()
	defer cacheInitMu.Unlock()

	var client *redis.Client
	if config.IsRedisEnabled() {
		client = redis.NewClient(&redis.Options{
			Addr:     config.GetRedisAddr(),
			Password: config.GetRedisPassword(),
			DB:       config.GetRedisDB(),
		})
	}
	backend := kit.NewSharedBackend(kit.SharedOptions{
		Client:     client,
		Shape:      config.GetDeploymentShape(),
		Threshold:  config.GetBreakerThreshold(),
		Wait:       config.GetBreakerWait(),
		Probe:      config.GetBreakerProbe(),
		InstanceID: config.GetInstanceID(),
		OnEvent: func(event kit.SharedEvent) {
			if SharedEvents != nil {
				SharedEvents(event)
			}
		},
	})
	replaceCacheBackend(client, client != nil)
	kit.SetShared(backend)
	kit.InitSharedCache(backend)
	Cache = &globalCacheAdapter{cache: kit.GlobalCacheManager()}
	InitMemoryCache()
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		kit.Logger.Error("redis unavailable at start; shared state waits for it", zap.Error(err))
		backend.OpenNow(err)
		return
	}
	if config.GetLoggingLevel() == "debug" {
		kit.Logger.Info("redis connected", zap.String("addr", config.GetRedisAddr()))
	}
}

func replaceCacheBackend(client *redis.Client, enabled bool) {
	previousClient := RedisClient
	Cache = nil
	kit.SetGlobalCacheManager(nil)
	RedisClient = client
	RedisEnabled = enabled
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

// CacheGet 从缓存获取数据（自动选择Redis或内存缓存）
func CacheGet(key string, dest interface{}) error {
	if cache := kit.GlobalCacheManager(); cache != nil {
		return cache.Get(context.Background(), key, dest)
	}
	return MemoryCacheGet(key, dest)
}

// CacheSet 设置缓存数据（自动选择Redis或内存缓存）
func CacheSet(key string, value interface{}, expiration time.Duration) error {
	if cache := kit.GlobalCacheManager(); cache != nil {
		return cache.Set(context.Background(), key, value, expiration)
	}
	return MemoryCacheSet(key, value, expiration)
}

// CacheDelete 删除缓存（自动选择Redis或内存缓存）
func CacheDelete(key string) error {
	if cache := kit.GlobalCacheManager(); cache != nil {
		return cache.Delete(context.Background(), key)
	}
	return MemoryCacheDelete(key)
}

// CacheDeleteByPattern 根据模式删除缓存（自动选择Redis或内存缓存）
func CacheDeleteByPattern(pattern string) error {
	if cache := kit.GlobalCacheManager(); cache != nil {
		return cache.DeleteByPattern(context.Background(), pattern)
	}
	return MemoryCacheDeleteByPattern(pattern)
}

// CacheExists 检查缓存是否存在（自动选择Redis或内存缓存）
func CacheExists(key string) (bool, error) {
	if cache := kit.GlobalCacheManager(); cache != nil {
		return cache.Exists(context.Background(), key)
	}
	return MemoryCacheExists(key)
}
