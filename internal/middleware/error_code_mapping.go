/******************************************************************************
 *  File: internal/middleware/error_code_mapping.go
 *  Description: HTTP middleware for code, exposing RefreshMappingCache, RefreshMappingCacheWithContext, ApplyMapping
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

package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"sync"
	"time"

	"go.uber.org/zap"
)

// 缓存键前缀
const errorCodeMappingCachePrefix = "error_code_mapping:"
const errorCodeMappingEmptyKey = "error_code_mapping_empty:"

var mappingGenerations = struct {
	sync.RWMutex
	values map[string]uint64
}{values: make(map[string]uint64)}

func mappingGeneration(appID string) uint64 {
	mappingGenerations.RLock()
	defer mappingGenerations.RUnlock()
	return mappingGenerations.values[appID]
}

func bumpMappingGeneration(appID string) uint64 {
	mappingGenerations.Lock()
	defer mappingGenerations.Unlock()
	mappingGenerations.values[appID]++
	return mappingGenerations.values[appID]
}

func versionedMappingKey(prefix, appID string, generation uint64) string {
	return prefix + appID + ":" + fmt.Sprint(generation)
}

// getErrorCodeMappings 获取应用的状态码映射（使用统一缓存）
func getErrorCodeMappings(appID string) (map[int]int, error) {
	mappings, err := getErrorCodeMappingsWithContext(context.Background(), appID)
	// Keep the legacy helper's cache key available for package-local callers;
	// request handling uses the generation-scoped path below.
	if err == nil && len(mappings) == 0 {
		if cache := kit.GlobalCacheManager(); cache != nil {
			_ = cache.Set(context.Background(), errorCodeMappingEmptyKey+appID, true, 5*time.Minute)
		}
	}
	return mappings, err
}

func getErrorCodeMappingsWithContext(ctx context.Context, appID string) (map[int]int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	generation := mappingGeneration(appID)
	cacheKey := versionedMappingKey(errorCodeMappingCachePrefix, appID, generation)

	// 尝试从缓存获取
	if cachedMappings, ok := lookupErrorCodeMappingsCache(ctx, cacheKey); ok {
		return cachedMappings, nil
	}

	// 从服务层加载 DB 映射
	mappings, err := services.NewErrorCodeMappingService().WithContext(ctx).ListRuntimeMappings(appID)
	if err != nil {
		return nil, err
	}
	if mappingGeneration(appID) != generation {
		return getErrorCodeMappingsWithContext(ctx, appID)
	}

	// 存入缓存（缓存5分钟）
	storeErrorCodeMappings(ctx, appID, generation, cacheKey, mappings)

	return mappings, nil
}

// lookupErrorCodeMappingsCache 尝试从缓存获取映射；命中返回 (mappings, true)。
func lookupErrorCodeMappingsCache(ctx context.Context, cacheKey string) (map[int]int, bool) {
	cache := kit.GlobalCacheManager()
	if cache == nil {
		return nil, false
	}
	var cachedMappings map[int]int
	if err := cache.Get(ctx, cacheKey, &cachedMappings); err != nil {
		return nil, false
	}
	return cachedMappings, true
}

// storeErrorCodeMappings 将映射存入缓存；空映射记录在独立 key 上，均带 5 分钟 TTL。
func storeErrorCodeMappings(ctx context.Context, appID string, generation uint64, cacheKey string, mappings map[int]int) {
	cache := kit.GlobalCacheManager()
	if cache == nil {
		return
	}
	if len(mappings) == 0 {
		emptyKey := versionedMappingKey(errorCodeMappingEmptyKey, appID, generation)
		if err := cache.Set(ctx, emptyKey, true, 5*time.Minute); err != nil && kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("failed to cache empty error code mappings: %v", err)
		}
		return
	}
	if mappingGeneration(appID) != generation {
		return
	}
	if err := cache.Set(ctx, cacheKey, mappings, 5*time.Minute); err != nil && kit.SugaredLogger != nil {
		kit.SugaredLogger.Warnf("failed to cache error code mappings: %v", err)
	}
}

// RefreshMappingCache 刷新映射缓存
func RefreshMappingCache(appID string) {
	RefreshMappingCacheWithContext(context.Background(), appID)
}

// RefreshMappingCacheWithContext invalidates the current generation without
// allowing an in-flight load from the previous generation to repopulate it.
func RefreshMappingCacheWithContext(ctx context.Context, appID string) {
	if ctx == nil {
		ctx = context.Background()
	}
	generation := bumpMappingGeneration(appID)
	cacheKey := versionedMappingKey(errorCodeMappingCachePrefix, appID, generation-1)
	emptyKey := versionedMappingKey(errorCodeMappingEmptyKey, appID, generation-1)

	if cache := kit.GlobalCacheManager(); cache != nil {
		if err := cache.Delete(ctx, cacheKey); err != nil && kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("failed to invalidate error code mapping cache: %v", err)
		}
		if err := cache.Delete(ctx, emptyKey); err != nil && kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("failed to invalidate empty error code mapping cache: %v", err)
		}
	}
}

// ApplyMapping 应用状态码映射（用于 ResponseEncryption 中间件）
func ApplyMapping(appID string, body []byte) []byte {
	return ApplyMappingWithContext(context.Background(), appID, body)
}

// ApplyMappingWithContext applies an app's mapping using the request context
// so cancellation reaches both cache and database calls on the response path.
func ApplyMappingWithContext(ctx context.Context, appID string, body []byte) []byte {
	if appID == "" {
		return body
	}
	if ctx == nil {
		ctx = context.Background()
	}
	generation := mappingGeneration(appID)

	// 先检查缓存中是否有"空映射"标记
	if errorCodeMappingsMarkedEmpty(ctx, appID, generation) {
		return body
	}

	mappings, err := getErrorCodeMappingsWithContext(ctx, appID)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("failed to load error code mappings", zap.String("app_id", appID), zap.Error(err))
		}
		return body
	}
	if len(mappings) == 0 {
		return body
	}

	var response map[string]interface{}
	if err := json.Unmarshal(body, &response); err != nil {
		return body
	}

	// 转换状态码
	applyErrorCodeMapping(response, mappings)

	newBody, err := json.Marshal(response)
	if err != nil {
		return body
	}
	return newBody
}

// errorCodeMappingsMarkedEmpty 检查缓存中的"空映射"标记。
func errorCodeMappingsMarkedEmpty(ctx context.Context, appID string, generation uint64) bool {
	cache := kit.GlobalCacheManager()
	if cache == nil {
		return false
	}
	emptyKey := versionedMappingKey(errorCodeMappingEmptyKey, appID, generation)
	var isEmpty bool
	if err := cache.Get(ctx, emptyKey, &isEmpty); err != nil {
		return false
	}
	return isEmpty
}

// applyErrorCodeMapping 按映射表就地转换响应中的状态码字段。
func applyErrorCodeMapping(response map[string]interface{}, mappings map[int]int) {
	code, ok := response["code"]
	if !ok {
		return
	}
	switch v := code.(type) {
	case float64:
		if mappedCode, exists := mappings[int(v)]; exists {
			response["code"] = mappedCode
		}
	case int:
		if mappedCode, exists := mappings[v]; exists {
			response["code"] = mappedCode
		}
	}
}
