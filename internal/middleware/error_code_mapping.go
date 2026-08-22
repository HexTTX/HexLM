package middleware

import (
	"context"
	"encoding/json"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"time"

	"go.uber.org/zap"
)

// 缓存键前缀
const errorCodeMappingCachePrefix = "error_code_mapping:"
const errorCodeMappingEmptyKey = "error_code_mapping_empty:"

// getErrorCodeMappings 获取应用的状态码映射（使用统一缓存）
func getErrorCodeMappings(appID string) (map[int]int, error) {
	cacheKey := errorCodeMappingCachePrefix + appID

	// 尝试从缓存获取
	if kit.GlobalCache != nil {
		var cachedMappings map[int]int
		if err := kit.GlobalCache.Get(context.Background(), cacheKey, &cachedMappings); err == nil {
			return cachedMappings, nil
		}
	}

	// 从服务层加载 DB 映射
	mappings, err := services.NewErrorCodeMappingService().ListRuntimeMappings(appID)
	if err != nil {
		return nil, err
	}

	// 存入缓存（缓存5分钟）
	if kit.GlobalCache != nil {
		if len(mappings) == 0 {
			emptyKey := errorCodeMappingEmptyKey + appID
			if err := kit.GlobalCache.Set(context.Background(), emptyKey, true, 5*time.Minute); err != nil && kit.SugaredLogger != nil {
				kit.SugaredLogger.Warnf("failed to cache empty error code mappings: %v", err)
			}
		} else if err := kit.GlobalCache.Set(context.Background(), cacheKey, mappings, 5*time.Minute); err != nil && kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("failed to cache error code mappings: %v", err)
		}
	}

	return mappings, nil
}

// RefreshMappingCache 刷新映射缓存
func RefreshMappingCache(appID string) {
	cacheKey := errorCodeMappingCachePrefix + appID
	emptyKey := errorCodeMappingEmptyKey + appID

	if kit.GlobalCache != nil {
		if err := kit.GlobalCache.Delete(context.Background(), cacheKey); err != nil {
			kit.SugaredLogger.Warnf("failed to invalidate error code mapping cache: %v", err)
		}
		if err := kit.GlobalCache.Delete(context.Background(), emptyKey); err != nil {
			kit.SugaredLogger.Warnf("failed to invalidate empty error code mapping cache: %v", err)
		}
	}
}

// ApplyMapping 应用状态码映射（用于 ResponseEncryption 中间件）
func ApplyMapping(appID string, body []byte) []byte {
	if appID == "" {
		return body
	}

	// 先检查缓存中是否有"空映射"标记
	emptyKey := errorCodeMappingEmptyKey + appID
	if kit.GlobalCache != nil {
		var isEmpty bool
		if err := kit.GlobalCache.Get(context.Background(), emptyKey, &isEmpty); err == nil && isEmpty {
			return body
		}
	}

	mappings, err := getErrorCodeMappings(appID)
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
	if code, ok := response["code"]; ok {
		switch v := code.(type) {
		case float64:
			originalCode := int(v)
			if mappedCode, exists := mappings[originalCode]; exists {
				response["code"] = mappedCode
			}
		case int:
			if mappedCode, exists := mappings[v]; exists {
				response["code"] = mappedCode
			}
		}
	}

	newBody, err := json.Marshal(response)
	if err != nil {
		return body
	}
	return newBody
}
