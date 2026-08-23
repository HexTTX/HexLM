/******************************************************************************
 *  File: internal/mcp/principal.go
 *  Description: MCP tools for principal, providing principalContextKey and related types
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

// Package mcp contains HexLM-specific MCP transport identities.
package mcp

import (
	"context"
	"strings"

	"hexlm/database/models"
)

type principalContextKey struct{}
type clientIPContextKey struct{}
type clientUserAgentContextKey struct{}

// Principal is the authenticated identity attached to one MCP HTTP request.
// It only contains safe token metadata and never the bearer secret or hash.
type Principal struct {
	TokenID          string
	TokenPrefix      string
	OwnerType        string
	UserID           string
	Username         string
	Role             string
	PermissionLevel  string
	AgentID          string
	AgentOwnerUserID string
	AuthorizedAppIDs []string
}

// WithPrincipal attaches an authenticated MCP identity to a request context.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	principal.AuthorizedAppIDs = append([]string(nil), principal.AuthorizedAppIDs...)
	return context.WithValue(ctx, principalContextKey{}, principal)
}

// PrincipalFromContext returns the authenticated MCP identity, when present.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	if ok {
		principal.AuthorizedAppIDs = append([]string(nil), principal.AuthorizedAppIDs...)
	}
	return principal, ok
}

// AgentScope is server-derived ownership data for agent MCP handlers. It
// deliberately has no caller-provided agent identity or application list.
type AgentScope struct {
	AgentID          string
	AgentOwnerUserID string
	AuthorizedAppIDs []string
}

// AgentScopeFromPrincipal returns the immutable scope attached during MCP
// authentication. Administrators do not receive an agent scope.
func AgentScopeFromPrincipal(principal Principal) (AgentScope, bool) {
	agentID := strings.TrimSpace(principal.AgentID)
	ownerUserID := strings.TrimSpace(principal.AgentOwnerUserID)
	if principal.OwnerType != models.MCPTokenOwnerTypeAgent ||
		principal.Role != models.UserRoleAgent ||
		agentID == "" ||
		ownerUserID == "" {
		return AgentScope{}, false
	}
	authorizedAppIDs := make([]string, 0, len(principal.AuthorizedAppIDs))
	for _, appID := range principal.AuthorizedAppIDs {
		if appID = strings.TrimSpace(appID); appID != "" {
			authorizedAppIDs = append(authorizedAppIDs, appID)
		}
	}
	return AgentScope{
		AgentID:          agentID,
		AgentOwnerUserID: ownerUserID,
		AuthorizedAppIDs: append([]string(nil), authorizedAppIDs...),
	}, true
}

// AllowsApp reports whether an app belongs to the authenticated agent scope.
func (s AgentScope) AllowsApp(appID string) bool {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return false
	}
	for _, authorizedAppID := range s.AuthorizedAppIDs {
		if appID == authorizedAppID {
			return true
		}
	}
	return false
}

// WithClientIP attaches the server-resolved request address for the MCP tool
// rate-limit layer. It is never derived from JSON-RPC tool arguments.
func WithClientIP(ctx context.Context, clientIP string) context.Context {
	return context.WithValue(ctx, clientIPContextKey{}, strings.TrimSpace(clientIP))
}

// ClientIPFromContext returns the server-resolved request address when set.
func ClientIPFromContext(ctx context.Context) (string, bool) {
	clientIP, ok := ctx.Value(clientIPContextKey{}).(string)
	return clientIP, ok && clientIP != ""
}

// WithClientUserAgent attaches the MCP client's HTTP user agent for operation
// auditing. It is an HTTP header value, never an MCP tool argument.
func WithClientUserAgent(ctx context.Context, userAgent string) context.Context {
	userAgent = strings.TrimSpace(userAgent)
	if runes := []rune(userAgent); len(runes) > 255 {
		userAgent = string(runes[:255])
	}
	return context.WithValue(ctx, clientUserAgentContextKey{}, userAgent)
}

// ClientUserAgentFromContext returns the server-received MCP user agent.
func ClientUserAgentFromContext(ctx context.Context) (string, bool) {
	userAgent, ok := ctx.Value(clientUserAgentContextKey{}).(string)
	return userAgent, ok && userAgent != ""
}
