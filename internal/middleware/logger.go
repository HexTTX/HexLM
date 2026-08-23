/******************************************************************************
 *  File: internal/middleware/logger.go
 *  Description: HTTP middleware for logger, exposing LoggerMiddleware, ErrorLoggerMiddleware, SlowRequestMiddleware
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
	"hexlm/config"
	"hexlm/internal/kit"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const errorResponseLoggedKey = "middleware.error_response_logged"

// LoggerMiddleware 日志中间件
func LoggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		startTime := time.Now()
		c.Next()

		if logged, exists := c.Get(errorResponseLoggedKey); exists && logged == true {
			return
		}

		duration := time.Since(startTime)
		statusCode := c.Writer.Status()

		// 获取请求ID
		requestID := GetRequestID(c)

		if config.GetLoggingLevel() == "debug" || statusCode >= 400 {
			kit.Logger.Info("http request",
				zap.String("request_id", requestID),
				zap.String("method", c.Request.Method),
				zap.String("path", c.Request.URL.Path),
				zap.Int("status", statusCode),
				zap.Duration("duration", duration),
				zap.String("ip", c.ClientIP()),
				zap.String("user_agent", c.Request.UserAgent()),
			)
		}

		if len(c.Errors) > 0 {
			for _, e := range c.Errors {
				kit.Logger.Error("http request error",
					zap.String("request_id", requestID),
					zap.String("path", c.Request.URL.Path),
					zap.Error(e))
			}
		}
	}
}

// ErrorLoggerMiddleware 错误日志中间件
// 记录所有错误请求
func ErrorLoggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Writer.Status() >= 400 {
			c.Set(errorResponseLoggedKey, true)
			requestID := GetRequestID(c)
			kit.Logger.Warn("http error response",
				zap.String("request_id", requestID),
				zap.String("method", c.Request.Method),
				zap.String("path", c.Request.URL.Path),
				zap.Int("status", c.Writer.Status()),
				zap.String("ip", c.ClientIP()),
			)
		}
	}
}

// SlowRequestMiddleware 慢请求日志中间件
// 记录超过1秒的慢请求
func SlowRequestMiddleware(threshold time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		startTime := time.Now()
		c.Next()

		duration := time.Since(startTime)
		if duration > threshold {
			requestID := GetRequestID(c)
			kit.Logger.Warn("slow request",
				zap.String("request_id", requestID),
				zap.String("method", c.Request.Method),
				zap.String("path", c.Request.URL.Path),
				zap.Duration("duration", duration),
				zap.String("ip", c.ClientIP()),
			)
		}
	}
}
