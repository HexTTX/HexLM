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
		// 登录、公开商城和支付提供方回调不会携带管理端的 CSRF token。
		// 按已匹配路由模板精确豁免，避免新加的相邻写路由意外绕过保护。
		if isCSRFExemptPostRoute(c) {
			c.Next()
			return
		}

		// 对于 GET、HEAD、OPTIONS 请求，只返回现有的 CSRF token（不生成新的）
		if c.Request.Method == http.MethodGet ||
			c.Request.Method == http.MethodHead ||
			c.Request.Method == http.MethodOptions {
			// 尝试获取现有的 CSRF token
			csrfToken, err := c.Cookie(CSRFTokenCookieName)
			if err == nil && csrfToken != "" {
				// 将 CSRF token 添加到响应头
				c.Header("X-CSRF-Token", csrfToken)
			}
			c.Next()
			return
		}

		// 对于 POST、PUT、DELETE 等请求，需要 CSRF token
		// 获取或生成 CSRF token
		csrfToken, err := c.Cookie(CSRFTokenCookieName)
		if err != nil || csrfToken == "" {
			// 生成新的 CSRF token
			csrfToken, err = GenerateCSRFToken()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 CSRF token 失败"})
				c.Abort()
				return
			}

			setCSRFCookie(c, csrfToken)
		}

		// 将 CSRF token 添加到响应头
		c.Header("X-CSRF-Token", csrfToken)

		// 验证 CSRF token
		clientToken := c.GetHeader(CSRFTokenHeaderName)
		if clientToken == "" {
			// 尝试从表单中获取
			clientToken = c.PostForm("csrf_token")
		}

		if clientToken == "" {
			// 生成新的 CSRF token 并返回
			csrfToken, err = GenerateCSRFToken()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 CSRF token 失败"})
				c.Abort()
				return
			}

			setCSRFCookie(c, csrfToken)

			// 在响应头中返回新的 CSRF token
			c.Header("X-CSRF-Token", csrfToken)

			c.JSON(http.StatusForbidden, gin.H{
				"error":       "缺少 CSRF token",
				"csrf_token":  csrfToken,
				"header_name": CSRFTokenHeaderName,
			})
			c.Abort()
			return
		}

		// 验证 CSRF token：常量时间按字节比较，避免时序侧信道与大小写误匹配
		if subtle.ConstantTimeCompare([]byte(clientToken), []byte(csrfToken)) != 1 {
			// 验证失败，生成新的 CSRF token
			csrfToken, err = GenerateCSRFToken()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 CSRF token 失败"})
				c.Abort()
				return
			}

			setCSRFCookie(c, csrfToken)

			// 在响应头中返回新的 CSRF token
			c.Header("X-CSRF-Token", csrfToken)

			c.JSON(http.StatusForbidden, gin.H{
				"error":       "CSRF token 验证失败",
				"csrf_token":  csrfToken,
				"header_name": CSRFTokenHeaderName,
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

func isCSRFExemptPostRoute(c *gin.Context) bool {
	if c.Request.Method != http.MethodPost {
		return false
	}

	switch c.FullPath() {
	case "/auth/login",
		"/auth/register",
		"/mcp",
		"/api/shop/orders",
		"/api/shop/orders/:order_no/access",
		"/api/shop/orders/:order_no/recover",
		"/api/shop/orders/:order_no/reset-query-password",
		"/payment/callback/alipay",
		"/payment/callback/alipay/:channel_code",
		"/payment/callback/wxpay",
		"/payment/callback/wxpay/:channel_code":
		return true
	default:
		return false
	}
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

// CSRFTokenPair 返回 CSRF token 对（用于前端）
func CSRFTokenPair(c *gin.Context) gin.H {
	csrfToken, err := c.Cookie(CSRFTokenCookieName)
	if err != nil || csrfToken == "" {
		csrfToken, err = GenerateCSRFToken()
		if err != nil {
			return gin.H{"error": "生成 CSRF token 失败"}
		}

		setCSRFCookie(c, csrfToken)
	}

	return gin.H{
		"csrf_token":      csrfToken,
		"header_name":     CSRFTokenHeaderName,
		"csrf_token_body": csrfToken, // 同时在响应体中返回，供前端存储到 localStorage
	}
}

// ValidateCSRFToken 验证 CSRF token（用于手动验证）
func ValidateCSRFToken(c *gin.Context) bool {
	csrfToken, err := c.Cookie(CSRFTokenCookieName)
	if err != nil || csrfToken == "" {
		return false
	}

	clientToken := c.GetHeader(CSRFTokenHeaderName)
	if clientToken == "" {
		clientToken = c.PostForm("csrf_token")
	}

	if clientToken == "" {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(clientToken), []byte(csrfToken)) == 1
}
