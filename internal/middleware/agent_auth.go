package middleware

import (
	"net/http"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// AgentAuthMiddleware 代理商认证中间件
// 验证代理商身份并检查代理商状态
func AgentAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 获取 Token
		tokenString := c.GetHeader("Authorization")
		if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
			tokenString = tokenString[7:]
		}

		// 解析 Token
		claims, err := kit.ParseToken(tokenString)
		if err != nil {
			kit.Logger.Warn("代理商认证失败：Token无效",
				zap.String("ip", c.ClientIP()),
				zap.Error(err))
			alert.SendEvent("auth.token_abuse", alert.LevelWarning,
				"agent_invalid_token:"+c.ClientIP(),
				"Token 异常请求",
				"代理商认证失败：无效 Token",
				alert.Field{Key: "ip", Value: c.ClientIP()},
				alert.Field{Key: "error", Value: err.Error()},
			)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "登录已过期，请重新登录"})
			c.Abort()
			return
		}

		// 检查角色是否为代理商
		if claims.Role != models.UserRoleAgent {
			kit.Logger.Warn("代理商认证失败：角色不匹配",
				zap.String("user_id", claims.UserID),
				zap.String("role", claims.Role),
				zap.String("ip", c.ClientIP()))
			alert.SendEvent("auth.token_abuse", alert.LevelWarning,
				"agent_role_mismatch:"+claims.UserID,
				"Token 异常请求",
				"代理商认证失败：角色不匹配",
				alert.Field{Key: "user_id", Value: claims.UserID},
				alert.Field{Key: "role", Value: claims.Role},
				alert.Field{Key: "ip", Value: c.ClientIP()},
			)
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此接口"})
			c.Abort()
			return
		}

		// 查询代理商信息（使用缓存）
		agent, err := core.GetAgentInfo(claims.UserID)
		if err != nil {
			kit.Logger.Warn("代理商认证失败：代理商不存在",
				zap.String("agent_id", claims.UserID),
				zap.String("ip", c.ClientIP()),
				zap.Error(err))
			alert.SendEvent("auth.token_abuse", alert.LevelWarning,
				"agent_not_found:"+claims.UserID,
				"Token 异常请求",
				"代理商认证失败：代理商不存在",
				alert.Field{Key: "agent_id", Value: claims.UserID},
				alert.Field{Key: "ip", Value: c.ClientIP()},
			)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "代理商不存在，请检查后重试"})
			c.Abort()
			return
		}

		// 检查代理商状态
		if agent.Status != models.AgentStatusActive {
			kit.Logger.Warn("代理商认证失败：代理商未激活",
				zap.String("agent_id", claims.UserID),
				zap.String("status", agent.Status),
				zap.String("ip", c.ClientIP()))
			alert.SendEvent("auth.disabled_account_login", alert.LevelWarning,
				"disabled_agent_middleware:"+agent.AgentID,
				"停用账号尝试登录",
				"代理商账号未激活，中间件拦截",
				alert.Field{Key: "agent_id", Value: agent.AgentID},
				alert.Field{Key: "status", Value: agent.Status},
				alert.Field{Key: "ip", Value: c.ClientIP()},
			)
			c.JSON(http.StatusForbidden, gin.H{"error": "您的账户未激活，请联系管理员"})
			c.Abort()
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

// RequirePermission 权限检查中间件
// 检查用户是否拥有指定的权限
func RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 从上下文中获取用户信息
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
			c.Abort()
			return
		}

		role, exists := c.Get("role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "无法获取用户角色"})
			c.Abort()
			return
		}

		// 检查权限
		roleStr, ok := role.(string)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "角色类型错误"})
			c.Abort()
			return
		}

		if !models.HasPermission(roleStr, permission) {
			userIDStr, _ := userID.(string)
			kit.Logger.Warn("权限检查失败：权限不足",
				zap.String("user_id", userIDStr),
				zap.String("role", roleStr),
				zap.String("permission", permission),
				zap.String("ip", c.ClientIP()))
			c.JSON(http.StatusForbidden, gin.H{"error": "您没有权限执行此操作"})
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequireAnyPermission 权限检查中间件（任意一个权限）
// 检查用户是否拥有指定权限中的任意一个
func RequireAnyPermission(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 从上下文中获取用户信息
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
			c.Abort()
			return
		}

		role, exists := c.Get("role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "无法获取用户角色"})
			c.Abort()
			return
		}

		// 检查权限
		roleStr, ok := role.(string)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "角色类型错误"})
			c.Abort()
			return
		}

		if !models.HasAnyPermission(roleStr, permissions) {
			userIDStr, _ := userID.(string)
			kit.Logger.Warn("权限检查失败：权限不足",
				zap.String("user_id", userIDStr),
				zap.String("role", roleStr),
				zap.Any("permissions", permissions),
				zap.String("ip", c.ClientIP()))
			c.JSON(http.StatusForbidden, gin.H{"error": "您没有权限执行此操作"})
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequireAllPermissions 权限检查中间件（所有权限）
// 检查用户是否拥有所有指定的权限
func RequireAllPermissions(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 从上下文中获取用户信息
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
			c.Abort()
			return
		}

		role, exists := c.Get("role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "无法获取用户角色"})
			c.Abort()
			return
		}

		// 检查权限
		roleStr, ok := role.(string)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "角色类型错误"})
			c.Abort()
			return
		}

		if !models.HasAllPermissions(roleStr, permissions) {
			userIDStr, _ := userID.(string)
			kit.Logger.Warn("权限检查失败：权限不足",
				zap.String("user_id", userIDStr),
				zap.String("role", roleStr),
				zap.Any("permissions", permissions),
				zap.String("ip", c.ClientIP()))
			c.JSON(http.StatusForbidden, gin.H{"error": "您没有权限执行此操作"})
			c.Abort()
			return
		}

		c.Next()
	}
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

// GetAgentIDFromContext 从上下文中获取代理商 ID
func GetAgentIDFromContext(c *gin.Context) string {
	if agentID, exists := c.Get("agent_id"); exists {
		if id, ok := agentID.(string); ok {
			return id
		}
	}
	return ""
}
