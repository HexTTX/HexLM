/******************************************************************************
 *  File: internal/bootstrap/routes_admin_test.go
 *  Description: Unit tests for routes_admin module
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

	"hexlm/api"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAdminAgentRoutesCoexistStaticAndParam(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerAdminRoutes(router)

	routes := registeredRouteSet(router)

	require.True(t, routes[http.MethodGet+" /api/v1/agents/ledger"], "/agents/ledger static route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/agents/stats"], "/agents/stats static route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/agents/:id"], "/agents/:id param route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/agents/supply"], "/agents/supply static route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/agents/supply/:id"], "/agents/supply/:id param route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/agents/audit"], "/agents/audit static route must be registered")
	require.False(t, routes[http.MethodGet+" /api/v1/agents/audit/:id"], "per-card audit records are gone")
}

func TestAdminRoutesHavePermissionMappings(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerAdminRoutes(router)
	for _, route := range router.Routes() {
		if len(route.Path) < len("/api/v1/") || route.Path[:len("/api/v1/")] != "/api/v1/" {
			continue
		}
		_, ok := middleware.AdminRoutePermission(route.Method, route.Path)
		require.True(t, ok, "Admin route has no permission mapping: %s %s", route.Method, route.Path)
	}
}

func TestAdminApplicationRoutesAreRegistered(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerAdminRoutes(router)
	routes := registeredRouteSet(router)

	for _, route := range []string{
		http.MethodGet + " /api/v1/apps",
		http.MethodPost + " /api/v1/apps",
		http.MethodGet + " /api/v1/apps/:id",
		http.MethodGet + " /api/v1/apps/:id/versions",
		http.MethodPost + " /api/v1/apps/:id/versions",
		http.MethodPost + " /api/v1/apps/versions/:id/revoke",
		http.MethodDelete + " /api/v1/apps/versions/:id",
		http.MethodGet + " /api/v1/lines/:sid",
		http.MethodPatch + " /api/v1/lines/:sid",
		http.MethodGet + " /api/v1/license/users",
		http.MethodPost + " /api/v1/license/users",
		http.MethodGet + " /api/v1/license/users/:id",
		http.MethodGet + " /api/v1/license/users/:id/export",
		http.MethodPost + " /api/v1/license/users/:id/reset-password",
		http.MethodPost + " /api/v1/license/users/:id/hold",
		http.MethodDelete + " /api/v1/license/users/:id",
		http.MethodGet + " /api/v1/license/cards",
		http.MethodGet + " /api/v1/license/cards/allowance",
		http.MethodPost + " /api/v1/license/cards/trial",
		http.MethodPost + " /api/v1/license/cards/lookup",
		http.MethodPost + " /api/v1/license/cards/revoke-code",
		http.MethodGet + " /api/v1/license/cards/:id/cards",
		http.MethodPost + " /api/v1/license/cards/:id/revoke",
		http.MethodPost + " /api/v1/license/cards/:id/cards/:card_id/revoke",
	} {
		require.True(t, routes[route], "application domain route must be registered: %s", route)
	}
}

func TestAdminCommerceRoutesAreRegistered(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerAdminRoutes(router)
	routes := registeredRouteSet(router)

	for _, route := range []string{
		http.MethodGet + " /api/v1/market/products",
		http.MethodPost + " /api/v1/market/orders/:id/deliver",
		http.MethodPost + " /api/v1/market/orders/:id/refund/reconcile",
		http.MethodGet + " /api/v1/payment/channels",
		http.MethodPost + " /api/v1/payment/channels/health-check",
		http.MethodPost + " /api/v1/payment/channels/reconciliation-cases/resolve",
		http.MethodGet + " /api/v1/promotions",
	} {
		require.True(t, routes[route], "commerce domain route must be registered: %s", route)
	}
}

func TestAdminOperationsRoutesAreRegistered(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerAdminRoutes(router)
	routes := registeredRouteSet(router)

	for _, route := range []string{
		http.MethodGet + " /api/v1/dashboard/stats",
		http.MethodGet + " /api/v1/agents",
		http.MethodPost + " /api/v1/agents/supply/:id/process",
		http.MethodPost + " /api/v1/announcements/:id/publish",
		http.MethodPost + " /api/v1/sessions/:id/disconnect",
		http.MethodGet + " /api/v1/logs/operation",
		http.MethodGet + " /api/v1/logs/script-errors",
		http.MethodGet + " /api/v1/sales/stats",
	} {
		require.True(t, routes[route], "operations domain route must be registered: %s", route)
	}
}

func TestAdminSystemAccountRouteRegistered(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerAdminRoutes(router)

	routes := registeredRouteSet(router)
	require.True(t, routes[http.MethodGet+" /api/v1/system/accounts"], "/system/accounts route must be registered")
	require.True(t, routes[http.MethodPost+" /api/v1/system/accounts"], "/system/accounts create route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/system/accounts/:id/mcp-tokens"], "/system/accounts/:id/mcp-tokens list route must be registered")
	require.True(t, routes[http.MethodPost+" /api/v1/system/accounts/:id/mcp-tokens"], "/system/accounts/:id/mcp-tokens create route must be registered")
	require.True(t, routes[http.MethodDelete+" /api/v1/system/accounts/:id/mcp-tokens/:token_id"], "/system/accounts/:id/mcp-tokens/:token_id revoke route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/system/accounts/:id"], "/system/accounts/:id detail route must be registered")
	require.True(t, routes[http.MethodPut+" /api/v1/system/accounts/:id"], "/system/accounts/:id update route must be registered")
	require.True(t, routes[http.MethodDelete+" /api/v1/system/accounts/:id"], "/system/accounts/:id delete route must be registered")
	require.True(t, routes[http.MethodPost+" /api/v1/system/accounts/:id/reset-password"], "/system/accounts/:id/reset-password route must be registered")
	require.True(t, routes[http.MethodPost+" /api/v1/system/accounts/:id/force-password-change"], "/system/accounts/:id/force-password-change route must be registered")
	require.True(t, routes[http.MethodPost+" /api/v1/system/accounts/:id/unlock"], "/system/accounts/:id/unlock route must be registered")
	require.True(t, routes[http.MethodPost+" /api/v1/system/accounts/:id/send-verification-email"], "/system/accounts/:id/send-verification-email route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/system/accounts/:id/sessions"], "/system/accounts/:id/sessions route must be registered")
	require.True(t, routes[http.MethodPost+" /api/v1/system/accounts/:id/sessions/revoke"], "/system/accounts/:id/sessions/revoke route must be registered")
	require.True(t, routes[http.MethodPost+" /api/v1/system/accounts/:id/sessions/:session_id/revoke"], "/system/accounts/:id/sessions/:session_id/revoke route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/system/accounts/:id/audit"], "/system/accounts/:id/audit route must be registered")
}

func TestPaymentChannelHealthRoutesKeepReadPublicAndMutationAdminOnly(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	adminRouter := gin.New()
	registerAdminRoutes(adminRouter)
	adminRoutes := registeredRouteSet(adminRouter)

	require.False(t, adminRoutes[http.MethodGet+" /api/v1/payment/channels/available"], "public channel discovery must not require admin routing")
	require.True(t, adminRoutes[http.MethodPost+" /api/v1/payment/channels/health-check"], "health refresh must remain an admin mutation")

	publicRouter := gin.New()
	api.RegisterShopRoutes(publicRouter)
	publicRoutes := registeredRouteSet(publicRouter)
	require.True(t, publicRoutes[http.MethodGet+" /api/shop/payment/channels/available"], "sales channel discovery must be public")
}
