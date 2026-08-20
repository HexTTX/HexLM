package bootstrap

import (
	"net/http"
	"testing"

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
	require.True(t, routes[http.MethodGet+" /api/v1/agents/audit/:id"], "/agents/audit/:id param route must be registered")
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
