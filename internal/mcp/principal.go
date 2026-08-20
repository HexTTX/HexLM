// Package mcp contains HexLM-specific MCP transport identities.
package mcp

import "context"

type principalContextKey struct{}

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
	AuthorizedAppIDs []string
}

// WithPrincipal attaches an authenticated MCP identity to a request context.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

// PrincipalFromContext returns the authenticated MCP identity, when present.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}
