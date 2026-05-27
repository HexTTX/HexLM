package core

import (
	"context"
	"encoding/json"
	"hexmlm/config"
	"hexmlm/internal/kit"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

var (
	RedisClient  *redis.Client
	RedisEnabled bool
	Cache        CacheInterface // 统一缓存接口
)

// CacheInterface 缓存接口
type CacheInterface interface {
	Get(key string) (string, error)
	Set(key string, value string, expiration time.Duration) error
	Delete(key string) error
}

// RedisCache Redis 缓存实现
type RedisCache struct {
	client *redis.Client
}

func (r *RedisCache) Get(key string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return r.client.Get(ctx, key).Result()
}

func (r *RedisCache) Set(key string, value string, expiration time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return r.client.Set(ctx, key, value, expiration).Err()
}

func (r *RedisCache) Delete(key string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return r.client.Del(ctx, key).Err()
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
	// 检查配置文件中是否启用Redis
	if !config.IsRedisEnabled() {
		if config.GetLoggingLevel() == "debug" {
			kit.Logger.Info("redis disabled, using memory cache")
		}
		InitMemoryCache()
		Cache = &MemoryCacheInterface{cache: memoryCache}
		return
	}

	// 从配置文件读取Redis配置
	redisAddr := config.GetRedisAddr()
	redisPassword := config.GetRedisPassword()
	redisDB := config.GetRedisDB()

	// 创建Redis客户端
	RedisClient = redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPassword,
		DB:       redisDB,
	})

	// 测试连接
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := RedisClient.Ping(ctx).Result()
	if err != nil {
		kit.Logger.Warn("redis unavailable, using memory cache", zap.Error(err))
		RedisEnabled = false
		RedisClient = nil
		// 初始化内存缓存
		InitMemoryCache()
		Cache = &MemoryCacheInterface{cache: memoryCache}
		return
	}

	// Redis连接成功
	RedisEnabled = true
	Cache = &RedisCache{client: RedisClient}
	if config.GetLoggingLevel() == "debug" {
		kit.Logger.Info("redis connected", zap.String("addr", redisAddr))
	}
}

// CacheGet 从缓存获取数据（自动选择Redis或内存缓存）
func CacheGet(key string, dest interface{}) error {
	if RedisEnabled && RedisClient != nil {
		// 使用Redis缓存
		return CacheGetFromRedis(key, dest)
	}
	// 使用内存缓存
	return MemoryCacheGet(key, dest)
}

// CacheSet 设置缓存数据（自动选择Redis或内存缓存）
func CacheSet(key string, value interface{}, expiration time.Duration) error {
	if RedisEnabled && RedisClient != nil {
		// 使用Redis缓存
		return CacheSetToRedis(key, value, expiration)
	}
	// 使用内存缓存
	return MemoryCacheSet(key, value, expiration)
}

// CacheDelete 删除缓存（自动选择Redis或内存缓存）
func CacheDelete(key string) error {
	if RedisEnabled && RedisClient != nil {
		// 使用Redis缓存
		return CacheDeleteFromRedis(key)
	}
	// 使用内存缓存
	return MemoryCacheDelete(key)
}

// CacheDeleteByPattern 根据模式删除缓存（自动选择Redis或内存缓存）
func CacheDeleteByPattern(pattern string) error {
	if RedisEnabled && RedisClient != nil {
		// 使用Redis缓存
		return CacheDeleteByPatternFromRedis(pattern)
	}
	// 使用内存缓存
	return MemoryCacheDeleteByPattern(pattern)
}

// CacheExists 检查缓存是否存在（自动选择Redis或内存缓存）
func CacheExists(key string) (bool, error) {
	if RedisEnabled && RedisClient != nil {
		// 使用Redis缓存
		return CacheExistsInRedis(key)
	}
	// 使用内存缓存
	return MemoryCacheExists(key)
}

// ========== Redis缓存函数 ==========

// CacheGetFromRedis 从Redis获取数据
func CacheGetFromRedis(key string, dest interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	val, err := RedisClient.Get(ctx, key).Result()
	if err != nil {
		return err
	}

	return json.Unmarshal([]byte(val), dest)
}

// CacheSetToRedis 设置Redis缓存
func CacheSetToRedis(key string, value interface{}, expiration time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	data, err := json.Marshal(value)
	if err != nil {
		return err
	}

	return RedisClient.Set(ctx, key, data, expiration).Err()
}

// CacheDeleteFromRedis 删除Redis缓存
func CacheDeleteFromRedis(key string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	return RedisClient.Del(ctx, key).Err()
}

// CacheDeleteByPatternFromRedis 根据模式删除Redis缓存
func CacheDeleteByPatternFromRedis(pattern string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	iter := RedisClient.Scan(ctx, 0, pattern, 0).Iterator()
	for iter.Next(ctx) {
		RedisClient.Del(ctx, iter.Val())
	}

	return iter.Err()
}

// CacheExistsInRedis 检查Redis缓存是否存在
func CacheExistsInRedis(key string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	count, err := RedisClient.Exists(ctx, key).Result()
	if err != nil {
		return false, err
	}

	return count > 0, nil
}
