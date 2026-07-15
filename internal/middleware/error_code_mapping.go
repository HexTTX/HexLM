package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// responseWriter 拦截响应写入的自定义 Writer
type mappingResponseWriter struct {
	gin.ResponseWriter
	body       *bytes.Buffer
	statusCode int
}

func (w *mappingResponseWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *mappingResponseWriter) WriteHeader(statusCode int) {
	w.statusCode = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

// 缓存键前缀
const errorCodeMappingCachePrefix = "error_code_mapping:"
const errorCodeMappingEmptyKey = "error_code_mapping_empty:"

// ErrorCodeMappingMiddleware 状态码映射中间件
// 用于将内部状态码转换为对外传输的映射状态码
func ErrorCodeMappingMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 只处理客户端 API 请求
		if len(c.Request.URL.Path) < 8 || c.Request.URL.Path[:8] != "/client/" {
			c.Next()
			return
		}

		// 获取 App ID
		appID := c.GetHeader("X-App-ID")
		if appID == "" {
			c.Next()
			return
		}

		// 先检查缓存中是否有"空映射"标记（避免重复查数据库）
		emptyKey := errorCodeMappingEmptyKey + appID
		if kit.GlobalCache != nil {
			var isEmpty bool
			if err := kit.GlobalCache.Get(context.Background(), emptyKey, &isEmpty); err == nil && isEmpty {
				c.Next()
				return
			}
		}

		// 获取映射表（优先从缓存读取）
		mappings := getErrorCodeMappings(appID)
		if len(mappings) == 0 {
			// 缓存"无映射"状态，避免重复查询（缓存5分钟）
			if kit.GlobalCache != nil {
				if err := kit.GlobalCache.Set(context.Background(), emptyKey, true, 5*time.Minute); err != nil {
					kit.SugaredLogger.Warnf("failed to cache empty error code mapping: %v", err)
				}
			}
			c.Next()
			return
		}

		// 创建自定义 ResponseWriter
		writer := &mappingResponseWriter{
			ResponseWriter: c.Writer,
			body:           bytes.NewBufferString(""),
			statusCode:     http.StatusOK,
		}
		c.Writer = writer

		// 继续处理请求
		c.Next()

		// 处理响应
		if writer.body.Len() > 0 && writer.statusCode == http.StatusOK {
			// 解析响应体
			var response map[string]interface{}
			if err := json.Unmarshal(writer.body.Bytes(), &response); err == nil {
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

				// 重新序列化
				if newBody, err := json.Marshal(response); err == nil {
					// 更新 Content-Length
					c.Writer.Header().Set("Content-Length", strconv.Itoa(len(newBody)))

					// 重置 body 并写入新内容
					writer.body.Reset()
					writer.body.Write(newBody)
				}
			}
		}
	}
}

// getErrorCodeMappings 获取应用的状态码映射（使用统一缓存）
func getErrorCodeMappings(appID string) map[int]int {
	cacheKey := errorCodeMappingCachePrefix + appID

	// 尝试从缓存获取
	if kit.GlobalCache != nil {
		var cachedMappings map[int]int
		if err := kit.GlobalCache.Get(context.Background(), cacheKey, &cachedMappings); err == nil {
			return cachedMappings
		}
	}

	// 从服务层加载 DB 映射
	mappings, err := services.NewErrorCodeMappingService().ListRuntimeMappings(appID)
	if err != nil {
		return nil
	}

	// 存入缓存（缓存5分钟）
	if kit.GlobalCache != nil && len(mappings) > 0 {
		if err := kit.GlobalCache.Set(context.Background(), cacheKey, mappings, 5*time.Minute); err != nil {
			kit.SugaredLogger.Warnf("failed to cache error code mappings: %v", err)
		}
	}

	return mappings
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

// RefreshAllMappingCache 刷新所有映射缓存
func RefreshAllMappingCache() {
	// 由于不知道所有 appID，这里只能清空整个缓存
	if kit.GlobalCache != nil {
		if err := kit.GlobalCache.Clear(context.Background()); err != nil {
			kit.SugaredLogger.Warnf("failed to clear error code mapping cache: %v", err)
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

	mappings := getErrorCodeMappings(appID)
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
