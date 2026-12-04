/******************************************************************************
 *  File: internal/middleware/admin_auth.go
 *  Description: HTTP middleware for admin / authentication, exposing AdminAuthMiddleware, ValidateAdminRuntimeAccess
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
	"net/http"
	"slices"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// AdminAuthMiddleware 管理员认证中间件
// 验证管理员身份并检查用户状态
func AdminAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 获取 Token
		tokenString := c.GetHeader("Authorization")
		if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
			tokenString = tokenString[7:]
		}

		// 解析 Token
		claims, err := kit.ParseAccessToken(tokenString)
		if err != nil {
			kit.Logger.Warn("管理员认证失败：Token无效",
				zap.String("ip", c.ClientIP()),
				zap.Error(err))
			alert.SendEvent("auth.token_abuse", alert.LevelWarning,
				"admin_invalid_token:"+c.ClientIP(),
				"Token 异常请求",
				"管理员认证失败：无效 Token",
				alert.Field{Key: "ip", Value: c.ClientIP()},
				alert.Field{Key: "error", Value: err.Error()},
			)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "登录已过期，请重新登录"})
			c.Abort()
			return
		}

		user, statusCode, message, runtimeErr := ValidateAdminRuntimeAccess(claims, false)
		if runtimeErr != nil {
			kit.Logger.Warn("管理员认证失败：运行时状态无效",
				zap.String("user_id", claims.UserID),
				zap.String("session_id", claims.SessionID),
				zap.String("ip", c.ClientIP()),
				zap.Error(runtimeErr))
		}
		if user == nil {
			if statusCode == http.StatusForbidden && message == "无权访问此接口" {
				kit.Logger.Warn("管理员认证失败：角色不匹配",
					zap.String("user_id", claims.UserID),
					zap.String("role", claims.Role),
					zap.String("ip", c.ClientIP()))
				alert.SendEvent("auth.token_abuse", alert.LevelWarning,
					"admin_role_mismatch:"+claims.UserID,
					"Token 异常请求",
					"管理员认证失败：角色不匹配",
					alert.Field{Key: "user_id", Value: claims.UserID},
					alert.Field{Key: "role", Value: claims.Role},
					alert.Field{Key: "ip", Value: c.ClientIP()},
				)
			}
			c.JSON(statusCode, gin.H{"error": message})
			c.Abort()
			return
		}

		// 将用户信息存储到上下文中
		c.Set("user_id", user.UserID)
		c.Set("username", user.Username)
		c.Set("role", user.Role)
		c.Set("user", user)

		c.Next()
	}
}

// ValidateAdminRuntimeAccess 校验后台 token 对应账号的运行时访问状态。
func ValidateAdminRuntimeAccess(claims *kit.Claims, allowForcePasswordChange bool) (*models.User, int, string, error) {
	return validateConsoleRuntimeAccess(
		claims,
		allowForcePasswordChange,
		models.UserRoleSuperAdmin,
		models.UserRoleAdmin,
		models.UserRoleAuditor,
		models.UserRoleReadonlyOps,
	)
}

// ValidateConsoleRuntimeAccess admits every console account that signs in through /login and keeps a
// console session: administrators (including auditor/readonly_ops) and enterprise admins. The auth endpoints they share use it.
func ValidateConsoleRuntimeAccess(claims *kit.Claims, allowForcePasswordChange bool) (*models.User, int, string, error) {
	return validateConsoleRuntimeAccess(
		claims,
		allowForcePasswordChange,
		models.UserRoleSuperAdmin,
		models.UserRoleAdmin,
		models.UserRoleAuditor,
		models.UserRoleReadonlyOps,
		models.UserRoleOrgAdmin,
	)
}

// validateConsoleRuntimeAccess checks that the token's role and the stored account's role are both
// among roles, that the console session is live and that the account may sign in.
func validateConsoleRuntimeAccess(claims *kit.Claims, allowForcePasswordChange bool, roles ...string) (*models.User, int, string, error) {
	if claims == nil {
		return nil, http.StatusUnauthorized, "登录已过期，请重新登录", nil
	}

	if !slices.Contains(roles, claims.Role) {
		return nil, http.StatusForbidden, "无权访问此接口", nil
	}

	if err := core.EnsureAdminSessionActive(claims.UserID, claims.SessionID); err != nil {
		return nil, http.StatusUnauthorized, "会话已失效，请重新登录", err
	}

	user, err := core.GetAdminInfo(claims.UserID)
	if err != nil {
		return nil, http.StatusUnauthorized, "用户不存在，请检查后重试", err
	}
	if !slices.Contains(roles, user.Role) {
		return nil, http.StatusForbidden, "账户角色暂不允许登录后台", nil
	}
	switch user.Status {
	case "", models.AdminAccountStatusEnabled:
	case models.AdminAccountStatusLocked:
		return nil, http.StatusForbidden, "账户已锁定，请联系管理员解锁", nil
	case models.AdminAccountStatusDisabled:
		return nil, http.StatusForbidden, "账户已停用，请联系管理员", nil
	case models.AdminAccountStatusPending:
		return nil, http.StatusForbidden, "账户待启用，请联系管理员", nil
	default:
		return nil, http.StatusForbidden, "账户状态异常，请联系管理员", nil
	}
	if user.ForcePasswordChange && !allowForcePasswordChange {
		return nil, http.StatusForbidden, "请先修改密码", nil
	}
	return user, http.StatusOK, "", nil
}
