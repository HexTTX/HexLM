/******************************************************************************
 *  File: internal/bootstrap/routes_mcp.go
 *  Description: Startup bootstrap for routes mcp, with helper functions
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

package bootstrap

import (
	"net/http"

	"hexlm/api"
	"hexlm/internal/mcp"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
)

const mcpRoutePath = "/mcp"

// registerMCPRoutes installs the authenticated Streamable HTTP endpoint before
// static SPA fallback registration. Passing nil lets MCPAuthMiddleware resolve
// core.ActiveDB() dynamically per request after a live web installation.
func registerMCPRoutes(r *gin.Engine) {
	registerMCPRoutesWithDatabase(r, nil)
}

func registerMCPRoutesWithDatabase(r *gin.Engine, db *gorm.DB) {
	handler := mcpgo.NewStreamableHTTPHandler(func(request *http.Request) *mcpgo.Server {
		principal, ok := mcp.PrincipalFromContext(request.Context())
		if !ok {
			return nil
		}
		return newMCPTransportServer(principal)
	}, &mcpgo.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: middleware.DefaultJSONRequestBodyLimit,
	})

	r.Any(mcpRoutePath, middleware.MCPAuthMiddleware(db), gin.WrapH(handler))
}

func newMCPTransportServer(principal mcp.Principal) *mcpgo.Server {
	server := mcpgo.NewServer(&mcpgo.Implementation{
		Name:    "hexlm",
		Version: api.Version,
	}, &mcpgo.ServerOptions{
		Capabilities: &mcpgo.ServerCapabilities{Tools: &mcpgo.ToolCapabilities{}},
	})
	mcp.AddAvailableTools(server, principal)
	return server
}
