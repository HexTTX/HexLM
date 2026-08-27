/******************************************************************************
 *  File: internal/bootstrap/routes_agent.go
 *  Description: Startup bootstrap for agent, with helper functions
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

package bootstrap

import (
	agentapi "hexlm/api/agent"
	"time"

	"github.com/gin-gonic/gin"
)

// registerAgentRoutes 注册代理商门户 /api/v1/agent/* 路由（代理商认证中间件）
func registerAgentRoutes(r *gin.Engine) {
	agentapi.RegisterRoutes(r)
}

func agentWriteRateLimit(rateLimitKey string) gin.HandlerFunc {
	return agentapi.AgentWriteRateLimit(rateLimitKey)
}

func agentReadRateLimit() gin.HandlerFunc {
	return agentapi.AgentReadRateLimit()
}

func agentRateLimit(interval time.Duration, burst int, rateLimitKey string) gin.HandlerFunc {
	return agentapi.AgentRateLimit(interval, burst, rateLimitKey)
}

func agentRateLimitBucketKey(c *gin.Context, rateLimitKey string) string {
	return agentapi.AgentRateLimitBucketKey(c, rateLimitKey)
}
