package middleware

import (
	"time"

	"github.com/gin-gonic/gin"
	"hexmlm/database/core"
)

// RequestMetrics 请求指标统计中间件
// 用于收集请求数、响应时间等指标，供负载监控使用
func RequestMetrics() gin.HandlerFunc {
	return func(c *gin.Context) {
		monitor := core.GetLoadMonitor()

		// 记录请求开始
		monitor.IncrementActiveRequests()
		monitor.RecordRequest()
		startTime := time.Now()

		// 处理请求
		c.Next()

		// 记录请求结束
		monitor.DecrementActiveRequests()

		// 记录响应时间
		elapsed := time.Since(startTime).Milliseconds()
		monitor.RecordResponseTime(elapsed)
	}
}
