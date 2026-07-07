package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCSRFMiddlewareAllowsSafeMethodsWithoutToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(CSRFMiddleware())
	router.GET("/resource", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/resource", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Empty(t, rec.Header().Get(CSRFTokenHeaderName))
}

func TestCSRFMiddlewareRejectsProtectedMethodWithoutToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(CSRFMiddleware())
	router.POST("/resource", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodPost, "/resource", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	require.NotEmpty(t, rec.Header().Get(CSRFTokenHeaderName))

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "缺少 CSRF token", body["error"])
	require.Equal(t, CSRFTokenHeaderName, body["header_name"])
	require.NotEmpty(t, body["csrf_token"])
}

func TestCSRFMiddlewareRejectsInvalidToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(CSRFMiddleware())
	router.DELETE("/resource", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodDelete, "/resource", nil)
	req.AddCookie(&http.Cookie{Name: CSRFTokenCookieName, Value: "server-token"})
	req.Header.Set(CSRFTokenHeaderName, "client-token")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "CSRF token 验证失败", body["error"])
	require.Equal(t, CSRFTokenHeaderName, body["header_name"])
	require.NotEmpty(t, body["csrf_token"])
}

func TestCSRFMiddlewareAllowsValidToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(CSRFMiddleware())
	router.PUT("/resource", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodPut, "/resource", nil)
	req.AddCookie(&http.Cookie{Name: CSRFTokenCookieName, Value: "same-token"})
	req.Header.Set(CSRFTokenHeaderName, "same-token")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "same-token", rec.Header().Get(CSRFTokenHeaderName))
}

func TestCSRFMiddlewareRejectsCaseDifferingToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(CSRFMiddleware())
	router.PATCH("/resource", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// CSRF token 为 base64URL 编码，大小写敏感：仅大小写不同的 token 必须按字节不等被拒，
	// 避免strings.EqualFold 的时序与语义双重问题。
	req := httptest.NewRequest(http.MethodPatch, "/resource", nil)
	req.AddCookie(&http.Cookie{Name: CSRFTokenCookieName, Value: "Abc-123_xyz"})
	req.Header.Set(CSRFTokenHeaderName, "abc-123_xyz")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
}

func TestCSRFMiddlewareUsesConfiguredSameSiteNoneSecureCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.CSRF.SameSite = "none"
	config.ConfigData.CSRF.CookieSecure = false
	t.Cleanup(func() {
		config.ConfigData = oldConfig
	})

	router := gin.New()
	router.Use(CSRFMiddleware())
	router.POST("/resource", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodPost, "/resource", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Header().Values("Set-Cookie")[0], "SameSite=None")
	require.Contains(t, rec.Header().Values("Set-Cookie")[0], "Secure")
}
