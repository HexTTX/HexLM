/******************************************************************************
 *  File: internal/middleware/metrics.go
 *  Description: HTTP middleware for metrics, exposing RequestMetrics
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
	"time"

	"github.com/gin-gonic/gin"
	"hexlm/database/core"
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
		defer func() {
			monitor.DecrementActiveRequests()
			monitor.RecordResponseTime(time.Since(startTime).Milliseconds())
		}()

		// 处理请求
		c.Next()
	}
}
