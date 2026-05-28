package api

import (
	"fmt"
	"regexp"
	"strings"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
)

// ValidationError 验证错误
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error 实现 error 接口
func (e *ValidationError) Error() string {
	return e.Message
}

// getUserIDFromToken 从 JWT token 中获取用户 ID
// 用于在 API 处理器中获取当前登录用户的 ID
// ⚠️ 安全提示：此函数只验证 Token 有效性，不验证角色
//
//	对于需要角色验证的 API，应使用 AdminAuthMiddleware 或 AgentAuthMiddleware
func getUserIDFromToken(c *gin.Context) (string, error) {
	tokenString := c.GetHeader("Authorization")
	if strings.HasPrefix(tokenString, "Bearer ") {
		tokenString = tokenString[7:]
	}
	claims, err := kit.ParseToken(tokenString)
	if err != nil {
		return "", err
	}
	return claims.UserID, nil
}

// getUserIDAndRoleFromToken 从 JWT token 中获取用户 ID 和角色
// 用于在 API 处理器中获取当前登录用户的 ID 和角色
func getUserIDAndRoleFromToken(c *gin.Context) (string, string, error) {
	tokenString := c.GetHeader("Authorization")
	if strings.HasPrefix(tokenString, "Bearer ") {
		tokenString = tokenString[7:]
	}
	claims, err := kit.ParseToken(tokenString)
	if err != nil {
		return "", "", err
	}
	return claims.UserID, claims.Role, nil
}

func getUserID(c *gin.Context) (string, error) {
	if userID, exists := c.Get("user_id"); exists {
		if id, ok := userID.(string); ok && id != "" {
			return id, nil
		}
	}
	return getUserIDFromToken(c)
}

func getUserIDAndRole(c *gin.Context) (string, string, error) {
	userID, userIDExists := c.Get("user_id")
	role, roleExists := c.Get("role")
	if userIDExists && roleExists {
		if id, ok := userID.(string); ok && id != "" {
			if roleStr, ok := role.(string); ok && roleStr != "" {
				return id, roleStr, nil
			}
		}
	}
	return getUserIDAndRoleFromToken(c)
}

// verifyUserRole 验证用户角色
// 检查当前用户是否具有指定的角色
func verifyUserRole(c *gin.Context, requiredRole string) bool {
	_, role, err := getUserIDAndRole(c)
	if err != nil {
		return false
	}
	return role == requiredRole
}

// requireRole 要求指定角色
// 如果当前用户不是指定角色，返回错误
func requireRole(c *gin.Context, requiredRole string) bool {
	if !verifyUserRole(c, requiredRole) {
		return false
	}
	return true
}

// verifyAppOwnership 验证应用归属（防止 IDOR 漏洞）
// 检查当前用户是否有权访问指定的应用
// ⚠️ 安全提示：所有需要应用级别的 API 都应调用此函数
func verifyAppOwnership(c *gin.Context, appIDStr string) bool {
	userID, err := getUserID(c)
	if err != nil || userID == "" {
		return false
	}
	return serviceProvider().AppOwnership().OwnsApp(userID, appIDStr)
}

// verifyAppOwnershipByAppID 验证应用归属（使用 appID 参数）
// 与 verifyAppOwnership 功能相同，但参数类型不同
func verifyAppOwnershipByAppID(c *gin.Context, appID string) bool {
	userID, err := getUserID(c)
	if err != nil || userID == "" {
		return false
	}
	return serviceProvider().AppOwnership().OwnsApp(userID, appID)
}

// respondError 统一错误响应
// 使用 internal/kit/response 中的函数，提供更一致的错误响应格式
func respondError(c *gin.Context, code int, message string) {
	c.JSON(code, kit.Response{
		Code:    code,
		Message: message,
	})
	c.Abort()
}

// respondSuccess 统一成功响应
func respondSuccess(c *gin.Context, data interface{}) {
	c.JSON(200, kit.Response{
		Code:    0,
		Message: "success",
		Data:    data,
	})
}

// ========== 密码强度验证 ==========

// validatePasswordStrength 验证密码强度
// ⚠️ 安全提示：密码强度要求直接影响账户安全
//   - 弱密码容易被暴力破解
//   - 复杂密码可以显著提高安全性
func validatePasswordStrength(password string) error {
	// 从配置文件读取密码强度要求
	minLength := kit.GetPasswordMinLength()
	requireUpper := kit.GetPasswordRequireUpper()
	requireLower := kit.GetPasswordRequireLower()
	requireDigit := kit.GetPasswordRequireDigit()
	requireSpecial := kit.GetPasswordRequireSpecial()

	// 检查密码长度
	if len(password) < minLength {
		return fmt.Errorf("密码长度至少 %d 位", minLength)
	}

	// 检查大写字母
	if requireUpper {
		hasUpper := regexp.MustCompile(`[A-Z]`).MatchString(password)
		if !hasUpper {
			return fmt.Errorf("密码必须包含大写字母")
		}
	}

	// 检查小写字母
	if requireLower {
		hasLower := regexp.MustCompile(`[a-z]`).MatchString(password)
		if !hasLower {
			return fmt.Errorf("密码必须包含小写字母")
		}
	}

	// 检查数字
	if requireDigit {
		hasDigit := regexp.MustCompile(`[0-9]`).MatchString(password)
		if !hasDigit {
			return fmt.Errorf("密码必须包含数字")
		}
	}

	// 检查特殊字符
	if requireSpecial {
		hasSpecial := regexp.MustCompile(`[!@#$%^&*(),.?":{}|<>]`).MatchString(password)
		if !hasSpecial {
			return fmt.Errorf("密码必须包含特殊字符")
		}
	}

	return nil
}
