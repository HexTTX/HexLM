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

	publicapi "hexlm/api/public"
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

	require.True(t, routes[http.MethodGet+" /api/v1/agents/program"], "/agents/program static route must be registered")
	require.True(t, routes[http.MethodPut+" /api/v1/agents/program"], "/agents/program static route must be registered")
	require.True(t, routes[http.MethodGet+" /api/v1/agents/:id"], "/agents/:id param route must be registered")
	for _, route := range []string{
		http.MethodGet + " /api/v1/agents/wholesale",
		http.MethodPost + " /api/v1/agents/wholesale",
		http.MethodGet + " /api/v1/agents/wholesale/buyers",
		http.MethodGet + " /api/v1/agents/wholesale/items",
		http.MethodGet + " /api/v1/agents/wholesale/fetches",
		http.MethodGet + " /api/v1/agents/commissions",
		http.MethodGet + " /api/v1/agents/commissions/queue",
		http.MethodGet + " /api/v1/agents/commissions/summary",
		http.MethodGet + " /api/v1/agents/commissions/payouts",
		http.MethodPost + " /api/v1/agents/commissions/payouts",
		http.MethodGet + " /api/v1/agents/grades",
		http.MethodGet + " /api/v1/agents/grades/:id/periods",
	} {
		require.True(t, routes[route], "wholesale and commission routes must be registered: %s", route)
	}
	// The agent ledger, supply orders and card fetch audits left with the old commerce model, and
	// the status counts with the old list.
	for _, route := range []string{
		http.MethodGet + " /api/v1/agents/stats",
		http.MethodGet + " /api/v1/agents/ledger",
		http.MethodPost + " /api/v1/agents/:id/recharge",
		http.MethodGet + " /api/v1/agents/supply",
		http.MethodGet + " /api/v1/agents/supply/:id",
		http.MethodGet + " /api/v1/agents/audit",
		http.MethodGet + " /api/v1/agents/audit/:id",
	} {
		require.False(t, routes[route], "removed agent route is still registered: %s", route)
	}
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
		http.MethodGet + " /api/v1/market/prices",
		http.MethodPut + " /api/v1/market/tier-features",
		http.MethodGet + " /api/v1/system/merchant-configs",
		http.MethodPost + " /api/v1/system/merchant-configs/:id/test",
		http.MethodPut + " /api/v1/system/pay-refs/:sid",
		http.MethodGet + " /api/v1/market/orders",
		http.MethodPost + " /api/v1/market/orders/:id/mark-paid",
		http.MethodPost + " /api/v1/market/orders/:id/void",
		http.MethodGet + " /api/v1/ledger/sales",
		http.MethodGet + " /api/v1/ledger/revenue",
		http.MethodGet + " /api/v1/market/coupons",
		http.MethodPost + " /api/v1/market/coupons",
		http.MethodPut + " /api/v1/market/coupons/:id",
		http.MethodPost + " /api/v1/market/coupons/:id/pause",
		http.MethodPost + " /api/v1/market/coupons/:id/resume",
		http.MethodDelete + " /api/v1/market/coupons/:id",
		http.MethodGet + " /api/v1/market/sales",
		http.MethodPost + " /api/v1/market/sales",
		http.MethodPut + " /api/v1/market/sales/:id",
		http.MethodPost + " /api/v1/market/sales/:id/end",
		http.MethodDelete + " /api/v1/market/sales/:id",
		http.MethodGet + " /api/v1/ledger/sales/merchants",
		http.MethodGet + " /api/v1/ledger/sales/export",
	} {
		require.True(t, routes[route], "commerce domain route must be registered: %s", route)
	}
	// Products, promotions and payment reconciliation left with the old commerce model, and so did
	// the old order steps; the payment channels gave way to merchant configs.
	for _, route := range []string{
		http.MethodGet + " /api/v1/market/products",
		http.MethodPost + " /api/v1/market/orders/:id/deliver",
		http.MethodPost + " /api/v1/market/orders/:id/refund/reconcile",
		http.MethodGet + " /api/v1/payment/channels/reconciliation-cases",
		http.MethodPost + " /api/v1/payment/channels/reconciliation-cases/resolve",
		http.MethodGet + " /api/v1/payment/channels",
		http.MethodPost + " /api/v1/payment/channels/health-check",
		http.MethodPost + " /api/v1/payment/channels/:id/certs/refresh",
		http.MethodGet + " /api/v1/promotions",
	} {
		require.False(t, routes[route], "removed commerce route is still registered: %s", route)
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
		http.MethodPost + " /api/v1/sessions/:id/disconnect",
		http.MethodGet + " /api/v1/logs/operation",
		http.MethodGet + " /api/v1/logs/script-errors",
	} {
		require.True(t, routes[route], "operations domain route must be registered: %s", route)
	}
	for _, route := range []string{
		http.MethodGet + " /api/v1/dashboard/finance-stats",
		http.MethodGet + " /api/v1/dashboard/finance-trends",
		http.MethodPost + " /api/v1/agents/supply/:id/process",
		http.MethodGet + " /api/v1/sales",
		http.MethodGet + " /api/v1/sales/stats",
	} {
		require.False(t, routes[route], "removed operations route is still registered: %s", route)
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

// Merchant configs are console-only: the public router answers none of them, and the old channel
// discovery left with the store.
func TestMerchantConfigRoutesStayAdminOnly(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	adminRouter := gin.New()
	registerAdminRoutes(adminRouter)
	adminRoutes := registeredRouteSet(adminRouter)

	require.False(t, adminRoutes[http.MethodGet+" /api/v1/payment/channels/available"], "public channel discovery must not move under admin routing")
	require.True(t, adminRoutes[http.MethodGet+" /api/v1/system/merchant-configs"], "merchant configs live in the console")

	publicRouter := gin.New()
	publicapi.RegisterRoutes(publicRouter)
	publicRoutes := registeredRouteSet(publicRouter)
	require.False(t, publicRoutes[http.MethodGet+" /api/shop/payment/channels/available"], "the old store's channel discovery is gone")
	require.False(t, publicRoutes[http.MethodGet+" /api/v1/system/merchant-configs"], "merchant configs are never public")
}
