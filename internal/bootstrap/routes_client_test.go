/******************************************************************************
 *  File: internal/bootstrap/routes_client_test.go
 *  Description: Unit tests for routes_client module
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

package bootstrap

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClientCaptchaRoutesAreRegistered(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerInstallAndAuthRoutes(router)
	registerClientRoutes(router)

	routes := registeredRouteSet(router)
	require.True(t, routes[http.MethodGet+" /auth/captcha-config"], "网页登录验证码配置路由应保持注册")
	require.True(t, routes[http.MethodGet+" /auth/captcha"], "网页登录验证码图片路由应保持注册")
	require.True(t, routes[http.MethodGet+" /client/captcha-config"], "客户端验证码配置路由应已注册")
	require.True(t, routes[http.MethodGet+" /client/captcha"], "客户端验证码图片路由应已注册")
}

func TestClientAccessDecisionRouteIsRegistered(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerClientRoutes(router)

	routes := registeredRouteSet(router)
	require.True(t, routes[http.MethodPost+" /client/access/decision"], "客户端授权决策路由应已注册")
}

func registeredRouteSet(router *gin.Engine) map[string]bool {
	routes := make(map[string]bool)
	for _, route := range router.Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	return routes
}
