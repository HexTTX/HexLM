package kit

import (
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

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
	if userID, exists := c.Get("user_id"); exists {
		fields = append(fields, zap.String("user_id", userID.(string)))
	}
	if appID, exists := c.Get("app_id"); exists {
		fields = append(fields, zap.String("app_id", appID.(string)))
	}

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
		Logger.Error("Security Event", fields...)
	case "medium":
		Logger.Warn("Security Event", fields...)
	default:
		Logger.Info("Security Event", fields...)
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

	if userID, exists := c.Get("user_id"); exists {
		fields = append(fields, zap.String("user_id", userID.(string)))
	}

	for key, value := range details {
		fields = append(fields, zap.Any(key, value))
	}

	Logger.Error(msg, fields...)
}

// LogDBQuery 记录慢查询
func LogDBQuery(query string, duration time.Duration, err error) {
	if duration > 100*time.Millisecond { // 超过 100ms 记录
		fields := []zap.Field{
			zap.String("query", query),
			zap.Duration("duration", duration),
		}
		if err != nil {
			fields = append(fields, zap.Error(err))
		}
		Logger.Warn("Slow Query", fields...)
	}
}
