package middleware

import (
	"hexmlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// RequestIDMiddleware 为每个请求分配唯一ID，用于日志追踪
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 从请求头获取，或生成新的请求ID
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = uuid.New().String()
		}

		// 存入上下文，供后续处理器使用
		c.Set("request_id", requestID)

		// 设置响应头，返回给客户端
		c.Header("X-Request-ID", requestID)

		c.Next()
	}
}

// GetRequestID 从上下文获取请求ID
func GetRequestID(c *gin.Context) string {
	if requestID, exists := c.Get("request_id"); exists {
		if id, ok := requestID.(string); ok {
			return id
		}
	}
	return ""
}

// GetRequestLogger 从上下文获取带请求ID的日志器
func GetRequestLogger(c *gin.Context) *zap.Logger {
	requestID := GetRequestID(c)
	if requestID != "" {
		return kit.Logger.With(
			zap.String("request_id", requestID),
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.String("client_ip", c.ClientIP()),
		)
	}
	return kit.Logger
}
