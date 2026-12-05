/******************************************************************************
 *  File: internal/middleware/security_headers.go
 *  Description: HTTP middleware for security headers, exposing SecurityHeadersMiddleware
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
	"fmt"
	"strings"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
)

// SecurityHeadersMiddleware 添加安全相关响应头
// 防止常见 Web 攻击（XSS、点击劫持、MIME 类型嗅探等）
func SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 禁止 MIME 类型嗅探
		// 防止浏览器将非脚本文件当作脚本执行
		c.Header("X-Content-Type-Options", "nosniff")

		// 禁止页面被嵌入 iframe
		// 防止点击劫持攻击
		c.Header("X-Frame-Options", "DENY")

		// 启用 XSS 过滤器
		// 防止反射型 XSS 攻击
		c.Header("X-XSS-Protection", "1; mode=block")

		// 控制 Referrer 信息
		// 跨域时只发送源，同源时发送完整 URL
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")

		// 权限策略
		// 禁用不必要的浏览器功能
		c.Header("Permissions-Policy", "geolocation=(), microphone=(), camera=()")

		securityConfig := config.GetSecurityConfig()
		if securityConfig.CSP.Enabled {
			c.Header("Content-Security-Policy", selectCSPPolicy(securityConfig.CSP))
		}
		if securityConfig.HSTS.Enabled && shouldSetHSTS(c, securityConfig.HSTS) {
			c.Header("Strict-Transport-Security", buildHSTSValue(securityConfig.HSTS))
		}

		c.Next()
	}
}

func selectCSPPolicy(csp config.CSPConfig) string {
	if strings.EqualFold(config.GetAppEnvironment(), "development") {
		return csp.DevelopmentPolicy
	}
	return csp.Policy
}

func shouldSetHSTS(c *gin.Context, hsts config.HSTSConfig) bool {
	if hsts.Force || c.Request.TLS != nil {
		return true
	}
	return isTrustedForwardedHTTPS(c)
}

func isTrustedForwardedHTTPS(c *gin.Context) bool {
	if c == nil {
		return false
	}
	return kit.IsTrustedForwardedHTTPS(c.Request)
}

func buildHSTSValue(hsts config.HSTSConfig) string {
	parts := []string{fmt.Sprintf("max-age=%d", hsts.MaxAge)}
	if hsts.IncludeSubDomains {
		parts = append(parts, "includeSubDomains")
	}
	if hsts.Preload {
		parts = append(parts, "preload")
	}
	return strings.Join(parts, "; ")
}
