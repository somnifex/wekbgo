package router

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/handler"
	"github.com/somnifex/wekbgo/internal/mcpserver"
	"github.com/somnifex/wekbgo/internal/middleware"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

func RegisterMCPEndpointRoutes(r *gin.RouterGroup, h *handler.MCPEndpointHandler, g *rbacGuards) {
	if h == nil {
		return
	}
	grp := r.Group("/mcp-endpoints", g.SystemAdmin())
	grp.GET("", h.ListMCPEndpoints)
	grp.GET("/tools", h.ListToolCatalog)
	grp.POST("", h.CreateMCPEndpoint)
	grp.GET("/:endpoint_id", h.GetMCPEndpoint)
	grp.PUT("/:endpoint_id", h.UpdateMCPEndpoint)
	grp.DELETE("/:endpoint_id", h.DeleteMCPEndpoint)
	grp.POST("/:endpoint_id/rotate-token", h.RotateMCPEndpointToken)
}

// RegisterMCPServerRoutes mounts the public MCP server surface at
// /mcp/:endpoint_id. It carries its own bearer-token auth and is registered
// before the global Auth middleware, like the embed public routes.
func RegisterMCPServerRoutes(
	r *gin.Engine,
	srv *mcpserver.Server,
	endpointService interfaces.MCPEndpointService,

) {
	if srv == nil || endpointService == nil {
		return
	}
	h := gin.WrapH(srv.Handler())
	auth := middleware.MCPEndpointAuth(endpointService)
	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		r.Handle(method, handler.MCPEndpointPath+":endpoint_id", auth, h)
	}
}
