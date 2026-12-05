/******************************************************************************
 *  File: internal/middleware/mcp_auth.go
 *  Description: HTTP middleware for authentication, exposing MCPAuthMiddleware, MCPPrincipalFromContext
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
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
	"errors"
	"net/http"
	"strings"
	"time"

	"hexlm/database/core"
	"hexlm/internal/mcp"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const mcpPrincipalContextKey = "mcp_principal"

// MCPAuthMiddleware accepts only HexLM MCP bearer tokens. It rechecks the
// credential and account state against the database for every request.
// When no explicit non-nil database is provided, core.ActiveDB() is resolved per
// request so routes registered before web installation work immediately after setup.
func MCPAuthMiddleware(db ...*gorm.DB) gin.HandlerFunc {
	var pinnedService *services.MCPAuthenticationService
	if len(db) > 0 && db[0] != nil {
		pinnedService = services.NewMCPAuthenticationService(db[0])
	}

	return func(c *gin.Context) {
		secret, ok := mcpBearerSecret(c.Request.Header.Values("Authorization"))
		if !ok {
			writeMCPUnauthorized(c)
			return
		}

		authenticationService := pinnedService
		if authenticationService == nil {
			authenticationService = services.NewMCPAuthenticationService(core.ActiveDB())
		}
		token, subject, err := authenticationService.AuthenticateContext(c.Request.Context(), secret, time.Now())
		if err != nil {
			if errors.Is(err, services.ErrMCPTokenInvalidSecret) || errors.Is(err, services.ErrMCPTokenInactive) {
				writeMCPUnauthorized(c)
				return
			}
			if errors.Is(err, services.ErrMCPAccountNotEligible) {
				c.JSON(http.StatusForbidden, gin.H{"error": "当前账户无权使用 MCP"})
				c.Abort()
				return
			}
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "MCP 服务暂不可用"})
			c.Abort()
			return
		}

		principal := mcp.Principal{
			TokenID:          token.TokenID,
			TokenPrefix:      token.Prefix,
			OwnerType:        subject.OwnerType,
			UserID:           subject.UserID,
			Username:         subject.Username,
			Role:             subject.Role,
			PermissionLevel:  token.PermissionLevel,
			AgentID:          subject.AgentID,
			AgentOwnerUserID: subject.AgentOwnerUserID,
			AuthorizedAppIDs: subject.AuthorizedAppIDs,
		}
		c.Set(mcpPrincipalContextKey, principal)
		requestContext := mcp.WithPrincipal(c.Request.Context(), principal)
		requestContext = mcp.WithClientIP(requestContext, c.ClientIP())
		requestContext = mcp.WithClientUserAgent(requestContext, c.GetHeader("User-Agent"))
		c.Request = c.Request.WithContext(requestContext)
		c.Next()
	}
}

// MCPPrincipalFromContext returns the MCP identity established by
// MCPAuthMiddleware for Gin handlers that need it.
func MCPPrincipalFromContext(c *gin.Context) (mcp.Principal, bool) {
	principal, ok := c.Get(mcpPrincipalContextKey)
	value, isPrincipal := principal.(mcp.Principal)
	return value, ok && isPrincipal
}

func mcpBearerSecret(authorizationValues []string) (string, bool) {
	if len(authorizationValues) != 1 {
		return "", false
	}

	scheme, secret, found := strings.Cut(authorizationValues[0], " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || secret == "" || secret != strings.TrimSpace(secret) {
		return "", false
	}
	if !strings.HasPrefix(secret, services.MCPTokenSecretPrefix) {
		return "", false
	}
	return secret, true
}

func writeMCPUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	c.JSON(http.StatusUnauthorized, gin.H{"error": "MCP Token 无效或已失效"})
	c.Abort()
}
