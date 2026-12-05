/******************************************************************************
 *  File: internal/middleware/csrf.go
 *  Description: HTTP middleware for csrf, exposing GenerateCSRFToken, CSRFMiddleware, CSRFTokenPair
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
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"

	"hexlm/config"

	"github.com/gin-gonic/gin"
)

// CSRFTokenLength CSRF token 的长度（字节）
const CSRFTokenLength = 32

// CSRFTokenCookieName CSRF token 的 cookie 名称
const CSRFTokenCookieName = "csrf_token"

// CSRFTokenHeaderName CSRF token 的请求头名称
const CSRFTokenHeaderName = "X-CSRF-Token" // #nosec G101 -- HTTP header name, not a credential

var csrfTokenGenerator = GenerateCSRFToken

// GenerateCSRFToken 生成 CSRF token
func GenerateCSRFToken() (string, error) {
	b := make([]byte, CSRFTokenLength)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

// CSRFMiddleware CSRF 保护中间件
// 使用 Double Submit Cookie 模式
func CSRFMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if isCSRFExemptRoute(c) {
			c.Next()
			return
		}

		if isCSRFSafeMethod(c.Request.Method) {
			addExistingCSRFHeader(c)
			c.Next()
			return
		}

		csrfToken, ok := getOrCreateCSRFToken(c)
		if !ok {
			return
		}
		c.Header(CSRFTokenHeaderName, csrfToken)
		if !validateCSRFToken(c, csrfToken) {
			return
		}

		c.Next()
	}
}

func isCSRFSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

func addExistingCSRFHeader(c *gin.Context) {
	csrfToken, err := c.Cookie(CSRFTokenCookieName)
	if err == nil && csrfToken != "" {
		c.Header(CSRFTokenHeaderName, csrfToken)
	}
}

func getOrCreateCSRFToken(c *gin.Context) (string, bool) {
	csrfToken, err := c.Cookie(CSRFTokenCookieName)
	if err == nil && csrfToken != "" {
		return csrfToken, true
	}
	csrfToken, err = csrfTokenGenerator()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 CSRF token 失败"})
		c.Abort()
		return "", false
	}
	setCSRFCookie(c, csrfToken)
	return csrfToken, true
}

func validateCSRFToken(c *gin.Context, csrfToken string) bool {
	clientToken := c.GetHeader(CSRFTokenHeaderName)
	if clientToken == "" {
		clientToken = c.PostForm("csrf_token")
	}
	if clientToken == "" {
		respondCSRFValidationError(c, "缺少 CSRF token", csrfToken)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(clientToken), []byte(csrfToken)) == 1 {
		return true
	}
	respondCSRFValidationError(c, "CSRF token 验证失败", csrfToken)
	return false
}

func respondCSRFValidationError(c *gin.Context, message, csrfToken string) {
	c.JSON(http.StatusForbidden, gin.H{
		"error":       message,
		"csrf_token":  csrfToken,
		"header_name": CSRFTokenHeaderName,
	})
	c.Abort()
}

func isCSRFExemptRoute(c *gin.Context) bool {
	fullPath := c.FullPath()
	switch c.Request.Method {
	case http.MethodPost:
		switch fullPath {
		case "/auth/login",
			"/auth/login/mfa",
			"/auth/passkey/login/options",
			"/auth/passkey/login/verify",
			"/auth/register",
			"/api/install/setup",
			"/mcp",
			"/term",
			"/pay/notify/:merchant_config_id",
			// Store buyers have no session for a forged request to ride on; the order address they
			// hold is the credential.
			"/api/store/:storeId/quote",
			"/api/store/:storeId/orders",
			"/api/order/:purchaseId/pay",
			"/api/order/:purchaseId/refund":
			return true
		}
	case http.MethodPut:
		// Pre-signed SDK file transfers authenticate with the single-use URL token rather than cookies.
		if fullPath == "/api/xfer/:token" {
			return true
		}
	case http.MethodDelete:
		// Streamable HTTP MCP clients authenticate via bearer tokens and terminate sessions with DELETE /mcp.
		if fullPath == "/mcp" {
			return true
		}
	}
	return false
}

func setCSRFCookie(c *gin.Context, csrfToken string) {
	sameSite, secure := csrfCookieOptions()
	c.SetSameSite(sameSite)
	c.SetCookie(
		CSRFTokenCookieName,
		csrfToken,
		86400,
		"/",
		"",
		secure,
		true,
	)
}

func csrfCookieOptions() (http.SameSite, bool) {
	secure := config.GetCSRFCookieSecure()
	switch strings.ToLower(strings.TrimSpace(config.GetCSRFSameSite())) {
	case "strict":
		return http.SameSiteStrictMode, secure
	case "none":
		return http.SameSiteNoneMode, true
	default:
		return http.SameSiteLaxMode, secure
	}
}

// CSRFTokenPair returns the CSRF token payload for the frontend.
func CSRFTokenPair(c *gin.Context) (gin.H, error) {
	csrfToken, err := c.Cookie(CSRFTokenCookieName)
	if err != nil || csrfToken == "" {
		csrfToken, err = csrfTokenGenerator()
		if err != nil {
			return nil, err
		}

		setCSRFCookie(c, csrfToken)
	}

	return gin.H{
		"csrf_token":      csrfToken,
		"header_name":     CSRFTokenHeaderName,
		"csrf_token_body": csrfToken, // 同时在响应体中返回，供前端存储到 localStorage
	}, nil
}
