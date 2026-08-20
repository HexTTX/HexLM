package bootstrap

import (
	"net/http"

	"hexlm/api"
	"hexlm/database/core"
	"hexlm/internal/mcp"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
)

const mcpRoutePath = "/mcp"

// registerMCPRoutes installs the authenticated Streamable HTTP endpoint before
// static SPA fallback registration.
func registerMCPRoutes(r *gin.Engine) {
	registerMCPRoutesWithDatabase(r, core.DB)
}

func registerMCPRoutesWithDatabase(r *gin.Engine, db *gorm.DB) {
	handler := mcpgo.NewStreamableHTTPHandler(func(request *http.Request) *mcpgo.Server {
		if _, ok := mcp.PrincipalFromContext(request.Context()); !ok {
			return nil
		}
		return newMCPTransportServer()
	}, &mcpgo.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: middleware.DefaultJSONRequestBodyLimit,
	})

	r.Any(mcpRoutePath, middleware.MCPAuthMiddleware(db), gin.WrapH(handler))
}

func newMCPTransportServer() *mcpgo.Server {
	return mcpgo.NewServer(&mcpgo.Implementation{
		Name:    "hexlm",
		Version: api.Version,
	}, &mcpgo.ServerOptions{
		// Keep the tools capability visible while the registry is introduced in
		// the next step. tools/list therefore returns an explicit empty set.
		Capabilities: &mcpgo.ServerCapabilities{Tools: &mcpgo.ToolCapabilities{}},
	})
}
