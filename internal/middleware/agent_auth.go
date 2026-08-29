/******************************************************************************
 *  File: internal/middleware/agent_auth.go
 *  Description: HTTP middleware for agent / authentication, exposing AgentAuthMiddleware, GetAgentFromContext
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
	"errors"
	"net/http"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	agentTokenAbuseEventType = "auth.token_abuse" // #nosec G101 -- stable audit event type, not a credential
	agentTokenAbuseTitle     = "Token 异常请求"       // #nosec G101 -- user-facing audit title, not a credential
)

// AgentAuthMiddleware 代理商认证中间件
// 验证代理商身份并检查代理商状态
func AgentAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := parseAgentAuthClaims(c)
		if !ok || !requireAgentRole(c, claims) {
			return
		}
		agent, ok := loadAgentForAuth(c, claims)
		if !ok || !requireActiveAgent(c, agent) {
			return
		}

		// 将代理商信息存储到上下文中
		c.Set("agent_id", agent.AgentID)
		c.Set("agent", agent)
		c.Set("user_id", agent.AgentID)
		c.Set("username", agent.Username)
		c.Set("role", models.UserRoleAgent)

		c.Next()
	}
}

func parseAgentAuthClaims(c *gin.Context) (*kit.Claims, bool) {
	tokenString := c.GetHeader("Authorization")
	if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
		tokenString = tokenString[7:]
	}
	claims, err := kit.ParseAccessToken(tokenString)
	if err == nil {
		return claims, true
	}
	kit.Logger.Warn("代理商认证失败：Token无效", zap.String("ip", c.ClientIP()), zap.Error(err))
	alert.SendEvent(agentTokenAbuseEventType, alert.LevelWarning,
		"agent_invalid_token:"+c.ClientIP(), agentTokenAbuseTitle, "代理商认证失败：无效 Token",
		alert.Field{Key: "ip", Value: c.ClientIP()}, alert.Field{Key: "error", Value: err.Error()})
	c.JSON(http.StatusUnauthorized, gin.H{"error": "登录已过期，请重新登录"})
	c.Abort()
	return nil, false
}

func requireAgentRole(c *gin.Context, claims *kit.Claims) bool {
	if claims.Role == models.UserRoleAgent {
		return true
	}
	kit.Logger.Warn("代理商认证失败：角色不匹配", zap.String("user_id", claims.UserID), zap.String("role", claims.Role), zap.String("ip", c.ClientIP()))
	alert.SendEvent(agentTokenAbuseEventType, alert.LevelWarning,
		"agent_role_mismatch:"+claims.UserID, agentTokenAbuseTitle, "代理商认证失败：角色不匹配",
		alert.Field{Key: "user_id", Value: claims.UserID}, alert.Field{Key: "role", Value: claims.Role}, alert.Field{Key: "ip", Value: c.ClientIP()})
	c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此接口"})
	c.Abort()
	return false
}

func loadAgentForAuth(c *gin.Context, claims *kit.Claims) (*models.Agent, bool) {
	agent, err := core.GetAgentInfoFresh(claims.UserID)
	if err == nil {
		return agent, true
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		kit.Logger.Error("代理商认证查询失败", zap.String("agent_id", claims.UserID), zap.String("ip", c.ClientIP()), zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "代理商认证服务暂不可用，请稍后重试"})
		c.Abort()
		return nil, false
	}
	kit.Logger.Warn("代理商认证失败：代理商不存在", zap.String("agent_id", claims.UserID), zap.String("ip", c.ClientIP()), zap.Error(err))
	alert.SendEvent(agentTokenAbuseEventType, alert.LevelWarning,
		"agent_not_found:"+claims.UserID, agentTokenAbuseTitle, "代理商认证失败：代理商不存在",
		alert.Field{Key: "agent_id", Value: claims.UserID}, alert.Field{Key: "ip", Value: c.ClientIP()})
	c.JSON(http.StatusUnauthorized, gin.H{"error": "代理商不存在，请检查后重试"})
	c.Abort()
	return nil, false
}

func requireActiveAgent(c *gin.Context, agent *models.Agent) bool {
	if agent.Status == models.AgentStatusActive {
		return true
	}
	kit.Logger.Warn("代理商认证失败：代理商未激活", zap.String("agent_id", agent.AgentID), zap.String("status", agent.Status), zap.String("ip", c.ClientIP()))
	alert.SendEvent("auth.disabled_account_login", alert.LevelWarning,
		"disabled_agent_middleware:"+agent.AgentID, "停用账号尝试登录", "代理商账号未激活，中间件拦截",
		alert.Field{Key: "agent_id", Value: agent.AgentID}, alert.Field{Key: "status", Value: agent.Status}, alert.Field{Key: "ip", Value: c.ClientIP()})
	c.JSON(http.StatusForbidden, gin.H{"error": "您的账户未激活，请联系管理员"})
	c.Abort()
	return false
}

// GetAgentFromContext 从上下文中获取代理商信息
func GetAgentFromContext(c *gin.Context) *models.Agent {
	if agent, exists := c.Get("agent"); exists {
		if a, ok := agent.(*models.Agent); ok {
			return a
		}
	}
	return nil
}
