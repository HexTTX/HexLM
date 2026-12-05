/******************************************************************************
 *  File: internal/middleware/csrf_test.go
 *  Description: Unit tests for csrf module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func failCSRFTokenGeneration(t *testing.T) {
	t.Helper()
	oldGenerator := csrfTokenGenerator
	csrfTokenGenerator = func() (string, error) { return "", errors.New("random source unavailable") }
	t.Cleanup(func() { csrfTokenGenerator = oldGenerator })
}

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
	require.Equal(t, body["csrf_token"], rec.Header().Get(CSRFTokenHeaderName))
	require.Len(t, rec.Header().Values("Set-Cookie"), 1)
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
	require.Equal(t, "server-token", body["csrf_token"])
	require.Equal(t, "server-token", rec.Header().Get(CSRFTokenHeaderName))
	require.Empty(t, rec.Header().Values("Set-Cookie"))
}

func TestCSRFMiddlewareKeepsExistingTokenWhenRequestOmitsIt(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(CSRFMiddleware())
	router.POST("/resource", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	req := httptest.NewRequest(http.MethodPost, "/resource", nil)
	req.AddCookie(&http.Cookie{Name: CSRFTokenCookieName, Value: "stable-token"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "stable-token", rec.Header().Get(CSRFTokenHeaderName))
	require.Empty(t, rec.Header().Values("Set-Cookie"))
}

func TestCSRFMiddlewareReturnsServerErrorWhenInitialTokenGenerationFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	failCSRFTokenGeneration(t)

	router := gin.New()
	router.Use(CSRFMiddleware())
	router.POST("/resource", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/resource", nil))

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Empty(t, rec.Header().Values("Set-Cookie"))
}

func TestCSRFTokenPairReturnsGenerationError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	failCSRFTokenGeneration(t)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/auth/csrf-token", nil)

	pair, err := CSRFTokenPair(c)
	require.Error(t, err)
	require.Nil(t, pair)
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

func TestCSRFMiddlewareAllowsExplicitPublicPostRoutesWithoutToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	routes := []struct {
		name    string
		method  string
		path    string
		pattern string
	}{
		{name: "login", method: http.MethodPost, path: "/auth/login", pattern: "/auth/login"},
		{name: "register", method: http.MethodPost, path: "/auth/register", pattern: "/auth/register"},
		{name: "install setup", method: http.MethodPost, path: "/api/install/setup", pattern: "/api/install/setup"},
		{name: "MCP POST", method: http.MethodPost, path: "/mcp", pattern: "/mcp"},
		{name: "MCP DELETE", method: http.MethodDelete, path: "/mcp", pattern: "/mcp"},
		{name: "terminal", method: http.MethodPost, path: "/term", pattern: "/term"},
		{name: "SDK transfer upload", method: http.MethodPut, path: "/api/xfer/tok_abc123", pattern: "/api/xfer/:token"},
		{name: "payment callback", method: http.MethodPost, path: "/pay/notify/mc-Wech-at01", pattern: "/pay/notify/:merchant_config_id"},
		{name: "store quote", method: http.MethodPost, path: "/api/store/stOwner7xKp2mQ9wRt/quote", pattern: "/api/store/:storeId/quote"},
		{name: "store order", method: http.MethodPost, path: "/api/store/stOwner7xKp2mQ9wRt/orders", pattern: "/api/store/:storeId/orders"},
		{name: "store payment", method: http.MethodPost, path: "/api/order/puAbCdEfGh23456789/pay", pattern: "/api/order/:purchaseId/pay"},
		{name: "store refund", method: http.MethodPost, path: "/api/order/puAbCdEfGh23456789/refund", pattern: "/api/order/:purchaseId/refund"},
	}

	for _, route := range routes {
		route := route
		t.Run(route.name, func(t *testing.T) {
			router := gin.New()
			router.Use(CSRFMiddleware())
			handlerCalled := false
			router.Handle(route.method, route.pattern, func(c *gin.Context) {
				handlerCalled = true
				require.Equal(t, route.pattern, c.FullPath())
				c.Status(http.StatusNoContent)
			})

			req := httptest.NewRequest(route.method, route.path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			require.Equal(t, http.StatusNoContent, rec.Code)
			require.True(t, handlerCalled)
		})
	}
}

func TestCSRFMiddlewareDoesNotBroadenPublicPostExemption(t *testing.T) {
	gin.SetMode(gin.TestMode)

	routes := []struct {
		name    string
		method  string
		path    string
		pattern string
	}{
		{name: "admin write", method: http.MethodPost, path: "/api/v1/apps", pattern: "/api/v1/apps"},
		// The old shop and payment callbacks are gone; a route reusing their paths gets no exemption.
		{name: "former shop order", method: http.MethodPost, path: "/api/shop/orders", pattern: "/api/shop/orders"},
		{name: "former payment callback", method: http.MethodPost, path: "/payment/callback/alipay", pattern: "/payment/callback/alipay"},
		{name: "shop sibling", method: http.MethodPost, path: "/api/shop/orders-extra", pattern: "/api/shop/orders-extra"},
		{name: "shop extra segment", method: http.MethodPost, path: "/api/shop/orders/ORD-123/access/extra", pattern: "/api/shop/orders/:order_no/access/extra"},
		{name: "shop order detail write", method: http.MethodPost, path: "/api/shop/orders/ORD-123", pattern: "/api/shop/orders/:order_no"},
		{name: "shop order wrong method", method: http.MethodPut, path: "/api/shop/orders", pattern: "/api/shop/orders"},
		{name: "callback sibling", method: http.MethodPost, path: "/payment/callback/alipay-extra", pattern: "/payment/callback/alipay-extra"},
		{name: "callback wrong method", method: http.MethodPut, path: "/payment/callback/alipay/channel-a", pattern: "/payment/callback/alipay/:channel_code"},
		{name: "pay notify sibling", method: http.MethodPost, path: "/pay/notify-extra/mc-Wech-at01", pattern: "/pay/notify-extra/:merchant_config_id"},
		{name: "pay notify wrong method", method: http.MethodPut, path: "/pay/notify/mc-Wech-at01", pattern: "/pay/notify/:merchant_config_id"},
		{name: "store sibling", method: http.MethodPost, path: "/api/store/stOwner7xKp2mQ9wRt/orders-extra", pattern: "/api/store/:storeId/orders-extra"},
		{name: "store order wrong method", method: http.MethodPut, path: "/api/store/stOwner7xKp2mQ9wRt/orders", pattern: "/api/store/:storeId/orders"},
		{name: "order payment wrong method", method: http.MethodPut, path: "/api/order/puAbCdEfGh23456789/pay", pattern: "/api/order/:purchaseId/pay"},
		{name: "SDK transfer wrong method", method: http.MethodPost, path: "/api/xfer/tok_abc123", pattern: "/api/xfer/:token"},
		{name: "MCP wrong method", method: http.MethodPut, path: "/mcp", pattern: "/mcp"},
		{name: "install setup wrong method", method: http.MethodPut, path: "/api/install/setup", pattern: "/api/install/setup"},
	}

	for _, route := range routes {
		route := route
		t.Run(route.name, func(t *testing.T) {
			router := gin.New()
			router.Use(CSRFMiddleware())
			handlerCalled := false
			handler := func(c *gin.Context) {
				handlerCalled = true
				t.Fatalf("protected route reached handler")
			}
			router.Handle(route.method, route.pattern, handler)

			req := httptest.NewRequest(route.method, route.path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			require.Equal(t, http.StatusForbidden, rec.Code)
			require.False(t, handlerCalled)
		})
	}
}
