/******************************************************************************
 *  File: internal/kit/log_utils.go
 *  Description: Shared utilities for logging, exposing LogBusinessEvent, LogSecurityEvent, LogError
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

package kit

import (
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const securityEventMessage = "Security Event"

func appendContextString(fields []zap.Field, c *gin.Context, key string) []zap.Field {
	value, exists := c.Get(key)
	if !exists {
		return fields
	}
	stringValue, ok := value.(string)
	if !ok {
		return fields
	}
	return append(fields, zap.String(key, stringValue))
}

// LogBusinessEvent 记录业务事件
func LogBusinessEvent(c *gin.Context, event string, details map[string]interface{}) {
	fields := []zap.Field{
		zap.String("event", event),
		zap.String("ip", c.ClientIP()),
		zap.String("user_agent", c.Request.UserAgent()),
		zap.String("path", c.Request.URL.Path),
		zap.Time("timestamp", time.Now()),
	}

	// 添加用户信息（如果存在）
	fields = appendContextString(fields, c, "user_id")
	fields = appendContextString(fields, c, "app_id")

	// 添加自定义字段
	for key, value := range details {
		fields = append(fields, zap.Any(key, value))
	}

	Logger.Info("Business Event", fields...)
}

// LogSecurityEvent 记录安全事件
func LogSecurityEvent(c *gin.Context, event string, severity string, details map[string]interface{}) {
	fields := []zap.Field{
		zap.String("event_type", "security"),
		zap.String("event", event),
		zap.String("severity", severity), // low, medium, high, critical
		zap.String("ip", c.ClientIP()),
		zap.String("user_agent", c.Request.UserAgent()),
		zap.Time("timestamp", time.Now()),
	}

	for key, value := range details {
		fields = append(fields, zap.Any(key, value))
	}

	// 根据严重程度选择日志级别
	switch severity {
	case "critical", "high":
		Logger.Error(securityEventMessage, fields...)
	case "medium":
		Logger.Warn(securityEventMessage, fields...)
	default:
		Logger.Info(securityEventMessage, fields...)
	}
}

// LogError 记录错误
func LogError(c *gin.Context, err error, msg string, details map[string]interface{}) {
	fields := []zap.Field{
		zap.Error(err),
		zap.String("ip", c.ClientIP()),
		zap.String("path", c.Request.URL.Path),
		zap.String("method", c.Request.Method),
	}

	fields = appendContextString(fields, c, "user_id")

	for key, value := range details {
		fields = append(fields, zap.Any(key, value))
	}

	Logger.Error(msg, fields...)
}
