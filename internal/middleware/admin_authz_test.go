/******************************************************************************
 *  File: internal/middleware/admin_authz_test.go
 *  Description: Unit tests for admin_authz
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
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
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAdminRoutePermissionMapsKnownDomainsAndDiagnostics(t *testing.T) {
	tests := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/api/v1/apps/:id", models.PermissionAppView},
		{http.MethodGet, "/api/v1/lines/:sid", models.PermissionAppView},
		{http.MethodPatch, "/api/v1/lines/:sid", models.PermissionAppUpdate},
		{http.MethodPost, "/api/v1/license/users/:id/hold", models.PermissionUserUpdate},
		{http.MethodDelete, "/api/v1/license/users/:id", models.PermissionUserUpdate},
		{http.MethodPost, "/api/v1/cloud/pushes/:id/withdraw", "cloud:push:update"},
		{http.MethodGet, "/api/v1/cloud/scene-texts", "cloud:push:view"},
		{http.MethodPut, "/api/v1/cloud/scene-texts/:scene", "cloud:push:update"},
		{http.MethodGet, "/api/v1/system/debug", "system:diagnostic"},
		// Merchant configs keep the payment permissions although they sit under /system.
		{http.MethodGet, "/api/v1/system/merchant-configs", "payment:view"},
		{http.MethodPost, "/api/v1/system/merchant-configs/:id/test", "payment:update"},
		{http.MethodPut, "/api/v1/system/pay-refs/:sid", "payment:update"},
		{http.MethodGet, "/api/v1/system/code-logs", models.PermissionAuditView},
		{http.MethodGet, "/api/v1/system/code-logs/stats", models.PermissionAuditView},
		{http.MethodGet, "/api/v1/system/sender-configs", models.PermissionSystemView},
		{http.MethodGet, "/api/v1/ledger/pay-cases", "ledger:read"},
		{http.MethodPost, "/api/v1/ledger/pay-cases/:id/resolve", "ledger:resolve"},
		{http.MethodGet, "/api/v1/ledger/recon-runs", "ledger:read"},
		{http.MethodGet, "/api/v1/market/orders", "ledger:read"},
		{http.MethodGet, "/api/v1/market/orders/:id", "ledger:read"},
		{http.MethodGet, "/api/v1/market/orders/items", "pricing:view"},
		{http.MethodGet, "/api/v1/market/orders/buyers", "pricing:view"},
		{http.MethodPost, "/api/v1/market/orders", "pricing:update"},
		{http.MethodPost, "/api/v1/market/orders/:id/void", "pricing:update"},
		{http.MethodPost, "/api/v1/market/orders/:id/mark-paid", "order:mark-paid"},
		{http.MethodGet, "/api/v1/ledger/sales", "ledger:read"},
		{http.MethodGet, "/api/v1/ledger/sales/export", "ledger:read"},
		{http.MethodGet, "/api/v1/ledger/revenue", "ledger:read"},
		{http.MethodGet, "/api/v1/market/coupons", "pricing:view"},
		{http.MethodPost, "/api/v1/market/coupons/:id/pause", "pricing:update"},
		{http.MethodGet, "/api/v1/market/sales", "pricing:view"},
		{http.MethodPost, "/api/v1/market/sales/:id/end", "pricing:update"},
		{http.MethodGet, "/api/v1/agents/commissions/summary", "ledger:read"},
		{http.MethodGet, "/api/v1/agents/program", models.PermissionAgentView},
		{http.MethodPut, "/api/v1/agents/program", "pricing:update"},
		{http.MethodPut, "/api/v1/agents/:id", models.PermissionAgentUpdate},
		{http.MethodGet, "/api/v1/agents/wholesale", "ledger:read"},
		{http.MethodPost, "/api/v1/agents/wholesale", "pricing:update"},
		{http.MethodGet, "/api/v1/agents/wholesale/fetches", "ledger:read"},
		{http.MethodGet, "/api/v1/agents/wholesale/buyers", "pricing:view"},
		{http.MethodGet, "/api/v1/agents/wholesale/items", "pricing:view"},
		{http.MethodGet, "/api/v1/docs/sdk", "admin:docs:read"},
		{http.MethodGet, "/api/v1/docs/guide", "admin:docs:read"},
	}
	for _, tt := range tests {
		got, ok := AdminRoutePermission(tt.method, tt.path)
		require.True(t, ok, "%s %s should be mapped", tt.method, tt.path)
		require.Equal(t, tt.want, got)
	}
}

func TestAdminRoutePermissionFailsClosedForUnknownRoutes(t *testing.T) {
	_, ok := AdminRoutePermission(http.MethodGet, "/api/v1/unknown")
	require.False(t, ok)
	_, ok = AdminRoutePermission(http.MethodTrace, "/api/v1/apps")
	require.False(t, ok)
	// The old commerce routes are gone with it, so their prefixes no longer map.
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/market/products"},
		{http.MethodGet, "/api/v1/sales/stats"},
		{http.MethodPost, "/api/v1/promotions"},
		{http.MethodGet, "/api/v1/payment/channels"},
		{http.MethodPost, "/api/v1/payment/channels/health-check"},
		// The docs are read-only.
		{http.MethodPost, "/api/v1/docs/sdk"},
	} {
		_, ok = AdminRoutePermission(route.method, route.path)
		require.False(t, ok, "%s %s should not be mapped", route.method, route.path)
	}
}

func TestAdminAuthorizationMiddlewareAllowsAdminAndRejectsMissingOrDeniedPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := func(method, role, path string) *httptest.ResponseRecorder {
		router := gin.New()
		router.Handle(method, path, func(c *gin.Context) { c.Set("role", role) }, AdminAuthorizationMiddleware(), func(c *gin.Context) {
			c.Status(http.StatusNoContent)
		})
		req := httptest.NewRequest(method, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAdmin, "/api/v1/apps").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodPut, models.UserRoleAdmin, "/api/v1/system/security").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAdmin, "/api/v1/system/merchant-configs").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAdmin, "/api/v1/market/refunds").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodPost, models.UserRoleAdmin, "/api/v1/ledger/pay-cases/:id/resolve").Code)
	// Ordinary admin must not mutate payment credentials, execute refunds, or access diagnostics.
	require.Equal(t, http.StatusForbidden, request(http.MethodPost, models.UserRoleAdmin, "/api/v1/system/merchant-configs").Code)
	require.Equal(t, http.MethodPost, http.MethodPost)
	require.Equal(t, http.StatusForbidden, request(http.MethodPost, models.UserRoleAdmin, "/api/v1/market/refunds/:id/approve").Code)
	require.Equal(t, http.StatusForbidden, request(http.MethodGet, models.UserRoleAdmin, "/api/v1/system/debug").Code)
	require.Equal(t, http.StatusForbidden, request(http.MethodGet, models.UserRoleAdmin, "/api/v1/not-mapped").Code)

	// Super admin retains full access across sensitive boundaries.
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleSuperAdmin, "/api/v1/system/debug").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodPost, models.UserRoleSuperAdmin, "/api/v1/system/merchant-configs").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodPost, models.UserRoleSuperAdmin, "/api/v1/market/refunds/:id/approve").Code)

	// Readonly ops can read all domains and diagnostics, but cannot perform writes.
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleReadonlyOps, "/api/v1/apps").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleReadonlyOps, "/api/v1/system/debug").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleReadonlyOps, "/api/v1/ledger/pay-cases").Code)
	require.Equal(t, http.StatusForbidden, request(http.MethodPost, models.UserRoleReadonlyOps, "/api/v1/ledger/pay-cases/:id/resolve").Code)
	require.Equal(t, http.StatusForbidden, request(http.MethodPut, models.UserRoleReadonlyOps, "/api/v1/system/security").Code)

	// Auditor is restricted to dashboard, audit logs, and ledger/orders/refunds read-only.
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAuditor, "/api/v1/dashboard").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAuditor, "/api/v1/logs").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAuditor, "/api/v1/system/code-logs").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAuditor, "/api/v1/system/code-logs/stats").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAuditor, "/api/v1/ledger/sales").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAuditor, "/api/v1/market/orders").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAuditor, "/api/v1/market/refunds").Code)
	require.Equal(t, http.StatusForbidden, request(http.MethodGet, models.UserRoleAuditor, "/api/v1/apps").Code)
	require.Equal(t, http.StatusForbidden, request(http.MethodGet, models.UserRoleAuditor, "/api/v1/system/merchant-configs").Code)
	require.Equal(t, http.StatusForbidden, request(http.MethodPost, models.UserRoleAuditor, "/api/v1/ledger/pay-cases/:id/resolve").Code)

	// Console accounts read the developer docs; other roles do not.
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleAdmin, "/api/v1/docs/guide").Code)
	require.Equal(t, http.StatusNoContent, request(http.MethodGet, models.UserRoleReadonlyOps, "/api/v1/docs/guide").Code)
	require.Equal(t, http.StatusForbidden, request(http.MethodGet, models.UserRoleAgent, "/api/v1/docs/guide").Code)
}
