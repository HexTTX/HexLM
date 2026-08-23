/******************************************************************************
 *  File: api/helpers.go
 *  Description: HTTP API handlers for helpers, providing ValidationError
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

package api

import (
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
	tokenString = strings.TrimPrefix(tokenString, "Bearer ")
	claims, err := kit.ParseAccessToken(tokenString)
	if err != nil {
		return "", err
	}
	return claims.UserID, nil
}

func getUserID(c *gin.Context) (string, error) {
	if userID, exists := c.Get("user_id"); exists {
		if id, ok := userID.(string); ok && id != "" {
			return id, nil
		}
	}
	return getUserIDFromToken(c)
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
