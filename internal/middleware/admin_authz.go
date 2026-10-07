/******************************************************************************
 *  File: internal/middleware/admin_authz.go
 *  Description: Admin route permission mapping and authorization middleware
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
	"strings"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// AdminRoutePermission resolves the permission required by an Admin route.
// Route patterns are intentionally resolved from the registered Gin pattern;
// an unrecognized pattern is denied instead of inheriting a parent permission.
func AdminRoutePermission(method, path string) (string, bool) {
	method = strings.ToUpper(strings.TrimSpace(method))
	path = strings.TrimSpace(path)
	if !strings.HasPrefix(path, "/api/v1/") {
		return "", false
	}

	if path == "/api/v1/openapi.yaml" || routeUnderPrefix(path, "/api/v1/docs") {
		return "admin:docs:read", method == http.MethodGet
	}
	// Internal diagnostics get a separate permission boundary from business data.
	if path == "/api/v1/system/debug" || path == "/api/v1/system/debug-mode" {
		return "system:diagnostic", method == http.MethodGet
	}

	segments := []struct {
		prefix string
		read   string
		write  string
	}{
		{"/api/v1/apps", models.PermissionAppView, models.PermissionAppUpdate},
		{"/api/v1/lines", models.PermissionAppView, models.PermissionAppUpdate},
		{"/api/v1/dashboard", "dashboard:view", "dashboard:update"},
		{"/api/v1/license/users", models.PermissionUserView, models.PermissionUserUpdate},
	{"/api/v1/license/appeals", models.PermissionUserView, models.PermissionUserUpdate},
		{"/api/v1/license/cards", models.PermissionCardView, models.PermissionCardUpdate},
		{"/api/v1/license/enterprises", models.PermissionEnterpriseView, models.PermissionEnterpriseUpdate},
		{"/api/v1/market/prices", "pricing:view", "pricing:update"},
		{"/api/v1/market/coupons", "pricing:view", "pricing:update"},
		{"/api/v1/market/sales", "pricing:view", "pricing:update"},
		{"/api/v1/market/tier-features", "pricing:view", "pricing:update"},
		// Refunds move money back to buyers: WriteRefund, apart from the ledger read.
		{"/api/v1/market/refunds", "refund:view", "refund:write"},
		// Orders read with the ledger; making and voiding a console order is pricing work, while
		// booking its offline payment is MarkPaid, which accountants hold too.
		{"/api/v1/market/orders/:id/mark-paid", "ledger:read", "order:mark-paid"},
		{"/api/v1/market/orders/items", "pricing:view", "pricing:update"},
		{"/api/v1/market/orders/buyers", "pricing:view", "pricing:update"},
		{"/api/v1/market/orders", "ledger:read", "pricing:update"},
		// ReadLedger covers resolving a payment case too: the conclusion moves no money.
		{"/api/v1/ledger", "ledger:read", "ledger:read"},
		// Wholesale orders read with the ledger and are opened as pricing work, like console orders;
		// the buyers and items an order can take are read as prices.
		{"/api/v1/agents/wholesale/buyers", "pricing:view", "pricing:update"},
		{"/api/v1/agents/wholesale/items", "pricing:view", "pricing:update"},
		{"/api/v1/agents/wholesale", "ledger:read", "pricing:update"},
		// Commissions read with the ledger; marking a payout paid is PayoutMark, which moves no money.
		{"/api/v1/agents/commissions", "ledger:read", "payout:mark"},
		// The agent program is pricing work; the agents themselves are account work.
		{"/api/v1/agents/program", models.PermissionAgentView, "pricing:update"},
		{"/api/v1/agents", models.PermissionAgentView, models.PermissionAgentUpdate},
		{"/api/v1/sessions", "session:view", "session:update"},
		{"/api/v1/logs", models.PermissionAuditView, models.PermissionAuditView},
		{"/api/v1/cloud/functions", "cloud:function:view", "cloud:function:update"},
		{"/api/v1/cloud/vars", "cloud:var:view", "cloud:var:update"},
		{"/api/v1/cloud/links", "cloud:link:view", "cloud:link:update"},
		{"/api/v1/cloud/telemetry", "cloud:telemetry:view", "cloud:telemetry:view"},
		{"/api/v1/cloud/pushes", "cloud:push:view", "cloud:push:update"},
		{"/api/v1/cloud/scene-texts", "cloud:push:view", "cloud:push:update"},
		{"/api/v1/cloud/storage", "cloud:storage:view", "cloud:storage:update"},
		// Merchant configs sit under /system with the other owner credentials but keep the payment permissions.
		{"/api/v1/system/merchant-configs", "payment:view", "payment:update"},
		{"/api/v1/system/pay-refs", "payment:view", "payment:update"},
		{"/api/v1/system", models.PermissionSystemView, models.PermissionSystemUpdate},
		// An account's own alert channels are system work: only the owner holds it for now.
		{"/api/v1/me/alert-channels", models.PermissionSystemView, models.PermissionSystemUpdate},
		{"/api/v1/me/alert-deliveries", models.PermissionSystemView, models.PermissionSystemUpdate},
	}
	for _, segment := range segments {
		if !routeUnderPrefix(path, segment.prefix) {
			continue
		}
		if method == http.MethodGet {
			return segment.read, true
		}
		switch method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			return segment.write, true
		default:
			return "", false
		}
	}
	return "", false
}

func routeUnderPrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// AdminAuthorizationMiddleware enforces the permission decision after AdminAuthMiddleware.
func AdminAuthorizationMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		permission, mapped := AdminRoutePermission(c.Request.Method, c.FullPath())
		if !mapped {
			kit.Logger.Warn("admin authorization denied: route is not mapped",
				zap.String("method", c.Request.Method), zap.String("path", c.FullPath()))
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此接口"})
			c.Abort()
			return
		}

		role := c.GetString("role")
		if !adminRoleHasPermission(role, permission) {
			kit.Logger.Warn("admin authorization denied",
				zap.String("user_id", c.GetString("user_id")),
				zap.String("role", role),
				zap.String("permission", permission),
				zap.String("method", c.Request.Method),
				zap.String("path", c.FullPath()))
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此接口"})
			c.Abort()
			return
		}
		c.Next()
	}
}

func adminRoleHasPermission(role, permission string) bool {
	if role == models.UserRoleSuperAdmin {
		return true
	}
	for _, granted := range models.RolePermissions[role] {
		if granted == permission {
			return true
		}
	}
	// Existing admin accounts predate the fine-grained permission registry.
	// Keep their established access while still denying unknown route mappings.
	return role == models.UserRoleAdmin
}
